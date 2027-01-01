package climate

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// depth is the only number of a climate that changes with the height.
const depth = 4

// search finds the nearest points for all cells of a chunk. In a column everything but the depth stays the same, so what the other
// numbers add to a distance is computed once for each node that the column looks at.
type search struct {
	part    []int64  // of each node, without the depth
	column  []uint32 // for which column that is
	current uint32
	target  [6]int64
	found   []nearest // of each cell
}

// nearest is the first of the nearest points, in the order of the tree.
type nearest struct {
	point int32
	far   int64
}

func (s *search) room(n int) {
	if len(s.found) != n {
		s.found = make([]nearest, n)
	}
}

// quantize turns a number into the unit of the points.
func quantize(v float32) int64 { return int64(v * 10000) }

// columns finds the points of a volume in which only the depth depends on the height.
func (s *search) columns(t *Tree, values *[6][]float32, v *noise.Volume) {
	s.room(v.Len())
	tall := int(v.SY)
	lowest, highest := t.nodes[t.root].min[depth], t.nodes[t.root].max[depth]
	for i := range int(v.SX * v.SZ) {
		if s.current++; s.current == 0 { // it went once around
			clear(s.column)
			s.current = 1
		}
		for k := range s.target {
			if k != depth {
				s.target[k] = quantize(values[k][i])
			}
		}
		found, depths := s.found[i*tall:][:tall], values[depth][i*tall:][:tall]
		// Outside of all spans of the depth, a point whose span ends there stays the nearest when the depth goes on in that direction.
		above, below, last := -1, -1, -1
		var aboveAt, belowAt int64
		for y := range found {
			d := quantize(depths[y])
			s.target[depth] = d
			p := -1
			if above >= 0 && d <= aboveAt {
				p = above
			} else if below >= 0 && d >= belowAt {
				p = below
			}
			if p >= 0 {
				found[y] = nearest{int32(p), s.whole(t, p)}
				continue
			}
			best := int64(math.MaxInt64)
			if last >= 0 {
				best = s.whole(t, last) + 1 // one more, for a point that is as near but comes first
			}
			p, best = s.first(t, t.root, best, last)
			found[y], last = nearest{int32(p), best}, p
			if d <= lowest && t.nodes[p].min[depth] == lowest {
				above, aboveAt = p, d
			}
			if d >= highest && t.nodes[p].max[depth] == highest {
				below, belowAt = p, d
			}
		}
	}
}

// whole returns the squared distance of a node from the target.
func (s *search) whole(t *Tree, n int) int64 {
	b := &t.nodes[n]
	if s.column[n] != s.current {
		s.column[n] = s.current
		sum := b.min[6] * b.min[6]
		for i, v := range &s.target {
			if i != depth {
				sum += square(v, b.min[i], b.max[i])
			}
		}
		s.part[n] = sum
	}
	return s.part[n] + square(s.target[depth], b.min[depth], b.max[depth])
}

// square is what one number adds to a distance. The end of a span does not belong to it.
func square(v, low, high int64) int64 {
	d := low - v
	if v >= high {
		d = v - high + 1
	} else if d < 0 {
		return 0
	}
	return d * d
}

// first returns the first point below a node that is nearer than best, and nearer than all points after it.
func (s *search) first(t *Tree, n int, best int64, point int) (int, int64) {
	nd := &t.nodes[n]
	if nd.count == 0 {
		if d := s.whole(t, n); d < best {
			return n, d
		}
		return point, best
	}
	for _, id := range t.kids[nd.first : nd.first+nd.count] {
		// When the column knows that a kid is too far away whatever the depth is, its box needs no look.
		if s.column[id] == s.current && s.part[id] >= best {
			continue
		}
		if s.whole(t, id) < best {
			point, best = s.first(t, id, best, point)
		}
	}
	return point, best
}

// cells is columns for climates of which more depends on the height.
func (s *search) cells(t *Tree, values *[6][]float32, v *noise.Volume) {
	s.room(v.Len())
	for i := range s.found {
		for k := range s.target {
			s.target[k] = quantize(values[k][i])
		}
		if s.current++; s.current == 0 {
			clear(s.column)
			s.current = 1
		}
		p, best := s.first(t, t.root, math.MaxInt64, -1)
		s.found[i] = nearest{int32(p), best}
	}
}

// after returns the nearest point of a cell for a search that has found last before: it stays when it is as near as any other.
func (s *search) after(t *Tree, values *[6][]float32, cell int, last int32) int32 {
	f := &s.found[cell]
	if f.point != last && (last < 0 || s.far(t, values, cell, int(last)) != f.far) {
		return f.point
	}
	return last
}

// far returns the squared distance of a point from the climate of a cell.
func (s *search) far(t *Tree, values *[6][]float32, cell int, point int) int64 {
	b := &t.nodes[point]
	tall := len(values[depth]) / len(values[0])
	sum := b.min[6] * b.min[6]
	for i := range values {
		at := cell
		if i != depth {
			at = cell / tall
		}
		sum += square(quantize(values[i][at]), b.min[i], b.max[i])
	}
	return sum
}
