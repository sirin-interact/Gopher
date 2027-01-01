package density

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
)

// Precise is a density function that is computed with doubles, as the versions before 26.3 did. It is slow and meant for the few places where the usual value lies
// too close to a limit to tell on which side the game is.
type Precise func(x, y, z int32) float64

// exact is a part of such a function.
type exact struct {
	at   func(m *memory, x, y, z int32) float64
	tall bool // it may depend on the height
}

// memory keeps what was computed last of the parts that many others ask for: a spline of the land wants the same few noises again and again, and blocks that are next to each other have
// the same corners. Without it one block took a millisecond.
type memory []kept

// kept are some values of one part.
type kept [32]struct {
	x, y, z int32
	known   bool
	v       float64
}

// Precise reads a function, as Function does. It knows only what the files of those versions have.
func (b *Builder) Precise(raw json.RawMessage) (Precise, error) {
	r := &preciseReader{Builder: b, active: map[string]bool{}, known: map[string]exact{}}
	e, err := r.precise(raw)
	if err != nil {
		return nil, err
	}
	memories := &sync.Pool{New: func() any { m := make(memory, r.parts); return &m }}
	return func(x, y, z int32) float64 {
		m := memories.Get().(*memory)
		v := e.at(m, x, y, z)
		memories.Put(m)
		return v
	}, nil
}

// preciseReader reads one function.
type preciseReader struct {
	*Builder
	active map[string]bool
	known  map[string]exact // the parts that are kept, by their JSON
	parts  int
}

// keep makes a part remember its values.
func (b *preciseReader) keep(raw json.RawMessage, e exact) exact {
	part := b.parts
	b.parts++
	of := e.at
	e.at = func(m *memory, x, y, z int32) float64 {
		if !e.tall {
			y = 0
		}
		k := &(*m)[part][(uint32(x)*0x9e3779b1^uint32(y)*0x85ebca6b^uint32(z)*0xc2b2ae35)>>27]
		if !k.known || k.x != x || k.y != y || k.z != z {
			k.v = of(m, x, y, z)
			k.x, k.y, k.z, k.known = x, y, z, true
		}
		return k.v
	}
	b.known[string(raw)] = e
	return e
}

