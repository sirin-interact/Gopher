package density

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// Everything that does not depend on the height, like the shape of continents, is asked for at every fourth block only, but by many: the
// biomes, the ground, the caves, the chunks next to it. So a Context keeps such values from one chunk to the next, in tiles of a chunk.

const (
	gridWide = 32 // chunks in each direction, before a tile takes the place of an older one
	tileWide = 4
)

type grid [gridWide * gridWide]tile

type tile struct {
	x, z   int32
	known  bool
	values [tileWide * tileWide]float32 // by x and z
}

// onGrid reports whether all places of a volume are such for which tiles have values. Places that are farther apart than tiles are wide are not
// worth it, as all of a tile is computed for each of them.
func onGrid(v *noise.Volume) bool {
	near := func(n, step int32) bool { return n == 1 || step&3 == 0 && step < tileWide<<2 }
	return v.SY == 1 && v.X&3 == 0 && v.Z&3 == 0 && near(v.SX, v.DX) && near(v.SZ, v.DZ)
}

// keeps reports whether the values of a node are worth a grid. root is the node that a function begins with.
func keeps(n node, t trait, root bool) bool {
	if !t.flat || t.tall || t.mixed {
		return false
	}
	switch n.(type) {
	case *findTopSurface, *cache:
		return true
	}
	return t.shared || root
}

func (c *Context) tile(g *grid, n node, x, z int32) *tile {
	t := &g[(x&(gridWide-1))*gridWide+z&(gridWide-1)]
	if !t.known || t.x != x || t.z != z {
		t.x, t.z, t.known = x, z, true
		c.compute(n, noise.Volume{X: x << 4, Z: z << 4, SX: tileWide, SY: 1, SZ: tileWide, DX: 4, DZ: 4}, t.values[:])
	}
	return t
}

func (c *Context) grid(n node) *grid {
	g := c.grids[n]
	if g == nil {
		g = &grid{}
		c.grids[n] = g
	}
	return g
}

// gather puts the values of a volume together from tiles.
func (c *Context) gather(n node, v noise.Volume, out []float32) {
	g, i := c.grid(n), 0
	for k := range v.SX {
		x := v.X + k*v.DX
		var t *tile
		for l := range v.SZ {
			z := v.Z + l*v.DZ
			if t == nil || t.z != z>>4 {
				t = c.tile(g, n, x>>4, z>>4)
			}
			out[i] = t.values[x>>2&3*tileWide+z>>2&3]
			i++
		}
	}
}

// Flat returns the value of a function that does not depend on the height, for a place whose coordinates can be divided by four.
func (f *Function) Flat(c *Context, x, z int32) float32 {
	c.begin(f)
	if !f.traits[f.node].grid || x&3 != 0 || z&3 != 0 {
		return f.At(x, 0, z)
	}
	return c.tile(c.grid(f.node), f.node, x>>4, z>>4).values[x>>2&3*tileWide+z>>2&3]
}

// IsFlat reports whether a function has the same value at all heights.
func (f *Function) IsFlat() bool { return !f.traits[f.node].tall }

// top does what findTopSurface.at does for many columns at once.
func (c *Context) top(n *findTopSurface, v noise.Volume, out []float32) {
	h := n.cellHeight
	up, lentUp := c.values(n.upper, v)
	low, lentLow := c.values(n.lower, v)
	from := func(i int) int32 { return int32(math.Floor(float64(up[i]/float32(h))) * float64(h)) }
	open := float32(math.NaN()) // for a column that is not settled
	left, high, deep := 0, int32(math.MinInt32), int32(math.MaxInt32)
	for i := range out {
		t := from(i)
		if !(float32(t) > low[i]) {
			out[i] = low[i]
			continue
		}
		out[i], left, high, deep = open, left+1, max(high, t), min(deep, t)
	}
	for deep -= h; left > 0; high, deep = deep-h, deep-4*h {
		box := v
		box.Y, box.SY, box.DY = deep, (high-deep)/h+1, h
		values, lent := c.values(n.density, box)
		for i := range out {
			if out[i] == out[i] {
				continue
			}
			column := values[i*int(box.SY):][:box.SY]
			for y := min(high, from(i)); y >= deep; y -= h {
				if float32(y) < low[i] {
					out[i] = low[i]
				} else if column[(y-deep)/h] > 0 {
					out[i] = float32(y)
				} else {
					continue
				}
				left--
				break
			}
		}
		c.done(values, lent)
	}
	c.done(low, lentLow)
	c.done(up, lentUp)
}
