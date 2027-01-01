package density

import "github.com/sirin-interact/gopher/internal/domain/worldgen/noise"

// Rough writes for each layer of cells of a box a number that no value there is above. It costs much less than the values: of the smaller of two it
// computes only the first one, and nothing that lies below that. So it tells soon which cells above the land have nothing above zero. The box begins and ends
// like that of Begin, which has to come again before Go. With finer the numbers cost three times as much and are nearer to the values.
func (b *Blocks) Rough(c *Context, v noise.Volume, finer bool, most []float32) {
	c.begin(b.f)
	c.finer = finer
	b.c, b.open = c, v.SY/b.Y
	b.SX, b.SY, b.SZ = v.SX/b.X, v.SY/b.Y, v.SZ/b.Z
	b.cell = noise.Volume{X: v.X, Y: v.Y, Z: v.Z, SX: v.SX, SY: b.Y, SZ: v.SZ, DX: 1, DY: 1, DZ: 1} // all cells of a layer
	b.shape = noise.Volume{X: v.X, Y: v.Y, Z: v.Z, SX: b.SX + 1, SY: b.SY + 1, SZ: b.SZ + 1, DX: b.X, DY: b.Y, DZ: b.Z}
	for i := range b.parts {
		b.parts[i].rough = false
	}
	for y := range b.SY {
		b.cell.Y = v.Y + y*b.Y
		most[y] = b.most(b.root, y)
	}
}

// forget gives back what overOnce kept.
func (c *Context) forget() {
	for _, k := range c.guesses {
		c.give(k.values)
	}
	c.guesses = c.guesses[:0]
}

// most returns a number that no value of a node is above in a layer of cells.
func (b *Blocks) most(i int, y int32) float32 {
	p := &b.parts[i]
	if k, ok := constValue(p.n); ok {
		return k
	}
	high := float32(endless)
	switch n := p.n.(type) {
	case *add:
		high = b.most(p.kids[0], y) + b.most(p.kids[1], y)
	case *mul: // by a number that is not below zero
		for k := range 2 {
			if f, ok := constValue(b.parts[p.kids[k]].n); ok && f >= 0 {
				high = b.most(p.kids[1-k], y) * f
			}
		}
	case *minN:
		if high = b.most(p.kids[0], y); high >= -Surely {
			high = min(high, b.most(p.kids[1], y))
		}
	case *maxN:
		high = max(b.most(p.kids[0], y), b.most(p.kids[1], y))
	case *squeeze:
		_, high = wider(0, n.of(b.most(p.kids[0], y)))
	case *clampN:
		high = clamp(b.most(p.kids[0], y), n.low, n.high)
	case *halved:
		if n.factor >= 0 {
			high = n.of(b.most(p.kids[0], y))
		}
	case *cache, *blendDensity:
		high = b.most(p.kids[0], y)
	case *upscale:
		if !b.mixes(n) {
			break
		}
		if !p.rough {
			if p.rough = true; len(p.corners) != b.shape.Len() {
				p.corners = make([]float32, b.shape.Len())
			}
			b.c.over(n.input, b.shape, p.corners)
			b.c.forget()
		}
		high = -endless
		for at := int(y); at < len(p.corners); at += int(b.shape.SY) {
			high = max(high, p.corners[at], p.corners[at+1])
		}
		_, high = wider(0, high)
	case beardifier:
		if b.c.Beard == nil || !b.c.Beard.Near(&b.cell) {
			high = 0
		}
	}
	return min(high, endless)
}

// guess is what over found for a node.
type guess struct {
	n      node
	values []float32
}

// overOnce is over for a node that somebody else may ask for as well, in the same volume: what decides about a choice is often what it chooses, too.
func (c *Context) overOnce(n node, v noise.Volume, out []float32) {
	for _, k := range c.guesses {
		if k.n == n {
			copy(out, k.values)
			return
		}
	}
	c.over(n, v, out)
	b := c.take(len(out))
	copy(b, out)
	c.guesses = append(c.guesses, guess{n, b})
}

// over writes for each place of a volume a number that the value of a node is not above, and the value itself where there is no quicker way.
func (c *Context) over(n node, v noise.Volume, out []float32) {
	switch n := n.(type) {
	case *minN:
		c.overOnce(n.left, v, out)
		return
	case *add:
		c.over(n.left, v, out)
		b := c.take(len(out))
		c.over(n.right, v, b)
		for i, k := range b {
			out[i] += k
		}
		c.give(b)
		return
	case *mul:
		for _, l := range [2][2]node{{n.left, n.right}, {n.right, n.left}} {
			if k, ok := constValue(l[1]); ok && k >= 0 {
				c.over(l[0], v, out)
				for i := range out {
					out[i] *= k
				}
				return
			}
		}
	case *cache:
		c.over(n.input, v, out)
		return
	case *blendDensity:
		c.over(n.input, v, out)
		return
	case *blendedVal:
		if !c.finer {
			n.n.FillAbove(&c.room, out, &v)
			return
		}
	case *lerp:
		t, lent := c.values(n.alpha, v)
		first, second := true, true
		for _, a := range t {
			first, second = first && a == 0, second && a == 1
		}
		c.done(t, lent)
		if second {
			c.over(n.second, v, out)
			return
		}
		if first {
			c.over(n.first, v, out)
			return
		}
	case *rangeChoice:
		// The second function is there for the depths of the land. Who wants to know that nothing is there does not look for caves.
		if low, _ := c.span(n.input, &v, true); low < n.low {
			break
		}
		in := c.take(len(out))
		c.overOnce(n.input, v, in)
		c.overOnce(n.inRange, v, out)
		for i, a := range in {
			if a >= n.high {
				out[i] = endless
			}
		}
		c.give(in)
		return
	}
	b, lent := c.values(n, v)
	copy(out, b)
	c.done(b, lent)
}
