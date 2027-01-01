package publish

import (
	"cmp"
	"math/bits"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// changes is the part of world.World that tells what happened to its blocks.
type changes interface {
	Changed() []*world.Column
	ClearChanges()
}

// turnover is the part of a store that tells in which chunks somebody has come or left.
type turnover interface {
	// Turnover returns false when it does not know.
	Turnover(visit func(geom.ChunkPos)) bool
}

type level struct {
	*tick.Level
	changes changes
	veil    *veil // nil when nothing is hidden

	cells     map[geom.ChunkPos]*cell
	list      []*cell
	unwatched []*cell // may be watched again by now

	entities map[entity.ID]*tracked
	bySlot   []*tracked
	free     []uint32
	gone     []*tracked // their slots stay reserved until every viewer has forgotten them
	early    []*tracked // had an event before the first publish after they came
	again    []*tracked // who may see them has changed

	filled         []uint64 // cells with entities, one bit for each entry of list
	fresh          []*cell  // since the last publish
	loud           []*cell  // that have had events since the last publish
	looks          func(geom.ChunkPos)
	hits           []uint64 // cells with something to look at, one bit for each entry of list
	work           []*cell
	active         cellIndex // cells with news for viewers
	occupied       cellIndex // including departures, when a view changed
	limited        cellIndex // entities with height limits, when a viewer moved vertically
	vertical       cellIndex // height-limited entities that moved vertically
	review, rising bool

	audiences map[geom.ChunkPos]*viewGroup
	soundTick uint64
	nearby    messages
	sounds    []byte
	ahead     messages // before the blocks that changed, also in sounds
	queued    queue    // what nearby, sounds and ahead are next
	hushed    []hush   // in this tick

	viewers int
	beacons []beacon
}

// nearby is a message for everybody close to a position.
type nearby struct {
	at       geom.Vec3
	radius   float64 // squared
	except   entity.ID
	from, to int
}

// queue collects messages until the workers hand them out.
type queue struct {
	nearby, ahead []nearby
	sounds        []byte
}

// hush is what has become of a block without clients being told.
type hush struct {
	at    geom.BlockPos
	state registry.State
}

// cell is one chunk that somebody watches.
type cell struct {
	pos        geom.ChunkPos
	index      int
	watchers   int32
	stale      bool // its entities are no longer those in list
	again      bool // so many blocks have changed that clients need all of it again
	spectators bool // the frame includes players that not everybody may see
	known      []member
	list       []*tracked // the farthest visible ones first
	arrived    []*tracked // in this tick
	left       []*tracked // in this tick
	column     *world.Column
	hushed     []hush // of column

	events []byte // since the last publish, for everyone who has the chunk
	frame  []byte
	tiers  []tier
	tail   []byte // last events of entities that are gone
	light  []byte // for viewers that have the chunk at the edge of their area
	limits *heightLimits

	chunk cachedChunk
	mask  *mask // nil when clients know all blocks
}

// Most watched chunks never have an entity with a height limit.
type heightLimits struct {
	all   []*tracked // in the same order as cell.list
	moved []*tracked // those whose Y changed this tick
}

type member struct {
	entity *entity.Entity
	id     entity.ID
}

// tier says how much of cell.frame concerns viewers up to a distance.
type tier struct {
	reach int32
	end   int
}

type cachedChunk struct {
	mu     sync.Mutex
	frame  *buf.Frame
	failed bool          // the chunk cannot be encoded as it is
	old    bool          // it hides blocks that came to light since
	broken atomic.Uint64 // Rev plus one of the chunk that cannot be encoded with nothing hidden
	rev    uint32
	used   uint64
	kept   bool // listed in Publisher.cached
}

// tracked is an entity in a watched chunk.
type tracked struct {
	entity   *entity.Entity
	id       entity.ID
	slot     uint32
	cell     *cell
	last     *cell // where it was before it left the world
	mark     uint64
	reach    int32
	height   float64 // blocks upwards and downwards, 0 for any
	y        float64 // last height checked, independent of the movement packet interval
	interval uint64
	owner    *Viewer // the player whose body it is
	watchers watchers
	steers   bool // tells its speed only when something pushes it
	motion   motion

	others []byte // events since the last publish that its own player does not get
	all    []byte

	// The part of cell.frame about it: from off for others, from mid for its own player as well.
	off, mid, end int

	spawn atomic.Pointer[buf.Frame]
}

func newLevel(l *tick.Level) *level {
	c, _ := l.Blocks.(changes)
	lv := &level{
		Level: l, changes: c, cells: map[geom.ChunkPos]*cell{}, entities: map[entity.ID]*tracked{},
		audiences: map[geom.ChunkPos]*viewGroup{},
	}
	lv.looks = lv.look
	return lv
}

func (l *level) watch(p geom.ChunkPos) {
	c := l.cells[p]
	if c == nil {
		c = &cell{pos: p, index: len(l.list), stale: true}
		l.cells[p] = c
		l.list = append(l.list, c)
		if l.items() > len(l.filled) {
			l.filled = append(l.filled, 0)
		}
		l.fresh = append(l.fresh, c)
	}
	c.watchers++
}

func (l *level) unwatch(p geom.ChunkPos) {
	c := l.cells[p]
	if c.watchers--; c.watchers == 0 {
		l.unwatched = append(l.unwatched, c)
	}
}

// track starts to follow e. It returns nil for entities that clients never see.
func (l *level) track(p *Publisher, e *entity.Entity) *tracked {
	reach := p.reach(l.Level, e.Type)
	if reach <= 0 {
		return nil
	}
	t := &tracked{entity: e, id: e.ID, reach: reach, interval: p.interval(e.Type), owner: p.bodies[e.ID]}
	if p.height != nil {
		t.height = float64(p.height(l.Level, e.Type))
		t.y = e.Body.Pos.Y
	}
	if t.owner != nil && t.owner.level == l { // or Enter does it, when a plugin changes a player who is not that far yet
		t.owner.own = t
	}
	if n := len(l.free); n > 0 {
		t.slot = l.free[n-1]
		l.free = l.free[:n-1]
		l.bySlot[t.slot] = t
	} else {
		t.slot = uint32(len(l.bySlot))
		l.bySlot = append(l.bySlot, t)
	}
	kind := &p.data.Entities[e.Type]
	t.motion.living, t.steers = kind.Is("LivingEntity"), kind.Key == "minecraft:wither"
	t.motion.start(&e.Body)
	if g, ok := e.Logic.(glider); ok {
		g.TakePath() // clients begin at the end of it
	}
	if t.owner == nil {
		e.MetaDirt = 0 // its first viewers get everything
	}
	l.entities[t.id] = t
	return t
}

func (l *level) forget(t *tracked) {
	delete(l.entities, t.id)
	t.cell, t.last = nil, t.cell
	if t.owner != nil && t.owner.own == t {
		if len(t.all) > 0 {
			t.owner.queueOwn(t.all)
		}
		t.owner.own = nil
	}
	l.gone = append(l.gone, t)
}

const cellsPerItem = 64

func (l *level) items() int { return (len(l.list) + cellsPerItem - 1) / cellsPerItem }

// search finds the cells that need work. It returns how many items are left for scan, none when the store says what has changed.
func (l *level) search() int {
	n := l.items()
	if n > cap(l.hits) {
		l.hits = make([]uint64, n, 2*n)
	}
	l.hits = l.hits[:n]
	copy(l.hits, l.filled)
	if store, ok := l.Ents.(turnover); ok && store.Turnover(l.looks) {
		for _, c := range l.fresh {
			l.hit(c)
		}
		for _, c := range l.loud {
			if l.cells[c.pos] == c { // or it was dropped in the tick in which a plugin sent the event
				l.hit(c)
			}
		}
		n = 0
	}
	clear(l.fresh)
	clear(l.loud)
	l.fresh, l.loud = l.fresh[:0], l.loud[:0]
	return n
}

// recheck takes in what calls of plugins have moved since the search. Otherwise somebody could be in two cells, which two workers encode.
func (l *level) recheck() {
	if store, ok := l.Ents.(turnover); ok && store.Turnover(l.looks) {
		return
	}
	for _, c := range l.list {
		l.look(c.pos)
	}
}

// look compares one cell with the store.
func (l *level) look(p geom.ChunkPos) {
	if c := l.cells[p]; c != nil && !c.stale && c.differs(l.Ents.InChunk(p)) {
		c.stale = true
		l.hit(c)
	}
}

// fill keeps whether a cell has entities.
func (l *level) fill(index int, on bool) {
	if bit := uint64(1) << (index % cellsPerItem); on {
		l.filled[index/cellsPerItem] |= bit
	} else {
		l.filled[index/cellsPerItem] &^= bit
	}
}

// scan compares some cells with the store. Several workers do this at the same time.
func (l *level) scan(item int) {
	var hits uint64
	from := item * cellsPerItem
	for i, c := range l.list[from:min(from+cellsPerItem, len(l.list))] {
		c.stale = c.stale || c.differs(l.Ents.InChunk(c.pos))
		if c.stale || len(c.list) > 0 || len(c.events) > 0 {
			hits |= 1 << i
		}
	}
	l.hits[item] = hits
}

func (c *cell) differs(now []*entity.Entity) bool {
	return !slices.EqualFunc(c.known, now, func(m member, e *entity.Entity) bool { return m.entity == e && m.id == e.ID })
}

// hit makes the next step look at a cell.
func (l *level) hit(c *cell) { l.hits[c.index/cellsPerItem] |= 1 << (c.index % cellsPerItem) }

// collect lists the cells that need work and moves entities to the cells they are in now.
func (l *level) collect(p *Publisher) {
	l.recheck()
	if l.changes != nil {
		for _, col := range l.changes.Changed() {
			if c := l.cells[col.Pos]; c != nil {
				c.column = col
				l.hit(c)
			}
			if l.veil != nil {
				l.spread(col)
			}
		}
	}
	for _, h := range l.hushed {
		if c := l.cells[h.at.Chunk()]; c != nil && c.column != nil {
			c.hushed = append(c.hushed, h)
		}
	}
	l.hushed = l.hushed[:0]
	if l.veil != nil {
		l.wakeTouched()
	}
	for item, hits := range l.hits {
		for ; hits != 0; hits &= hits - 1 {
			l.work = append(l.work, l.list[item*cellsPerItem+bits.TrailingZeros64(hits)])
		}
	}
	for _, c := range l.work {
		if c.stale {
			l.enter(p, c)
		}
	}
	for _, c := range l.work {
		if c.stale {
			l.settle(p, c)
			c.stale = false
		}
	}
	for _, t := range l.again {
		if c := t.cell; c != nil {
			c.arrived, c.left = append(c.arrived, t), append(c.left, t)
		}
	}
	l.again = l.again[:0]
	for _, t := range l.early {
		if t.cell == nil && l.entities[t.id] == t {
			l.forget(t)
		}
	}
	clear(l.early)
	l.early = l.early[:0]
}

func (l *level) enter(p *Publisher, c *cell) {
	c.known = c.known[:0]
	for _, e := range l.Ents.InChunk(c.pos) {
		c.known = append(c.known, member{e, e.ID})
		t := l.entities[e.ID]
		if t == nil {
			if t = l.track(p, e); t == nil {
				continue
			}
		}
		t.entity, t.mark = e, p.now
		if t.cell == c {
			continue
		}
		if t.cell != nil {
			t.cell.left = append(t.cell.left, t)
		}
		t.cell = c
		c.arrived = append(c.arrived, t)
	}
}

func (l *level) settle(p *Publisher, c *cell) {
	for _, t := range c.list {
		if t.cell == c && t.mark != p.now {
			c.left = append(c.left, t)
			l.forget(t)
		}
	}
	clear(c.list)
	c.list = c.list[:0]
	for _, m := range c.known {
		if t := l.entities[m.id]; t != nil && t.cell == c {
			c.list = append(c.list, t)
		}
	}
	l.fill(c.index, len(c.list) > 0)
	slices.SortStableFunc(c.list, func(a, b *tracked) int { return cmp.Compare(b.reach, a.reach) })
	if c.limits != nil {
		clear(c.limits.all)
		c.limits.all = c.limits.all[:0]
	}
	for _, t := range c.list {
		if t.height > 0 {
			if c.limits == nil {
				c.limits = &heightLimits{}
			}
			c.limits.all = append(c.limits.all, t)
		}
	}
	if c.limits != nil && len(c.limits.all) == 0 {
		c.limits = nil
	}
}

// index builds only the lists needed by this tick's viewers. Even a cell
// without a movement packet can have crossed a height boundary.
func (l *level) index() {
	for _, c := range l.work {
		if len(c.frame) > 0 || len(c.arrived) > 0 || len(c.left) > 0 || len(c.light) > 0 || c.again {
			l.active.add(c)
		}
		if l.review && (len(c.list) > 0 || len(c.left) > 0) {
			l.occupied.add(c)
		}
		if c.limits != nil {
			if l.rising {
				l.limited.add(c)
			}
			if len(c.limits.moved) > 0 {
				l.vertical.add(c)
			}
		}
	}
	l.active.build()
	l.occupied.build()
	l.limited.build()
	l.vertical.build()
	q := &l.queued
	l.nearby.list, q.nearby = q.nearby, l.nearby.list
	l.ahead.list, q.ahead = q.ahead, l.ahead.list
	l.sounds, q.sounds = q.sounds, l.sounds
	l.route(&l.ahead)
	l.route(&l.nearby)
}

// finish forgets everything about the tick that was just sent, but nothing that plugins have added since.
func (l *level) finish(p *Publisher) {
	for _, c := range l.work {
		if c.limits != nil {
			clear(c.limits.moved)
			c.limits.moved = c.limits.moved[:0]
		}
		clear(c.arrived)
		clear(c.left)
		c.arrived, c.left, c.column, c.again = c.arrived[:0], c.left[:0], nil, false
		c.frame, c.tail, c.light = trimmed(c.frame), trimmed(c.tail), trimmed(c.light)
		c.tiers, c.hushed = c.tiers[:0], c.hushed[:0]
	}
	if l.veil != nil {
		l.veil.touched = l.veil.touched[:0]
	}
	clear(l.work)
	l.work = l.work[:0]
	l.active.reset()
	l.occupied.reset()
	l.limited.reset()
	l.vertical.reset()
	l.review, l.rising = false, false
	// Reset each tile on its next event. One sound shouldn't have to
	// clear the lists of every occupied tile in the level.
	l.soundTick++
	l.ahead.reset()
	l.nearby.reset()
	l.sounds = trimmed(l.sounds)
	for _, c := range l.unwatched {
		if c.watchers == 0 && l.cells[c.pos] == c {
			l.drop(p, c)
		}
	}
	clear(l.unwatched)
	l.unwatched = l.unwatched[:0]
	for _, t := range l.gone {
		l.bySlot[t.slot] = nil
		l.free = append(l.free, t.slot)
	}
	clear(l.gone)
	l.gone = l.gone[:0]
}

func (l *level) drop(p *Publisher, c *cell) {
	for _, t := range c.list {
		l.forget(t)
	}
	p.evict(c)
	delete(l.cells, c.pos)
	last := len(l.list) - 1
	moved := l.list[last]
	l.fill(last, false)
	if moved != c {
		l.fill(c.index, len(moved.list) > 0)
	}
	l.list[c.index], moved.index = moved, c.index
	l.list[last] = nil
	l.list = l.list[:last]
	l.filled = l.filled[:l.items()]
}

const keptBuffer = 256 << 10

// trimmed empties a buffer and gives up one that grew unusually large.
func trimmed(b []byte) []byte {
	if cap(b) > keptBuffer {
		return nil
	}
	return b[:0]
}
