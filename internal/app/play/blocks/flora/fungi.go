package flora

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// fungus grows a stem with a cap that hangs down at the edges.
func (g *growth) fungus() bool {
	if s, ok := g.get(block.Next(g.at, geom.Down)); !ok || g.needs != registry.None && g.table.Block(s) != g.needs {
		return false
	}
	height := 4 + g.rand.Int32N(10)
	if g.rand.IntN(12) == 0 {
		height *= 2
	}
	for y := range height {
		p := block.Add(g.at, 0, y, 0)
		if s, ok := g.get(p); ok && (g.table.Any(s, registry.Air|registry.Replaceable) || g.table.In(s, g.through)) {
			g.put(p, g.log[0])
		}
	}
	deep := min(g.rand.Int32N(1+height/3)+5, height)
	for y := height - deep; y <= height; y++ {
		width := int32(2)
		if deep > 8 && y < height-deep+4 {
			width = 3
		} else if y >= height-g.rand.Int32N(3) {
			width = 1
		}
		for x := -width; x <= width; x++ {
			for z := -width; z <= width; z++ {
				p := block.Add(g.at, x, y, z)
				if s, ok := g.get(p); ok && (x != 0 || z != 0 || y == height) && g.table.Any(s, registry.Air|registry.Replaceable) {
					if !g.table.Any(s, registry.Air) && g.table.Liquid(s) == block.Dry {
						g.put(p, block.Air) // plants vanish also where the hat stays empty
					}
					g.cap(p, max(x, -x) == width, max(z, -z) == width, y-height+deep < 3, y == height)
				}
			}
		}
	}
	return true
}

// cap puts one block of the hat. Its lowest three layers only hang from its edges and its inside is mostly empty.
func (g *growth) cap(p geom.BlockPos, a, b, hangs, top bool) {
	light, wart, vines := 0.1, 0.2, 0.1
	switch {
	case hangs:
		below, _ := g.state(block.Next(p, geom.Down))
		if light, wart, vines = 0, 0.15, 1.0/12; g.table.Block(below) == g.table.Block(g.leaf[0]) {
			wart = 1
		}
		if !a && !b {
			return
		}
	case a && b:
		light, wart, vines = 0.01, 0.7, 1.0/12
	case a || b || top:
		light, wart, vines = 0.0005, 0.98, 0.07
	}
	switch {
	case g.decor != block.Air && g.chance(light):
		g.replace(p, g.decor)
	case g.chance(wart):
		if g.replace(p, g.leaf[0]); g.chance(vines) {
			g.weep(block.Next(p, geom.Down))
		}
	}
}

// weep lets vines hang from a hat of crimson fungus.
func (g *growth) weep(p geom.BlockPos) {
	tip, ok := g.table.Find("minecraft:weeping_vines")
	plant, known := g.table.Find("minecraft:weeping_vines_plant")
	if wart, _ := g.table.Find("minecraft:nether_wart_block"); !ok || !known || g.table.Block(wart) != g.table.Block(g.leaf[0]) {
		return
	}
	long := 1 + g.rand.Int32N(5)
	if g.rand.IntN(7) == 0 {
		long *= 2
	}
	for ; g.isAir(p); p, long = block.Next(p, geom.Down), long-1 {
		if long == 0 || !g.isAir(block.Next(p, geom.Down)) {
			g.put(p, g.table.With(tip, block.Age, 23+g.rand.IntN(3)))
			return
		}
		g.put(p, plant)
	}
}
