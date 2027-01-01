package building

import (
	"math"
	"slices"
)

// Quest is what somebody looks for from a place.
type Quest struct {
	X, Z   int32
	Radius int32                // how many squares of a set beside the one of the place are looked at in each direction. Strongholds are found from everywhere
	Wanted func(id string) bool // the structures that count
	// Made returns the structures that begin in a chunk that is there already, because it may be from an older version. With false the chunk
	// will get what the seed says. It may be nil.
	Made func(x, z int32) (ids []string, made bool)
	// Take is asked about every structure that the search comes upon, also when it finds a nearer one after that, and leaves out those for
	// which it returns false. It may be nil.
	Take func(f Find) bool
	Stop func() bool // ends the search, may be nil
}

// Find is a structure that a quest has led to.
type Find struct {
	ID             string
	X, Z           int32 // what is told to who looks for it, in blocks
	ChunkX, ChunkZ int32 // where it begins
}

// far is how far a structure is from the place, squared.
func (q *Quest) far(f Find) int64 {
	x, z := int64(f.X-q.X), int64(f.Z-q.Z)
	return x*x + z*z
}

func (q *Quest) stopped() bool { return q.Stop != nil && q.Stop() }

// Nearest finds a structure as the game does, which is not always the nearest one. It looks at the squares of all sets in growing rings around
// the place. The first ring with something ends the search. Each set gives the first structure of that ring, by x and then by z, and the nearest
// of those counts, or a stronghold that is nearer.
func (p *Planner) Nearest(land Land, q *Quest) (best Find, ok bool) {
	keep := func(f Find) {
		if !ok || q.far(f) < q.far(best) {
			best, ok = f, true
		}
	}
	var scattered []*set
	for _, s := range p.sets {
		if !slices.ContainsFunc(s.entries, func(e setEntry) bool { return q.Wanted(e.kind.id) }) {
			continue
		}
		switch at := s.placement.(type) {
		case *rings:
			if f, found := p.nearestInRings(land, q, s, at); found {
				keep(f)
			}
		case *spread:
			scattered = append(scattered, s)
		}
	}
	for r := int32(0); r <= q.Radius && len(scattered) > 0 && !q.stopped(); r++ {
		some := false
		for _, s := range scattered {
			if f, found := p.firstInRing(land, q, s, r); found {
				keep(f)
				some = true
			}
		}
		if some {
			break
		}
	}
	return best, ok && !q.stopped()
}

// firstInRing looks at the squares that are r away from the one of the place.
func (p *Planner) firstInRing(land Land, q *Quest, s *set, r int32) (f Find, ok bool) {
	at := s.placement.(*spread)
	for i := -r; i <= r; i++ {
		step := max(2*r, 1) // from one side to the other
		if i == -r || i == r {
			step = 1
		}
		for k := -r; k <= r; k += step {
			x, z := at.chunk(q.X>>4+i*at.spacing, q.Z>>4+k*at.spacing)
			if !at.begins(x, z) {
				continue
			}
			if f, ok = p.found(land, q, s, x, z); ok {
				f.X, f.Z = f.X+at.offset[0], f.Z+at.offset[2]
				return f, true
			}
		}
		if q.stopped() {
			return f, false
		}
	}
	return f, false
}

// nearestInRings looks at the places around the middle of the world from the inside out, and comes only upon those that are nearer than all before.
// The middle of their chunks counts.
func (p *Planner) nearestInRings(land Land, q *Quest, s *set, r *rings) (best Find, ok bool) {
	least := int64(math.MaxInt64)
	for i := range r.all {
		if r.all[i].least(q.X, q.Z) >= least {
			continue
		}
		c := r.place(int32(i))
		x, z := int64(c[0])<<4+8-int64(q.X), int64(c[1])<<4+8-int64(q.Z)
		if far := x*x + z*z; far < least {
			if f, found := p.found(land, q, s, c[0], c[1]); found {
				best, ok, least = f, true, far
			}
		}
		if q.stopped() {
			break
		}
	}
	return best, ok
}

// found reports whether a structure of a set that counts begins in a chunk.
func (p *Planner) found(land Land, q *Quest, s *set, x, z int32) (f Find, ok bool) {
	f = Find{X: x << 4, Z: z << 4, ChunkX: x, ChunkZ: z}
	counts := func(id string) bool {
		f.ID = id
		return q.Wanted(id) && (q.Take == nil || q.Take(f))
	}
	if q.Made != nil {
		if ids, made := q.Made(x, z); made {
			return f, slices.ContainsFunc(s.entries, func(e setEntry) bool { return slices.Contains(ids, e.kind.id) && counts(e.kind.id) })
		}
	}
	id, ok := p.named(s, land, x, z)
	return f, ok && counts(id)
}
