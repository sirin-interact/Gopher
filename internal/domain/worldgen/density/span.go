package density

import "github.com/sirin-interact/gopher/internal/domain/worldgen/noise"

// Open returns the first layer of cells of a box from which on no block has a density above zero, whatever the noise is. It computes no noise that depends on the height: it only knows
// how large each can get. High above the land that is enough, and the corners there need not be computed (see BeginBelow).
func (b *Blocks) Open(c *Context, v noise.Volume) int32 {
	known, unknown := v.SY/b.Y, int32(-1)
	for known-unknown > 1 {
		if from := (known + unknown) / 2; b.Clear(c, v, from) {
			known = from
		} else {
			unknown = from
		}
	}
	return known
}

// Clear reports whether Open would return this layer of cells or one below it.
func (b *Blocks) Clear(c *Context, v noise.Volume, from int32) bool {
	c.begin(b.f)
	part := noise.Volume{X: v.X, Y: v.Y + from*b.Y, Z: v.Z, SX: v.SX/b.X + 1, SY: v.SY/b.Y + 1 - from, SZ: v.SZ/b.Z + 1, DX: b.X, DY: b.Y, DZ: b.Z} // the corners
	_, high := c.span(b.f.node, &part, false)
	return high < -Surely
}

// Surely is how far from zero a bound has to be. Rounding, and the doubles of old versions, are far below that.
const Surely = 1.0 / 1024

// byLayers looks for heights at which the bounds of an input say already what a node takes, so that the input need not be computed there. take returns the function that gives the values
// between two bounds, or nil if that is not sure. Deep below the land and high above it the density hangs on a few values, and the noise that belongs to the others costs the most.
// It reports whether it has written all values of n.
func (c *Context) byLayers(input node, v noise.Volume, out []float32, take func(low, high float32) node, n node) bool {
	if t := c.traits[input]; v.SY < 4 || !t.tall || !t.flat { // what hangs on the height alone is cheap
		return false
	}
	part := func(from, to int32) noise.Volume {
		p := v
		p.Y, p.SY = v.Y+from*v.DY, to-from
		return p
	}
	sure := func(from, to int32) node {
		p := part(from, to)
		return take(c.span(input, &p, true))
	}
	// The more heights, the wider the bounds. So the most from the bottom and the most from the top can be found by halving.
	low, no := int32(0), v.SY+1
	for no-low > 1 {
		if at := (low + no) / 2; sure(0, at) != nil {
			low = at
		} else {
			no = at
		}
	}
	if low == v.SY {
		c.fill(sure(0, low), v, out)
		return true
	}
	high, no := v.SY, low-1
	for high-no > 1 {
		if at := (high + no) / 2; at < v.SY && sure(at, v.SY) != nil {
			high = at
		} else {
			no = at
		}
	}
	if low == 0 && high == v.SY {
		return false
	}
	for _, p := range [3]struct {
		from, to int32
		sure     bool
	}{{0, low, true}, {low, high, false}, {high, v.SY, true}} {
		if p.from == p.to {
			continue
		}
		some := part(p.from, p.to)
		b := c.take(some.Len())
		if p.sure {
			c.fill(sure(p.from, p.to), some, b)
		} else {
			c.compute(n, some, b) // finds nothing sure any more
		}
		for i, j := int(p.from), 0; j < len(b); i, j = i+int(v.SY), j+int(some.SY) {
			copy(out[i:], b[j:][:some.SY])
		}
		c.give(b)
	}
	return true
}

// flatSpan is what span has found for a node that does not depend on the height. The bounds of a chunk are asked for again and again for other heights.
type flatSpan struct {
	n         node
	v         noise.Volume
	low, high float32
}

