package feature

// Measured with src/measure/n_pil2.py and n_sq2.py to n_sq5.py of the oracle, in a world of holes with lava: 2280 pillars (one of 144 readings fits all
// of them, the next one 2174) and 1152 squares of five sizes and four heights, with three rules for what is open.
// not measured: a pillar whose provider knows of no block for a place, a pillar that starts beyond the world, a square larger than 6.

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() {
	kinds["single_block_pillar"] = (*Book).singlePillar
	kinds["projected_random_patchy_square"] = (*Book).patchySquare
}

// singlePillar puts one block after the other up or down until something is in the way or luck ends it, and a feature on its last block.
type singlePillar struct {
	of     provider
	free   predicate
	step   int32 // up or down
	chance float32
	end    *Placed // or nil
}

func (b *Book) singlePillar(o *object) (Feature, error) {
	p := &singlePillar{of: b.providerOf(o, "block"), free: b.predicateOf(o, "can_replace", nil), chance: float32(o.number("chance_to_continue", 1)), step: o.side("direction")[1]}
	if o.err == nil && p.step == 0 {
		return nil, fmt.Errorf("%s to a side: %w", o.kind, ErrUnsupported) // the game does not take it either
	}
	if o.has("cap_feature") {
		end, err := b.Placed(o.raw("cap_feature"))
		o.fail(err)
		p.end = end
	}
	return p, o.end()
}

func (p *singlePillar) Place(a *Area, r random.Source, x, y, z int32) bool {
	// The number is drawn also where no luck is needed, and below and above the world too.
	for p.free.test(a, x, y, z) && r.Float() < p.chance && y >= a.Bottom && y < a.Top {
		if s, ok := p.of.at(a, r, x, y, z); ok {
			a.Set(x, y, z, s)
		}
		y += p.step
	}
	if p.end != nil {
		p.end.Place(a, r, x, y-p.step, z) // before the start when there was no room at all
	}
	return true
}

// patchySquare covers the ground below a square. Cells are left out by luck, more of them the nearer they are to a corner, none on the two
// lines through the middle.
type patchySquare struct {
	of      provider
	through predicate
	size    int32
	deep    int32 // how far down a cell may go
}

func (b *Book) patchySquare(o *object) (Feature, error) {
	// A cell looks one block down even when it may go no way at all.
	p := &patchySquare{of: b.providerOf(o, "block"), through: b.predicateOf(o, "project_through", nil), size: o.integer("size"), deep: max(o.integer("max_projection_height"), 1)}
	return p, o.end()
}

func (p *patchySquare) Place(a *Area, r random.Source, x, y, z int32) bool {
	all := p.size*p.size + 1
	for dx := -p.size; dx <= p.size; dx++ {
		for dz := -p.size; dz <= p.size; dz++ {
			if r.IntN(all) >= all-max(dx*dz, -dx*dz) {
				continue
			}
			ground := y
			for y-ground < p.deep && p.through.test(a, x+dx, ground-1, z+dz) {
				ground--
			}
			if s, ok := p.of.at(a, r, x+dx, ground, z+dz); ok {
				a.Set(x+dx, ground, z+dz, s)
			}
		}
	}
	return true
}
