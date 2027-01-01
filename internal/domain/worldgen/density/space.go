package density

import (
	"encoding/json"
	"fmt"
	"math"
)

// gradient is a value that runs from one coordinate to another.
type gradient struct {
	axis               int
	from, to           float64
	fromValue, toValue float32
	step               float32
}

func (g *gradient) at(x, y, z int32) float32 {
	coordinate := float64(x)
	switch g.axis {
	case 1:
		coordinate = float64(y)
	case 2:
		coordinate = float64(z)
	}
	c := clampF(coordinate, g.from, g.to)
	return g.fromValue + float32(float32(c-g.from)*g.step)
}

// gradientNode reads {"type": "gradient"}.
func (b *Builder) gradientNode(f fields, s *parseState) (node, error) {
	axis, err := axisOf(f, "axis")
	if err != nil {
		return nil, err
	}
	from, err := number(f, "from_coordinate")
	if err != nil {
		return nil, err
	}
	to, err := number(f, "to_coordinate")
	if err != nil {
		return nil, err
	}
	fromValue, err := number(f, "from_value")
	if err != nil {
		return nil, err
	}
	toValue, err := number(f, "to_value")
	if err != nil {
		return nil, err
	}
	if err := known(f, "axis", "from_coordinate", "to_coordinate", "from_value", "to_value"); err != nil {
		return nil, err
	}
	first, second := float32(fromValue), float32(toValue)
	return &gradient{
		axis:      axis,
		from:      from,
		to:        to,
		fromValue: first,
		toValue:   second,
		step:      (second - first) / float32(to-from),
	}, nil
}

// axisOf returns the place of a field that names an axis.
func axisOf(f fields, name string) (int, error) {
	axis, err := text(f, name)
	if err != nil {
		return 0, err
	}
	switch axis {
	case "x":
		return 0, nil
	case "y":
		return 1, nil
	case "z":
		return 2, nil
	}
	return 0, fmt.Errorf("%w: the axis %q", ErrUnsupported, axis)
}

// clampF keeps a float64 between two others.
func clampF(v, low, high float64) float64 { return math.Min(math.Max(v, low), high) }

// sliceOf is a function of one coordinate of a place.
type sliceOf struct {
	input node
	axis  int
	place float64 // the coordinate the input sees in place of the real one
}

func (s *sliceOf) at(x, y, z int32) float32 {
	px, py, pz := x, y, z
	switch s.axis {
	case 0:
		px = int32(s.place)
	case 1:
		py = int32(s.place)
	default:
		pz = int32(s.place)
	}
	return float32(s.input.at(px, py, pz))
}

// sliceNode reads {"type": "slice"}.
func (b *Builder) sliceNode(f fields, s *parseState) (node, error) {
	in, err := b.sub(f, "input", s)
	if err != nil {
		return nil, err
	}
	axis, err := axisOf(f, "axis")
	if err != nil {
		return nil, err
	}
	place, err := number(f, "coordinate")
	if err != nil {
		return nil, err
	}
	if err := known(f, "input", "axis", "coordinate"); err != nil {
		return nil, err
	}
	return &sliceOf{input: in, axis: axis, place: place}, nil
}

// distanceToPoint is the distance of a block to a place.
type distanceToPoint struct{ a, b, c float32 }

func (d *distanceToPoint) at(x, y, z int32) float32 {
	dx := float32(x) - d.a
	dy := float32(y) - d.b
	dz := float32(z) - d.c
	sum := float32(dx*dx) + float32(dy*dy) + float32(dz*dz)
	return float32(math.Sqrt(float64(sum)))
}

// distanceNode reads {"type": "distance_to_point"}.
func (b *Builder) distanceNode(f fields, s *parseState) (node, error) {
	metric, err := text(f, "metric")
	if err != nil {
		return nil, err
	}
	if metric = stripNamespace(metric); metric != "euclidean" {
		return nil, fmt.Errorf("%w: the metric %q", ErrUnsupported, metric)
	}
	raw, ok := f["point"]
	if !ok {
		return nil, fmt.Errorf("%w: without a point", ErrUnsupported)
	}
	var point [3]float64
	if err := json.Unmarshal(raw, &point); err != nil {
		return nil, fmt.Errorf("%w: the point is not three numbers: %v", ErrUnsupported, err)
	}
	if err := known(f, "metric", "point"); err != nil {
		return nil, err
	}
	return &distanceToPoint{a: float32(point[0]), b: float32(point[1]), c: float32(point[2])}, nil
}

// findTopSurface walks down a column to the first block a density takes.
type findTopSurface struct {
	density, upper, lower node
	cellHeight            int32
}

