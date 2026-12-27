package entity

import (
	"cmp"
	"iter"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Index is the store of one dimension. Any number of goroutines may read it while nobody changes it.
type Index struct {
	dim   key.Key
	ids   map[ID]place
	uuids map[UUID]*Entity
	cells map[geom.ChunkPos]*cell
	list  []*cell
	spare []*cell
	gone  []*Entity
	kinds []int   // entities by type
	reach float64 // half the width of the widest entity so far
}

type place struct {
	ent  *Entity
	cell *cell
}

// cell holds the entities of one chunk by rising id.
type cell struct {
	pos  geom.ChunkPos
	at   int // in Index.list
	ents []*Entity
}

var _ Store = (*Index)(nil)

func NewIndex(dim key.Key) *Index {
	return &Index{dim: dim, ids: map[ID]place{}, uuids: map[UUID]*Entity{}, cells: map[geom.ChunkPos]*cell{}}
}

func (x *Index) Len() int { return len(x.ids) }

// Count returns how many entities of a type there are.
func (x *Index) Count(kind registry.ID) int {
	if kind < 0 || int(kind) >= len(x.kinds) {
		return 0
	}
	return x.kinds[kind]
}

func (x *Index) count(e *Entity, by int) {
	if e.Type < 0 {
		return
	}
	for len(x.kinds) <= int(e.Type) {
		x.kinds = append(x.kinds, 0)
	}
	x.kinds[e.Type] += by
}

func (x *Index) ByID(id ID) *Entity { return x.ids[id].ent }

func (x *Index) ByUUID(id UUID) *Entity { return x.uuids[id] }

func (x *Index) InChunk(p geom.ChunkPos) []*Entity {
	if c := x.cells[p]; c != nil {
		return c.ents
	}
	return nil
}

// Chunks yields the chunks that have entities. The store must not change meanwhile.
func (x *Index) Chunks() iter.Seq[geom.ChunkPos] {
	return func(yield func(geom.ChunkPos) bool) {
		for _, c := range x.list {
			if !yield(c.pos) {
				return
			}
		}
	}
}

// All yields every entity. The store must not change meanwhile.
func (x *Index) All() iter.Seq[*Entity] {
	return func(yield func(*Entity) bool) {
		for _, c := range x.list {
			for _, e := range c.ents {
				if !yield(e) {
					return
				}
			}
		}
	}
}

func (x *Index) InBox(box geom.AABB, visit func(*Entity) bool) {
	from := ChunkAt(geom.Vec3{X: box.Min.X - x.reach, Z: box.Min.Z - x.reach})
	to := ChunkAt(geom.Vec3{X: box.Max.X + x.reach, Z: box.Max.Z + x.reach})
	if to.X < from.X || to.Z < from.Z {
		return
	}
	width, depth, all := int64(to.X)-int64(from.X)+1, int64(to.Z)-int64(from.Z)+1, int64(len(x.list))
	if width > all || depth > all || width*depth > all {
		for _, c := range x.list {
			if !c.visit(box, visit) {
				return
			}
		}
		return
	}
	for dz := range to.Z - from.Z + 1 {
		for dx := range to.X - from.X + 1 {
			if c := x.cells[geom.ChunkPos{X: from.X + dx, Z: from.Z + dz}]; c != nil && !c.visit(box, visit) {
				return
			}
		}
	}
}

func (c *cell) visit(box geom.AABB, visit func(*Entity) bool) bool {
	for _, e := range c.ents {
		if Overlap(e.Body.Box(), box) && !visit(e) {
			return false
		}
	}
	return true
}

func (x *Index) Add(e *Entity) {
	if x.ids[e.ID].ent != nil {
		panic("entity: this id is in the store already")
	}
	e.Dim, e.Removed = x.dim, Alive
	if x.uuids[e.UUID] == nil {
		x.uuids[e.UUID] = e
	}
	x.count(e, 1)
	x.put(e)
}

// Remove takes the entity out at once. Gone lists it until Sweep.
func (x *Index) Remove(id ID, why Removal) {
	p, ok := x.ids[id]
	if !ok {
		return
	}
	x.take(p)
	x.count(p.ent, -1)
	delete(x.ids, id)
	if x.uuids[p.ent.UUID] == p.ent {
		delete(x.uuids, p.ent.UUID)
	}
	p.ent.Removed = why
	x.gone = append(x.gone, p.ent)
}

func (x *Index) Moved(e *Entity) {
	p, ok := x.ids[e.ID]
	if !ok || p.ent != e {
		return
	}
	if p.cell.pos == ChunkAt(e.Body.Pos) {
		x.widen(e)
		return
	}
	x.take(p)
	x.put(e)
}

// Gone returns what was removed since the last Sweep, in that order. Players may be back in a level already.
func (x *Index) Gone() []*Entity { return x.gone }

// Sweep forgets the removed entities.
func (x *Index) Sweep() {
	clear(x.gone)
	x.gone = x.gone[:0]
}

func (x *Index) widen(e *Entity) { x.reach = max(x.reach, float64(e.Body.Size.Width)/2) }

func byID(e *Entity, id ID) int { return cmp.Compare(e.ID, id) }

func (x *Index) put(e *Entity) {
	x.widen(e)
	pos := ChunkAt(e.Body.Pos)
	c := x.cells[pos]
	if c == nil {
		c = x.newCell(pos)
	}
	i, _ := slices.BinarySearchFunc(c.ents, e.ID, byID)
	c.ents = slices.Insert(c.ents, i, e)
	x.ids[e.ID] = place{e, c}
}

func (x *Index) newCell(pos geom.ChunkPos) *cell {
	var c *cell
	if n := len(x.spare); n > 0 {
		c, x.spare = x.spare[n-1], x.spare[:n-1]
	} else {
		c = &cell{}
	}
	c.pos, c.at = pos, len(x.list)
	x.list = append(x.list, c)
	x.cells[pos] = c
	return c
}

const mostSpareCells = 256

func (x *Index) take(p place) {
	c := p.cell
	i, _ := slices.BinarySearchFunc(c.ents, p.ent.ID, byID)
	c.ents = slices.Delete(c.ents, i, i+1)
	if len(c.ents) > 0 {
		return
	}
	last := x.list[len(x.list)-1]
	x.list[c.at], last.at = last, c.at
	x.list[len(x.list)-1] = nil
	x.list = x.list[:len(x.list)-1]
	delete(x.cells, c.pos)
	if len(x.spare) < mostSpareCells {
		x.spare = append(x.spare, c)
	}
}
