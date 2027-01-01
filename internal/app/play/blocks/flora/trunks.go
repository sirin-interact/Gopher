package flora

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// end is a place where leaves grow: the top of a trunk or branch.
type end struct {
	at    geom.BlockPos
	wide  bool // the trunk has two by two logs
	extra int32
}

func (g *growth) grow(height int32) []end {
	switch plain(g.trunk.Type) {
	case "giant_trunk_placer":
		return g.giant(height)
	case "mega_jungle_trunk_placer":
		return append(g.giant(height), g.boughs(height)...)
	case "dark_oak_trunk_placer":
		lean, from := g.side(), height-1-g.rand.Int32N(4)
		top := g.at
		for y := range height {
			if y >= from && y < from+2 {
				top = block.Next(top, lean)
			}
			for x := range int32(2) {
				for z := range int32(2) {
					g.wood(block.Add(top, x, y, z))
				}
			}
		}
		return []end{{at: block.Add(top, 0, height, 0), wide: true}}
	case "forking_trunk_placer":
		return g.fork(height)
	case "bending_trunk_placer":
		return g.bend(height)
	case "fancy_trunk_placer", "cherry_trunk_placer", "upwards_branching_trunk_placer":
		ends := g.pillar(height)
		for i := range 1 + g.rand.IntN(3) {
			side := block.Sides[(g.rand.IntN(4)+i)%4]
			y := height/2 + g.rand.Int32N(max(height/2, 1))
			ends = append(ends, end{at: g.branch(block.Add(g.at, 0, y, 0), side, 2+g.rand.Int32N(2)), extra: -1})
		}
		return ends
	}
	return g.pillar(height)
}

func (g *growth) side() geom.Face { return block.Sides[g.rand.IntN(4)] }

func (g *growth) pillar(height int32) []end {
	for y := range height {
		g.wood(block.Add(g.at, 0, y, 0))
	}
	return []end{{at: block.Add(g.at, 0, height, 0)}}
}

// giant is two by two logs thick, but for the last one.
func (g *growth) giant(height int32) []end {
	for y := range height {
		g.wood(block.Add(g.at, 0, y, 0))
		if y < height-1 {
			g.wood(block.Add(g.at, 1, y, 0))
			g.wood(block.Add(g.at, 0, y, 1))
			g.wood(block.Add(g.at, 1, y, 1))
		}
	}
	return []end{{at: block.Add(g.at, 0, height, 0), wide: true}}
}

// boughs leave a large jungle tree in any direction, from below its crown down to its middle.
func (g *growth) boughs(height int32) (ends []end) {
	for y := height - 2 - g.rand.Int32N(4); y > height/2; y -= 2 + g.rand.Int32N(4) {
		sin, cos := math.Sincos(g.rand.Float64() * 2 * math.Pi)
		var p geom.BlockPos
		for i := range int32(5) {
			p = block.Add(g.at, int32(1.5+cos*float64(i)), y-3+i/2, int32(1.5+sin*float64(i)))
			g.wood(p)
		}
		ends = append(ends, end{at: block.Next(p, geom.Up), extra: -2})
	}
	return ends
}

// fork leans to one side and has a second, short arm at another one.
func (g *growth) fork(height int32) []end {
	lean, bend, steps := g.side(), height-1-g.rand.Int32N(4), 1+g.rand.Int32N(3)
	top := g.at
	for y := range height {
		if y >= bend && steps > 0 {
			top, steps = block.Next(top, lean), steps-1
		}
		g.wood(block.Add(top, 0, y, 0))
	}
	ends := []end{{at: block.Add(top, 0, height, 0), extra: 1}}
	arm := g.side()
	if arm == lean {
		return ends
	}
	from := bend - 1 - g.rand.Int32N(2)
	high := min(from+1+g.rand.Int32N(3), height)
	p := g.at
	for y := max(from, 1); y < high; y++ {
		p = block.Next(p, arm)
		g.wood(block.Add(p, 0, y, 0))
	}
	if high > max(from, 1) {
		ends = append(ends, end{at: block.Add(p, 0, high, 0)})
	}
	return ends
}

// bend lets a trunk turn aside at its top, where leaves grow on every log.
func (g *growth) bend(height int32) (ends []end) {
	lean, p, bare := g.side(), g.at, g.trunk.pick("min_height_for_leaves", 1, g.rand)
	log := func(y int32) {
		g.wood(block.Add(p, 0, y, 0))
		if y >= bare {
			ends = append(ends, end{at: block.Add(p, 0, y, 0)})
		}
	}
	for y := range height {
		if y+1 >= height-1+g.rand.Int32N(2) {
			p = block.Next(p, lean)
		}
		log(y)
	}
	for range g.trunk.pick("bend_length", 1, g.rand) + 1 {
		log(height)
		p = block.Next(p, lean)
	}
	return ends
}