func (f *findTopSurface) at(x, y, z int32) float32 {
	h := float32(f.cellHeight)
	top := int32(math.Floor(float64(float32(f.upper.at(x, y, z))/h)) * float64(h))
	low := float32(f.lower.at(x, y, z))
	if !(float32(top) > low) {
		return low
	}
	// The first place of the column whose density is above nothing.
	for at := top; float32(at) >= low; at -= f.cellHeight {
		if f.density.at(x, at, z) > 0 {
			return float32(at)
		}
	}
	return low
}

// topSurfaceNode reads {"type": "find_top_surface"}.
func (b *Builder) topSurfaceNode(f fields, s *parseState) (node, error) {
	density, err := b.sub(f, "density", s)
	if err != nil {
		return nil, err
	}
	upper, err := b.sub(f, "upper_bound", s)
	if err != nil {
		return nil, err
	}
	lower, err := b.sub(f, "lower_bound", s)
	if err != nil {
		return nil, err
	}
	height, err := number(f, "cell_height")
	if err != nil {
		return nil, err
	}
	if err := known(f, "density", "upper_bound", "lower_bound", "cell_height"); err != nil {
		return nil, err
	}
	if height != math.Trunc(height) || height <= 0 {
		return nil, fmt.Errorf("%w: a cell height of %v", ErrUnsupported, height)
	}
	return &findTopSurface{density: density, upper: upper, lower: lower, cellHeight: int32(height)}, nil
}

// largestCell is far more than any file of the game has, which is 16.
const largestCell = 1024

// cell is one axis of an upscale: the size of a cell.
type cell struct{ size int32 }

// base returns the start of the cell and how far into it a coordinate is. The
// division goes toward the lower cell, also below zero.
func (c cell) base(at int32) (base, in int32) {
	in = at % c.size
	if in < 0 {
		in += c.size
	}
	return at - in, in
}

// upscale reads an input at the corners of the cells around a block.
type upscale struct {
	input   node
	x, y, z cell
}

func (u *upscale) at(x, y, z int32) float32 {
	x0, ix := u.x.base(x)
	y0, iy := u.y.base(y)
	z0, iz := u.z.base(z)

	// The eight corners of the cell of the block. The index counts x, then y, then z.
	var v [8]float32
	for i := range 8 {
		v[i] = float32(u.input.at(x0+int32(i%2)*u.x.size, y0+int32(i/2%2)*u.y.size, z0+int32(i/4)*u.z.size))
	}

	fx, fy, fz := float32(ix)/float32(u.x.size), float32(iy)/float32(u.y.size), float32(iz)/float32(u.z.size)

	// Along x, then along z, then along y, one rounding per step.
	var xz [4]float32
	for i := range 4 {
		xz[i] = mix(fx, v[2*i], v[2*i+1])
	}
	var zz [2]float32
	for i := range 2 {
		zz[i] = mix(fz, xz[i], xz[i+2])
	}
	return mix(fy, zz[0], zz[1])
}

// mix is one step of an interpolation.
func mix(f float32, p, q float32) float32 { return float32((1-f)*p) + float32(f*q) }

// upscaleNode reads {"type": "upscale"}.
func (b *Builder) upscaleNode(f fields, s *parseState) (node, error) {
	in, err := b.sub(f, "input", s)
	if err != nil {
		return nil, err
	}
	u := upscale{input: in}
	axes := []struct {
		name string
		dst  *cell
	}{
		{"x", &u.x}, {"y", &u.y}, {"z", &u.z},
	}
	for _, a := range axes {
		raw, ok := f[a.name]
		if !ok {
			return nil, fmt.Errorf("%w: without a %q", ErrUnsupported, a.name)
		}
		cell := fields{}
		if err := json.Unmarshal(raw, &cell); err != nil {
			return nil, fmt.Errorf("%w: the %q is not a cell: %v", ErrUnsupported, a.name, err)
		}
		mode, err := text(cell, "mode")
		if err != nil {
			return nil, err
		}
		if mode = stripNamespace(mode); mode != "interpolate_linear" {
			return nil, fmt.Errorf("%w: the mode %q", ErrUnsupported, mode)
		}
		delete(cell, "mode")

		size, err := number(cell, "cell_size")
		if err != nil {
			return nil, err
		}
		delete(cell, "cell_size")
		if err := known(cell); err != nil {
			return nil, fmt.Errorf("%s: %w", a.name, err)
		}
		if size != math.Trunc(size) || size < 1 || size > largestCell {
			return nil, fmt.Errorf("%w: a cell of size %v", ErrUnsupported, size)
		}
		a.dst.size = int32(size)
	}
	if err := known(f, "input", "x", "y", "z"); err != nil {
		return nil, err
	}
	return &u, nil
}
