package entity

import (
	"cmp"
	"fmt"
	"iter"
	"math"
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
	Lids   []geom.AABB // of open shulker boxes, which nothing gets through either

	// Moving adds the boxes of what a piston moves through p to dst. nil as long as nobody knows them.
	Moving func(dst []geom.AABB, p geom.BlockPos) []geom.AABB

	// Firm are the types that are in the way of others like blocks, and everything is in the way of the Blunt ones, both as far as
	// Stops agrees. by is nil for nobody in particular. Like Common they have to be set before the first Add.
	Firm, Blunt Kinds
	Stops       func(by, o *Entity) (geom.AABB, bool)

	dim     key.Key
	ids     map[ID]place
	uuids   map[UUID]*Entity
	cells   map[geom.ChunkPos]*cell
	list    []*cell
	spare   []*cell
	gone    []*Entity
	kinds   []tally // entities by type
	reach   float64 // half the width of the widest entity, or of one that was here not long ago
	order   uint64  // number of the last call of Arrange
	resized func()

	firms     int     // entities of the firm types
	firmReach float64 // reach for these alone

	// Within has an order of its own for the entities of a full chunk, so that Around finds what it has always found.
	stamp     uint64      // what cell.stamp is while that order holds; another one after every notice of Stir
	stirred   atomic.Bool // somebody has moved inside of a chunk without a call of Moved
	moved     atomic.Bool
	positions uint64
	found     []*Entity // buffer
	checking  bool      // a fast search is comparing itself with the plain one

	// Chunks that somebody has entered or left since the last call of Turnover, and whether anybody has called it yet.
	turned  []geom.ChunkPos
	watched bool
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
	firm []*Entity // those of the firm types
	has  Kinds     // of these entities, and perhaps of some that have left
	told bool      // it is in Index.turned

	// The same entities by tile, as Arrange has left them.
	order uint64                 // 0 since somebody came or left
	tiles [tiles*tiles + 1]int32 // where each tile begins
	laid  []laid

	// And as Within has left them. Who leaves is taken out, so that the others stay in order.
	stamp uint64 // 0 since somebody came or moved
	spots [tiles*tiles + 1]int32
	now   []laid
	asked int // entities that visitHeap has looked at without that order since the last one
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
	return &Index{Common: registry.None, dim: dim, ids: map[ID]place{}, uuids: map[UUID]*Entity{}, cells: map[geom.ChunkPos]*cell{}, order: 1, stamp: 1}
}

func (x *Index) Len() int { return len(x.ids) }

// Reach is the most by which a body may stick out of the column of its position.
func (x *Index) Reach() float64 { return x.reach }

// WatchSize reports additions and removals after the index is up to date.
func (x *Index) WatchSize(resized func()) { x.resized = resized }

type tally struct {
	count int
	group *Group
}

// Group keeps the members of a few uncommon types together, even when they cross chunks.
type Group struct {
	store *Index
	list  []*Entity
}

// Track selects types to keep in a group. Set up disjoint groups before the first Add.
func (x *Index) Track(kinds []registry.ID) *Group {
	g := &Group{store: x}
	for _, kind := range kinds {
		if kind < 0 {
			continue
		}
		t := x.tally(kind)
		if t.count != 0 || t.group != nil {
			panic("entity: type already present or tracked")
		}
		t.group = g
	}
	return g
}

// Members returns a read-only view in ID order, valid until the next Add or Remove.
func (g *Group) Members() []*Entity { return g.list }

// InOrder appends the members in the order of All. The position of a chunk can change
// when the last entity in another chunk leaves.
func (g *Group) InOrder(dst []*Entity) []*Entity {
	first := len(dst)
	dst = append(dst, g.list...)
	slices.SortFunc(dst[first:], func(a, b *Entity) int {
		return cmp.Or(cmp.Compare(g.store.ids[a.ID].cell.at, g.store.ids[b.ID].cell.at), cmp.Compare(a.ID, b.ID))
	})
	return dst
}

