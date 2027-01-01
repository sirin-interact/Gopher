package feature

// PROVENANCE: not clean. Written from what its author remembered of the game and then compared with samples: the whole procedure.
// It has to be derived from measurements anew, see README of the oracle.

import "github.com/sirin-interact/gopher/internal/domain/worldgen/random"

func init() { kinds["random_neighbor_spread"] = (*Book).spread }

// spread is a lump that grows from one block: of many tries around it each one that touches exactly one block of the lump makes it larger.
type spread struct {
	block provider
	near  *Set
	gives predicate
	tries int32
	xz, y ints
}

func (b *Book) spread(o *object) (Feature, error) {
	f := &spread{block: b.providerOf(o, "block"), gives: b.predicateOf(o, "can_replace", nil), tries: o.integer("attempts"), xz: o.ints("xz_offset"), y: o.ints("y_offset")}
	var err error
	f.near, err = b.NamedIn(o.raw("accepted_neighbors"))
	o.fail(err)
	return f, o.end()
}

func (f *spread) Place(a *Area, r random.Source, x, y, z int32) bool {
	if !f.gives.test(a, x, y, z) {
		return false
	}
	s, ok := f.block.at(a, r, x, y, z)
	if !ok {
		return false
	}
	a.Set(x, y, z, s)
	for range f.tries {
		px := x + f.xz.draw(r)
		py := y + f.y.draw(r)
		pz := z + f.xz.draw(r)
		if !f.gives.test(a, px, py, pz) {
			continue
		}
		n := 0
		for _, side := range allSides {
			if f.near.Has(a.Get(px+side[0], py+side[1], pz+side[2])) {
				if n++; n > 1 {
					break
				}
			}
		}
		if n == 1 {
			if s, ok := f.block.at(a, r, px, py, pz); ok {
				a.Set(px, py, pz, s)
			}
		}
	}
	return true
}
