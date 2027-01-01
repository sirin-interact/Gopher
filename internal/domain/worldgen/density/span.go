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

// span returns two numbers that no value of a node in a box is outside of. The box is given by the corners of its cells. below says that the node is asked for at corners only, as it lies
// under an upscale.
func (c *Context) span(n node, v *noise.Volume, below bool) (low, high float32) {
	if k, ok := constValue(n); ok {
		return k, k
	}
	if t := c.traits[n]; below && t.shared && !t.tall { // somebody needs these values anyway
		layer := *v
		layer.SY = 1
		b, lent := c.values(n, layer)
		low, high = b[0], b[0]
		for _, k := range b {
			low, high = min(low, k), max(high, k)
		}
		c.done(b, lent)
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
		blocks := noise.Volume{X: v.X, Y: v.Y, Z: v.Z, SX: (v.SX - 1) * v.DX, SY: (v.SY - 1) * v.DY, SZ: (v.SZ - 1) * v.DZ, DX: 1, DY: 1, DZ: 1}
		if !c.Beard.Near(&blocks) {
			return 0, 0
		}
		return -endless, endless
	default:
		return -endless, endless
	}
	return max(low, -endless), min(high, endless)
}
