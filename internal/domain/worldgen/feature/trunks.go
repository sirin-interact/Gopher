package feature

import "github.com/sirin-interact/gopher/internal/domain/worldgen/random"

// compass are the sides in the order in which numbers choose them: north, east, south and west, by x and z.
var compass = [4][2]int32{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}

type (
	// forkingTrunk leans to one side near its top, and often has a branch to another side. Both the lean and the branch of all 324 trees that
	// were looked at were foretold by it.
	forkingTrunk struct{ straightTrunk }
	// darkOakTrunk is four blocks thick, may lean, and has short posts around its top.
	darkOakTrunk struct{ straightTrunk }
)

func (s *forkingTrunk) grow(t *tree, a *Area, r random.Source, height, x, y, z int32) {
	t.dirt(a, r, x, y-1, z)
	way := r.IntN(4)
	from, steps := height-r.IntN(4)-1, 3-r.IntN(3)
	px, pz, top := x, z, int32(-1)
	for h := range height {
		if h >= from && steps > 0 {
			px, pz, steps = px+compass[way][0], pz+compass[way][1], steps-1
		}
		if t.log(a, r, px, y+h, pz) {
			top = h + 1
		}
	}
	if top >= 0 {
		a.grown.ends = append(a.grown.ends, treeEnd{x: px, y: y + top, z: pz, more: 1})
	}
	other := r.IntN(4)
	if other == way {
		return
	}
	h, steps := from-r.IntN(2)-1, 1+r.IntN(3)
	px, pz, top = x, z, -1
	for ; h < height && steps > 0; h, steps = h+1, steps-1 {
		if h < 1 {
			continue
		}
		px, pz = px+compass[other][0], pz+compass[other][1]
		if t.log(a, r, px, y+h, pz) {
			top = h + 1
		}
	}
	if top >= 0 {
		a.grown.ends = append(a.grown.ends, treeEnd{x: px, y: y + top, z: pz})
	}
}

func (s *darkOakTrunk) grow(t *tree, a *Area, r random.Source, height, x, y, z int32) {
	for _, c := range [4][2]int32{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
		t.dirt(a, r, x+c[0], y-1, z+c[1])
	}
	way := r.IntN(4)
	from, steps := height-r.IntN(4), 2-r.IntN(3)
	px, pz := x, z
	for h := range height {
		if h >= from && steps > 0 {
			px, pz, steps = px+compass[way][0], pz+compass[way][1], steps-1
		}
		if t.free.Has(a.Get(px, y+h, pz)) {
			t.log(a, r, px, y+h, pz)
			t.log(a, r, px+1, y+h, pz)
			t.log(a, r, px, y+h, pz+1)
			t.log(a, r, px+1, y+h, pz+1)
		}
	}
	top := y + height - 1
	a.grown.ends = append(a.grown.ends, treeEnd{x: px, y: top, z: pz, wide: true})
	for dx := int32(-1); dx <= 2; dx++ {
		for dz := int32(-1); dz <= 2; dz++ {
			if (dx == 0 || dx == 1) && (dz == 0 || dz == 1) || r.IntN(3) > 0 {
				continue
			}
			for k := range r.IntN(3) + 2 {
				t.log(a, r, x+dx, top-1-k, z+dz)
			}
			a.grown.ends = append(a.grown.ends, treeEnd{x: x + dx, y: top, z: z + dz})
		}
	}
}

func (b *Book) trunk(o, of *object) trunkShape {
	s := straightTrunk{o.integer("base_height"), o.integer("height_rand_a"), o.integer("height_rand_b")}
	var t trunkShape
	switch o.kind {
	case "straight_trunk_placer":
		t = &s
	case "forking_trunk_placer":
		t = &forkingTrunk{s}
	case "dark_oak_trunk_placer":
		t = &darkOakTrunk{s}
	default:
		of.fail(o.unknown("trunk"))
	}
	of.fail(o.end())
	return t
}
