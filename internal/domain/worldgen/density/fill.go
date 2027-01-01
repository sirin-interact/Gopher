package density

import (
	"fmt"
	"math"
	"math/bits"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// Context is the memory for filling volumes. It belongs to one goroutine at a time.
type Context struct {
	// Beard is what structures change about the ground, or nil.
	Beard Beard

	traits map[node]trait
	known  map[place][]float32
	free   [32][][]float32 // the buffers that are not in use: in each list those with room for 2^i values and less than twice as many
	flats  []flatSpan      // since the last Reset
	curves [][]curve
	room   noise.Room
	grids  map[node]*grid

	guesses []guess // of Rough
	finer   bool
}

// Beard adds to the density around structures.
type Beard interface {
	// Near reports whether anything in a volume may change.
	Near(v *noise.Volume) bool
	// Fill writes what is added to the density of each place.
	Fill(v *noise.Volume, out []float32)
}

// place is a node in a volume, whose values are kept because somebody will ask for them again.
type place struct {
	n node
	v noise.Volume
}

// trait says on what the values of a node depend and whether it is used more than once.
type trait struct {
	flat, tall, shared bool
	mixed              bool // there is an upscale below, whose values may depend on the volume
	grid               bool // the values are kept in a grid
}

// Reset forgets the values and keeps the memory.
func (c *Context) Reset() {
	for k, b := range c.known {
		c.give(b)
		delete(c.known, k)
	}
	c.flats = c.flats[:0]
}

// Fill computes the function for every place of a volume, as the game does it for whole chunks. Below an upscale this may differ from At
// in the last bit.
func (f *Function) Fill(c *Context, v noise.Volume, out []float32) {
	c.begin(f)
	c.fill(f.node, v, out[:v.Len()])
}

func (c *Context) begin(f *Function) {
	if c.known == nil {
		c.known, c.grids = map[place][]float32{}, map[node]*grid{}
	}
	c.traits = f.traits
}

// Take lends memory for so many values, whose content is unknown. Give returns it.
func (c *Context) Take(size int) []float32 {
	if c.known == nil {
		c.known, c.grids = map[place][]float32{}, map[node]*grid{}
	}
	return c.take(size)
}

// Give returns what Take has lent.
func (c *Context) Give(b []float32) { c.give(b) }

// take lends a buffer that holds so many values, and makes one when none is free.
func (c *Context) take(size int) []float32 {
	k := bits.Len(uint(max(size, 1) - 1))
	l := &c.free[k]
	if n := len(*l); n > 0 {
		b := (*l)[n-1]
		*l = (*l)[:n-1]
		return b[:size]
	}
	return make([]float32, size, 1<<k)
}

// give takes a buffer back, with all the room it has.
func (c *Context) give(b []float32) {
	if n := cap(b); n > 0 {
		k := bits.Len(uint(n)) - 1
		c.free[k] = append(c.free[k], b[:n])
	}
}

// values returns the values of a node, not to be changed, and whether they have to be given back.
func (c *Context) values(n node, v noise.Volume) (b []float32, lent bool) {
	if t := c.traits[n]; t.shared && !(t.grid && onGrid(&v)) {
		k := place{n, v}
		b, ok := c.known[k]
		if !ok {
			b = c.take(v.Len())
			c.fill(n, v, b)
			c.known[k] = b
		}
		return b, false
	}
	b = c.take(v.Len())
	c.fill(n, v, b)
	return b, true
}

func (c *Context) done(b []float32, lent bool) {
	if lent {
		c.give(b)
	}
}

// fill writes the values of a node. One that is the same along an axis is computed only once there.
func (c *Context) fill(n node, v noise.Volume, out []float32) {
	if k, ok := constValue(n); ok {
		for i := range out {
			out[i] = k
		}
		return
	}
	t := c.traits[n]
	if !t.tall && v.SY > 1 {
		layer := v
		layer.SY = 1
		b, lent := c.values(n, layer)
		for i, k := range b {
			column := out[i*int(v.SY):][:v.SY]
			for j := range column {
				column[j] = k
			}
		}
		c.done(b, lent)
		return
	}
	if !t.flat && v.SX*v.SZ > 1 {
		column := v
		column.SX, column.SZ = 1, 1
		b, lent := c.values(n, column)
		for i := 0; i < len(out); i += len(b) {
			copy(out[i:], b)
		}
		c.done(b, lent)
		return
	}
	if t.grid && onGrid(&v) {
		c.gather(n, v, out)
		return
	}
	if t.shared {
		if b, ok := c.known[place{n, v}]; ok {
			copy(out, b)
			return
		}
	}
	c.compute(n, v, out)
}

// compute writes the values of a node without looking for shorter ways.
func (c *Context) compute(n node, v noise.Volume, out []float32) {
	switch n := n.(type) {
	case *add:
		c.fill(n.left, v, out)
		if k, ok := constValue(n.right); ok {
			for i := range out {
				out[i] += k
			}
			return
		}
		b, lent := c.values(n.right, v)
		for i, w := range b {
			out[i] += w
		}
		c.done(b, lent)
	case *sub:
		c.fill(n.left, v, out)
		b, lent := c.values(n.right, v)
		for i, w := range b {
			out[i] -= w
		}
		c.done(b, lent)
	case *mul:
		c.fill(n.left, v, out)
		if k, ok := constValue(n.right); ok {
			for i := range out {
				out[i] *= k
			}
			return
		}
		b, lent := c.values(n.right, v)
		for i, w := range b {
			out[i] *= w
		}
		c.done(b, lent)
	case *div:
		c.fill(n.left, v, out)
		b, lent := c.values(n.right, v)
		for i, w := range b {
			out[i] /= w
		}
		c.done(b, lent)
	case *minN:
		c.fill(n.left, v, out)
		b, lent := c.values(n.right, v)
		for i, w := range b {
			out[i] = min(out[i], w)
		}
		c.done(b, lent)
	case *maxN:
		c.fill(n.left, v, out)
		b, lent := c.values(n.right, v)
		for i, w := range b {
			out[i] = max(out[i], w)
		}
		c.done(b, lent)
	case *absN:
		c.fill(n.input, v, out)
		for i, a := range out {
			out[i] = float32(math.Abs(float64(a)))
		}
	case *square:
		c.fill(n.input, v, out)
		for i, a := range out {
			out[i] = a * a
		}
	case *cube:
		c.fill(n.input, v, out)
		for i, a := range out {
			out[i] = a * a * a
		}
	case *negate:
		c.fill(n.input, v, out)
		for i, a := range out {
			out[i] = -a
		}
	case *reciprocal:
		c.fill(n.input, v, out)
		for i, a := range out {
			out[i] = 1 / a
		}
	case *sqrt:
		c.fill(n.input, v, out)
		for i, a := range out {
			out[i] = float32(math.Sqrt(float64(a)))
		}
	case *log:
		c.fill(n.input, v, out)
		for i, a := range out {
			out[i] = float32(random.Log(float64(a)))
		}
	case *sign:
		c.fill(n.input, v, out)
		for i, a := range out {
			switch {
			case a > 0:
				out[i] = 1
			case a < 0:
				out[i] = -1
			}
		}
	case *halved:
		c.fill(n.input, v, out)
		for i, a := range out {
			if !(a > 0) {
				out[i] = a * n.factor
			}
		}
	case *squeeze:
		c.fill(n.input, v, out)
		for i, a := range out {
			a = clamp(a, -1, 1)
			out[i] = a/2 - float32(a*a*a)/24
		}
	case *clampN:
		if c.byLayers(n.input, v, out, func(low, high float32) node {
			switch {
			case high <= n.low:
				return n.ends[0]
			case low >= n.high:
				return n.ends[1]
			}
			return nil
		}, n) {
			return
		}
		c.fill(n.input, v, out)
		for i, a := range out {
			out[i] = clamp(a, n.low, n.high)
		}
	case *cache:
		c.fill(n.input, v, out)
	case *blendDensity:
		c.fill(n.input, v, out)
	case *lerp:
		c.lerp(n, v, out)
	case *rangeChoice:
		if c.byLayers(n.input, v, out, func(low, high float32) node {
			switch {
			case low >= n.low && high < n.high:
				return n.inRange
			case high < n.low || low >= n.high:
				return n.outRange
			}
			return nil
		}, n) {
			return
		}
		c.fillChoice(n.input, []node{n.inRange, n.outRange}, v, out, func(a float32) int {
			if n.low <= a && a < n.high {
				return 0
			}
			return 1
		})
	case *intervalSelect:
		c.fillChoice(n.input, n.functions, v, out, func(a float32) int {
			k := 0
			for k < len(n.thresholds) && a >= n.thresholds[k] {
				k++
			}
			return k
		})
	case beardifier:
		if c.Beard != nil {
			v := v // the beard asks for a pointer of its own
			c.Beard.Fill(&v, out)
		} else {
			clear(out)
		}
	case *noiseVal:
		c.noise(n, v, out)
	case *blendedVal:
		n.n.Fill(&c.room, out, &v)
	case *sliceOf:
		at := v
		switch n.axis {
		case 0:
			at.X, at.DX = int32(n.place), 0
		case 1:
			at.Y, at.DY = int32(n.place), 0
		default:
			at.Z, at.DZ = int32(n.place), 0
		}
		c.fill(n.input, at, out)
	case *upscale:
		c.upscale(n, v, out)
	case *spline:
		c.spline(n, v, out)
	case *findTopSurface:
		if v.SY == 1 {
			c.top(n, v, out)
			return
		}
		each(v, func(i int, x, y, z int32) { out[i] = n.at(x, y, z) })
	case *islands:
		c.fillIslands(n, v, out)
	case *shift, *gradient, *distanceToPoint:
		each(v, func(i int, x, y, z int32) { out[i] = n.at(x, y, z) })
	default:
		panic(fmt.Sprintf("density: %T cannot fill a volume", n))
	}
}

// each walks a volume in the order of its values.
func each(v noise.Volume, do func(i int, x, y, z int32)) {
	i := 0
	for x := range v.SX {
		for z := range v.SZ {
			for y := range v.SY {
				do(i, v.X+x*v.DX, v.Y+y*v.DY, v.Z+z*v.DZ)
				i++
			}
		}
	}
}

func (c *Context) lerp(n *lerp, v noise.Volume, out []float32) {
	t, lentT := c.values(n.alpha, v)
	some, others := false, false // of the places want the second value, or the first
	for _, a := range t {
		some, others = some || a != 0, others || a != 1
	}
	switch {
	case !others:
		c.fill(n.second, v, out)
	case !some:
		c.fill(n.first, v, out)
	default:
		c.fill(n.first, v, out)
		b, lent := c.values(n.second, v)
		for i, w := range b {
			out[i] = lerpV(t[i], out[i], w)
		}
		c.done(b, lent)
	}
	c.done(t, lentT)
}

// fillChoice computes only the functions that some place takes.
func (c *Context) fillChoice(input node, of []node, v noise.Volume, out []float32, which func(float32) int) {
	if t := c.traits[input]; !t.flat && t.tall && v.SY > 1 {
		c.fillRuns(input, of, v, out, which)
		return
	}
	in, lent := c.values(input, v)
	var used uint64
	for _, a := range in {
		used |= 1 << which(a)
	}
	for k, n := range of {
		switch {
		case used>>k&1 == 0:
			continue
		case used == 1<<k:
			c.fill(n, v, out)
			c.done(in, lent)
			return
		}
		if w, ok := constValue(n); ok {
			for i, a := range in {
				if which(a) == k {
					out[i] = w
				}
			}
			continue
		}
		b, lentB := c.values(n, v)
		for i, a := range in {
			if which(a) == k {
				out[i] = b[i]
			}
		}
		c.done(b, lentB)
	}
	c.done(in, lent)
}

// fillRuns is fillChoice for an input that depends on the height alone: the volume falls apart into layers that take one function each.
func (c *Context) fillRuns(input node, of []node, v noise.Volume, out []float32, which func(float32) int) {
	column := v
	column.SX, column.SZ = 1, 1
	in, lent := c.values(input, column)
	for from := 0; from < len(in); {
		k, to := which(in[from]), from+1
		for to < len(in) && which(in[to]) == k {
			to++
		}
		part := v
		part.Y, part.SY = v.Y+int32(from)*v.DY, int32(to-from)
		if w, ok := constValue(of[k]); ok {
			for i := from; i < len(out); i += len(in) {
				layer := out[i : i+to-from]
				for j := range layer {
					layer[j] = w
				}
			}
		} else if to-from == len(in) {
			c.fill(of[k], v, out)
		} else {
			b, lentB := c.values(of[k], part)
			for i, j := from, 0; i < len(out); i, j = i+len(in), j+to-from {
				copy(out[i:i+to-from], b[j:])
			}
			c.done(b, lentB)
		}
		from = to
	}
	c.done(in, lent)
}

func (c *Context) noise(n *noiseVal, v noise.Volume, out []float32) {
	if n.shiftX == nil && n.shiftY == nil && n.shiftZ == nil {
		n.n.Fill(&c.room, out, &v, n.xz, n.y)
		return
	}
	var moved [3][]float32
	var lent [3]bool
	for i, s := range [3]node{n.shiftX, n.shiftY, n.shiftZ} {
		if s != nil {
			moved[i], lent[i] = c.values(s, v)
		}
	}
	i := 0
	for x := range v.SX {
		for z := range v.SZ {
			for y := range v.SY {
				out[i] = n.n.Get(float64(float64(v.X+x*v.DX)*n.xz)+by(moved[0], i), float64(float64(v.Y+y*v.DY)*n.y)+by(moved[1], i),
					float64(float64(v.Z+z*v.DZ)*n.xz)+by(moved[2], i))
				i++
			}
		}
	}
	for i := range moved {
		c.done(moved[i], lent[i])
	}
}

// by is what a shift adds to a coordinate at one place, and nothing where there is no shift.
func by(of []float32, i int) float64 {
	if of == nil {
		return 0
	}
	return float64(of[i])
}

// corners returns the cells that some places of an axis touch, as the first corner, how many there are and how far they are apart.
func (k cell) corners(at, count, step int32) (first, corners, apart int32) {
	if k.size == 1 {
		return at, count, step
	}
	first, _ = k.base(at)
	last, in := k.base(at + (count-1)*step)
	corners = (last-first)/k.size + 1
	if in != 0 || count > 1 && step%k.size != 0 || at != first {
		corners++
	}
	return first, corners, k.size
}

// split returns the corner below a place and how far it is on the way to the next.
func (k cell) split(at, first, i int32) (corner int, in float32) {
	if k.size == 1 {
		return int(i), 0
	}
	base, rest := k.base(at)
	return int((base - first) / k.size), float32(rest) / float32(k.size)
}

// upscale mixes the corners of cells: along x, then z, then y. The last axis that is mixed has another formula than for a single block,
// as in the game.
func (c *Context) upscale(n *upscale, v noise.Volume, out []float32) {
	alongX, alongZ := mix, mix
	switch {
	case n.y.size > 1:
	case n.z.size > 1:
		alongZ = mixV
	default:
		alongX = mixV
	}
	var k noise.Volume
	k.X, k.SX, k.DX = n.x.corners(v.X, v.SX, v.DX)
	k.Y, k.SY, k.DY = n.y.corners(v.Y, v.SY, v.DY)
	k.Z, k.SZ, k.DZ = n.z.corners(v.Z, v.SZ, v.DZ)
	b, lent := c.values(n.input, k)
	nz, ny := int(k.SZ), int(k.SY)
	side := c.take(nz * ny) // the cells between two corners of x
	line := c.take(ny)
	i := 0
	for x := range v.SX {
		ix, fx := n.x.split(v.X+x*v.DX, k.X, x)
		p := b[ix*nz*ny:][:nz*ny]
		if fx == 0 {
			copy(side, p)
		} else {
			q := b[(ix+1)*nz*ny:][:nz*ny]
			for j := range side {
				side[j] = alongX(fx, p[j], q[j])
			}
		}
		for z := range v.SZ {
			iz, fz := n.z.split(v.Z+z*v.DZ, k.Z, z)
			p := side[iz*ny:][:ny]
			if fz == 0 {
				copy(line, p)
			} else {
				q := side[(iz+1)*ny:][:ny]
				for j := range line {
					line[j] = alongZ(fz, p[j], q[j])
				}
			}
			for y := range v.SY {
				iy, fy := n.y.split(v.Y+y*v.DY, k.Y, y)
				w := line[iy]
				if fy != 0 {
					w = mixV(fy, w, line[iy+1])
				}
				out[i] = w
				i++
			}
		}
	}
	c.give(line)
	c.give(side)
	c.done(b, lent)
}

// curve is a coordinate of a spline with its values.
type curve struct {
	n    node
	b    []float32
	lent bool
}

// spline computes all coordinates for the volume first and then one place after the other.
func (c *Context) spline(n *spline, v noise.Volume, out []float32) {
	var l []curve
	if k := len(c.curves); k > 0 {
		l, c.curves = c.curves[k-1][:0], c.curves[:k-1]
	}
	l = c.coordinates(n, v, l)
	for i := range out {
		out[i] = n.from(l, i)
	}
	for _, k := range l {
		c.done(k.b, k.lent)
	}
	c.curves = append(c.curves, l)
}

func (c *Context) coordinates(n *spline, v noise.Volume, l []curve) []curve {
	if n.fixed != nil {
		return l
	}
	known := false
	for i := range l {
		known = known || l[i].n == n.coordinate
	}
	if !known {
		b, lent := c.values(n.coordinate, v)
		l = append(l, curve{n.coordinate, b, lent})
	}
	for i := range n.points {
		l = c.coordinates(n.points[i].value, v, l)
	}
	return l
}

// from is at with coordinates that are computed already.
func (s *spline) from(l []curve, i int) float32 {
	if s.fixed != nil {
		return *s.fixed
	}
	for k := range l {
		if l[k].n == s.coordinate {
			return s.mix(l[k].b[i], func(p *spline) float32 { return p.from(l, i) })
		}
	}
	panic("density: a spline without its coordinate")
}

// inspect finds out what the values of a node and of all below depend on.
func inspect(n node, seen map[node]trait) trait {
	if n == nil {
		return trait{}
	}
	if _, ok := constValue(n); ok {
		return trait{}
	}
	if t, ok := seen[n]; ok {
		t.shared = true
		seen[n] = t
		return t
	}
	var t trait
	of := func(l ...node) {
		for _, k := range l {
			i := inspect(k, seen)
			t.flat, t.tall, t.mixed = t.flat || i.flat, t.tall || i.tall, t.mixed || i.mixed
		}
	}
	switch n := n.(type) {
	case *add:
		of(n.left, n.right)
	case *sub:
		of(n.left, n.right)
	case *mul:
		of(n.left, n.right)
	case *div:
		of(n.left, n.right)
	case *minN:
		of(n.left, n.right)
	case *maxN:
		of(n.left, n.right)
	case *absN:
		of(n.input)
	case *square:
		of(n.input)
	case *cube:
		of(n.input)
	case *negate:
		of(n.input)
	case *reciprocal:
		of(n.input)
	case *sqrt:
		of(n.input)
	case *log:
		of(n.input)
	case *sign:
		of(n.input)
	case *halved:
		of(n.input)
	case *squeeze:
		of(n.input)
	case *clampN:
		of(n.input)
	case *blendDensity:
		of(n.input)
	case *cache:
		of(n.input)
		t.shared = true
	case *lerp:
		of(n.alpha, n.first, n.second)
	case *rangeChoice:
		of(n.input, n.inRange, n.outRange)
	case *intervalSelect:
		of(n.input)
		of(n.functions...)
	case *noiseVal:
		of(n.shiftX, n.shiftY, n.shiftZ)
		t.flat, t.tall = t.flat || n.xz != 0, t.tall || n.y != 0
	case *shift, *islands:
		t.flat = true
	case *gradient:
		t.flat, t.tall = n.axis != 1, n.axis == 1
	case *sliceOf:
		of(n.input)
		if n.axis == 1 {
			t.tall = false
		}
	case *findTopSurface:
		of(n.density, n.upper, n.lower)
		t.tall = inspect(n.upper, seen).tall || inspect(n.lower, seen).tall
	case *upscale:
		of(n.input)
		t.mixed = true
	case *spline:
		var walk func(s *spline)
		walk = func(s *spline) {
			if s.fixed == nil {
				of(s.coordinate)
				for i := range s.points {
					walk(s.points[i].value)
				}
			}
		}
		walk(n)
	default: // the old noise, distances and beards
		t.flat, t.tall = true, true
	}
	seen[n] = t
	return t
}
