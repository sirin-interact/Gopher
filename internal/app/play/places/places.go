// Package places knows where the beds, bells and job blocks of a level are, and which of them are taken.
package places

import (
	"cmp"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Place is one of them.
type Place struct {
	At    geom.BlockPos
	Kind  registry.ID
	Taken uint8
	Doubt uint8 // tickets that an old file has, but nobody has confirmed
}

func (p *Place) leave() {
	if p.Taken > 0 {
		p.Taken--
	} else if p.Doubt > 0 {
		p.Doubt--
	}
}

// Land is what the store reads. *world.World is one.
type Land interface {
	Column(geom.ChunkPos) *world.Column
	Get(geom.BlockPos) (registry.State, bool)
}

type section struct{ x, y, z int32 }

func sectionOf(p geom.BlockPos) section { return section{p.X >> 4, p.Y >> 4, p.Z >> 4} }

type chunk struct {
	places []Place // by Y, Z, X, as the cells of sections
	old    bool    // its tickets come from a file that was not kept up to date, or from none
}

// debt is what has happened to a place while its chunk was not loaded.
type debt struct {
	at         geom.BlockPos
	of         Kinds
	sure, back uint8 // tickets that were confirmed and given back
}

// Map holds the places of the loaded chunks of a level. Only the tick goroutine changes it, workers read it while the world is frozen.
type Map struct {
	book    *Book
	land    Land
	chunks  map[geom.ChunkPos]*chunk
	homes   map[section]int32 // how many places of a village are taken
	owed    map[geom.ChunkPos][]debt
	village Kinds // those that homes counts
	edition int   // of the book

	cells [world.Volume]uint16
	fresh []Place
}

func NewMap(b *Book, l Land) *Map {
	return &Map{
		book: b, land: l, village: b.village, edition: b.edition,
		chunks: map[geom.ChunkPos]*chunk{}, homes: map[section]int32{}, owed: map[geom.ChunkPos][]debt{},
	}
}

func inOrder(a, b geom.BlockPos) int {
	switch {
	case a.Y != b.Y:
		return cmp.Compare(a.Y, b.Y)
	case a.Z != b.Z:
		return cmp.Compare(a.Z, b.Z)
	}
	return cmp.Compare(a.X, b.X)
}

func (c *chunk) find(at geom.BlockPos) (int, bool) {
	return slices.BinarySearchFunc(c.places, at, func(p Place, at geom.BlockPos) int { return inOrder(p.At, at) })
}

// spot returns the position of cell n in section i.
func spot(c *world.Column, i, n int) geom.BlockPos {
	return geom.BlockPos{X: c.Pos.X<<4 + int32(n&15), Y: c.Dim.MinY + int32(i-1)<<4 + int32(n>>8), Z: c.Pos.Z<<4 + int32(n>>4&15)}
}

// Arrive finds the places of a chunk and reads the tickets out of Extra.
func (m *Map) Arrive(c *world.Column) {
	m.Leave(c.Pos)
	h := &chunk{}
	for i := 1; i <= int(c.Dim.Sections); i++ {
		b := c.Blocks(i)
		if !m.book.within(b) {
			continue
		}
		b.Unpack(m.cells[:])
		for n, s := range m.cells {
			if kind := m.book.Kind(registry.State(s)); kind != registry.None {
				h.places = append(h.places, Place{At: spot(c, i, n), Kind: kind})
			}
		}
	}
	m.read(c, h)
	m.settle(c, h)
	m.chunks[c.Pos] = h
	for _, p := range h.places {
		m.count(p, 1)
	}
}

// Leave forgets a chunk that is unloaded. Pack it before.
func (m *Map) Leave(p geom.ChunkPos) {
	h := m.chunks[p]
	if h == nil {
		return
	}
	doubts := slices.ContainsFunc(h.places, func(p Place) bool { return p.Doubt > 0 })
	for _, p := range h.places {
		m.count(p, -1)
		if doubts && p.Taken > 0 { // the file cannot tell it from a doubt, and nobody confirms it twice
			m.owe(debt{at: p.At, of: 1 << p.Kind, sure: p.Taken})
		}
	}
	delete(m.chunks, p)
}

// count adds a place to the taken ones of its section, or takes it off with -1.
func (m *Map) count(p Place, by int32) {
	if p.Taken == 0 || !m.village.Has(p.Kind) {
		return
	}
	s := sectionOf(p.At)
	if m.homes[s] += by; m.homes[s] == 0 {
		delete(m.homes, s)
	}
}

// Follow takes over what has changed since publishing. Twice does no harm.
func (m *Map) Follow() {
	if m.edition != m.book.edition {
		m.recount()
	}
	land, ok := m.land.(interface{ Changed() []*world.Column })
	if !ok {
		return
	}
	for _, c := range land.Changed() {
		h := m.chunks[c.Pos]
		if h == nil {
			continue
		}
		for left := c.ChangedSections(); left.Any(); {
			m.follow(c, h, left.Pop())
		}
	}
}

func (m *Map) recount() {
	m.village, m.edition = m.book.village, m.book.edition
	clear(m.homes)
	for _, h := range m.chunks {
		for _, p := range h.places {
			m.count(p, 1)
		}
	}
}

// follow looks at the changed blocks of a section. Those of the same kind as before keep their tickets.
func (m *Map) follow(c *world.Column, h *chunk, i int) {
	low, _ := h.find(spot(c, i, 0))
	high, last := h.find(spot(c, i, world.Volume-1))
	if last {
		high++
	}
	if low == high && !m.book.within(c.Blocks(i)) {
		return
	}
	before, now := h.places[low:high], m.fresh[:0]
	c.ChangedCells(i).Each(func(n int) {
		at := spot(c, i, n)
		for len(before) > 0 && inOrder(before[0].At, at) < 0 {
			now, before = append(now, before[0]), before[1:]
		}
		p := Place{At: at, Kind: m.book.Kind(c.StateAt(i, n))}
		if len(before) > 0 && before[0].At == at {
			if before[0].Kind == p.Kind {
				p = before[0]
			} else {
				m.count(before[0], -1)
			}
			before = before[1:]
		}
		if p.Kind != registry.None {
			now = append(now, p)
		}
	})
	now = append(now, before...)
	h.places = slices.Replace(h.places, low, high, now...)
	m.fresh = now
}

// look finds the place at a block as it is right now, nil for none.
func (m *Map) look(h *chunk, at geom.BlockPos) *Place {
	s, _ := m.land.Get(at)
	kind := m.book.Kind(s)
	i, known := h.find(at)
	if known && h.places[i].Kind != kind {
		m.count(h.places[i], -1)
		h.places, known = slices.Delete(h.places, i, i+1), false
	}
	if kind == registry.None {
		return nil
	}
	if !known {
		h.places = slices.Insert(h.places, i, Place{At: at, Kind: kind})
	}
	return &h.places[i]
}

// change lets f change the tickets of a place. It is false when the chunk is not loaded.
func (m *Map) change(at geom.BlockPos, of Kinds, f func(*chunk, *Place)) bool {
	c, h := m.land.Column(at.Chunk()), m.chunks[at.Chunk()]
	if c == nil || h == nil {
		return false
	}
	p := m.look(h, at)
	if p == nil || !of.Has(p.Kind) {
		return true
	}
	was := *p
	f(h, p)
	if *p != was {
		c.Dirty = true
		m.count(was, -1)
		m.count(*p, 1)
	}
	return true
}

// free reports whether somebody can take a place.
func (m *Map) free(p *Place) bool {
	if p.Taken >= m.book.seats[p.Kind] {
		return false
	}
	if len(m.book.barred) == 0 {
		return true
	}
	s, _ := m.land.Get(p.At)
	return !m.book.barred[s]
}

// Take is false when there is no place of these kinds any more or others were faster.
func (m *Map) Take(at geom.BlockPos, of Kinds) (ok bool) {
	m.change(at, of, func(_ *chunk, p *Place) {
		if ok = m.free(p); ok {
			p.Taken++
		}
	})
	return ok
}

// Release gives a ticket back, also when the chunk is not loaded.
func (m *Map) Release(at geom.BlockPos, of Kinds) {
	if !m.change(at, of, func(_ *chunk, p *Place) { p.leave() }) {
		m.owe(debt{at: at, of: of, back: 1})
	}
}

// Confirm says that somebody who remembers the place has come, once for each. It only matters where no file has kept the tickets up to date,
// or where nobody has the place.
// It is false when others have all its tickets.
func (m *Map) Confirm(at geom.BlockPos, of Kinds) (ok bool) {
	ok = true
	if !m.change(at, of, func(h *chunk, p *Place) { ok = m.confirm(h, p) }) {
		m.owe(debt{at: at, of: of, sure: 1})
	}
	return ok
}

func (m *Map) confirm(h *chunk, p *Place) bool {
	if !h.old && p.Taken > 0 {
		return true
	}
	if p.Doubt > 0 {
		p.Doubt--
	}
	if p.Taken < m.book.seats[p.Kind] {
		p.Taken++
		return true
	}
	return false
}

func (m *Map) owe(o debt) {
	list := m.owed[o.at.Chunk()]
	i := slices.IndexFunc(list, func(d debt) bool { return d.at == o.at && d.of == o.of })
	if i < 0 {
		m.owed[o.at.Chunk()] = append(list, o)
		return
	}
	list[i].sure, list[i].back = min(list[i].sure, 254)+o.sure, min(list[i].back, 254)+o.back
}

// settle does to a chunk that has arrived what was owed to it.
func (m *Map) settle(c *world.Column, h *chunk) {
	for _, o := range m.owed[c.Pos] {
		i, ok := h.find(o.at)
		if !ok || !o.of.Has(h.places[i].Kind) {
			continue
		}
		p := &h.places[i]
		was := *p
		for range o.sure {
			m.confirm(h, p)
		}
		for range o.back {
			p.leave()
		}
		c.Dirty = c.Dirty || *p != was
	}
	delete(m.owed, c.Pos)
}

// Forgive forgets what is still owed to a chunk that has been loaded or was never made.
func (m *Map) Forgive(p geom.ChunkPos) { delete(m.owed, p) }

// Owed returns the chunks that are not loaded and have tickets to give back.
func (m *Map) Owed() (list []geom.ChunkPos) {
	for p, debts := range m.owed {
		if slices.ContainsFunc(debts, func(o debt) bool { return o.back > 0 }) {
			list = append(list, p)
		}
	}
	slices.SortFunc(list, func(a, b geom.ChunkPos) int { return cmp.Or(cmp.Compare(a.Z, b.Z), cmp.Compare(a.X, b.X)) })
	return list
}