func (b *preciseReader) precise(raw json.RawMessage) (exact, error) {
	if e, ok := b.known[string(raw)]; ok {
		return e, nil
	}
	var v float64
	if json.Unmarshal(raw, &v) == nil {
		return exact{at: func(*memory, int32, int32, int32) float64 { return v }}, nil
	}
	var id string
	if json.Unmarshal(raw, &id) == nil {
		if b.active[id] {
			return exact{}, fmt.Errorf("%w: %q", ErrCircle, id)
		}
		b.active[id] = true
		defer delete(b.active, id)
		file, err := b.files.JSON(kindFunc, id)
		if err != nil {
			return exact{}, err
		}
		p, err := b.precise(file)
		if err != nil {
			return exact{}, fmt.Errorf("%s: %w", id, err)
		}
		return b.keep(raw, p), nil
	}
	f := fields{}
	if err := json.Unmarshal(raw, &f); err != nil {
		return exact{}, fmt.Errorf("%w: %v", ErrUnsupported, err)
	}
	kind, err := text(f, "type")
	if err != nil {
		return exact{}, err
	}
	delete(f, "type")
	// The first mistake stays.
	of := func(name string) exact {
		inner, ok := f[name]
		if !ok && err == nil {
			err = fmt.Errorf("%w: without a %q", ErrUnsupported, name)
		}
		if err != nil {
			return exact{}
		}
		var p exact
		p, err = b.precise(inner)
		return p
	}
	num := func(name string) float64 {
		if err != nil {
			return 0
		}
		var v float64
		v, err = number(f, name)
		return v
	}
	var p exact
	switch kind = strings.TrimPrefix(kind, "minecraft:"); kind {
	case "add", "mul", "min", "max":
		l, r := of("left"), of("right")
		p.tall = l.tall || r.tall
		switch kind {
		case "add":
			p.at = func(m *memory, x, y, z int32) float64 { return l.at(m, x, y, z) + r.at(m, x, y, z) }
		case "mul":
			p.at = func(m *memory, x, y, z int32) float64 { return l.at(m, x, y, z) * r.at(m, x, y, z) }
		case "min":
			p.at = func(m *memory, x, y, z int32) float64 { return min(l.at(m, x, y, z), r.at(m, x, y, z)) }
		default:
			p.at = func(m *memory, x, y, z int32) float64 { return max(l.at(m, x, y, z), r.at(m, x, y, z)) }
		}
	case "abs", "square", "cube", "half_negative", "quarter_negative", "squeeze", "reciprocal", "cache", "blend_density":
		in := of("input")
		do := map[string]func(v float64) float64{
			"abs": math.Abs, "square": func(v float64) float64 { return v * v }, "cube": func(v float64) float64 { return v * v * v },
			"half_negative": func(v float64) float64 { return lessen(v, 0.5) }, "quarter_negative": func(v float64) float64 { return lessen(v, 0.25) },
			"squeeze":    func(v float64) float64 { v = clampF(v, -1, 1); return v/2 - v*v*v/24 },
			"reciprocal": func(v float64) float64 { return 1 / v },
		}[kind]
		if p = in; do != nil {
			p.at = func(m *memory, x, y, z int32) float64 { return do(in.at(m, x, y, z)) }
		}
	case "interval_select":
		in := of("input")
		var limits []float64
		var all []json.RawMessage
		if wrong := errors.Join(json.Unmarshal(f["thresholds"], &limits), json.Unmarshal(f["functions"], &all)); wrong != nil || len(all) != len(limits)+1 {
			return exact{}, fmt.Errorf("%w: an interval_select with %d functions", ErrUnsupported, len(all))
		}
		p.tall = in.tall
		functions := make([]exact, len(all))
		for i, one := range all {
			e, wrong := b.precise(one)
			if wrong != nil {
				return exact{}, wrong
			}
			functions[i] = e
			p.tall = p.tall || e.tall
		}
		p.at = func(m *memory, x, y, z int32) float64 {
			v, k := in.at(m, x, y, z), 0
			for k < len(limits) && !(v < limits[k]) {
				k++
			}
			return functions[k].at(m, x, y, z)
		}
	case "find_top_surface":
		in, high, low, step := of("density"), of("upper_bound"), of("lower_bound"), num("cell_height")
		p.tall = high.tall || low.tall
		p.at = func(m *memory, x, y, z int32) float64 {
			bottom := low.at(m, x, y, z)
			for at := math.Floor(high.at(m, x, y, z)/step) * step; at >= bottom; at -= step {
				if in.at(m, x, int32(at), z) > 0 {
					return at
				}
			}
			return bottom
		}
	case "spline":
		s, wrong := b.preciseSpline(f["spline"])
		if wrong != nil {
			return exact{}, wrong
		}
		p.tall = s.tall
		p.at = func(m *memory, x, y, z int32) float64 { return float64(s.at(m, x, y, z)) }
	case "clamp":
		in, low, high := of("input"), num("min"), num("max")
		p.tall = in.tall
		p.at = func(m *memory, x, y, z int32) float64 { return clampF(in.at(m, x, y, z), low, high) }
	case "range_choice":
		in, low, high, inside, outside := of("input"), num("min_inclusive"), num("max_exclusive"), of("when_in_range"), of("when_out_of_range")
		p.tall = in.tall || inside.tall || outside.tall
		p.at = func(m *memory, x, y, z int32) float64 {
			if v := in.at(m, x, y, z); low <= v && v < high {
				return inside.at(m, x, y, z)
			}
			return outside.at(m, x, y, z)
		}
	case "gradient":
		from, to, first, second := num("from_coordinate"), num("to_coordinate"), num("from_value"), num("to_value")
		axis, wrong := axisOf(f, "axis")
		if err == nil {
			err = wrong
		}
		p.tall = axis == 1
		p.at = func(m *memory, x, y, z int32) float64 {
			t := clampF((float64([3]int32{x, y, z}[axis])-from)/(to-from), 0, 1)
			return first + t*(second-first)
		}
	case "upscale":
		in := of("input")
		u, wrong := b.upscaleNode(f, &parseState{active: map[string]bool{}})
		if wrong != nil {
			return exact{}, wrong
		}
		p = between(in, *u.(*upscale))
	case "blend_alpha":
		p.at = func(*memory, int32, int32, int32) float64 { return 1 }
	case "blend_offset", "beardifier":
		p.at = func(*memory, int32, int32, int32) float64 { return 0 }
	case "noise", "shift_a", "shift_b", "old_blended_noise", "end_outer_islands", "slice", "distance_to_point":
		n, wrong := b.parse(raw, &parseState{active: map[string]bool{}})
		if wrong != nil {
			return exact{}, wrong
		}
		switch n := n.(type) {
		case *noiseVal:
			none := exact{at: func(*memory, int32, int32, int32) float64 { return 0 }}
			dx, dz := none, none
			if f["shift_x"] != nil {
				dx = of("shift_x")
			}
			if f["shift_z"] != nil {
				dz = of("shift_z")
			}
			p.tall = n.y != 0 || dx.tall || dz.tall
			p.at = func(m *memory, x, y, z int32) float64 {
				return n.n.Precise(float64(x)*n.xz+dx.at(m, x, y, z), float64(y)*n.y, float64(z)*n.xz+dz.at(m, x, y, z))
			}
		case *shift:
			p.at = func(_ *memory, x, _, z int32) float64 {
				if n.byZ {
					return n.n.Precise(float64(z)*0.25, float64(x)*0.25, 0) * 4
				}
				return n.n.Precise(float64(x)*0.25, 0, float64(z)*0.25) * 4
			}
		case *blendedVal:
			p.tall = true
			p.at = func(_ *memory, x, y, z int32) float64 { return n.n.Precise(float64(x), float64(y), float64(z)) }
		default: // the islands of the end were made of floats in all versions
			_, flat := n.(*islands)
			p.tall = !flat
			p.at = func(_ *memory, x, y, z int32) float64 { return float64(n.at(x, y, z)) }
		}
		if err == nil {
			p = b.keep(raw, p)
		}
	default:
		return exact{}, fmt.Errorf("%w: the type %q with doubles", ErrUnsupported, kind)
	}
	return p, err
}

