package density

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

// Precise is a density function that is computed with doubles, as the versions before 26.3 did. It is slow and meant for the few places where the usual value lies
// too close to a limit to tell on which side the game is.
type Precise func(x, y, z int32) float64

// Precise reads a function, as Function does. It knows only what the files of those versions have.
func (b *Builder) Precise(raw json.RawMessage) (Precise, error) {
	return b.precise(raw, map[string]bool{})
}

func (b *Builder) precise(raw json.RawMessage, active map[string]bool) (Precise, error) {
	var v float64
	if json.Unmarshal(raw, &v) == nil {
		return func(_, _, _ int32) float64 { return v }, nil
	}
	var id string
	if json.Unmarshal(raw, &id) == nil {
		if active[id] {
			return nil, fmt.Errorf("%w: %q", ErrCircle, id)
		}
		active[id] = true
		defer delete(active, id)
		file, err := b.files.JSON(kindFunc, id)
		if err != nil {
			return nil, err
		}
		p, err := b.precise(file, active)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
		return p, nil
	}
	f := fields{}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
	}
	kind, err := text(f, "type")
	if err != nil {
		return nil, err
	}
	delete(f, "type")
	// The first mistake stays.
	of := func(name string) Precise {
		inner, ok := f[name]
		if !ok && err == nil {
			err = fmt.Errorf("%w: without a %q", ErrUnsupported, name)
		}
		if err != nil {
			return nil
		}
		var p Precise
		p, err = b.precise(inner, active)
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
	var p Precise
	switch kind = strings.TrimPrefix(kind, "minecraft:"); kind {
	case "add", "mul", "min", "max":
		l, r := of("left"), of("right")
		switch kind {
		case "add":
			p = func(x, y, z int32) float64 { return l(x, y, z) + r(x, y, z) }
		case "mul":
			p = func(x, y, z int32) float64 { return l(x, y, z) * r(x, y, z) }
		case "min":
			p = func(x, y, z int32) float64 { return min(l(x, y, z), r(x, y, z)) }
		default:
			p = func(x, y, z int32) float64 { return max(l(x, y, z), r(x, y, z)) }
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
			p = func(x, y, z int32) float64 { return do(in(x, y, z)) }
		}
	case "clamp":
		in, low, high := of("input"), num("min"), num("max")
		p = func(x, y, z int32) float64 { return clampF(in(x, y, z), low, high) }
	case "range_choice":
		in, low, high, inside, outside := of("input"), num("min_inclusive"), num("max_exclusive"), of("when_in_range"), of("when_out_of_range")
		p = func(x, y, z int32) float64 {
			if v := in(x, y, z); low <= v && v < high {
				return inside(x, y, z)
			}
			return outside(x, y, z)
		}
	case "gradient":
		from, to, first, second := num("from_coordinate"), num("to_coordinate"), num("from_value"), num("to_value")
		axis, wrong := axisOf(f, "axis")
		if err == nil {
			err = wrong
		}
		p = func(x, y, z int32) float64 {
			t := clampF((float64([3]int32{x, y, z}[axis])-from)/(to-from), 0, 1)
			return first + t*(second-first)
		}
	case "upscale":
		in := of("input")
		u, wrong := b.upscaleNode(f, &parseState{active: map[string]bool{}})
		if wrong != nil {
			return nil, wrong
		}
		p = between(in, *u.(*upscale))
	case "blend_alpha":
		p = func(_, _, _ int32) float64 { return 1 }
	case "blend_offset", "beardifier":
		p = func(_, _, _ int32) float64 { return 0 }
	case "noise", "shift_a", "shift_b", "old_blended_noise", "end_outer_islands", "slice", "distance_to_point":
		n, wrong := b.parse(raw, &parseState{active: map[string]bool{}})
		if wrong != nil {
			return nil, wrong
		}
		switch n := n.(type) {
		case *noiseVal:
			none := func(_, _, _ int32) float64 { return 0 }
			dx, dz := none, none
			if f["shift_x"] != nil {
				dx = of("shift_x")
			}
			if f["shift_z"] != nil {
				dz = of("shift_z")
			}
			p = func(x, y, z int32) float64 {
				return n.n.Precise(float64(x)*n.xz+dx(x, y, z), float64(y)*n.y, float64(z)*n.xz+dz(x, y, z))
			}
		case *shift:
			p = func(x, _, z int32) float64 {
				if n.byZ {
					return n.n.Precise(float64(z)*0.25, float64(x)*0.25, 0) * 4
				}
				return n.n.Precise(float64(x)*0.25, 0, float64(z)*0.25) * 4
			}
		case *blendedVal:
			p = func(x, y, z int32) float64 { return n.n.Precise(float64(x), float64(y), float64(z)) }
		default: // the islands of the end were made of floats in all versions
			p = func(x, y, z int32) float64 { return float64(n.at(x, y, z)) }
		}
	default:
		return nil, fmt.Errorf("%w: the type %q with doubles", ErrUnsupported, kind)
	}
	return p, err
}

// lessen takes a part of a value below 0.
func lessen(v, part float64) float64 {
	if v > 0 {
		return v
	}
	return v * part
}

// between mixes the values at the corners of a cell.
func between(in Precise, u upscale) Precise {
	mix := func(t, a, b float64) float64 { return a + t*(b-a) }
	return func(x, y, z int32) float64 {
		x0, ix := u.x.base(x)
		y0, iy := u.y.base(y)
		z0, iz := u.z.base(z)
		at := func(i, j, k int32) float64 { return in(x0+i*u.x.size, y0+j*u.y.size, z0+k*u.z.size) }
		fx, fy, fz := float64(ix)/float64(u.x.size), float64(iy)/float64(u.y.size), float64(iz)/float64(u.z.size)
		side := func(k int32) float64 {
			return mix(fx, mix(fy, at(0, 0, k), at(0, 1, k)), mix(fy, at(1, 0, k), at(1, 1, k)))
		}
		return mix(fz, side(0), side(1))
	}
}
