package density

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// Blocks computes a function block by block, for one box of blocks after the other. What costs much in such functions is known at the
// corners of cells only and mixed between them. So the corners often tell already that a whole cell is above or below zero, and nobody
// needs its values. It belongs to one goroutine at a time.
type Blocks struct {
	X, Y, Z    int32 // how many blocks a cell has
	SX, SY, SZ int32 // how many cells the box has

	c     *Context
	f     *Function
	cell  noise.Volume // the current cell
	shape noise.Volume // of the corners
	i     int32        // the lowest corner of the cell in the shape
	open  int32        // the layer of cells from which on all is below zero, and has no corners
	above bool         // the cell is there
	now   uint32       // the number of the cell, for what is known about it
	parts []part
	mixed int // how many parts have corners
	root  int
}

// part is a node that is computed for each block.
type part struct {
	n         node
	kids      [3]int
	corners   []float32 // of an upscale
	buffer    []float32
	values    []float32 // of the cell, maybe the buffer of another part
	low, high float32   // no value of the cell is outside
	bounded   uint32    // the cell that low and high are for
	known     uint32    // the cell that values are for
	rough     bool      // the corners are those of Rough
}

// Blocks prepares the function. The box that Begin gets has to begin at the corner of a cell and to end at one.
func (f *Function) Blocks() *Blocks {
	b := &Blocks{f: f}
	b.root = b.add(f.node, map[node]int{})
	if b.X == 0 {
		b.X, b.Y, b.Z = 4, 8, 4
	}
	for i := range b.parts {
		b.parts[i].buffer = make([]float32, b.X*b.Y*b.Z)
	}
	f.once.Do(func() {
		if b.keepsSides() {
			f.sides = &sides{}
		}
	})
	return b
}

func (b *Blocks) add(n node, seen map[node]int) int {
	if i, ok := seen[n]; ok {
		return i
	}
	p := part{n: n}
	of := func(l ...node) {
		for i, k := range l {
			p.kids[i] = b.add(k, seen)
		}
	}
	switch n := n.(type) {
	case *add:
		of(n.left, n.right)
	case *sub:
		of(n.left, n.right)
	case *mul:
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
	case *squeeze:
		of(n.input)
	case *clampN:
		of(n.input)
	case *halved:
		of(n.input)
	case *cache:
		of(n.input)
	case *blendDensity:
		of(n.input)
	case *rangeChoice:
		of(n.input, n.inRange, n.outRange)
	case *upscale:
		if b.X == 0 {
			b.X, b.Y, b.Z = n.x.size, n.y.size, n.z.size
		}
	}
	b.parts = append(b.parts, p)
	seen[n] = len(b.parts) - 1
	return len(b.parts) - 1
}

// mixes reports whether an upscale has the cells that all share.
func (b *Blocks) mixes(n *upscale) bool {
	return n.x.size == b.X && n.y.size == b.Y && n.z.size == b.Z && b.Y > 1
}

// Begin goes to another box and computes the corners of its cells.
func (b *Blocks) Begin(c *Context, v noise.Volume) { b.BeginBelow(c, v, v.SY/b.Y) }

// BeginBelow is Begin for somebody who knows from Open that all cells from a layer on are below zero, and needs no values of them.
func (b *Blocks) BeginBelow(c *Context, v noise.Volume, layers int32) {
	c.begin(b.f)
	b.c, b.open = c, layers
	b.SX, b.SY, b.SZ = v.SX/b.X, v.SY/b.Y, v.SZ/b.Z
	b.cell = noise.Volume{X: v.X, Y: v.Y, Z: v.Z, SX: b.X, SY: b.Y, SZ: b.Z, DX: 1, DY: 1, DZ: 1}
	b.shape = noise.Volume{X: v.X, Y: v.Y, Z: v.Z, SX: b.SX + 1, SY: layers + 1, SZ: b.SZ + 1, DX: b.X, DY: b.Y, DZ: b.Z}
	b.mixed = 0
	for i := range b.parts {
		p := &b.parts[i]
		if n, ok := p.n.(*upscale); ok && b.mixes(n) {
			b.mixed++
			if size := b.shape.Len(); cap(p.corners) < size {
				p.corners = make([]float32, size)
			} else {
				p.corners = p.corners[:size]
			}
			if b.f.sides == nil {
				c.fill(n.input, b.shape, p.corners)
			}
		}
	}
	if b.f.sides != nil {
		b.fillCorners()
	}
	b.now++
}

// Go goes to a cell of the box.
func (b *Blocks) Go(x, y, z int32) {
	b.now++
	b.cell.X, b.cell.Y, b.cell.Z = b.shape.X+x*b.X, b.shape.Y+y*b.Y, b.shape.Z+z*b.Z
	b.i, b.above = (x*b.shape.SZ+z)*b.shape.SY+y, y >= b.open
}

