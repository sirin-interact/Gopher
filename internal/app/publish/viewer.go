package publish

import (
	"iter"
	"maps"
	"math"
	"sort"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

const (
	firstRate   = 9 // chunks per tick until the client says what it wants
	slowestRate = 0.01
	fastestRate = 64
	openBatches = 10        // without an answer, once the client has answered at all
	mostEarly   = 90        // chunks before the client says anything
	farBehind   = 256 << 10 // bytes in the backlog of a client that gets no more chunks
	noAck       = -1
)

// Viewer is what one client sees. Its methods belong to the tick goroutine.
type Viewer struct {
	p      *Publisher
	link   port.Link
	body   *entity.Entity
	level  *level
	own    *tracked
	index  int // in Publisher.viewers
	group  *viewGroup
	member int // in group.members

	view    int32
	loaded  int32 // chunks around the player that stay loaded, if that is more than it gets
	alive   int32 // chunks around the player that run, 0 for as many as the level has
	area    area
	before  area // at the previous publish
	y       float64
	order   []geom.ChunkPos
	sent    chunkSet
	next    int     // first position in order not tried in this view
	retry   []*cell // earlier positions that were not ready
	missing int
	old     chunkSet // of those that were sent, what has to come again
	again   int      // how many that are
	seen    bitSet   // by tracked.slot
	turned  bool     // all it sees has to be checked again

	news []News // for whoever watches the chunks of clients

	waypoints map[entity.UUID]waypoint
	hears     float64 // how far, for the locator bar

	hidden    map[entity.UUID]struct{}
	waits     map[entity.UUID]wait
	sights    []Sight
	spectator bool
	idle      bool // a spectator who makes no new land
	trusted   bool // gets chunks with everything in them

	rate, quota     float32
	open, openLimit int // batches
	early           int // chunks that were sent without a batch
	awake           bool
	acknowledge     int32
	held            int32       // what to acknowledge once passed says so
	passed          func() bool // nil while nothing is held
	centered        bool

	heard   uint64 // number of the next shared frame
	reading Reading
	listed  bool                       // has the list of players
	accepts func(*out.PlayerChat) bool // nil for everything
}

// News is a chunk that a client has got or has to forget.
type News struct {
	Pos geom.ChunkPos
	On  bool
}

// News returns what has happened since the last call while Publisher.Watch was set.
func (v *Viewer) News() []News {
	list := v.news
	v.news = nil
	return list
}

// Send queues m for this client alone.
func (v *Viewer) Send(m out.Message) {
	w := &v.p.workers[0]
	if _, ok := m.(*out.Commands); ok {
		w.out = v.p.again(w.out[:0], m)
	} else {
		w.out = w.append(w.out[:0], m)
	}
	if len(w.out) > 0 {
		v.queueOwn(w.out)
	}
}

// SetView changes how many chunks the client gets in each direction.
func (v *Viewer) SetView(chunks int32) { v.view = min(max(chunks, minView), maxView) }

// SetLoaded changes how many chunks around the player stay loaded. There are never fewer than the client gets.
func (v *Viewer) SetLoaded(chunks int32) {
	if v.loaded != chunks {
		v.loaded = chunks
		v.Revive()
	}
}

// Narrow lets nobody see more than so many chunks in each direction, or everybody what he wants with 0. It is for a server that has no memory for more.
func (p *Publisher) Narrow(chunks int32) {
	if p.most = chunks; chunks > 0 {
		p.most = max(chunks, minView)
	}
	for _, v := range p.viewers {
		v.Revive() // the chunks that run around him follow as well
	}
}

func (v *Viewer) sees() int32 {
	if v.p.most > 0 {
		return min(v.view, v.p.most)
	}
	return v.view
}

// SetAlive changes how many chunks around the player run, 0 for as many as the level has.
func (v *Viewer) SetAlive(chunks int32) {
	if v.alive != chunks {
		v.alive = chunks
		v.Revive()
	}
}

// Revive says again which chunks around the player are alive, after that has changed for its level.
func (v *Viewer) Revive() {
	if v.level != nil && v.centered {
		v.load()
	}
}

func (v *Viewer) load() {
	v.p.chunks.View(v.link.ID(), v.level.Level, v.area.center, max(v.area.radius, min(v.loaded, maxView)), v.alive, !v.idle)
}

// Enter moves the viewer to a level, after its client was told to forget everything. The chunks come again from the next publish on.
func (v *Viewer) Enter(l *tick.Level) {
	v.Leave()
	v.catchUp()
	v.level = v.p.levelOf(l)
	v.level.viewers++
	if t := v.level.entities[v.body.ID]; t != nil {
		t.owner, v.own = v, t
	}
}

// Leave takes everything out of sight: entities are removed from the client, chunks stay there until it changes the level.
func (v *Viewer) Leave() {
	l := v.level
	if l == nil {
		return
	}
	v.catchUp()
	w := &v.p.workers[0]
	w.removed = w.removed[:0]
	v.eachSeen(func(t *tracked) {
		w.removed = append(w.removed, int32(t.id))
		if v.p.Asks {
			v.sights = append(v.sights, Sight{Entity: t.entity})
		}
	})
	if len(w.removed) > 0 {
		w.removing = out.RemoveEntities{IDs: w.removed}
		v.Send(&w.removing)
	}
	for id := range v.waypoints {
		v.Send(&out.Waypoint{ID: id, Op: forgetWaypoint, Color: -1})
	}
	v.detach()
}

func (v *Viewer) detach() {
	l := v.level
	v.leaveAudience()
	v.before, v.retry = area{}, nil
	v.area.each(l.unwatch)
	clear(v.sent.bits)
	clear(v.old.bits)
	v.eachSeen(func(t *tracked) { t.watchers.set(v.index, false) })
	clear(v.seen)
	if v.own != nil {
		v.own.owner, v.own = nil, nil
	}
	l.viewers--
	v.waypoints, v.waits = nil, nil
	v.level, v.area, v.missing, v.again, v.centered = nil, area{}, 0, 0, false
	v.quota, v.open = 0, 0
}

// Awake notes that something came from the client. Until then it may not have finished its switch to the play state, and one that
// has to answer a batch in the middle of the switch loses the connection. So the first chunks go without a batch.
func (v *Viewer) Awake() { v.awake = true }

// Answered takes the client's answer to a batch of chunks: how many it wants per tick.
func (v *Viewer) Answered(rate float32) {
	if rate != rate {
		rate = slowestRate
	}
	v.rate = min(max(rate, slowestRate), fastestRate)
	v.open, v.openLimit = max(0, v.open-1), openBatches
	if v.open == 0 && v.rate <= v.p.sendRate {
		v.quota = 1
	}
}

// Acknowledge confirms block changes of the client up to seq, once it has the blocks of this tick.
func (v *Viewer) Acknowledge(seq int32) { v.acknowledge = max(v.acknowledge, seq) }

// Hide takes an entity out of the viewer's sight until Show is called, also when it leaves and comes back.
func (v *Viewer) Hide(id entity.UUID) {
	v.catchUp()
	if v.hidden == nil {
		v.hidden = map[entity.UUID]struct{}{}
	}
	v.hidden[id] = struct{}{}
	v.turned = true
}

func (v *Viewer) Show(id entity.UUID) {
	v.catchUp()
	delete(v.hidden, id)
	v.turned = true
}

func (v *Viewer) Hides(id entity.UUID) bool {
	_, hidden := v.hidden[id]
	return hidden
}

// Hidden returns what Hide was called for, in no particular order.
func (v *Viewer) Hidden() iter.Seq[entity.UUID] { return maps.Keys(v.hidden) }

func (v *Viewer) HidesAnybody() bool { return len(v.hidden) > 0 }

// Sees reports whether the client knows e.
func (v *Viewer) Sees(e *entity.Entity) bool {
	if v.level == nil {
		return false
	}
	t := v.level.entities[e.ID]
	return t != nil && int(t.slot) < len(v.seen)*64 && v.seen.has(t.slot)
}

// Sent returns the chunks that the client has.
func (v *Viewer) Sent() (list []geom.ChunkPos) {
	v.area.each(func(p geom.ChunkPos) {
		if v.sent.has(p) {
			list = append(list, p)
		}
	})
	return list
}

// Has reports whether the client has a chunk.
func (v *Viewer) Has(p geom.ChunkPos) bool { return v.area.has(p) && v.sent.has(p) }

// SetSpectator tells whether the player is a spectator, whom only other spectators see.
func (v *Viewer) SetSpectator(on bool) {
	if v.spectator == on {
		return
	}
	v.spectator, v.turned = on, true
	if v.own != nil {
		v.level.again = append(v.level.again, v.own)
	}
}

// follow moves the area along with the player.
func (v *Viewer) follow() {
	if v.level == nil {
		return
	}
	old, to, idle := v.area, area{v.body.Body.Pos.Chunk(), v.sees()}, v.idle
	v.idle = v.spectator && v.p.explores != nil && !v.p.explores(v.level.Level)
	if to == old && v.centered {
		if v.idle != idle {
			v.load()
		}
		return
	}
	w := &v.p.workers[0]
	w.out = w.out[:0]
	if !v.centered || to.center != old.center {
		w.center = out.Center{X: to.center.X, Z: to.center.Z}
		w.out = w.append(w.out, &w.center)
		v.centered = true
	}
	to.outside(old, func(p geom.ChunkPos) {
		v.level.watch(p)
		v.missing++
	})
	old.outside(to, func(p geom.ChunkPos) {
		v.level.unwatch(p)
		if !v.sent.has(p) {
			v.missing--
			return
		}
		v.sent.remove(p)
		if v.p.Watch {
			v.news = append(v.news, News{Pos: p})
		}
		v.fetched(p)
		w.forget.Pos = p
		w.out = w.append(w.out, &w.forget)
	})
	if to.radius != old.radius {
		sent, again := v.sent, v.old
		v.sent, v.old = newChunkSet(to.radius), newChunkSet(to.radius)
		old.each(func(p geom.ChunkPos) {
			if to.has(p) && sent.has(p) {
				v.sent.add(p)
				if again.has(p) {
					v.old.add(p)
				}
			}
		})
		v.order = v.p.orderOf(to.radius)
	}
	v.area, v.next = to, 0
	clear(v.retry)
	v.retry = v.retry[:0]
	v.joinAudience()
	if len(w.out) > 0 {
		v.queueOwn(w.out)
	}
	v.load()
}

// fetched forgets that a chunk had to come again.
func (v *Viewer) fetched(p geom.ChunkPos) {
	if v.again > 0 && v.old.has(p) {
		v.old.remove(p)
		v.again--
	}
}

// allowed reports whether this viewer may ever see t.
func (v *Viewer) allowed(t *tracked) bool {
	if t.owner != nil && (t.owner == v || t.owner.spectator && !v.spectator) {
		return false
	}
	return (len(v.hidden) == 0 || !v.Hides(t.entity.UUID)) && (len(v.waits) == 0 || !v.waiting(t.entity.UUID))
}

func (v *Viewer) near(t *tracked) bool {
	c := t.cell
	return c != nil && t.reach >= distance(v.area.center, c.pos) && v.Has(c.pos) && (t.height == 0 || math.Abs(t.entity.Body.Pos.Y-v.body.Body.Pos.Y) <= t.height)
}

func (v *Viewer) wants(t *tracked) bool { return v.near(t) && v.allowed(t) }

// serve puts together everything the client gets in this tick.
func (w *worker) serve(v *Viewer) {
	w.out, w.removed, w.fresh = w.out[:0], w.removed[:0], w.fresh[:0]
	l := v.level
	if l == nil {
		return
	}
	if v.turned {
		w.review(v)
		v.turned = false
	} else {
		if v.area != v.before {
			w.shift(v)
		}
		if v.y != v.body.Body.Pos.Y {
			l.limited.each(v.area, func(c *cell) {
				if v.sent.has(c.pos) {
					w.heights(v, c.limits.all)
				}
			})
		} else {
			l.vertical.each(v.area, func(c *cell) {
				if v.sent.has(c.pos) {
					w.heights(v, c.limits.moved)
				}
			})
		}
	}
	v.before, v.y = v.area, v.body.Body.Pos.Y
	w.sounds(v, &l.ahead)
	again := v.again > 0 // before this tick, or nobody has asked whether the viewer is trusted
	l.active.each(v.area, func(c *cell) {
		if v.sent.has(c.pos) {
			if c.again && !v.old.has(c.pos) {
				v.old.add(c.pos)
				v.again++
			}
			w.cell(v, c, 0)
		}
	})
	w.sounds(v, &l.nearby)
	if own := v.own; own != nil && own.cell != nil {
		w.out = append(w.out, own.cell.frame[own.mid:own.end]...)
	}
	if len(w.removed) > 0 {
		w.removing = out.RemoveEntities{IDs: w.removed}
		w.out = w.append(w.out, &w.removing)
	}
	// the new chunks may bring back what was just removed
	w.send(v, again)
	for _, c := range w.fresh {
		for _, t := range c.list {
			w.show(v, t)
		}
		w.cell(v, c, c.upTo(math.MaxInt32)) // the chunk has the changed blocks already, in disguise
	}
	clear(w.fresh)
	w.locate(v)
	w.confirm(v)
	w.flush(v)
}

// confirm ends what the client shows in advance. It would show the old blocks again for a moment if this overtook the new ones, which
// plugins may hold back. So behind plugins it waits for a later tick.
func (w *worker) confirm(v *Viewer) {
	if v.passed != nil && v.passed() {
		w.acknowledge(v.held)
		v.passed = nil
	}
	if v.acknowledge == noAck || v.passed != nil {
		return
	}
	seq := v.acknowledge
	v.acknowledge = noAck
	if l, ok := v.link.(port.Detour); ok {
		w.flush(v)
		if v.passed = l.Trail(); v.passed != nil {
			v.held = seq
			return
		}
	}
	w.acknowledge(seq)
}

func (w *worker) acknowledge(seq int32) {
	w.ack = out.BlockAck{Seq: seq}
	w.out = w.append(w.out, &w.ack)
}

func (w *worker) flush(v *Viewer) {
	if len(w.out) > 0 {
		v.queueOwn(w.out)
		w.out = w.out[:0]
	}
}

// review compares what the client knows with what it should see. What left the world is up to the cell it was in.
func (w *worker) review(v *Viewer) {
	l := v.level
	if len(v.waits) > 0 {
		v.lose()
	}
	v.eachSeen(func(t *tracked) {
		if !v.wants(t) && (t.cell != nil || !v.Has(t.last.pos)) {
			w.hide(v, t)
		}
	})
	l.occupied.each(v.area, func(c *cell) {
		if v.sent.has(c.pos) {
			for _, t := range c.list {
				w.show(v, t)
			}
		}
	})
}

// shift deals only with the old view. New chunks introduce their entities
// when sent. A retained chunk can only gain or lose the reach tiers between
// its old and new distances. The cell itself handles arrivals and departures.
func (w *worker) shift(v *Viewer) {
	if len(v.waits) > 0 {
		v.lose()
	}
	v.level.occupied.each(v.before, func(c *cell) {
		if !v.area.has(c.pos) {
			for _, t := range c.list {
				if v.seen.has(t.slot) {
					w.hide(v, t)
				}
			}
			for _, t := range c.left {
				if v.seen.has(t.slot) && !v.wants(t) {
					w.hide(v, t)
				}
			}
			return
		}
		if !v.sent.has(c.pos) {
			return
		}
		old, now := distance(v.before.center, c.pos), distance(v.area.center, c.pos)
		if old == now {
			return
		}
		first := sort.Search(len(c.list), func(i int) bool { return c.list[i].reach < max(old, now) })
		for _, t := range c.list[first:] {
			if t.reach < min(old, now) {
				break
			}
			if now < old {
				w.show(v, t)
			} else if v.seen.has(t.slot) {
				w.hide(v, t)
			}
		}
	})
}

func (w *worker) heights(v *Viewer, list []*tracked) {
	for _, t := range list {
		if !v.near(t) {
			if v.seen.has(t.slot) {
				w.hide(v, t)
			}
			if len(v.waits) > 0 && v.waits[t.entity.UUID].t == t {
				delete(v.waits, t.entity.UUID)
			}
		} else {
			w.show(v, t)
		}
	}
}

func (w *worker) show(v *Viewer, t *tracked) {
	if v.seen.has(t.slot) || !v.wants(t) || v.p.Asks && v.asks(t) {
		return
	}
	v.seen.add(t.slot)
	t.watchers.set(v.index, true)
	w.out = append(w.out, w.introduction(v.level, t)...)
}

func (w *worker) hide(v *Viewer, t *tracked) {
	v.seen.remove(t.slot)
	t.watchers.set(v.index, false)
	w.removed = append(w.removed, int32(t.id))
	if v.p.Asks {
		v.sights = append(v.sights, Sight{Entity: t.entity})
	}
}

// cell appends the news of a chunk the client has, without the first bytes of the frame.
func (w *worker) cell(v *Viewer, c *cell, from int) {
	for _, t := range c.arrived {
		w.show(v, t)
	}
	d := distance(v.area.center, c.pos)
	end := c.upTo(d)
	check := c.list
	if len(v.hidden) == 0 && len(v.waits) == 0 && (!c.spectators || v.spectator) && (v.own == nil || v.own.cell != c) {
		check = nil
		if c.limits != nil {
			check = c.limits.all
		}
	}
	if len(check) == 0 {
		w.out = append(w.out, c.frame[from:end]...)
	} else {
		w.part(v, c, check, d, from, end)
	}
	if len(v.waits) > 0 && len(c.left) > 0 {
		v.lose()
	}
	for _, t := range c.left {
		if v.seen.has(t.slot) && !v.wants(t) {
			if t.cell == nil {
				w.out = append(w.out, c.tail[t.off:t.end]...)
			}
			w.hide(v, t)
		}
	}
	if len(c.light) > 0 && v.area.atEdge(c.pos) {
		w.out = append(w.out, c.light...)
	}
}

// part copies the frame of a cell around the entities that are none of the viewer's business.
func (w *worker) part(v *Viewer, c *cell, check []*tracked, d int32, from, end int) {
	for _, t := range check {
		if t.reach < d {
			break
		}
		if !v.allowed(t) || t.height > 0 && !v.seen.has(t.slot) {
			w.out = append(w.out, c.frame[from:t.off]...)
			from = t.end
		}
	}
	w.out = append(w.out, c.frame[from:end]...)
}

// send continues with the chunks the client does not have yet, the closest ones first, and then with those it needs again.
func (w *worker) send(v *Viewer, again bool) {
	if v.missing == 0 && !again || v.link.Pending() > farBehind {
		return
	}
	v.quota = min(v.quota+min(v.rate, w.p.sendRate), max(1, v.rate))
	if v.quota < 1 || v.open >= v.openLimit || !v.awake && v.early >= mostEarly {
		return
	}
	w.initial(v, int(v.quota))
	n := len(w.fresh)
	v.missing -= n
	if v.missing == 0 {
		v.retry = nil
	}
	for i := 0; again && v.again > 0 && i < len(v.order) && n < int(v.quota); i++ {
		p := geom.ChunkPos{X: v.area.center.X + v.order[i].X, Z: v.area.center.Z + v.order[i].Z}
		if v.old.has(p) && w.sendChunk(v, v.level.cells[p], n == 0) {
			v.fetched(p)
			n++
		}
	}
	v.quota -= float32(n)
	if !v.awake {
		v.early += n
	} else if n > 0 {
		w.end.Chunks = int32(n)
		w.out = w.append(w.out, &w.end)
		v.open++
	}
}

// initial retries unloaded chunks before visiting new positions. A watched
// cell lives at least until follow changes the view or the viewer leaves.
func (w *worker) initial(v *Viewer, quota int) {
	i, kept := 0, 0
	for i < len(v.retry) && len(w.fresh) < quota {
		c := v.retry[i]
		i++
		if !w.offer(v, c) {
			v.retry[kept] = c
			kept++
		}
	}
	if sent := i - kept; sent > 0 {
		// Keep the failed prefix next to the untouched suffix. Moving
		// only the prefix bounds the work by the number tried.
		copy(v.retry[sent:i], v.retry[:kept])
		clear(v.retry[:sent])
		v.retry = v.retry[sent:]
	}
	for v.next < len(v.order) && len(w.fresh) < quota {
		d := v.order[v.next]
		v.next++
		p := geom.ChunkPos{X: v.area.center.X + d.X, Z: v.area.center.Z + d.Z}
		if !v.sent.has(p) {
			c := v.level.cells[p]
			if !w.offer(v, c) {
				v.retry = append(v.retry, c)
			}
		}
	}
}

func (w *worker) offer(v *Viewer, c *cell) bool {
	if !w.sendChunk(v, c, len(w.fresh) == 0) {
		return false
	}
	v.sent.add(c.pos)
	if v.p.Watch {
		v.news = append(v.news, News{c.pos, true})
	}
	w.fresh = append(w.fresh, c)
	return true
}

// sendChunk reports false when the chunk has to wait. The first one opens a batch.
func (w *worker) sendChunk(v *Viewer, c *cell, first bool) bool {
	var f *buf.Frame
	var raw []byte
	if v.trusted {
		f = w.real(v.level, c)
	} else {
		f, raw = w.chunkWithBody(v.level, c)
	}
	if f == nil {
		return false
	}
	if first {
		if v.awake {
			w.out = w.append(w.out, &w.begin)
		}
		w.flush(v)
	}
	if v.trusted {
		v.Queue(f)
		f.Release()
	} else {
		v.queueChunk(f, raw)
	}
	return true
}

func (n *nearby) inRange(p geom.Vec3) bool { return p.Minus(n.at).Squared() <= n.radius }

func (n *nearby) concerns(b *entity.Entity) bool {
	return b.ID != n.except && n.inRange(b.Body.Pos)
}
