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
	radius, offset := g.crown.pick("radius", 2, r)+e.extra, g.crown.pick("offset", 0, r)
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
		g.disk(&e, -2, radius+2, square(radius+2))
		g.disk(&e, -1, radius+3, round(radius+3))
		g.disk(&e, 0, radius+2, square(radius+2))
		g.disk(&e, 1, radius, round(radius))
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
	case "fancy_foliage_placer", "cherry_foliage_placer", "poplar_foliage_placer":
		layers := g.crown.pick("height", 4, r)
		for y := range layers {
			width := radius
			if y == 0 || y == layers-1 {
				width = max(radius-1, 1)
			}
			g.disk(&e, offset-y, width, round(width))
		}
	case "bush_foliage_placer":
		layers := g.crown.pick("height", 2, r)
		for y := range layers + 1 {
			width := max(radius-layers+y, 0)
			g.disk(&e, offset-y, width, func(x, z int32) bool { return x == width && z == width && r.IntN(2) == 0 })
		}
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
