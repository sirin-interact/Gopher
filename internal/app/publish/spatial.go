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
	cells  []*cell
	rows   []row
	spare  []*cell
	starts []int32
}

type row struct {
	z          int32
	first, end int
}

func (s *cellIndex) add(c *cell) { s.cells = append(s.cells, c) }

func (s *cellIndex) build() {
	if !s.count() {
		slices.SortFunc(s.cells, func(a, b *cell) int {
			return cmp.Or(cmp.Compare(a.pos.Z, b.pos.Z), cmp.Compare(a.pos.X, b.pos.X))
		})
	}
	for i, c := range s.cells {
		n := len(s.rows)
		if n == 0 || s.rows[n-1].z != c.pos.Z {
			s.rows = append(s.rows, row{c.pos.Z, i, i + 1})
		} else {
			s.rows[n-1].end++
		}
	}
}

// count sorts by the number of cells in each column and then in each row. That takes a crowd much less time than to compare them. It
// reports false when they are few or far apart.
func (s *cellIndex) count() bool {
	if len(s.cells) < 64 {
		return false
	}
	lo, hi := s.cells[0].pos, s.cells[0].pos
	for _, c := range s.cells {
		lo.X, lo.Z, hi.X, hi.Z = min(lo.X, c.pos.X), min(lo.Z, c.pos.Z), max(hi.X, c.pos.X), max(hi.Z, c.pos.Z)
	}
	width, depth, most := int64(hi.X)-int64(lo.X)+1, int64(hi.Z)-int64(lo.Z)+1, int64(8*len(s.cells))
	if width > most || depth > most {
		return false
	}
	s.spare = append(s.spare[:0], s.cells...)
	s.pass(s.spare, s.cells, width, func(c *cell) int32 { return c.pos.X - lo.X })
	s.pass(s.cells, s.spare, depth, func(c *cell) int32 { return c.pos.Z - lo.Z })
	clear(s.spare)
	return true
}