// Count returns how many entities of a type there are.
func (x *Index) Count(kind registry.ID) int {
	if kind < 0 || int(kind) >= len(x.kinds) {
		return 0
	}
	return x.kinds[kind].count
}

func (x *Index) tally(kind registry.ID) *tally {
	for len(x.kinds) <= int(kind) {
		x.kinds = append(x.kinds, tally{})
	}
	return &x.kinds[kind]
}

func (x *Index) count(e *Entity, by int) {
	if e.Type < 0 {
		return
	}
	t := x.tally(e.Type)
	t.count += by
	if g := t.group; g != nil {
		if by > 0 {
			g.list = with(g.list, e)
		} else {
			g.list = without(g.list, e)
		}
	}
}

func (x *Index) ByID(id ID) *Entity { return x.ids[id].ent }

func (x *Index) ByUUID(id UUID) *Entity { return x.uuids[id] }

func (x *Index) InChunk(p geom.ChunkPos) []*Entity {
	if c := x.cells[p]; c != nil {
		return c.ents
	}
	return nil
}

// Turnover visits the chunks for which InChunk may return others than at the last call, some of them perhaps twice, and forgets them. It
// reports false, and visits none, when it cannot know: the first time. Only one caller can use it. visit must not change the store.
func (x *Index) Turnover(visit func(geom.ChunkPos)) bool {
	if !x.watched {
		x.watched = true
		return false
	}
	for _, p := range x.turned {
		if c := x.cells[p]; c != nil {
			c.told = false
		}
		visit(p)
	}
	x.turned = x.turned[:0]
	return true
}

