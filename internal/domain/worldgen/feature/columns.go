package feature

// PROVENANCE: not clean. Written from what its author remembered of the game and then compared with samples: the whole procedure.
// It has to be derived from measurements anew, see README of the oracle.

import "github.com/sirin-interact/gopher/internal/domain/worldgen/random"

func init() { kinds["stepped_column_cluster"] = (*Book).columns }

// columns are many lumps of columns that get lower away from the middle of all and away from the middle of each.
type columns struct {
	of            provider
	gives, passes predicate
	bad           *Set // what a column does not stand on
	wide, count   int32
	reach, height ints
}

func (b *Book) columns(o *object) (Feature, error) {
	f := &columns{of: b.providerOf(o, "block"), gives: b.predicateOf(o, "can_replace", nil), passes: b.predicateOf(o, "continue_through", nil),
		wide: o.integer("cluster_reach"), count: o.integer("column_count"), reach: o.ints("column_reach"), height: o.ints("height")}
	var err error
	f.bad, err = b.NamedIn(o.raw("cannot_place_on"))
	o.fail(err)
	return f, o.end()
}

func (f *columns) Place(a *Area, r random.Source, x, y, z int32) bool {
	if !f.stands(a, x, y, z) {
		return false
	}
	height := f.height.draw(r)
	wide := min(height, f.wide)
	some := false
	for range f.count {
		px := x - wide + r.IntN(2*wide+1)
		py := y + r.IntN(1)
		pz := z - wide + r.IntN(2*wide+1)
		tall := height - max(px-x, x-px) - max(pz-z, z-pz)
		if tall >= 0 && f.lump(a, r, px, py, pz, tall, f.reach.draw(r)) {
			some = true
		}
	}
	return some
}

// stands reports whether a column may begin at a place.
func (f *columns) stands(a *Area, x, y, z int32) bool {
	if !f.gives.test(a, x, y, z) {
		return false
	}
	b := a.Get(x, y-1, z)
	return !a.IsAir(b) && !f.bad.Has(b)
}

func (f *columns) lump(a *Area, r random.Source, x, y, z, tall, reach int32) bool {
	some := false
	for dz := -reach; dz <= reach; dz++ {
		for dx := -reach; dx <= reach; dx++ {
			far := max(dx, -dx) + max(dz, -dz)
			h, ok := f.ground(a, x+dx, y, z+dz, far)
			if !ok {
				continue
			}
			for left := tall - far/2; left >= 0; left-- {
				if f.gives.test(a, x+dx, h, z+dz) {
					if s, ok := f.of.at(a, r, x+dx, h, z+dz); ok {
						a.Set(x+dx, h, z+dz, s)
					}
					some = true
				} else if !f.passes.test(a, x+dx, h, z+dz) {
					break
				}
				h++
			}
		}
	}
	return some
}

// ground looks for the place at which a column begins, no further away than its distance from the middle.
func (f *columns) ground(a *Area, x, y, z, far int32) (int32, bool) {
	if f.gives.test(a, x, y, z) {
		for h := y; h > a.Bottom+1 && far > 0; h-- {
			far--
			if f.stands(a, x, h, z) {
				return h, true
			}
		}
		return 0, false
	}
	for h := y; h <= a.Top && far > 0; h++ {
		far--
		b := a.Get(x, h, z)
		if f.bad.Has(b) {
			return 0, false
		}
		if a.IsAir(b) {
			return h, true
		}
	}
	return 0, false
}
