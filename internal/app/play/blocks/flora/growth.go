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

// end is the top of a trunk or branch, where leaves grow.
type end struct {
	at    geom.BlockPos
	wide  bool // the trunk has two by two logs
	extra int32
}

func (g *growth) grow(height int32) []end {
	switch plain(g.trunk.Type) {
	case "giant_trunk_placer":
		g.pillar(height)
		return []end{{at: block.Add(g.at, 0, height, 0), wide: true}}
	case "mega_jungle_trunk_placer":
		g.pillar(height)
		ends := []end{{at: block.Add(g.at, 0, height, 0), wide: true}}
		for y := height - 2 - g.rand.Int32N(4); y > height/2; y -= 2 + g.rand.Int32N(4) {
			side := block.Sides[g.rand.IntN(4)]
			ends = append(ends, end{at: g.branch(block.Add(g.at, 0, y, 0), side, 4), extra: -2})
		}
		return ends
	case "dark_oak_trunk_placer":
		lean, from := block.Sides[g.rand.IntN(4)], height-1-g.rand.Int32N(4)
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
		side := block.Sides[g.rand.IntN(4)]
		g.pillar(height)
		return []end{{at: g.branch(block.Add(g.at, 0, height-1, 0), side, 1+g.rand.Int32N(2))}}
	case "fancy_trunk_placer", "cherry_trunk_placer", "upwards_branching_trunk_placer":
		g.pillar(height)
		ends := []end{{at: block.Add(g.at, 0, height, 0)}}
		for i := range 1 + g.rand.IntN(3) {
			side := block.Sides[(g.rand.IntN(4)+i)%4]
			y := height/2 + g.rand.Int32N(max(height/2, 1))
			ends = append(ends, end{at: g.branch(block.Add(g.at, 0, y, 0), side, 2+g.rand.Int32N(2)), extra: -1})
		}
		return ends
	}
	g.pillar(height)
	return []end{{at: block.Add(g.at, 0, height, 0)}}
}

func (g *growth) pillar(height int32) {
	for y := range height {
		for x := range g.width() {
			for z := range g.width() {
				g.wood(block.Add(g.at, x, y, z))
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

// fork leans to one side and has a second, lower arm at another one.
func (g *growth) fork(height int32) []end {
	arm := func(p geom.BlockPos, from int32, side geom.Face, steps int32) geom.BlockPos {
		for y := from; y < height; y++ {
			if steps > 0 {
				p, steps = block.Next(p, side), steps-1
			}
			g.wood(geom.BlockPos{X: p.X, Y: g.at.Y + y, Z: p.Z})
		}
		return geom.BlockPos{X: p.X, Y: g.at.Y + height, Z: p.Z}
	}
	lean := g.rand.IntN(4)
	bend := max(height-1-g.rand.Int32N(4), 1)
	for y := range bend {
		g.wood(block.Add(g.at, 0, y, 0))
	}
	ends := []end{{at: arm(g.at, bend, block.Sides[lean], 1+g.rand.Int32N(3)), extra: 1}}
	if other := g.rand.IntN(4); other != lean && bend > 2 {
		ends = append(ends, end{at: arm(g.at, bend-1, block.Sides[other], 1+g.rand.Int32N(2))})
	}
	return ends
}

// disk puts one layer of leaves. Corners stay free where cut says so.
func (g *growth) disk(e *end, y, radius int32, cut func(x, z int32) bool) {
	far := radius
	if e.wide {
		far++
	}
	for x := -radius; x <= far; x++ {
		for z := -radius; z <= far; z++ {
			// How far it is from the trunk, whatever its width.
			dx, dz := max(-x, x-(far-radius)), max(-z, z-(far-radius))
			if !cut(dx, dz) {
				g.leaves(block.Add(e.at, x, y, z))
			}
		}
	}
}

func (g *growth) foliage(e end, height int32) {
	r := g.rand
	radius := max(roll(g.crown.Radius, r, 2)+e.extra, 1)
	offset := roll(g.crown.Offset, r, 0)
	corners := func(radius int32, keep func() bool) func(x, z int32) bool {
		return func(x, z int32) bool { return x == radius && z == radius && radius > 0 && !keep() }
	}
	round := func(radius int32) func(x, z int32) bool {
		return func(x, z int32) bool { return x*x+z*z > radius*radius+1 }
	}
	never, sometimes := func() bool { return false }, func() bool { return r.IntN(2) == 0 }
	switch plain(g.crown.Type) {
	case "spruce_foliage_placer":
		bare := max(roll(g.crown.Trunk, r, 1), 1)
		width, widest := int32(r.IntN(2)), int32(1)
		for y := offset; y >= bare-height; y-- {
			g.disk(&e, y, width, corners(width, never))
			if width++; width > widest {
				width, widest = min(1, widest), min(widest+1, radius)
			}
		}
	case "pine_foliage_placer":
		for y := range min(4, height) {
			g.disk(&e, offset-y, min(y, radius), corners(min(y, radius), never))
		}
	case "mega_pine_foliage_placer":
		crown := min(roll(g.crown.Crown, r, 5), height-2)
		for y := range crown {
			g.disk(&e, offset-y, radius+int32(float64(y)/float64(max(crown, 1))*3.5)+y%2, round(radius+int32(float64(y)/float64(max(crown, 1))*3.5)+y%2))
		}
	case "acacia_foliage_placer":
		g.disk(&e, offset-1, radius+1, corners(radius+1, never))
		g.disk(&e, offset, radius-1, round(radius-1))
	case "dark_oak_foliage_placer":
		g.disk(&e, -2, radius+2, corners(radius+2, never))
		g.disk(&e, -1, radius+3, round(radius+3))
		g.disk(&e, 0, radius+2, corners(radius+2, never))
		g.disk(&e, 1, radius, round(radius))
	case "random_spread_foliage_placer":
		for range 60 {
			x, y, z := r.Int32N(radius+1)-r.Int32N(radius+1), r.Int32N(3)-r.Int32N(2)-1, r.Int32N(radius+1)-r.Int32N(radius+1)
			g.leaves(block.Add(e.at, x, y, z))
		}
	case "fancy_foliage_placer", "jungle_foliage_placer", "cherry_foliage_placer", "poplar_foliage_placer":
		layers := roll(g.crown.Height, r, 4)
		for y := range layers {
			width := radius
			if y == 0 || y == layers-1 {
				width = max(radius-1, 1)
			}
			g.disk(&e, offset-y, width, round(width))
		}
	default:
		// Two wide layers below, two narrow ones on top.
		layers := roll(g.crown.Height, r, 3)
		for y := int32(0); y <= layers; y++ {
			width := max(radius-1+y/2, 0)
			keep := sometimes
			if y == 0 {
				keep = never
			}
			g.disk(&e, offset-y, width, corners(width, keep))
		}
	}
}

// hangVines lets vines hang from some of the leaves at the outside.
func (g *growth) hangVines(share float64) {
	vine, ok := g.table.Find("minecraft:vine")
	if !ok {
		return
	}
	for _, c := range append([]blocks.Change(nil), g.changes...) {
		if !g.isLeaf(g.table.Block(c.State)) || !g.chance(share) {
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
