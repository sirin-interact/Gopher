package places

import (
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Keys of Column.Extra. The records are those of the files of points of interest.
const (
	keyExact   = "Exact" // false while there are doubts
	keyRecords = "Records"
	keyPos     = "pos"
	keyType    = "type"
	keyFree    = "free_tickets"
)

// read takes the tickets of a chunk out of Extra, as far as the blocks are there.
func (m *Map) read(c *world.Column, h *chunk) {
	saved, ok := c.Extra.Compound(world.InterestKey)
	if !ok {
		h.old = true // others have saved villagers who remember a place, but not that it is taken
		return
	}
	sure, _ := saved.Bool(keyExact)
	h.old = !sure
	list, ok := saved.List(keyRecords)
	if !ok {
		return
	}
	for _, v := range list.Items {
		r, _ := v.(*nbt.Compound)
		at, _ := r.Get(keyPos)
		p, ok := at.([]int32)
		if !ok || len(p) != 3 {
			continue
		}
		name, _ := r.String(keyType)
		i, ok := h.find(geom.BlockPos{X: p[0], Y: p[1], Z: p[2]})
		if !ok || m.book.names.Key(h.places[i].Kind) != key.Key(name) {
			continue
		}
		most := m.book.seats[h.places[i].Kind]
		free, _ := r.Int32(keyFree)
		n := most - uint8(min(max(free, 0), int32(most)))
		if h.old {
			h.places[i].Doubt = n
		} else {
			h.places[i].Taken = n
		}
	}
}

// Pack writes the tickets of a chunk into Extra, right before the column is saved.
func (m *Map) Pack(c *world.Column) {
	h := m.chunks[c.Pos]
	if h == nil || len(h.places) == 0 && !c.Extra.Has(world.InterestKey) {
		return
	}
	sure, list := true, nbt.NewList(nbt.CompoundKind)
	for _, p := range h.places {
		sure = sure && p.Doubt == 0
		if n := p.Taken + p.Doubt; n > 0 {
			most := m.book.seats[p.Kind]
			list.Append(nbt.NewCompound().Put(keyPos, []int32{p.At.X, p.At.Y, p.At.Z}).Put(keyType, string(m.book.names.Key(p.Kind))).Put(keyFree, int32(most-min(n, most))))
		}
	}
	if c.Extra == nil {
		c.Extra = nbt.NewCompound()
	}
	c.Extra.Put(world.InterestKey, nbt.NewCompound().PutBool(keyExact, sure).Put(keyRecords, list))
}
