package flora

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
)

// cut tells which places of a layer stay free, by how far they are from the trunk.
type cut func(x, z int32) bool

// square lacks only its corners, and round everything outside of a circle.
func square(radius int32) cut {
	return func(x, z int32) bool { return x == radius && z == radius && radius > 0 }
}

func round(radius int32) cut {
	return func(x, z int32) bool { return x*x+z*z > radius*radius || x+z > 6 }
}

// disk puts one layer of leaves.
func (g *growth) disk(e *end, y, radius int32, free cut) {
	far := radius
	if e.wide {
		far++
	}
	for x := -radius; x <= far; x++ {
		for z := -radius; z <= far; z++ {
			if dx, dz := max(-x, x-(far-radius)), max(-z, z-(far-radius)); !free(dx, dz) {
				g.leaves(block.Add(e.at, x, y, z))
			}
		}
	}
}

func (g *growth) foliage(e end, height int32) {
	r := g.rand
	if plain(g.crown.Type) == "poplar_foliage_placer" {
		g.poplarCrown(e)
		return
	}
	radius, offset := g.crown.pick("radius", 2, r)+e.extra, g.crown.pick("offset", 0, r)
	whole := func(int32, int32) bool { return false }
	frayed := func(radius int32) cut { // half of the corners are there
		corner := square(radius)
		return func(x, z int32) bool { return corner(x, z) && r.IntN(2) == 0 }
	}
	switch plain(g.crown.Type) {
	case "spruce_foliage_placer":
		deep := max(height-g.crown.pick("trunk_height", 1, r), 4)
		width, widest, next := r.Int32N(2), int32(1), int32(0)
		for y := offset; y >= -deep; y-- {
			g.disk(&e, y, width, square(width))
			if width++; width > widest {
				width, next, widest = next, 1, min(widest+1, radius)
			}
		}
	case "pine_foliage_placer":
		layers := g.crown.pick("height", 3, r)
		radius += r.Int32N(max(height-layers, 0) + 1)
		for y := range layers {
			g.disk(&e, offset-y, min(y, radius), square(min(y, radius)))
		}
		last := max(min(layers-1, radius)-1, 0)
		g.disk(&e, offset-layers, last, square(last))
	case "mega_pine_foliage_placer":
		layers := max(g.crown.pick("crown_height", 5, r), 1)
		width := func(y int32) int32 { return radius + 7*y/(2*layers) }
		for y := range layers + 1 {
			wide := width(y)
			if (e.at.Y+offset-y)%2 == 0 && y > 0 && y < layers && width(y+1) == wide { // every other layer sticks out
				wide++
			}
			g.disk(&e, offset-y, wide, round(wide))
		}
	case "acacia_foliage_placer":
		g.disk(&e, offset-1, radius, square(radius))
		g.disk(&e, offset, radius-1, func(x, z int32) bool { return x > 0 && z > 0 && max(x, z) > 1 })
	case "dark_oak_foliage_placer":
		if !e.wide {
			g.disk(&e, offset-1, radius+2, square(radius+2))
			g.disk(&e, offset, radius+1, whole)
			return
		}
		g.disk(&e, offset-2, radius+2, whole)
		for x := -radius - 3; x <= radius+4; x++ {
			for z := -radius - 3; z <= radius+4; z++ {
				if max(x, -x) < radius+3 || max(z, -z) < radius+3 {
					g.leaves(block.Add(e.at, x, offset-1, z))
				}
			}
		}
		g.disk(&e, offset, radius+2, func(x, z int32) bool { return x+z > radius+2 })
		if r.IntN(2) == 0 {
			g.disk(&e, offset+1, radius, whole)
		}
	case "random_spread_foliage_placer":
		far, high := max(radius, 1), max(g.crown.pick("foliage_height", 1, r), 1)
		for range min(numberOf(g.crown.more["leaf_placement_attempts"], 50)(r), mostTries) {
			x, y, z := r.Int32N(far)-r.Int32N(far), r.Int32N(high)-r.Int32N(high), r.Int32N(far)-r.Int32N(far)
			g.leaves(block.Add(e.at, x, y, z))
		}
	case "jungle_foliage_placer":
		layers := g.crown.pick("height", 2, r)
		if !e.wide {
			layers = 1 + r.Int32N(max(layers, 1))
		}
		for y := range layers + 1 {
			g.disk(&e, offset-y, radius+1+y, round(radius+1+y))
		}
	case "fancy_foliage_placer":
		layers := g.crown.pick("height", 4, r)
		for y := range layers + 1 {
			width := radius
			if y == 0 || y == layers {
				width--
			}
			g.disk(&e, offset-y, width, square(width))
		}
	case "bush_foliage_placer":
		layers := g.crown.pick("height", 2, r)
		for y := range layers + 1 {
			width := max(radius-layers+y, 0)
			g.disk(&e, offset-y, width, func(x, z int32) bool { return x == width && z == width && r.IntN(2) == 0 })
		}
	case "cherry_foliage_placer":
		g.cherryCrown(e, radius, offset)
	default:
		// Two wide layers below, two narrow ones on top.
		for y := range g.crown.pick("height", 3, r) + 1 {
			width := max(radius-1+y/2, 0)
			if y == 0 {
				g.disk(&e, offset-y, width, square(width))
			} else {
				g.disk(&e, offset-y, width, frayed(width))
			}
		}
	}
}

