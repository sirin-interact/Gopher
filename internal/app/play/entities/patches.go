package entities

import (
	"cmp"
	"iter"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const patchShift = 3 // a patch is 8x8 chunks

// byPatch keeps the chunks of a patch together.
func byPatch(a, b geom.ChunkPos) int {
	if z, other := a.Z>>patchShift, b.Z>>patchShift; z != other {
		return int(z) - int(other)
	}
	if x, other := a.X>>patchShift, b.X>>patchShift; x != other {
		return int(x) - int(other)
	}
	return byPlace(a, b)
}

// patches says where each patch has its part of a list that is in the order of byPatch. So what is around a place is found without
// a look at all the others.
type patches []patch

type patch struct {
	x, z     int32
	from, to int32
}

// add counts the next one of the list.
func (l patches) add(home geom.ChunkPos) patches {
	x, z, n := home.X>>patchShift, home.Z>>patchShift, len(l)
	if n > 0 && l[n-1].x == x && l[n-1].z == z {
		l[n-1].to++
		return l
	}
	at := int32(0)
	if n > 0 {
		at = l[n-1].to
	}
	return append(l, patch{x, z, at, at + 1})
}

// near yields the parts of the list whose patches have some of the chunks from low to high.
func (l patches) near(low, high geom.ChunkPos) iter.Seq2[int, int] {
	return func(yield func(from, to int) bool) {
		west, z, east, south := low.X>>patchShift, low.Z>>patchShift, high.X>>patchShift, high.Z>>patchShift
		for i := 0; ; z++ {
			if i += l[i:].first(west, z); i < len(l) && l[i].z > z {
				if z = l[i].z; l[i].x < west {
					i += l[i:].first(west, z)
				}
			}
			if i == len(l) || z > south {
				return
			}
			from := i
			for i < len(l) && l[i].z == z && l[i].x <= east {
				i++
			}
			if i > from && !yield(int(l[from].from), int(l[i-1].to)) {
				return
			}
		}
	}
}

// first returns how many patches come before a place.
func (l patches) first(x, z int32) int {
	low, high := 0, len(l)
	for low < high {
		if mid := int(uint(low+high) >> 1); l[mid].z < z || l[mid].z == z && l[mid].x < x {
			low = mid + 1
		} else {
			high = mid
		}
	}
	return low
}

// position is where a player is.
type position struct {
	home  geom.ChunkPos
	who   int32 // index in the list of players
	seen  bool  // no spectator
	human bool  // as in human
	at    geom.Vec3
}

// whereabouts are the players of a level by place.
type whereabouts struct {
	list    []position
	patches patches
}

// follow takes down where some players are now. Few have left their chunk since the last time, so nearly all are in order already.
func (s *whereabouts) follow(players []*Player) {
	if len(s.list) > len(players) {
		s.list = slices.DeleteFunc(s.list, func(x position) bool { return int(x.who) >= len(players) })
	}
	for i := len(s.list); i < len(players); i++ {
		s.list = append(s.list, position{who: int32(i)})
	}
	for i := range s.list {
		x := &s.list[i]
		p := players[x.who]
		x.at, x.home, x.seen = p.Body.Pos, entity.ChunkAt(p.Body.Pos), p.Mode != Spectator
		x.human = x.seen && !p.Dead()
	}
	slices.SortFunc(s.list, func(a, b position) int { return cmp.Or(byPatch(a.home, b.home), cmp.Compare(a.who, b.who)) })
	s.patches = s.patches[:0]
	for i := range s.list {
		s.patches = s.patches.add(s.list[i].home)
	}
}

// square returns the chunks from which on and up to which somebody may be within reach of a place along both axes.
func square(x, z, reach float64) (low, high geom.ChunkPos) {
	return entity.ChunkAt(geom.Vec3{X: x - reach, Z: z - reach}), entity.ChunkAt(geom.Vec3{X: x + reach, Z: z + reach})
}

// crowded is how many times more humans there have to be than around a place for putting those in order to pay off.
const crowded = 8

// humansAround appends the humans up to reach blocks from a place along both axes, in their usual order.
func (r *room) humansAround(dst []human, x, z, reach float64) []human {
	near := 0
	low, high := square(x, z, reach)
	for from, to := range r.where.patches.near(low, high) {
		near += to - from
	}
	if near*crowded > len(r.humans) {
		for _, g := range r.humans {
			if max(math.Abs(g.at.X-x), math.Abs(g.at.Z-z)) <= reach {
				dst = append(dst, g)
			}
		}
		return dst
	}
	first := len(dst)
	for from, to := range r.where.patches.near(low, high) {
		for i := range r.where.list[from:to] {
			if g := &r.where.list[from+i]; g.human && max(math.Abs(g.at.X-x), math.Abs(g.at.Z-z)) <= reach {
				dst = append(dst, human{g.at, int(g.who)})
			}
		}
	}
	slices.SortFunc(dst[first:], func(a, b human) int { return cmp.Compare(a.who, b.who) })
	return dst
}
