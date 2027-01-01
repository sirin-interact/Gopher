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
		return g.leaning(height)
	case "forking_trunk_placer":
		return g.fork(height)
	case "bending_trunk_placer":
		return g.bend(height)
	case "fancy_trunk_placer":
		return g.fancy(height)
	case "cherry_trunk_placer":
		return g.cherry(height)
	case "upwards_branching_trunk_placer":
		return g.sprawl(height)
	case "poplar_trunk_placer":
		return g.poplar(height)
	}
	return g.pillar(height)
}

func (g *growth) side() geom.Face { return block.Sides[g.rand.IntN(4)] }

// lying puts a log along an axis.
func (g *growth) lying(p geom.BlockPos, axis int) {
	if g.fits(p) {
		g.put(p, g.table.With(g.log[0], block.Axis, axis))
	}
}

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

// leaning moves the upper part of a thick trunk to one side and puts short columns around its foot, high up.
func (g *growth) leaning(height int32) []end {
	lean, from, steps := g.side(), height-g.rand.Int32N(4), 2-g.rand.Int32N(3)
	top := g.at
	for y := range height {
		if y >= from && steps > 0 {
			top, steps = block.Next(top, lean), steps-1
		}
		for x := range int32(2) {
			for z := range int32(2) {
				g.wood(block.Add(top, x, y, z))
			}
		}
	}
	ends := []end{{at: block.Add(top, 0, height, 0), wide: true}}
	for x := int32(-1); x <= 2; x++ {
		for z := int32(-1); z <= 2; z++ {
			if x>>1 == 0 && z>>1 == 0 || g.rand.IntN(3) > 0 {
				continue
			}
			for y := range 2 + g.rand.Int32N(3) {
				g.wood(block.Add(g.at, x, height-2-y, z))
			}
			ends = append(ends, end{at: block.Add(g.at, x, height-1, z)})
		}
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

// fancy trunks hold round clusters of leaves, one at each height, on branches that rise from the trunk.
func (g *growth) fancy(height int32) []end {
	const trunk, slope, lowest, bare = 0.618, 0.381, 0.2, 0.3
	full := float64(height + 2)
	top := int32(full * trunk)
	g.beam(g.at, block.Add(g.at, 0, top, 0))
	var ends []end
	for y := height - 3; y >= 0 && (len(ends) == 0 || float64(y+1) >= bare*full); y-- {
		at := block.Add(g.at, 0, y, 0)
		if len(ends) > 0 {
			sin, cos := math.Sincos(g.rand.Float64() * 2 * math.Pi)
			far := 0.5 * math.Sqrt(float64(y+1)*(full-float64(y+1))) * (g.rand.Float64() + 0.33)
			at = block.Add(at, int32(math.Floor(far*cos+0.5)), 0, int32(math.Floor(far*sin+0.5)))
		}
		// The game cuts the height of the branch towards zero, so that it is higher below sea level.
		from := min(int32(float64(at.Y)-slope*math.Hypot(float64(at.X-g.at.X), float64(at.Z-g.at.Z))), g.at.Y+top)
		if len(ends) > 0 && float64(from-g.at.Y) < lowest*full {
			continue
		}
		g.beam(geom.BlockPos{X: g.at.X, Y: from, Z: g.at.Z}, at)
		ends = append(ends, end{at: at})
	}
	return ends
}

// beam puts logs in a straight line from the trunk to a place.
func (g *growth) beam(from, to geom.BlockPos) {
	dx, dy, dz := to.X-from.X, to.Y-from.Y, to.Z-from.Z
	n := max(dx, -dx, dy, -dy, dz, -dz)
	part := func(d, i int32) int32 { return int32(math.Floor(float64(d)*float64(i)/float64(max(n, 1)) + 0.5)) }
	for i := range n + 1 {
		p := block.Add(from, part(dx, i), part(dy, i), part(dz, i))
		axis := block.AxisY
		if x, z := max(p.X-g.at.X, g.at.X-p.X), max(p.Z-g.at.Z, g.at.Z-p.Z); x > 0 && x >= z {
			axis = block.AxisX
		} else if z > 0 {
			axis = block.AxisZ
		}
		g.lying(p, axis)
	}
}

// cherry trees have one branch, two at opposite sides, or two of them and a whole trunk.
func (g *growth) cherry(height int32) []end {
	set, r := &g.trunk, g.rand
	branches := set.pick("branch_count", 1, r)
	low, high := set.ends("branch_start_offset_from_top", -3)
	first := low + r.Int32N(max(high-low, 0)+1)
	second := low + r.Int32N(max(high-low, 1))
	if second >= first {
		second++
	}
	first, second = max(height-1+first, 0), max(height-1+second, 0)
	trunk := height
	switch {
	case branches < 2:
		trunk = first + 1
	case branches == 2:
		trunk = max(first, second) + 1
	}
	ends := g.pillar(trunk)
	if branches < 3 {
		ends = nil
	}
	side := g.side()
	ends = append(ends, g.arm(height, trunk, first, side))
	if branches > 1 {
		ends = append(ends, g.arm(height, trunk, second, block.Opposite(side)))
	}
	return ends
}

// arm goes sideways out of the trunk and then up and sideways in any order. It is longer where the trunk goes on.
func (g *growth) arm(height, trunk, from int32, side geom.Face) end {
	out := g.trunk.pick("branch_horizontal_length", 2, g.rand)
	up := height - 1 + g.trunk.pick("branch_end_offset_from_top", 0, g.rand) - from
	p := block.Add(g.at, 0, from, 0)
	sideways := func() {
		p, out = block.Next(p, side), out-1
		g.lying(p, block.AxisOf(side))
	}
	sideways()
	if from < trunk-1 {
		out++
		sideways()
	}
	for out > 0 || up != 0 {
		if g.rand.Int32N(max(out, 0)+max(up, -up)) >= max(up, -up) {
			sideways()
			continue
		}
		step := min(max(up, -1), 1)
		p, up = block.Add(p, 0, step, 0), up-step
		g.wood(p)
	}
	return end{at: block.Next(p, geom.Up)}
}

// sprawl lets branches rise from all along the trunk of a mangrove. Leaves grow on each of their logs.
func (g *growth) sprawl(height int32) (ends []end) {
	share := real(g.trunk.more["place_branch_per_log_probability"])
	for y := range height {
		p := block.Add(g.at, 0, y, 0)
		g.wood(p)
		if y >= height-1 || !g.chance(share) {
			continue
		}
		side, steps := g.side(), min(g.trunk.pick("extra_branch_steps", 1, g.rand), height)
		for range steps - 1 {
			p = block.Next(block.Next(p, side), geom.Up)
			g.wood(p)
			ends = append(ends, end{at: p})
		}
		if steps > 1 {
			ends = append(ends, end{at: block.Next(p, geom.Up)}, end{at: block.Next(p, geom.Down)})
		}
	}
	return append(ends, end{at: block.Add(g.at, 0, height, 0)})
}

// poplar has single logs at some sides where the crown begins, and a cross in the middle of a wide crown.
func (g *growth) poplar(height int32) []end {
	g.pillar(height)
	low := max(height-1-g.trunk.pick("trunk_height_above_branches", 4, g.rand), 0)
	sides := g.rand.Perm(4)
	for _, i := range sides[:min(max(g.trunk.pick("branch_amount", 1, g.rand), 0), 4)] {
		g.lying(block.Add(block.Next(g.at, block.Sides[i]), 0, low, 0), block.AxisOf(block.Sides[i]))
	}
	g.radius, g.layers = g.crown.pick("radius", 5, g.rand)-1, g.crown.pick("height", 5, g.rand)
	for _, side := range block.Sides {
		for i := range g.radius - 4 {
			g.lying(block.Add(block.Far(g.at, side, i+1), 0, low+g.layers/2, 0), block.AxisOf(side))
		}
	}
	return []end{{at: block.Add(g.at, 0, low, 0)}}
}