// Bounds returns two numbers that no value of the cell is outside of.
func (b *Blocks) Bounds() (low, high float32) {
	if b.above {
		return -endless, -Surely
	}
	return b.bounds(b.root)
}

// Values returns the values of the cell by x, z and y, until the next Go. Of a cell above all corners they only say that they are below zero.
func (b *Blocks) Values() []float32 {
	if b.above {
		out := b.parts[b.root].buffer
		for i := range out {
			out[i] = -Surely
		}
		return out
	}
	return b.values(b.root)
}

const endless = math.MaxFloat32

// wider makes room for the last bits, which a mixed value can be off.
func wider(low, high float32) (float32, float32) {
	const bits = 1.0 / (1 << 20)
	return low - float32(max(low, -low)*bits), high + float32(max(high, -high)*bits)
}

func (b *Blocks) bounds(i int) (low, high float32) {
	p := &b.parts[i]
	if p.bounded == b.now {
		return p.low, p.high
	}
	low, high = b.bound(p)
	p.low, p.high, p.bounded = max(low, -endless), min(high, endless), b.now
	return p.low, p.high
}

func (b *Blocks) bound(p *part) (low, high float32) {
	if k, ok := constValue(p.n); ok {
		return k, k
	}
	switch n := p.n.(type) {
	case *add:
		al, ah := b.bounds(p.kids[0])
		bl, bh := b.bounds(p.kids[1])
		return al + bl, ah + bh
	case *sub:
		al, ah := b.bounds(p.kids[0])
		bl, bh := b.bounds(p.kids[1])
		return al - bh, ah - bl
	case *mul:
		al, ah := b.bounds(p.kids[0])
		bl, bh := b.bounds(p.kids[1])
		return min(al*bl, al*bh, ah*bl, ah*bh), max(al*bl, al*bh, ah*bl, ah*bh)
	case *minN:
		al, ah := b.bounds(p.kids[0])
		bl, bh := b.bounds(p.kids[1])
		return min(al, bl), min(ah, bh)
	case *maxN:
		al, ah := b.bounds(p.kids[0])
		bl, bh := b.bounds(p.kids[1])
		return max(al, bl), max(ah, bh)
	case *absN:
		return size(b.bounds(p.kids[0]))
	case *square:
		l, h := size(b.bounds(p.kids[0]))
		return l * l, h * h
	case *cube:
		l, h := b.bounds(p.kids[0])
		return l * l * l, h * h * h
	case *negate:
		l, h := b.bounds(p.kids[0])
		return -h, -l
	case *squeeze:
		l, h := b.bounds(p.kids[0])
		return wider(n.of(l), n.of(h))
	case *clampN:
		l, h := b.bounds(p.kids[0])
		return clamp(l, n.low, n.high), clamp(h, n.low, n.high)
	case *halved:
		if n.factor >= 0 {
			l, h := b.bounds(p.kids[0])
			return n.of(l), n.of(h)
		}
	case *cache, *blendDensity:
		return b.bounds(p.kids[0])
	case *rangeChoice:
		switch l, h := b.bounds(p.kids[0]); {
		case l >= n.low && h < n.high:
			return b.bounds(p.kids[1])
		case h < n.low || l >= n.high:
			return b.bounds(p.kids[2])
		}
		al, ah := b.bounds(p.kids[1])
		bl, bh := b.bounds(p.kids[2])
		return min(al, bl), max(ah, bh)
	case *upscale:
		if p.corners != nil {
			var k [8]float32
			b.corners(p, &k)
			return wider(min(k[0], k[1], k[2], k[3], k[4], k[5], k[6], k[7]), max(k[0], k[1], k[2], k[3], k[4], k[5], k[6], k[7]))
		}
	case *gradient:
		v := &b.cell
		l, h := n.at(v.X, v.Y, v.Z), n.at(v.X+v.SX-1, v.Y+v.SY-1, v.Z+v.SZ-1)
		return min(l, h), max(l, h)
	case beardifier:
		if b.c.Beard == nil || !b.c.Beard.Near(&b.cell) {
			return 0, 0
		}
	}
	return -endless, endless
}

// size returns the bounds of how far the values between two bounds are from zero.
func size(low, high float32) (float32, float32) {
	switch {
	case low >= 0:
		return low, high
	case high <= 0:
		return -high, -low
	}
	return 0, max(-low, high)
}

// corners returns the values at the corners of the cell, by x, z and y.
func (b *Blocks) corners(p *part, to *[8]float32) {
	z, x := b.shape.SY, b.shape.SY*b.shape.SZ
	k := p.corners[b.i:]
	*to = [8]float32{k[0], k[1], k[z], k[z+1], k[x], k[x+1], k[x+z], k[x+z+1]}
}

func (b *Blocks) values(i int) []float32 {
	p := &b.parts[i]
	if p.known != b.now {
		p.known, p.values = b.now, b.compute(i)
	}
	return p.values
}