func (x *Index) turn(c *cell) {
	if x.watched && !c.told {
		c.told = true
		x.turned = append(x.turned, c.pos)
	}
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

// Occupied returns how many chunks have entities.
func (x *Index) Occupied() int { return len(x.list) }

// Part yields the chunks that have entities, with those, for one of several goroutines that share them.
func (x *Index) Part(n, of int) iter.Seq2[geom.ChunkPos, []*Entity] {
	return func(yield func(geom.ChunkPos, []*Entity) bool) {
		for _, c := range x.list[n*len(x.list)/of : (n+1)*len(x.list)/of] {
			if !yield(c.pos, c.ents) {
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

// Stir tells that entities have got another place inside of their chunks without a call of Moved for each of them, as the
// workers give it to those of their regions. Any goroutine may call it. Within needs to know, Around misses them as ever.
func (x *Index) Stir() {
	x.noteMove()
	if !x.stirred.Load() {
		x.stirred.Store(true)
	}
}

// PositionVersion changes after an addition or movement. Read it
// on the tick goroutine between worker phases, like Within. A single bit
// suffices for all the moves in a worker phase.
func (x *Index) PositionVersion() uint64 {
	if x.moved.Load() {
		x.moved.Store(false)
		x.positions++
	}
	return x.positions
}

func (x *Index) noteMove() {
	if !x.moved.Load() {
		x.moved.Store(true)
	}
}

// settle takes notice of Stir: no chunk is in the order any more that Within has left it in. Tick goroutine only.
func (x *Index) settle() {
	if x.stirred.Load() {
		x.stirred.Store(false)
		x.stamp++
	}
}

// Within is InBox for the tick goroutine at a time when no worker reads the store: it visits the same entities in the
// same order. In a crowd it looks only at those close to the box, also after some have moved, because it arranges their
// chunk anew. So a hopper below a farm does not look at every being of the chunk in every tick.
func (x *Index) Within(box geom.AABB, visit func(*Entity) bool) {
	x.settle()
	if checked && !x.checking {
		x.check(box, x.InBox, x.Within)
	}
	x.within(box, false, visit)
}

// OthersWithin is Within without the entities of the common type. visit may neither ask nor change the store, and the search stops as soon as it does. So a heap of items does not
// go through all of itself for every item that looks for others.
func (x *Index) OthersWithin(box geom.AABB, visit func(*Entity) bool) {
	x.settle()
	if checked && !x.checking {
		x.check(box, x.Others, x.OthersWithin)
	}
	x.within(box, true, visit)
}

func (x *Index) within(box geom.AABB, rest bool, visit func(*Entity) bool) {
	from := ChunkAt(geom.Vec3{X: box.Min.X - x.reach, Z: box.Min.Z - x.reach})
	to := ChunkAt(geom.Vec3{X: box.Max.X + x.reach, Z: box.Max.Z + x.reach})
	if to.X < from.X || to.Z < from.Z {
		return
	}
	if width, depth, all := int64(to.X)-int64(from.X)+1, int64(to.Z)-int64(from.Z)+1, int64(len(x.list)); width > all || depth > all || width*depth > all {
		x.search(box, rest, visit) // in the order of the list
		return
	}
	for dz := range to.Z - from.Z + 1 {
		for dx := range to.X - from.X + 1 {
			c, on := x.cells[geom.ChunkPos{X: from.X + dx, Z: from.Z + dz}], true
			switch {
			case c == nil:
			case rest && len(c.rest) >= crowd:
				on = x.visitHeap(c, box, visit)
			case rest || len(c.ents) < crowd:
				on = c.visit(box, rest, visit)
			default:
				on = x.visitCrowd(c, box, visit)
			}
			if !on {
				return
			}
		}
	}
}

// patience is how many times visitHeap has to have looked at everybody in a crowd before it arranges their chunk. That takes about as long as looking at all of them twice, so
// it costs little where somebody moves before every search and the order never gets used.
const patience = 8

// mostRuns is how many tiles visitHeap goes through side by side.
const mostRuns = 16

// visitHeap is cell.visit for those that are not of the common type, by way of the tiles. In each tile they lie by rising id, so the lowest of all tiles is always the next.
func (x *Index) visitHeap(c *cell, box geom.AABB, visit func(*Entity) bool) bool {
	if c.stamp != x.stamp && c.asked < patience*len(c.rest) {
		for i, e := range c.rest {
			if Overlap(e.Body.Box(), box) && !visit(e) {
				c.asked += i + 1
				return false
			}
		}
		c.asked += len(c.rest)
		return true
	}
	if c.stamp != x.stamp {
		c.stamp, c.asked = x.stamp, 0
		c.now = c.lay(&c.spots, c.now)
	}
	var runs [mostRuns][]laid
	n := 0
	left, right := c.tile(box.Min.X-x.reach, c.pos.X), c.tile(box.Max.X+x.reach, c.pos.X)
	for z := c.tile(box.Min.Z-x.reach, c.pos.Z); z <= c.tile(box.Max.Z+x.reach, c.pos.Z); z++ {
		for tile := z*tiles + left; tile <= z*tiles+right; tile++ {
			in := x.onward(c.now[c.spots[tile]:c.spots[tile+1]], box)
			if len(in) == 0 {
				continue
			}
			if n == mostRuns {
				return c.visit(box, true, visit)
			}
			runs[n] = in
			n++
		}
	}
	for n > 0 {
		next := 0
		for i := 1; i < n; i++ {
			if runs[i][0].ent.ID < runs[next][0].ent.ID {
				next = i
			}
		}
		if !visit(runs[next][0].ent) {
			return false
		}
		if runs[next] = x.onward(runs[next][1:], box); len(runs[next]) == 0 {
			n--
			runs[next] = runs[n]
		}
	}
	return true
}

// onward leaves out the first ones of a tile that the box does not overlap or that are of the common type.
func (x *Index) onward(in []laid, box geom.AABB) []laid {
	for len(in) > 0 && (in[0].kind == x.Common || !Overlap(in[0].box, box)) {
		in = in[1:]
	}
	return in
}

// askers is how many of the common type have to be in a crowded chunk for Ready to pay off.
const askers = 4

// Ready prepares those crowded chunks for Near in which some of the common type are, who may all ask. It is for the tick goroutine at a
// time when no worker reads the store.
func (x *Index) Ready() {
	x.settle()
	if x.Count(x.Common) < askers {
		return
	}
	for _, c := range x.list {
		if len(c.ents) >= crowd && len(c.ents)-len(c.rest) >= askers && c.stamp != x.stamp {
			c.stamp = x.stamp
			c.now = c.lay(&c.spots, c.now)
		}
	}
}

// Near is InBox in another order. Any goroutine may call it while nobody changes the store. In chunks that Ready has prepared it looks only
// at those close to the box, until somebody in there moves.
func (x *Index) Near(box geom.AABB, visit func(*Entity) bool) { x.near(box, false, visit) }

// OthersNear is Near without the entities of the common type.
func (x *Index) OthersNear(box geom.AABB, visit func(*Entity) bool) { x.near(box, true, visit) }

func (x *Index) near(box geom.AABB, rest bool, visit func(*Entity) bool) {
	from := ChunkAt(geom.Vec3{X: box.Min.X - x.reach, Z: box.Min.Z - x.reach})
	to := ChunkAt(geom.Vec3{X: box.Max.X + x.reach, Z: box.Max.Z + x.reach})
	if x.stirred.Load() || int64(to.X)-int64(from.X) > tiles || int64(to.Z)-int64(from.Z) > tiles {
		x.search(box, rest, visit)
		return
	}
	if checked {
		x.checkNear(from, to, box, rest)
	}
	for dz := range to.Z - from.Z + 1 {
		for dx := range to.X - from.X + 1 {
			c := x.cells[geom.ChunkPos{X: from.X + dx, Z: from.Z + dz}]
			switch {
			case c == nil || rest && len(c.rest) == 0:
			case c.stamp != x.stamp || rest && len(c.rest) < crowd:
				if !c.visit(box, rest, visit) {
					return
				}
			case !x.visitNear(c, box, rest, visit):
				return
			}
		}
	}
}

func (x *Index) visitNear(c *cell, box geom.AABB, rest bool, visit func(*Entity) bool) bool {
	left, right := c.tile(box.Min.X-x.reach, c.pos.X), c.tile(box.Max.X+x.reach, c.pos.X)
	for z := c.tile(box.Min.Z-x.reach, c.pos.Z); z <= c.tile(box.Max.Z+x.reach, c.pos.Z); z++ {
		in := c.now[c.spots[z*tiles+left]:c.spots[z*tiles+right+1]]
		for i := range in {
			if Overlap(in[i].box, box) && !(rest && in[i].kind == x.Common) && !visit(in[i].ent) {
				return false
			}
		}
	}
	return true
}

// checkNear panics when the tiles of a chunk do not give what all of its entities give. It is part of the same builds as check.
func (x *Index) checkNear(from, to geom.ChunkPos, box geom.AABB, rest bool) {
	for dz := range to.Z - from.Z + 1 {
		for dx := range to.X - from.X + 1 {
			c := x.cells[geom.ChunkPos{X: from.X + dx, Z: from.Z + dz}]
			if c == nil || c.stamp != x.stamp {
				continue
			}
			left := map[*Entity]bool{}
			c.visit(box, rest, func(e *Entity) bool {
				left[e] = true
				return true
			})
			x.visitNear(c, box, rest, func(e *Entity) bool {
				if !left[e] {
					panic(fmt.Sprintf("entity: Near visits %d in %v, InBox does not", e.ID, box))
				}
				delete(left, e)
				return true
			})
			if len(left) > 0 {
				panic(fmt.Sprintf("entity: Near misses %d in %v", len(left), box))
			}
		}
	}
}

// check panics when the fast search would not visit what the plain one visits. It is part of the builds that look for races only, which run all
// tests.
func (x *Index) check(box geom.AABB, plain, fast func(geom.AABB, func(*Entity) bool)) {
	var want, got []ID
	plain(box, func(e *Entity) bool {
		want = append(want, e.ID)
		return true
	})
	x.checking = true // or it would ask itself for ever
	fast(box, func(e *Entity) bool {
		got = append(got, e.ID)
		return true
	})
	x.checking = false
	if !slices.Equal(got, want) {
		panic(fmt.Sprintf("entity: the fast search visits %v in %v, the plain one %v", got, box, want))
	}
}

// visitCrowd is cell.visit by way of the tiles.
func (x *Index) visitCrowd(c *cell, box geom.AABB, visit func(*Entity) bool) bool {
	if c.stamp != x.stamp {
		c.stamp = x.stamp
		c.now = c.lay(&c.spots, c.now)
	}
	found := x.found[:0]
	x.found = nil // visit may ask again
	left, right := c.tile(box.Min.X-x.reach, c.pos.X), c.tile(box.Max.X+x.reach, c.pos.X)
	for z := c.tile(box.Min.Z-x.reach, c.pos.Z); z <= c.tile(box.Max.Z+x.reach, c.pos.Z); z++ {
		in := c.now[c.spots[z*tiles+left]:c.spots[z*tiles+right+1]]
		for i := range in {
			if Overlap(in[i].box, box) {
				found = append(found, in[i].ent)
			}
		}
	}
	slices.SortFunc(found, func(a, b *Entity) int { return cmp.Compare(a.ID, b.ID) })
	all := true
	for _, e := range found {
		if !visit(e) {
			all = false
			break
		}
	}
	clear(found)
	x.found = found[:0]
	return all
}

// Arrange prepares Around for all entities where they are now.
func (x *Index) Arrange() {
	x.order++
	for _, c := range x.list {
		if len(c.ents) >= crowd {
			c.arrange(x.order)
		} else if len(c.laid)+len(c.now) > 0 {
			c.forget()
		}
	}
	if x.order%measureEvery == 0 {
		x.reach, x.firmReach = 0, 0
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
		for _, c := range x.list {
			if c.pos.X < from.X || c.pos.X > to.X || c.pos.Z < from.Z || c.pos.Z > to.Z || kinds != nil && !kinds.meets(&c.has) {
				continue
			}
			if !c.visitOf(kinds, box, visit) {
				return
			}
		}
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

// mostInside is of how many others a blunt one can be inside before the rest is no longer looked at. In a heap everybody would ask about
// everybody.
const mostInside = 24

// obstacles calls visit with the box of everything in area that is in the way of by, until visit returns false.
func (x *Index) obstacles(area geom.AABB, by *Entity, visit func(geom.AABB) bool) {
	for _, list := range [...][]geom.AABB{x.Solid, x.Lids} {
		for _, b := range list {
			if collide(area, b) && !visit(b) {
				return
			}
		}
	}
	if by != nil && x.Blunt.has(by.Type) {
		in, inside := by.Body.Box(), 0
		x.Around(area, func(o *Entity) bool {
			if collide(in, o.Body.Box()) {
				if inside++; inside > mostInside {
					return false
				}
			}
			b, stops := x.Stops(by, o)
			return !stops || !collide(area, b) || visit(b)
		})
		return
	}
	if x.firms == 0 {
		return
	}
	from := ChunkAt(geom.Vec3{X: area.Min.X - x.firmReach, Z: area.Min.Z - x.firmReach})
	to := ChunkAt(geom.Vec3{X: area.Max.X + x.firmReach, Z: area.Max.Z + x.firmReach})
	if int64(to.X)-int64(from.X) > tiles || int64(to.Z)-int64(from.Z) > tiles {
		for _, c := range x.list {
			if !c.visitFirm(x, area, by, visit) {
				return
			}
		}
		return
	}
	for dz := range to.Z - from.Z + 1 {
		for dx := range to.X - from.X + 1 {
			if c := x.cells[geom.ChunkPos{X: from.X + dx, Z: from.Z + dz}]; c != nil && !c.visitFirm(x, area, by, visit) {
				return
			}
		}
	}
}

func (c *cell) visitFirm(x *Index, area geom.AABB, by *Entity, visit func(geom.AABB) bool) bool {
	for _, o := range c.firm {
		if !collide(area, o.Body.Box()) {
			continue
		}
		if b, stops := x.Stops(by, o); stops && !visit(b) {
			return false
		}
	}
	return true
}

func (c *cell) tile(v float64, chunk int32) int32 {
	return int32(min(max((v-float64(chunk)*16)/tileSize, 0), tiles-1))
}

func (c *cell) tileOf(e *Entity) int32 {
	return c.tile(e.Body.Pos.Z, c.pos.Z)*tiles + c.tile(e.Body.Pos.X, c.pos.X)
}

func (c *cell) arrange(order uint64) {
	c.order, c.has = order, Kinds{}
	for _, e := range c.ents {
		c.has.add(e.Type)
	}
	c.laid = c.lay(&c.tiles, c.laid)
}

// lay puts the entities in the order of their tiles and writes down where each tile begins.
func (c *cell) lay(begins *[tiles*tiles + 1]int32, list []laid) []laid {
	*begins = [tiles*tiles + 1]int32{}
	for _, e := range c.ents {
		begins[c.tileOf(e)]++
	}
	at := int32(0)
	for i, n := range begins {
		begins[i] = at
		at += n
	}
	list = slices.Grow(list[:0], len(c.ents))[:len(c.ents)]
	next := *begins
	for _, e := range c.ents {
		i := c.tileOf(e)
		list[next[i]] = laid{e.Body.Box(), e, e.Type}
		next[i]++
	}
	return list
}

func (c *cell) forget() {
	clear(c.laid)
	clear(c.now)
	c.laid, c.now, c.stamp = c.laid[:0], c.now[:0], 0
}

// nowhere is a box that nothing overlaps.
var nowhere = geom.AABB{Min: geom.Vec3{X: math.Inf(1), Y: math.Inf(1), Z: math.Inf(1)}, Max: geom.Vec3{X: math.Inf(-1), Y: math.Inf(-1), Z: math.Inf(-1)}}

// unlay takes an entity that leaves out of the order of Within, which stays good for the others.
func (c *cell) unlay(e *Entity) {
	tile := c.tileOf(e)
	in := c.now[c.spots[tile]:c.spots[tile+1]]
	for i := range in {
		if in[i].ent == e {
			in[i].ent, in[i].box = nil, nowhere
			return
		}
	}
	c.stamp = 0 // somebody has moved it without a word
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
		p.cell.order, p.cell.stamp = 0, 0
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
	if !ok || p.ent != e || p.cell.pos != ChunkAt(e.Body.Pos) || e.Body.half() > x.reach || x.Firm.has(e.Type) && e.Body.half() > x.firmReach {
		return false
	}
	x.noteMove()
	if atomic.LoadUint64(&p.cell.order) != 0 {
		atomic.StoreUint64(&p.cell.order, 0)
	}
	if atomic.LoadUint64(&p.cell.stamp) != 0 {
		atomic.StoreUint64(&p.cell.stamp, 0)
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

func (x *Index) widen(e *Entity) {
	x.noteMove()
	x.reach = max(x.reach, e.Body.half())
	if x.Firm.has(e.Type) {
		x.firmReach = max(x.firmReach, e.Body.half())
	}
}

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
	x.turn(c)
	c.ents, c.order, c.stamp = with(c.ents, e), 0, 0
	c.has.add(e.Type)
	if e.Type != x.Common {
		c.rest = with(c.rest, e)
	}
	if x.Firm.has(e.Type) {
		c.firm = with(c.firm, e)
		x.firms++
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
	c.pos, c.at, c.has, c.told = pos, len(x.list), Kinds{}, false
	x.list = append(x.list, c)
	x.cells[pos] = c
	return c
}

const mostSpareCells = 256

func (x *Index) take(p place) {
	c := p.cell
	x.turn(c)
	c.ents, c.order = without(c.ents, p.ent), 0
	if x.settle(); c.stamp == x.stamp && c.stamp != 0 {
		c.unlay(p.ent) // the others have not moved, so Within does not have to look at all of them again
	}
	if p.ent.Type != x.Common {
		c.rest = without(c.rest, p.ent)
	}
	if x.Firm.has(p.ent.Type) {
		c.firm = without(c.firm, p.ent)
		x.firms--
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
