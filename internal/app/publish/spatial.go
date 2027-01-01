package publish

import (
	"cmp"
	"math"
	"slices"
	"sort"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// cellIndex visits the populated part of a view in the same order as
// area.each. A long row of settlements costs one X search per viewer.
type cellIndex struct {
	cells []*cell
	rows  []row
}

type row struct {
	z          int32
	first, end int
}

func (s *cellIndex) add(c *cell) { s.cells = append(s.cells, c) }

func (s *cellIndex) build() {
	slices.SortFunc(s.cells, func(a, b *cell) int {
		return cmp.Or(cmp.Compare(a.pos.Z, b.pos.Z), cmp.Compare(a.pos.X, b.pos.X))
	})
	for i, c := range s.cells {
		n := len(s.rows)
		if n == 0 || s.rows[n-1].z != c.pos.Z {
			s.rows = append(s.rows, row{c.pos.Z, i, i + 1})
		} else {
			s.rows[n-1].end++
		}
	}
}

func (s *cellIndex) reset() {
	clear(s.cells)
	s.cells, s.rows = s.cells[:0], s.rows[:0]
}

func (s *cellIndex) each(a area, f func(*cell)) {
	if len(s.rows) == 0 || a.radius == 0 {
		return
	}
	first := sort.Search(len(s.rows), func(i int) bool { return s.rows[i].z >= a.center.Z-a.radius })
	for _, r := range s.rows[first:] {
		if r.z > a.center.Z+a.radius {
			break
		}
		width := halfWidth[a.radius][abs(r.z-a.center.Z)]
		left, right := a.center.X-width, a.center.X+width
		cells := s.cells[r.first:r.end]
		if cells[0].pos.X > right || cells[len(cells)-1].pos.X < left {
			continue
		}
		if cells[0].pos.X < left {
			cells = cells[sort.Search(len(cells), func(i int) bool { return cells[i].pos.X >= left }):]
		}
		for _, c := range cells {
			if c.pos.X > right {
				break
			}
			f(c)
		}
	}
}

// Index the centers of the views the clients actually have. A player may
// have moved since the last publish, and may still be waiting for chunks.
const tileShift = 2 // four chunks

func tile(p geom.ChunkPos) geom.ChunkPos {
	return geom.ChunkPos{X: p.X >> tileShift, Z: p.Z >> tileShift}
}

type viewGroup struct {
	pos           geom.ChunkPos
	members       []*Viewer
	ahead, nearby []int // indices into the level's messages, in arrival order
}

func (v *Viewer) joinAudience() {
	pos := tile(v.area.center)
	if v.group != nil {
		if v.group.pos == pos {
			return
		}
		v.leaveAudience()
	}
	g := v.level.audiences[pos]
	if g == nil {
		g = &viewGroup{pos: pos}
		v.level.audiences[pos] = g
	}
	v.group, v.member = g, len(g.members)
	g.members = append(g.members, v)
}

func (v *Viewer) leaveAudience() {
	g := v.group
	if g == nil {
		return
	}
	last := len(g.members) - 1
	g.members[v.member] = g.members[last]
	g.members[v.member].member = v.member
	g.members[last] = nil
	g.members = g.members[:last]
	if last == 0 {
		delete(v.level.audiences, g.pos)
	}
	v.group = nil
}

// clients visits the viewers whose clients have this chunk.
func (l *level) clients(p geom.ChunkPos, f func(*Viewer)) {
	from := tile(geom.ChunkPos{X: p.X - maxView, Z: p.Z - maxView})
	to := tile(geom.ChunkPos{X: p.X + maxView, Z: p.Z + maxView})
	for z := from.Z; z <= to.Z; z++ {
		for x := from.X; x <= to.X; x++ {
			if g := l.audiences[geom.ChunkPos{X: x, Z: z}]; g != nil {
				for _, v := range g.members {
					if v.Has(p) {
						f(v)
					}
				}
			}
		}
	}
}

type messages struct {
	list []nearby
	wide []int // too far-reaching to copy into individual tiles
}

func (m *messages) reset() {
	m.list, m.wide = m.list[:0], m.wide[:0]
}

// route runs after follow, so even a viewer that changed tiles after a sound
// was queued gets the right events. Bound the work for world-wide sounds.
func (l *level) route(m *messages) {
	const width = 16 << tileShift
	for i := range m.list {
		n := &m.list[i]
		if l.viewers <= 1 || !(n.radius <= (8*width)*(8*width)) ||
			!(math.Abs(n.at.X) <= math.MaxInt32 && math.Abs(n.at.Z) <= math.MaxInt32) {
			m.wide = append(m.wide, i)
			continue
		}
		// Round outwards. At a tile edge even a viewer just below zero
		// can have a rounded distance equal to the radius.
		r := math.Nextafter(math.Sqrt(math.Nextafter(n.radius, math.Inf(1))), math.Inf(1))
		left, right := int32(math.Floor((n.at.X-r)/width)), int32(math.Floor((n.at.X+r)/width))
		top, bottom := int32(math.Floor((n.at.Z-r)/width)), int32(math.Floor((n.at.Z+r)/width))
		for z := top; z <= bottom; z++ {
			for x := left; x <= right; x++ {
				g := l.audiences[geom.ChunkPos{X: x, Z: z}]
				if g == nil {
					continue
				}
				if m == &l.ahead {
					g.ahead = append(g.ahead, i)
				} else {
					g.nearby = append(g.nearby, i)
				}
			}
		}
	}
}

// sounds merges the two ordered lists before checking the exact 3D distance. Without a group it checks everything.
func (w *worker) sounds(v *Viewer, m *messages, g *viewGroup) {
	if g == nil {
		for i := range m.list {
			w.sound(v, &m.list[i])
		}
		return
	}
	local, wide := g.nearby, m.wide
	if m == &v.level.ahead {
		local = g.ahead
	}
	for len(local) > 0 || len(wide) > 0 {
		var i int
		if len(wide) == 0 || len(local) > 0 && local[0] < wide[0] {
			i, local = local[0], local[1:]
		} else {
			i, wide = wide[0], wide[1:]
		}
		w.sound(v, &m.list[i])
	}
}

func (w *worker) sound(v *Viewer, n *nearby) {
	if n.concerns(v.body) {
		w.out = append(w.out, v.level.sounds[n.from:n.to]...)
	}
}