func (b *Blocks) compute(i int) []float32 {
	p := &b.parts[i]
	out := p.buffer
	if low, high := b.bounds(i); low == high {
		for i := range out {
			out[i] = low
		}
		return out
	}
	switch n := p.n.(type) {
	case *add:
		l := b.values(p.kids[0])
		if k, h := b.bounds(p.kids[1]); k == h {
			if k == 0 {
				return l
			}
			for i, a := range l[:len(out)] {
				out[i] = a + k
			}
			return out
		}
		r := b.values(p.kids[1])[:len(out)]
		for i, a := range l[:len(out)] {
			out[i] = a + r[i]
		}
	case *sub:
		l, r := b.values(p.kids[0])[:len(out)], b.values(p.kids[1])[:len(out)]
		for i := range out {
			out[i] = l[i] - r[i]
		}
	case *mul:
		l := b.values(p.kids[0])[:len(out)]
		if k, h := b.bounds(p.kids[1]); k == h {
			for i := range out {
				out[i] = l[i] * k
			}
			return out
		}
		r := b.values(p.kids[1])[:len(out)]
		for i := range out {
			out[i] = l[i] * r[i]
		}
	case *minN, *maxN:
		_, least := n.(*minN)
		al, ah := b.bounds(p.kids[0])
		bl, bh := b.bounds(p.kids[1])
		switch {
		case least && ah <= bl, !least && al >= bh:
			return b.values(p.kids[0])
		case least && bh <= al, !least && bl >= ah:
			return b.values(p.kids[1])
		}
		l, r := b.values(p.kids[0])[:len(out)], b.values(p.kids[1])[:len(out)]
		if least {
			for i := range out {
				out[i] = min(l[i], r[i])
			}
		} else {
			for i := range out {
				out[i] = max(l[i], r[i])
			}
		}
	case *absN:
		l := b.values(p.kids[0])[:len(out)]
		for i := range out {
			out[i] = float32(math.Abs(float64(l[i])))
		}
	case *square:
		l := b.values(p.kids[0])[:len(out)]
		for i := range out {
			out[i] = l[i] * l[i]
		}
	case *cube:
		l := b.values(p.kids[0])[:len(out)]
		for i := range out {
			out[i] = l[i] * l[i] * l[i]
		}
	case *negate:
		l := b.values(p.kids[0])[:len(out)]
		for i := range out {
			out[i] = -l[i]
		}
	case *squeeze:
		l := b.values(p.kids[0])[:len(out)]
		for i := range out {
			out[i] = n.of(l[i])
		}
	case *clampN:
		l := b.values(p.kids[0])[:len(out)]
		for i := range out {
			out[i] = clamp(l[i], n.low, n.high)
		}
	case *halved:
		l := b.values(p.kids[0])[:len(out)]
		for i := range out {
			out[i] = n.of(l[i])
		}
	case *cache, *blendDensity:
		return b.values(p.kids[0])
	case *rangeChoice:
		switch l, h := b.bounds(p.kids[0]); {
		case l >= n.low && h < n.high:
			return b.values(p.kids[1])
		case h < n.low || l >= n.high:
			return b.values(p.kids[2])
		}
		in, l, r := b.values(p.kids[0])[:len(out)], b.values(p.kids[1])[:len(out)], b.values(p.kids[2])[:len(out)]
		for i, a := range in {
			if n.low <= a && a < n.high {
				out[i] = l[i]
			} else {
				out[i] = r[i]
			}
		}
	case *upscale:
		if p.corners == nil {
			b.fill(p.n, out)
			break
		}
		b.mix(p, out)
	default:
		b.fill(p.n, out)
	}
	return out
}

// fill computes a node that has no corners.
func (b *Blocks) fill(n node, out []float32) {
	b.c.begin(b.f)
	b.c.fill(n, b.cell, out)
}

// mix does for one cell what Context.upscale does for a volume.
func (b *Blocks) mix(p *part, out []float32) {
	var k [8]float32
	b.corners(p, &k)
	i := 0
	for x := range b.X {
		fx := float32(x) / float32(b.X)
		y00, y01, y10, y11 := mix(fx, k[0], k[4]), mix(fx, k[1], k[5]), mix(fx, k[2], k[6]), mix(fx, k[3], k[7])
		for z := range b.Z {
			fz := float32(z) / float32(b.Z)
			low := mix(fz, y00, y10)
			way := mix(fz, y01, y11) - low
			if b.Y == 8 {
				o := (*[8]float32)(out[i:])
				o[0] = low
				o[1] = low + float32(0.125*way)
				o[2] = low + float32(0.25*way)
				o[3] = low + float32(0.375*way)
				o[4] = low + float32(0.5*way)
				o[5] = low + float32(0.625*way)
				o[6] = low + float32(0.75*way)
				o[7] = low + float32(0.875*way)
				i += 8
				continue
			}
			for y := range b.Y {
				out[i] = low + float32(float32(y)/float32(b.Y)*way)
				i++
			}
		}
	}
}
