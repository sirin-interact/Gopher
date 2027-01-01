package feature

// Measured with src/measure/n_spr2.py and n_spr4.py of the oracle: 1152 places in a world of holes, with five kinds of neighbours (also the blocks that the
// feature puts itself) and three rules for the places. One of 384 readings fits all, the next one 529 of 576. 64 more with offsets of 16 from the corner
// of a chunk, so that cells in the last row of the nine chunks count neighbours further out: there the game reads the ground of the next chunk or
// nothing, whichever chunk it happened to make first. Here it is always nothing. No feature of the game has offsets that reach so far.

import (
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["random_neighbor_spread"] = (*Book).spread }

// spread puts a block at its place, whatever is there, and then tries places around it: one that is free gets a block when exactly one of
// its six neighbours is of the right kind. So it grows in threads, as glowstone does.
type spread struct {
	of    provider
	free  predicate
	near  *Set
	xz, y ints
	tries int32
}

func (b *Book) spread(o *object) (Feature, error) {
	s := &spread{of: b.providerOf(o, "block"), free: b.predicateOf(o, "can_replace", nil), near: b.named(o, "accepted_neighbors"),
		xz: o.ints("xz_offset"), y: o.ints("y_offset"), tries: o.integer("attempts")}
	return s, o.end()
}

func (s *spread) Place(a *Area, r random.Source, x, y, z int32) bool {
	s.put(a, r, x, y, z)
	for range s.tries {
		px := x + s.xz.draw(r)
		py := y + s.y.draw(r)
		pz := z + s.xz.draw(r)
		if s.free.test(a, px, py, pz) && s.oneNear(a, px, py, pz) {
			s.put(a, r, px, py, pz)
		}
	}
	return true
}

func (s *spread) put(a *Area, r random.Source, x, y, z int32) {
	if b, ok := s.of.at(a, r, x, y, z); ok {
		a.Set(x, y, z, b)
	}
}

// oneNear reports whether exactly one neighbour is accepted.
func (s *spread) oneNear(a *Area, x, y, z int32) bool {
	if u, v := x&15, z&15; u > 0 && u < 15 && v > 0 && v < 15 && y > a.Bottom && y < a.Top-1 {
		if c := a.chunk(x, z); c != nil { // as nearly always, all seven lie in one chunk
			i := int((y-a.Bottom)<<8 | v<<4 | u)
			l := c.States[i-256 : i+257]
			return s.near.count(l[0])+s.near.count(l[512])+s.near.count(l[240])+s.near.count(l[272])+s.near.count(l[255])+s.near.count(l[257]) == 1
		}
	}
	return s.near.count(a.Get(x, y-1, z))+s.near.count(a.Get(x, y+1, z))+s.near.count(a.Get(x, y, z-1))+
		s.near.count(a.Get(x, y, z+1))+s.near.count(a.Get(x-1, y, z))+s.near.count(a.Get(x+1, y, z)) == 1
}

// count is Has as a number.
func (s *Set) count(b State) int { return int(s.words[b>>6] >> (b & 63) & 1) }
