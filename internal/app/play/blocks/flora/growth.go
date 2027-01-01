package flora

import (
	"math/rand/v2"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// growth is one plant that is being planned.
type growth struct {
	*Flora
	*plant
	level   *tick.Level
	at      geom.BlockPos
	rand    *rand.Rand
	planned map[geom.BlockPos]registry.State
	changes []blocks.Change
	rooted  bool // the soil below the trunk has changed
}

const tallest = 48

func (g *growth) get(p geom.BlockPos) (registry.State, bool) {
	s, ok := g.level.Blocks.Get(p)
	return s, ok && p.Y >= g.level.Dim.MinY && p.Y < g.level.Dim.MinY+16*g.level.Dim.Sections
}

// fits reports whether the plant may take a place.
func (g *growth) fits(p geom.BlockPos) bool {
	s, ok := g.get(p)
	return ok && (g.table.In(s, g.open) || g.table.Any(s, registry.Air))
}

func (g *growth) put(p geom.BlockPos, s registry.State) {
	if _, taken := g.planned[p]; !taken {
		g.changes = append(g.changes, blocks.Change{Pos: p, State: s})
		g.planned[p] = s
	}
}

func (g *growth) wood(p geom.BlockPos) {
	if g.fits(p) {
		g.put(p, g.log[0])
	}
}

func (g *growth) leaves(p geom.BlockPos) {
	if s, ok := g.get(p); !ok || !g.table.In(s, g.open) && !g.table.Any(s, registry.Air) {
		return
	}
	g.put(p, g.leaf[g.rand.IntN(len(g.leaf))])
}

// tree grows the trunk first, so that leaves never take its place, and then a crown at every end.
func (g *growth) tree() bool {
	height := g.trunk.Base + g.rand.Int32N(max(g.trunk.RandA, 0)+1) + g.rand.Int32N(max(g.trunk.RandB, 0)+1)
	lift := int32(0)
	if g.stilts != nil {
		lift = min(max(g.stilts.lift(g.rand), 0), tallest)
	}
	if height < 1 || height > tallest || !g.hasRoom(height+lift) {
		return false
	}
	if g.at = block.Add(g.at, 0, lift, 0); lift == 0 {
		g.roots()
	} else if !g.stand(g.stilts) {
		return false
	}
	ends := g.grow(height)
	for _, e := range ends {
		g.foliage(e, height)
	}
	for _, trim := range g.trim {
		trim(g)
	}
	return true
}

// width is 1 for thin trunks and 2 for those of four saplings.
func (g *growth) width() int32 {
	if g.square {
		return 2
	}
	return 1
}

// hasRoom checks the soil, the way of the trunk and the space around the crown.
func (g *growth) hasRoom(height int32) bool {
	w := g.width()
	for x := range w {
		for z := range w {
			if s, ok := g.get(block.Add(g.at, x, -1, z)); !ok || !g.table.In(s, g.soil) {
				return false
			}
		}
	}
	for y := range height + 2 {
		around := int32(0)
		if y > height/2 {
			around = 1
		}
		for x := -around; x < w+around; x++ {
			for z := -around; z < w+around; z++ {
				if !g.fits(block.Add(g.at, x, y, z)) {
					return false
				}
			}
		}
	}
	return true
}

// roots turns the grass below the trunk into soil. Most other soil stays.
func (g *growth) roots() {
	foot := g.foot
	if foot == block.Air {
		foot = g.dirt
	}
	for x := range g.width() {
		for z := range g.width() {
			p := block.Add(g.at, x, -1, z)
			if s, _ := g.get(p); foot != block.Air && g.table.Block(s) != g.table.Block(foot) && (g.forced || !g.table.In(s, g.stays)) {
				g.put(p, foot)
				g.rooted = true
			}
		}
	}
}

// branch grows sideways and up. It returns the place above its last log.
func (g *growth) branch(from geom.BlockPos, side geom.Face, length int32) geom.BlockPos {
	p := from
	for i := range length {
		p = block.Next(p, side)
		if i%2 == 1 {
			p = block.Next(p, geom.Up)
		}
		if g.fits(p) {
			g.put(p, g.table.With(g.log[0], block.Axis, block.AxisOf(side)))
		}
	}
	return block.Next(p, geom.Up)
}

// hangVines lets vines hang from some of the leaves at the outside.
func (g *growth) hangVines(share float64) {
	vine, ok := g.table.Find("minecraft:vine")
	if !ok {
		return
	}
	for _, c := range g.crownOf() {
		if !g.chance(share) {
			continue
		}
		side := block.Sides[g.rand.IntN(4)]
		s := g.table.Put(vine, block.SideProperty(block.Opposite(side)), true)
		p := block.Next(c.Pos, side)
		for range 1 + g.rand.IntN(4) {
			there, loaded := g.get(p)
			if _, taken := g.planned[p]; taken || !loaded || !g.table.Any(there, registry.Air) {
				break
			}
			g.put(p, s)
			p = block.Next(p, geom.Down)
		}
	}
}

// mushroom grows a stem of 4 to 6 blocks, sometimes twice as high, with a flat or a round cap.
func (g *growth) mushroom() bool {
	height := 4 + g.rand.Int32N(3)
	if g.rand.IntN(12) == 0 {
		height *= 2
	}
	flat := g.kind == "huge_brown_mushroom"
	reach := g.reach
	if reach <= 0 {
		reach = 2
	}
	if s, ok := g.get(block.Next(g.at, geom.Down)); !ok || !g.table.Any(s, registry.Solid) {
		return false
	}
	for y := range height + 1 {
		around := int32(0)
		if y > height-3 {
			around = reach
		}
		for x := -around; x <= around; x++ {
			for z := -around; z <= around; z++ {
				if !g.fits(block.Add(g.at, x, y, z)) {
					return false
				}
			}
		}
	}
	for y := range height {
		g.put(block.Add(g.at, 0, y, 0), g.log[0])
	}
	lowest := height
	if !flat {
		lowest = height - 3
	}
	for y := lowest; y <= height; y++ {
		width := reach
		if !flat && y == height {
			width = reach - 1
		}
		for x := -width; x <= width; x++ {
			for z := -width; z <= width; z++ {
				ax, az := max(x, -x), max(z, -z)
				edge := ax == width || az == width
				if corner := ax == width && az == width; corner && (flat || y < height) || !flat && y < height && !edge {
					continue
				}
				s := g.leaf[0]
				outside := [6]bool{
					geom.Up: y >= height-1, geom.West: x == -width || x == 1-width && az == width, geom.East: x == width || x == width-1 && az == width,
					geom.North: z == -width || z == 1-width && ax == width, geom.South: z == width || z == width-1 && ax == width,
				}
				for side := geom.Down; side <= geom.East; side++ {
					s = g.table.Put(s, block.SideProperty(side), outside[side])
				}
				g.put(block.Add(g.at, x, y, z), s)
			}
		}
	}
	return true
}

// fungus grows a stem with a cap that hangs down at the edges.
func (g *growth) fungus() bool {
	if s, ok := g.get(block.Next(g.at, geom.Down)); !ok || g.needs != registry.None && g.table.Block(s) != g.needs {
		return false
	}
	height := 4 + g.rand.Int32N(10)
	if g.rand.IntN(12) == 0 {
		height *= 2
	}
	for y := range height + 1 {
		if !g.fits(block.Add(g.at, 0, y, 0)) {
			return false
		}
	}
	for y := range height {
		g.put(block.Add(g.at, 0, y, 0), g.log[0])
	}
	hang := min(g.rand.Int32N(1+height/3)+5, height)
	for y := height - hang; y <= height; y++ {
		width := int32(2)
		if y == height || y >= height-g.rand.Int32N(3) {
			width = 1
		}
		for x := -width; x <= width; x++ {
			for z := -width; z <= width; z++ {
				edge, corner := max(x, -x) == width || max(z, -z) == width, max(x, -x) == width && max(z, -z) == width
				p := block.Add(g.at, x, y, z)
				if !g.fits(p) || !edge && y < height || corner && g.rand.IntN(3) > 0 || y < height-2 && g.rand.IntN(4) == 0 {
					continue
				}
				s := g.leaf[0]
				if g.decor != block.Air && g.rand.IntN(20) == 0 {
					s = g.decor
				}
				g.put(p, s)
			}
		}
	}
	return true
}