// pass keeps the order of cells that are in the same place.
func (s *cellIndex) pass(dst, src []*cell, size int64, place func(*cell) int32) {
	s.starts = slices.Grow(s.starts[:0], int(size))[:size]
	clear(s.starts)
	for _, c := range src {
		s.starts[place(c)]++
	}
	sum := int32(0)
	for i, n := range s.starts {
		s.starts[i], sum = sum, sum+n
	}
	for _, c := range src {
		i := place(c)
		dst[s.starts[i]] = c
		s.starts[i]++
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
const (
	tileShift = 2 // four chunks
	tileSide  = 1 << tileShift
	tileArea  = tileSide * tileSide

	// Split when there are four listeners per chunk on average. Keep the
	// lists down to half that so a few players walking back and forth
	// don't keep allocating them.
	splitAt = 4 * tileArea

	soundBatch = 32
)

func tile(p geom.ChunkPos) geom.ChunkPos {
	return geom.ChunkPos{X: p.X >> tileShift, Z: p.Z >> tileShift}
}

type viewGroup struct {
	pos       geom.ChunkPos
	soundTick uint64
	split     bool                  // using the per-chunk lists this tick
	chunks    *[tileArea]soundLists // kept for reuse while the crowd stays
	members   []*Viewer
	events    soundLists
}

type soundLists struct {
	ahead, nearby []int // indices into the level's messages, in arrival order
}

func (s *soundLists) add(i int, ahead bool) {
	if ahead {
		s.ahead = append(s.ahead, i)
	} else {
		s.nearby = append(s.nearby, i)
	}
}

func inTile(x, z int32) int32 {
	const mask = tileSide - 1
	return (z&mask)*tileSide + (x & mask)
}

// A plugin can move a listener after follow. Read the current chunk
// even within a tile, and fall back to checking every event across tiles.
func (v *Viewer) soundIndices(ahead bool) ([]int, bool) {
	g := v.group
	if g == nil {
		return nil, false
	}
	p := v.body.Body.Pos.Chunk()
	if g.pos != tile(p) {
		return nil, false
	}
	if g.soundTick != v.level.soundTick {
		return nil, true // no local events reached this tile
	}
	s := &g.events
	if g.split {
		s = &g.chunks[inTile(p.X, p.Z)]
	}
	if ahead {
		return s.ahead, true
	}
	return s.nearby, true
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
	if last < splitAt/2 {
		g.chunks = nil
		g.split = false
	}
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
	ahead := m == &l.ahead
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
		lo := geom.Vec3{X: n.at.X - r, Z: n.at.Z - r}.Chunk()
		hi := geom.Vec3{X: n.at.X + r, Z: n.at.Z + r}.Chunk()
		from, to := tile(lo), tile(hi)
		for z := from.Z; z <= to.Z; z++ {
			for x := from.X; x <= to.X; x++ {
				if g := l.audiences[geom.ChunkPos{X: x, Z: z}]; g != nil {
					g.route(l.soundTick, i, ahead, lo, hi)
				}
			}
		}
	}
}

// Share one list until a sound misses part of a crowded tile. At
// that point every chunk still has the same prefix, in arrival order.
func (g *viewGroup) route(now uint64, i int, ahead bool, lo, hi geom.ChunkPos) {
	if g.soundTick != now {
		g.soundTick, g.split = now, false
		g.events.ahead, g.events.nearby = g.events.ahead[:0], g.events.nearby[:0]
	}
	x0, z0 := g.pos.X*tileSide, g.pos.Z*tileSide
	x1, z1 := x0+tileSide-1, z0+tileSide-1
	if !g.split {
		sparse := g.chunks == nil && len(g.members) < splitAt
		if sparse || lo.X <= x0 && lo.Z <= z0 && hi.X >= x1 && hi.Z >= z1 {
			g.events.add(i, ahead)
			return
		}
		if g.chunks == nil {
			g.chunks = new([tileArea]soundLists)
		}
		g.split = true
		for j := range g.chunks {
			s := &g.chunks[j]
			s.ahead = append(s.ahead[:0], g.events.ahead...)
			s.nearby = append(s.nearby[:0], g.events.nearby...)
		}
	}
	for z := max(z0, lo.Z); z <= min(z1, hi.Z); z++ {
		for x := max(x0, lo.X); x <= min(x1, hi.X); x++ {
			g.chunks[inTile(x, z)].add(i, ahead)
		}
	}
}

// Merge local and far-reaching events in arrival order.
func (w *worker) sounds(v *Viewer, m *messages) {
	if len(m.list) == 0 {
		return
	}
	local, indexed := v.soundIndices(m == &v.level.ahead)
	if !indexed || len(local)+len(m.wide) == len(m.list) {
		w.soundRun(v, m.list)
		return
	}
	for _, i := range m.wide {
		for len(local) > 0 && local[0] < i {
			w.sound(v, &m.list[local[0]])
			local = local[1:]
		}
		w.sound(v, &m.list[i])
	}
	// The indices are strictly increasing. A consecutive run can be
	// read directly even when the rest of the level is out of range.
	if len(local) > 1 {
		first, end := local[0], local[len(local)-1]+1
		if end-first == len(local) {
			w.soundRun(v, m.list[first:end])
			return
		}
	}
	if len(local) >= soundBatch {
		w.localSounds(v, m.list, local)
		return
	}
	for _, i := range local {
		w.sound(v, &m.list[i])
	}
}

// In a crowd the distance test is hard to predict. Select a batch
// first so the copy loop has no such branch. A miss leaves the slot
// free for the next index.
func (w *worker) localSounds(v *Viewer, list []nearby, local []int) {
	var heard [soundBatch]int
	body, sounds, out := v.body, v.level.sounds, w.out
	for len(local) > 0 {
		size := min(len(local), len(heard))
		count := 0
		for _, i := range local[:size] {
			n := &list[i]
			if n.except == body.ID {
				continue
			}
			heard[count] = i
			if n.inRange(body.Body.Pos) {
				count++
			}
		}
		for _, i := range heard[:count] {
			n := &list[i]
			out = append(out, sounds[n.from:n.to]...)
		}
		local = local[size:]
	}
	w.out = out
}

func (w *worker) sound(v *Viewer, n *nearby) {
	if n.concerns(v.body) {
		w.out = append(w.out, v.level.sounds[n.from:n.to]...)
	}
}

// Copy consecutive packets together. A gap can be an excluded event
// or a message that goes out in a different phase.
func (w *worker) soundRun(v *Viewer, list []nearby) {
	sounds := v.level.sounds
	start, end := 0, 0
	for i := range list {
		n := &list[i]
		if n.concerns(v.body) {
			if n.from != end {
				w.out = append(w.out, sounds[start:end]...)
				start = n.from
			}
			end = n.to
		}
	}
	w.out = append(w.out, sounds[start:end]...)
}
