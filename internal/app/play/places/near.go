package places

import (
	"cmp"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// At returns the place at a block. Like all that follows it may run on workers.
func (m *Map) At(at geom.BlockPos) (Place, bool) {
	if h := m.chunks[at.Chunk()]; h != nil {
		if i, ok := h.find(at); ok {
			return h.places[i], true
		}
	}
	return Place{Kind: registry.None}, false
}

func square(v int32) int64 { return int64(v) * int64(v) }

func apart(a, b geom.BlockPos) int64 { return square(a.X-b.X) + square(a.Y-b.Y) + square(a.Z-b.Z) }

// gap returns how many blocks a chunk is away from v along one axis.
func gap(v, chunk int32) int32 { return max(chunk<<4-v, v-chunk<<4-15, 0) }

// around calls f for all places of some kinds up to reach blocks away.
func (m *Map) around(from geom.BlockPos, reach int32, of Kinds, f func(*Place)) {
	most := square(reach)
	for x := (from.X - reach) >> 4; x <= (from.X+reach)>>4; x++ {
		for z := (from.Z - reach) >> 4; z <= (from.Z+reach)>>4; z++ {
			if square(gap(from.X, x))+square(gap(from.Z, z)) > most {
				continue
			}
			h := m.chunks[geom.ChunkPos{X: x, Z: z}]
			if h == nil {
				continue
			}
			for i := range h.places {
				if p := &h.places[i]; of.Has(p.Kind) && apart(p.At, from) <= most {
					f(p)
				}
			}
		}
	}
}

// Near appends the places up to reach blocks away, the nearest first, those equally far by position.
func (m *Map) Near(dst []Place, from geom.BlockPos, reach int32, of Kinds, free bool) []Place {
	first := len(dst)
	m.around(from, reach, of, func(p *Place) {
		if !free || m.free(p) {
			dst = append(dst, *p)
		}
	})
	slices.SortFunc(dst[first:], func(a, b Place) int {
		if x, y := apart(a.At, from), apart(b.At, from); x != y {
			return cmp.Compare(x, y)
		}
		return inOrder(a.At, b.At)
	})
	return dst
}

// Count returns how many places are up to reach blocks away, all of them or only the taken ones.
func (m *Map) Count(from geom.BlockPos, reach int32, of Kinds, taken bool) (n int) {
	m.around(from, reach, of, func(p *Place) {
		if !taken || p.Taken > 0 {
			n++
		}
	})
	return n
}

// Middle returns the mean of the taken places up to reach blocks away.
func (m *Map) Middle(from geom.BlockPos, reach int32) (geom.BlockPos, bool) {
	var n, x, y, z int64
	m.around(from, reach, m.village, func(p *Place) {
		if p.Taken > 0 {
			n, x, y, z = n+1, x+int64(p.At.X), y+int64(p.At.Y), z+int64(p.At.Z)
		}
	})
	if n == 0 {
		return geom.BlockPos{}, false
	}
	return geom.BlockPos{X: mean(x, n), Y: mean(y, n), Z: mean(z, n)}, true
}

// mean rounds down.
func mean(sum, n int64) int32 {
	if sum < 0 {
		sum -= n - 1
	}
	return int32(sum / n)
}

// Village reports whether a taken place of a village is up to reach sections away.
func (m *Map) Village(at geom.BlockPos, reach int32) bool { return m.Steps(at, reach) <= reach }

// Steps returns how many sections away the next village is, most+1 for farther.
func (m *Map) Steps(at geom.BlockPos, most int32) int32 {
	s := sectionOf(at)
	for far := int32(0); far <= most; far++ {
		if ring := cube(far) - cube(far-1); len(m.homes) <= ring {
			return m.nearest(s, most)
		}
		if m.ring(s, far) {
			return far
		}
	}
	return most + 1
}

// cube returns how many sections are up to far sections away.
func cube(far int32) int {
	side := int(max(2*far+1, 0))
	return side * side * side
}

// ring reports whether a section exactly far sections away has taken places.
func (m *Map) ring(s section, far int32) bool {
	for x := -far; x <= far; x++ {
		for y := -far; y <= far; y++ {
			step := int32(1)
			if max(x, -x, y, -y) < far {
				step = 2 * far
			}
			for z := -far; z <= far; z += step {
				if _, ok := m.homes[section{s.x + x, s.y + y, s.z + z}]; ok {
					return true
				}
			}
		}
	}
	return false
}

// nearest is Steps by a look at all sections with taken places.
func (m *Map) nearest(s section, most int32) int32 {
	far := most + 1
	for o := range m.homes {
		far = min(far, max(o.x-s.x, s.x-o.x, o.y-s.y, s.y-o.y, o.z-s.z, s.z-o.z))
	}
	return far
}