// exactSpline is a spline, which all versions compute with floats. Only its coordinates are doubles, until the spline takes them.
type exactSpline struct {
	at   func(m *memory, x, y, z int32) float32
	tall bool
}

func (b *preciseReader) preciseSpline(raw json.RawMessage) (exactSpline, error) {
	var v float64
	if json.Unmarshal(raw, &v) == nil {
		return exactSpline{at: func(*memory, int32, int32, int32) float32 { return float32(v) }}, nil
	}
	var o struct {
		Coordinate json.RawMessage
		Points     []struct {
			Location, Derivative float32
			Value                json.RawMessage
		}
	}
	if err := json.Unmarshal(raw, &o); err != nil || len(o.Points) == 0 {
		return exactSpline{}, fmt.Errorf("%w: a spline of %d points: %v", ErrUnsupported, len(o.Points), err)
	}
	in, err := b.precise(o.Coordinate)
	if err != nil {
		return exactSpline{}, err
	}
	s, tall := &spline{}, in.tall
	for _, p := range o.Points {
		e, err := b.preciseSpline(p.Value)
		if err != nil {
			return exactSpline{}, err
		}
		tall = tall || e.tall
		s.points = append(s.points, splinePoint{p.Location, p.Derivative, &spline{exact: e}})
	}
	return exactSpline{tall: tall, at: func(m *memory, x, y, z int32) float32 {
		return s.mix(float32(in.at(m, x, y, z)), func(p *spline) float32 { return p.exact.at(m, x, y, z) })
	}}, nil
}

// lessen takes a part of a value below 0.
func lessen(v, part float64) float64 {
	if v > 0 {
		return v
	}
	return v * part
}

// between mixes the values at the corners of a cell.
func between(in exact, u upscale) exact {
	mix := func(t, a, b float64) float64 { return a + t*(b-a) }
	return exact{tall: in.tall, at: func(m *memory, x, y, z int32) float64 {
		x0, ix := u.x.base(x)
		y0, iy := u.y.base(y)
		z0, iz := u.z.base(z)
		at := func(i, j, k int32) float64 { return in.at(m, x0+i*u.x.size, y0+j*u.y.size, z0+k*u.z.size) }
		fx, fy, fz := float64(ix)/float64(u.x.size), float64(iy)/float64(u.y.size), float64(iz)/float64(u.z.size)
		side := func(k int32) float64 {
			return mix(fx, mix(fy, at(0, 0, k), at(0, 1, k)), mix(fy, at(1, 0, k), at(1, 1, k)))
		}
		return mix(fz, side(0), side(1))
	}}
}