// cherryCrown is round, with holes at its widest layer and leaves that hang from the two lowest ones.
func (g *growth) cherryCrown(e end, radius, offset int32) {
	corner, hole := real(g.crown.more["corner_hole_chance"]), real(g.crown.more["wide_bottom_layer_hole_chance"])
	hang, longer := real(g.crown.more["hanging_leaves_chance"]), real(g.crown.more["hanging_leaves_extension_chance"])
	layer := func(y, width int32, rim float64, hangs bool) {
		for x := -width; x <= width; x++ {
			for z := -width; z <= width; z++ {
				far, near := max(x, -x, z, -z), min(max(x, -x), max(z, -z))
				last := near == far
				if width > 2 {
					last = near == far-1
				}
				if far == width && (width > 2 && near == far || last && g.chance(corner) || g.chance(rim)) {
					continue
				}
				p := block.Add(e.at, x, y, z)
				if g.leaves(p); far < width || !hangs || !g.chance(hang) {
					continue
				}
				if g.leaves(block.Add(p, 0, -1, 0)); !last && g.chance(longer) {
					g.leaves(block.Add(p, 0, -2, 0))
				}
			}
		}
	}
	height := g.crown.pick("height", 5, g.rand)
	layer(offset+height-3, radius-3, 0, false)
	layer(offset+height-4, radius-2, 0, false)
	for y := height - 5; y >= 0; y-- {
		layer(offset+y, radius-1, 0, false)
	}
	layer(offset-1, radius-1, hole, true)
	layer(offset-2, radius-2, 0, true)
}

// poplarCrown is a stack of slanted squares, which reach farther out in two opposite quarters.
func (g *growth) poplarCrown(e end) {
	hole, turn := real(g.crown.more["side_hole_chance"]), int32(1-2*g.rand.IntN(2))
	for y := range g.layers + 1 {
		top := g.layers - y
		width := min(g.radius-3+top, g.radius)
		switch {
		case y == 0:
			width = 2
		case y == 1:
			width = g.radius - 1
		}
		for x := -width; x <= width; x++ {
			for z := -width; z <= width; z++ {
				far := width
				if x*z*turn > 0 {
					if far++; top < 2 {
						far++
					}
				}
				if d := max(x, -x) + max(z, -z); d < far || d == far && !g.chance(hole) {
					g.leaves(block.Add(e.at, x, y, z))
				}
			}
		}
	}
}
