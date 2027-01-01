package feature

// PROVENANCE: not clean. Written from what its author remembered of the game and then compared with samples: the whole procedure; that each block draws a number was measured.
// It has to be derived from measurements anew, see README of the oracle.

import "github.com/sirin-interact/gopher/internal/domain/worldgen/random"

func init() {
	kinds["single_block_pillar"] = (*Book).singlePillar
	kinds["projected_random_patchy_square"] = (*Book).patchySquare
}

// singlePillar is a line of blocks that goes on until something is in its way, or by chance stops before.
type singlePillar struct {
	of     provider
	gives  predicate
	way    [3]int32
	chance float32 // to go on, asked for each block even when it is 1
	cap    Feature // comes to the last block, or nil
}

func (b *Book) singlePillar(o *object) (Feature, error) {
	f := &singlePillar{of: b.providerOf(o, "block"), gives: b.predicateOf(o, "can_replace", nil), chance: float32(o.number("chance_to_continue", 1))}
	way, ok := sideOf[o.text("direction")]
	if !ok {
		o.fail(o.unknown("direction"))
	}
	f.way = way
	if o.has("cap_feature") {
		p, err := b.Placed(o.raw("cap_feature"))
		o.fail(err)
		f.cap = p
	}
	return f, o.end()
}

func (f *singlePillar) Place(a *Area, r random.Source, x, y, z int32) bool {
	n := 0
	for ; y >= a.Bottom && y < a.Top && f.gives.test(a, x, y, z); n++ {
		if r.Float() >= f.chance {
			break
		}
		if s, ok := f.of.at(a, r, x, y, z); ok {
			a.Set(x, y, z, s)
		}
		x, y, z = x+f.way[0], y+f.way[1], z+f.way[2]
	}
	if n == 0 {
		return false
	}
	if f.cap != nil {
		f.cap.Place(a, r, x-f.way[0], y-f.way[1], z-f.way[2])
	}
	return true
}

// patchySquare is a square with holes, more of them towards its corners, of which each block sinks a few blocks down to the ground.
type patchySquare struct {
	of      provider
	through predicate
	deep    int32
	size    int32
}

func (b *Book) patchySquare(o *object) (Feature, error) {
	f := &patchySquare{b.providerOf(o, "block"), b.predicateOf(o, "project_through", nil), o.integer("max_projection_height"), o.integer("size")}
	return f, o.end()
}

func (f *patchySquare) Place(a *Area, r random.Source, x, y, z int32) bool {
	some := false
	for dx := -f.size; dx <= f.size; dx++ {
		for dz := -f.size; dz <= f.size; dz++ {
			if r.IntN(10) >= 10-max(dx, -dx)*max(dz, -dz) {
				continue
			}
			h := y
			for k := int32(0); k < f.deep && f.through.test(a, x+dx, h-1, z+dz); k++ {
				h--
			}
			if s, ok := f.of.at(a, r, x+dx, h, z+dz); ok {
				a.Set(x+dx, h, z+dz, s)
				some = true
			}
		}
	}
	return some
}