// span returns two numbers that no value of a node in a box is outside of. below says that the node is asked for only at the places of the volume. Otherwise these are the corners of cells,
// and the node is asked for everywhere between them.
func (c *Context) span(n node, v *noise.Volume, below bool) (low, high float32) {
	if k, ok := constValue(n); ok {
		return k, k
	}
	if t := c.traits[n]; below && t.shared && !t.tall { // somebody needs these values anyway
		layer := *v
		layer.Y, layer.SY, layer.DY = 0, 1, 0 // which do not matter
		for i := range c.flats {
			if f := &c.flats[i]; f.n == n && f.v == layer {
				return f.low, f.high
			}
		}
		layer.Y, layer.DY = v.Y, v.DY
		b, lent := c.values(n, layer)
		low, high = b[0], b[0]
		for _, k := range b {
			low, high = min(low, k), max(high, k)
		}
		c.done(b, lent)
		layer.Y, layer.DY = 0, 0
		c.flats = append(c.flats, flatSpan{n, layer, low, high})
		return low, high
	}
	two := func(n *binary) (al, ah, bl, bh float32) {
		al, ah = c.span(n.left, v, below)
		bl, bh = c.span(n.right, v, below)
		return al, ah, bl, bh
	}
	// All of these take the ends of their inputs through the same operations as the values, and rounding never turns an order around. So the bounds are exact.
	switch n := n.(type) {
	case *add:
		al, ah, bl, bh := two(&n.binary)
		low, high = al+bl, ah+bh
	case *sub:
		al, ah, bl, bh := two(&n.binary)
		low, high = al-bh, ah-bl
	case *mul:
		al, ah, bl, bh := two(&n.binary)
		low, high = min(al*bl, al*bh, ah*bl, ah*bh), max(al*bl, al*bh, ah*bl, ah*bh)
	case *minN:
		al, ah, bl, bh := two(&n.binary)
		low, high = min(al, bl), min(ah, bh)
	case *maxN:
		al, ah, bl, bh := two(&n.binary)
		low, high = max(al, bl), max(ah, bh)
	case *absN:
		low, high = size(c.span(n.input, v, below))
	case *square:
		l, h := size(c.span(n.input, v, below))
		low, high = l*l, h*h
	case *cube:
		l, h := c.span(n.input, v, below)
		low, high = l*l*l, h*h*h
	case *negate:
		l, h := c.span(n.input, v, below)
		low, high = -h, -l
	case *squeeze:
		l, h := c.span(n.input, v, below)
		low, high = wider(n.of(l), n.of(h))
	case *clampN:
		l, h := c.span(n.input, v, below)
		low, high = clamp(l, n.low, n.high), clamp(h, n.low, n.high)
	case *halved:
		if n.factor < 0 {
			return -endless, endless
		}
		l, h := c.span(n.input, v, below)
		low, high = n.of(l), n.of(h)
	case *cache:
		return c.span(n.input, v, below)
	case *blendDensity:
		return c.span(n.input, v, below)
	case *lerp:
		tl, th := c.span(n.alpha, v, below)
		if !(tl >= 0 && th <= 1) {
			return -endless, endless
		}
		al, ah := c.span(n.first, v, below)
		bl, bh := c.span(n.second, v, below)
		switch {
		case th == 0:
			return al, ah
		case tl == 1:
			return bl, bh
		}
		low, high = wider(min(al, bl), max(ah, bh))
	case *rangeChoice:
		switch l, h := c.span(n.input, v, below); {
		case l >= n.low && h < n.high:
			return c.span(n.inRange, v, below)
		case h < n.low || l >= n.high:
			return c.span(n.outRange, v, below)
		}
		al, ah := c.span(n.inRange, v, below)
		bl, bh := c.span(n.outRange, v, below)
		low, high = min(al, bl), max(ah, bh)
	case *intervalSelect:
		low, high = endless, -endless
		for _, k := range n.functions {
			l, h := c.span(k, v, below)
			low, high = min(low, l), max(high, h)
		}
	case *upscale:
		if below || n.x.size != v.DX || n.y.size != v.DY || n.z.size != v.DZ {
			return -endless, endless
		}
		low, high = wider(c.span(n.input, v, true))
	case *gradient:
		l, h := n.at(v.X, v.Y, v.Z), n.at(v.X+(v.SX-1)*v.DX, v.Y+(v.SY-1)*v.DY, v.Z+(v.SZ-1)*v.DZ)
		low, high = min(l, h), max(l, h)
	case *noiseVal:
		high = n.n.Most()
		low = -high
	case *blendedVal:
		high = n.n.Most()
		low = -high
	case beardifier:
		if c.Beard == nil {
			return 0, 0
		}
		blocks := noise.Volume{X: v.X, Y: v.Y, Z: v.Z, SX: (v.SX-1)*v.DX + 1, SY: (v.SY-1)*v.DY + 1, SZ: (v.SZ-1)*v.DZ + 1, DX: 1, DY: 1, DZ: 1}
		if !c.Beard.Near(&blocks) {
			return 0, 0
		}
		return -endless, endless
	default:
		return -endless, endless
	}
	return max(low, -endless), min(high, endless)
}
