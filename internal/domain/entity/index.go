package entity

import (
	"cmp"
	"iter"
	"slices"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Index is the store of one dimension. Any number of goroutines may read it while nobody changes it.
type Index struct {
	// Common is a type of which there may be a crowd, so that Others does not even look at them. It has to be set before the first Add.
	Common registry.ID
	Solid  []geom.AABB // beings that nothing gets through

	dim     key.Key
	ids     map[ID]place
	uuids   map[UUID]*Entity
	cells   map[geom.ChunkPos]*cell
	list    []*cell
	spare   []*cell
	gone    []*Entity
	kinds   []int   // entities by type
	reach   float64 // half the width of the widest entity, or of one that was here not long ago
	order   uint64  // number of the last call of Arrange
	resized func()
}

// Kinds is a set of entity types.
type Kinds [mostKinds / 64]uint64

const mostKinds = 256

func KindsOf(list []registry.ID) (k Kinds) {
	for _, kind := range list {
		k.add(kind)
	}
	return k
}

func (k *Kinds) add(kind registry.ID) {
	if uint(kind) < mostKinds {
		k[kind>>6] |= 1 << (kind & 63)
	}
}

func (k *Kinds) has(kind registry.ID) bool {
	return uint(kind) < mostKinds && k[kind>>6]>>(kind&63)&1 != 0
}

func (k *Kinds) meets(o *Kinds) bool {
	return k[0]&o[0]|k[1]&o[1]|k[2]&o[2]|k[3]&o[3] != 0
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
	rest []*Entity // those that are not of the common type
	has  Kinds     // of these entities, and perhaps of some that have left

	// The same entities by tile, as Arrange has left them.
	order uint64                 // 0 since somebody came or left
	tiles [tiles*tiles + 1]int32 // where each tile begins
	laid  []laid
}

// laid has the box of an entity next to it, so that a search does not load all those it passes by.
type laid struct {
	box  geom.AABB
	ent  *Entity
	kind registry.ID
}

// A crowded chunk is cut into tiles, so that looking for neighbors does not take longer with everybody in it.
const (
	crowd    = 24 // entities in a chunk from which on that pays off
	tiles    = 8  // on each side
	tileSize = 16.0 / tiles
)

var _ Store = (*Index)(nil)

func NewIndex(dim key.Key) *Index {
	return &Index{Common: registry.None, dim: dim, ids: map[ID]place{}, uuids: map[UUID]*Entity{}, cells: map[geom.ChunkPos]*cell{}, order: 1}
}

func (x *Index) Len() int { return len(x.ids) }

// WatchSize reports additions and removals after the index is up to date.
func (x *Index) WatchSize(resized func()) { x.resized = resized }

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

func (x *Index) InBox(box geom.AABB, visit func(*Entity) bool) { x.search(box, false, visit) }

// Others is InBox without the entities of the common type.
func (x *Index) Others(box geom.AABB, visit func(*Entity) bool) { x.search(box, true, visit) }

func (x *Index) search(box geom.AABB, rest bool, visit func(*Entity) bool) {
	from := ChunkAt(geom.Vec3{X: box.Min.X - x.reach, Z: box.Min.Z - x.reach})
	to := ChunkAt(geom.Vec3{X: box.Max.X + x.reach, Z: box.Max.Z + x.reach})
	if to.X < from.X || to.Z < from.Z {
		return
	}
	width, depth, all := int64(to.X)-int64(from.X)+1, int64(to.Z)-int64(from.Z)+1, int64(len(x.list))
	if width > all || depth > all || width*depth > all {
		for _, c := range x.list {
			if !c.visit(box, rest, visit) {
				return
			}
		}
		return
	}
	for dz := range to.Z - from.Z + 1 {
		for dx := range to.X - from.X + 1 {
			if c := x.cells[geom.ChunkPos{X: from.X + dx, Z: from.Z + dz}]; c != nil && !c.visit(box, rest, visit) {
				return
			}
		}
	}
}

// Arrange prepares Around for all entities where they are now.
func (x *Index) Arrange() {
	x.order++
	for _, c := range x.list {
		if len(c.ents) >= crowd {
			c.arrange(x.order)
		} else if len(c.laid) > 0 {
			c.forget()
		}
	}
	if x.order%measureEvery == 0 {
		x.reach = 0
		for _, c := range x.list {
			for _, e := range c.ents {
				x.widen(e)
			}
		}
	}
}

const measureEvery = 1200 // calls of Arrange, one in a tick

// Around is InBox, but faster in a crowd as long as nothing has moved since the last call of Arrange. It visits the
// entities in another order, and misses those that moved without a call of Moved.
func (x *Index) Around(box geom.AABB, visit func(*Entity) bool) { x.around(box, nil, visit) }

// AroundOf is Around for entities of some types only. It takes next to no time where there are none of them.
func (x *Index) AroundOf(kinds *Kinds, box geom.AABB, visit func(*Entity) bool) {
	x.around(box, kinds, visit)
}

func (x *Index) around(box geom.AABB, kinds *Kinds, visit func(*Entity) bool) {
	from := ChunkAt(geom.Vec3{X: box.Min.X - x.reach, Z: box.Min.Z - x.reach})
	to := ChunkAt(geom.Vec3{X: box.Max.X + x.reach, Z: box.Max.Z + x.reach})
	if int64(to.X)-int64(from.X) > tiles || int64(to.Z)-int64(from.Z) > tiles {
		x.InBox(box, func(e *Entity) bool { return kinds != nil && !kinds.has(e.Type) || visit(e) })
		return
	}
	for dz := range to.Z - from.Z + 1 {
		for dx := range to.X - from.X + 1 {
			c := x.cells[geom.ChunkPos{X: from.X + dx, Z: from.Z + dz}]
			switch {
			case c == nil || kinds != nil && !kinds.meets(&c.has):
			case c.order != x.order:
				if !c.visitOf(kinds, box, visit) {
					return
				}
			case !c.visitTiles(box, x.reach, kinds, visit):
				return
			}
		}
	}
}

func (c *cell) tile(v float64, chunk int32) int32 {
	return int32(min(max((v-float64(chunk)*16)/tileSize, 0), tiles-1))
}

func (c *cell) tileOf(e *Entity) int32 {
	return c.tile(e.Body.Pos.Z, c.pos.Z)*tiles + c.tile(e.Body.Pos.X, c.pos.X)
}

func (c *cell) arrange(order uint64) {
	c.order, c.tiles, c.has = order, [tiles*tiles + 1]int32{}, Kinds{}
	for _, e := range c.ents {
		c.tiles[c.tileOf(e)]++
		c.has.add(e.Type)
	}
	at := int32(0)
	for i, n := range c.tiles {
		c.tiles[i] = at
		at += n
	}
	c.laid = slices.Grow(c.laid[:0], len(c.ents))[:len(c.ents)]
	next := c.tiles
	for _, e := range c.ents {
		i := c.tileOf(e)
		c.laid[next[i]] = laid{e.Body.Box(), e, e.Type}
		next[i]++
	}
}

func (c *cell) forget() {
	clear(c.laid)
	c.laid = c.laid[:0]
}

func (c *cell) visitTiles(box geom.AABB, reach float64, kinds *Kinds, visit func(*Entity) bool) bool {
	left, right := c.tile(box.Min.X-reach, c.pos.X), c.tile(box.Max.X+reach, c.pos.X)
	for z := c.tile(box.Min.Z-reach, c.pos.Z); z <= c.tile(box.Max.Z+reach, c.pos.Z); z++ {
		in := c.laid[c.tiles[z*tiles+left]:c.tiles[z*tiles+right+1]]
		for i := range in {
			if (kinds == nil || kinds.has(in[i].kind)) && Overlap(in[i].box, box) && !visit(in[i].ent) {
				return false
			}
		}
	}
	return true
}

func (c *cell) visitOf(kinds *Kinds, box geom.AABB, visit func(*Entity) bool) bool {
	for _, e := range c.ents {
		if (kinds == nil || kinds.has(e.Type)) && Overlap(e.Body.Box(), box) && !visit(e) {
			return false
		}
	}
	return true
}

func (c *cell) visit(box geom.AABB, rest bool, visit func(*Entity) bool) bool {
	list := c.ents
	if rest {
		list = c.rest
	}
	for _, e := range list {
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
	if x.resized != nil {
		x.resized()
	}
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
	if x.resized != nil {
		x.resized()
	}
}

func (x *Index) Moved(e *Entity) {
	p, ok := x.ids[e.ID]
	if !ok || p.ent != e {
		return
	}
	if p.cell.pos == ChunkAt(e.Body.Pos) {
		p.cell.order = 0
		x.widen(e)
		return
	}
	x.take(p)
	x.put(e)
}

// Shifted is Moved for an entity that is still in the same chunk and no larger than before. It reports false, and does nothing, for
// all others. Several goroutines may call it, each for its own entities.
func (x *Index) Shifted(e *Entity) bool {
	p, ok := x.ids[e.ID]
	if !ok || p.ent != e || p.cell.pos != ChunkAt(e.Body.Pos) || e.Body.half() > x.reach {
		return false
	}
	if atomic.LoadUint64(&p.cell.order) != 0 {
		atomic.StoreUint64(&p.cell.order, 0)
	}
	return true
}

// Gone returns what was removed since the last Sweep, in that order. Players may be back in a level already.
func (x *Index) Gone() []*Entity { return x.gone }

// Sweep forgets the removed entities.
func (x *Index) Sweep() {
	clear(x.gone)
	x.gone = x.gone[:0]
}

func (x *Index) widen(e *Entity) { x.reach = max(x.reach, e.Body.half()) }

func byID(e *Entity, id ID) int { return cmp.Compare(e.ID, id) }

func with(list []*Entity, e *Entity) []*Entity {
	i, _ := slices.BinarySearchFunc(list, e.ID, byID)
	return slices.Insert(list, i, e)
}

func without(list []*Entity, e *Entity) []*Entity {
	if i, ok := slices.BinarySearchFunc(list, e.ID, byID); ok {
		return slices.Delete(list, i, i+1)
	}
	return list
}

func (x *Index) put(e *Entity) {
	x.widen(e)
	pos := ChunkAt(e.Body.Pos)
	c := x.cells[pos]
	if c == nil {
		c = x.newCell(pos)
	}
	c.ents, c.order = with(c.ents, e), 0
	c.has.add(e.Type)
	if e.Type != x.Common {
		c.rest = with(c.rest, e)
	}
	x.ids[e.ID] = place{e, c}
}

func (x *Index) newCell(pos geom.ChunkPos) *cell {
	var c *cell
	if n := len(x.spare); n > 0 {
		c, x.spare = x.spare[n-1], x.spare[:n-1]
	} else {
		c = &cell{}
	}
	c.pos, c.at, c.has = pos, len(x.list), Kinds{}
	x.list = append(x.list, c)
	x.cells[pos] = c
	return c
}

const mostSpareCells = 256

func (x *Index) take(p place) {
	c := p.cell
	c.ents, c.order = without(c.ents, p.ent), 0
	if p.ent.Type != x.Common {
		c.rest = without(c.rest, p.ent)
	}
	if len(c.ents) > 0 {
		return
	}
	c.forget()
	last := x.list[len(x.list)-1]
	x.list[c.at], last.at = last, c.at
	x.list[len(x.list)-1] = nil
	x.list = x.list[:len(x.list)-1]
	delete(x.cells, c.pos)
	if len(x.spare) < mostSpareCells {
		x.spare = append(x.spare, c)
	}
}
