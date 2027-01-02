// Package publish decides what every client sees and sends it once per tick.
package publish

import (
	"math"
	"slices"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// Looks tells what clients have to know about an entity besides its position, metadata and riders. All workers call it at the same time.
type Looks interface {
	// Data is the number in out.AddEntity, whose meaning depends on the type.
	Data(*entity.Entity) int32
	// Details appends messages for somebody who sees e for the first time, such as equipment and attributes.
	Details(e *entity.Entity, dst []out.Message) []out.Message
}

// Chunks keeps the surroundings of players loaded. It is called during the publish phase, by one goroutine at a time but not always that
// of the tick, so it must not add or remove chunks before it returns.
type Chunks interface {
	// View replaces what this viewer asked for before. alive is how many chunks around the center run, 0 for as many as in the level.
	View(viewer uint32, l *tick.Level, center geom.ChunkPos, radius, alive int32, makes bool)
	Forget(viewer uint32)
}

type Options struct {
	Data    *registry.Data
	Codec   port.Codec
	Framer  port.Framer
	Network port.Network
	Looks   Looks
	Chunks  Chunks
	Workers int // of the pool that runs the publish phase
	// Reach overrides how many chunks away an entity type is visible in a level.
	Reach func(*tick.Level, registry.ID) int32
	// Height is how many blocks above or below its viewers an entity type is visible in a level, 0 for any. Nil stands for any everywhere.
	Height func(*tick.Level, registry.ID) int32
	// SendRate is the most chunks per second for one player, 0 for no limit.
	SendRate float32
	// AntiXray returns which blocks of a level clients do not learn about, nil for none anywhere. It is asked once per level.
	AntiXray func(*tick.Level) AntiXray
	// Signal tells what locator bars show of a player or one of the Beacons, nil for no locator bars. It is asked every few ticks.
	Signal func(*entity.Entity) Signal
	// Beacons returns what else than players can be on the locator bars of a level, nil for nothing.
	Beacons func(*tick.Level) []*entity.Entity
	// Trusted reports whether a player sees hidden blocks in levels with AntiXray.Permission.
	Trusted func(*entity.Entity) bool
	// Explores reports whether spectators make new land in a level. Nil stands for yes.
	Explores func(*tick.Level) bool
	Log      tick.Logger
}

// Publisher owns everything between the state of the game and the frames of the connections.
type Publisher struct {
	Watch bool // collects News. Change it only on the tick goroutine
	Asks  bool // entities wait for Viewer.Admit before a client sees them. Change it only on the tick goroutine

	data    *registry.Data
	codec   port.Codec
	framer  port.Framer
	network port.Network
	looks   Looks
	chunks  Chunks
	reachOf func(*tick.Level, registry.ID) int32
	height  func(*tick.Level, registry.ID) int32
	log     tick.Logger
	glides  bool // the experiment for minecarts is on

	antiXray func(*tick.Level) AntiXray
	trusted  func(*entity.Entity) bool
	explores func(*tick.Level) bool

	signalOf     func(*entity.Entity) Signal
	beaconsOf    func(*tick.Level) []*entity.Entity
	locatorPause uint64 // ticks after which a client is next

	sendRate float32 // chunks per tick
	now      uint64
	workers  []worker
	levels   []*level // by tick.Level.Index
	open     []*level // those that are left
	byDim    map[key.Key]*level
	viewers  []*Viewer
	moved    []*Viewer // in this tick, whose new chunks nobody has asked for yet
	bodies   map[entity.ID]*Viewer
	hidden   map[entity.UUID]int // for how many viewers
	orders   [maxView + 1][]geom.ChunkPos

	groups []group
	jobs   []*cell
	stale  []stale // chunks that plugins want to be sent again

	shared         []shared
	sharedBytes    int
	unsharedBefore uint64    // how many shared frames are gone
	handedOut      uint64    // number of the first one that the workers have not given to everybody
	watched        []*Viewer // that never wait for shared frames

	cached      []*cell // with a chunk frame
	hand        int     // where the search for old frames goes on
	cachedBytes int64
	twins       []twin // the last ones

	reported   atomic.Uint64 // tick of the last report plus one
	suppressed atomic.Int64
}

type group struct {
	level *level
	item  int
}

const ticksPerSecond = 20

func New(o Options) *Publisher {
	p := &Publisher{
		data: o.Data, codec: o.Codec, framer: o.Framer, network: o.Network, looks: o.Looks, chunks: o.Chunks, reachOf: o.Reach, height: o.Height, log: o.Log,
		antiXray: o.AntiXray, trusted: o.Trusted, explores: o.Explores, signalOf: o.Signal, beaconsOf: o.Beacons,
		sendRate: math.MaxFloat32, workers: make([]worker, max(1, o.Workers)), bodies: map[entity.ID]*Viewer{}, hidden: map[entity.UUID]int{}, byDim: map[key.Key]*level{},
	}
	p.glides = slices.Contains(o.Data.Features, cartFeature)
	p.SetSendRate(o.SendRate)
	for i := range p.workers {
		p.workers[i].p, p.workers[i].index = p, i
	}
	return p
}

// SetSendRate changes how many chunks a player gets in a second at most, 0 for no limit.
func (p *Publisher) SetSendRate(perSecond float32) {
	if p.sendRate = math.MaxFloat32; perSecond > 0 {
		p.sendRate = perSecond / ticksPerSecond
	}
}

// Attach registers the publish phase with the engine.
func (p *Publisher) Attach(e interface{ AddPublish(tick.Batch) }) {
	for _, s := range p.steps() {
		e.AddPublish(s)
	}
}

func (p *Publisher) steps() []step {
	return []step{
		{"publish: scan", p.scan, func(_, i int) { p.groups[i].level.scan(p.groups[i].item) }, nil},
		{"publish: encode", p.collect, func(w, i int) { p.workers[w].encode(p.jobs[i]) }, p.forgetChanges},
		{"publish: send", p.prepare, p.send, nil},
		{"publish: finish", p.finish, nil, nil},
	}
}

// step is one stage of the phase. The next one starts when all items are done and plugins had a chance to change something.
type step struct {
	name  string
	items func(*tick.Tick) int
	run   func(worker, item int)
	done  func() // before plugins have that chance, or nil
}

func (s step) Name() string                       { return s.name }
func (s step) Items(t *tick.Tick) int             { return s.items(t) }
func (s step) Run(_ *tick.Tick, worker, item int) { s.run(worker, item) }
func (s step) Settle(*tick.Tick) {
	if s.done != nil {
		s.done()
	}
}

func (p *Publisher) scan(t *tick.Tick) int {
	p.now = t.Number
	for _, l := range t.Levels {
		if l != nil {
			p.levelOf(l)
		}
	}
	for _, v := range p.viewers {
		v.follow()
	}
	p.groups = p.groups[:0]
	for _, l := range p.open {
		for i := range l.search() {
			p.groups = append(p.groups, group{l, i})
		}
	}
	return len(p.groups)
}

func (p *Publisher) collect(*tick.Tick) int {
	p.jobs = p.jobs[:0]
	for _, l := range p.open {
		l.collect(p)
		p.jobs = append(p.jobs, l.work...)
	}
	return len(p.jobs)
}

// forgetChanges is for changed blocks that are in frames by now. Those that plugins change from here on belong to the next tick.
func (p *Publisher) forgetChanges() {
	for _, l := range p.open {
		if l.changes != nil {
			l.changes.ClearChanges()
		}
	}
}

const viewersPerItem = 8

func (p *Publisher) prepare(*tick.Tick) int {
	for _, v := range p.viewers { // not before, because calls of plugins come between the steps, too
		if l := v.level; l != nil {
			l.review = l.review || v.turned || v.before != v.area
			l.rising = l.rising || v.y != v.body.Body.Pos.Y
		}
	}
	for _, l := range p.open {
		l.index()
	}
	for _, v := range p.viewers {
		if v.level != nil {
			v.seen = v.seen.grown(len(v.level.bySlot))
			v.trusted = (v.missing > 0 || v.again > 0) && p.trusts(v)
		}
	}
	for i := range p.workers {
		p.workers[i].encoded = 0
	}
	p.refresh()
	p.signal()
	p.handedOut = p.unsharedBefore + uint64(len(p.shared))
	return min(len(p.moved), 1) + p.viewerItems()
}

func (p *Publisher) viewerItems() int { return (len(p.viewers) + viewersPerItem - 1) / viewersPerItem }

// send serves some viewers. It begins with others in every tick, so that all get their share of the chunks a tick has time for.
// The first item, which may take long, is the chunks for those who have moved. Nothing else in this phase has to do with who asks for what.
func (p *Publisher) send(worker, item int) {
	if len(p.moved) > 0 {
		if item == 0 {
			for _, v := range p.moved {
				if v.level != nil && v.centered { // or a plugin has taken it away since
					v.load()
				}
			}
			return
		}
		item--
	}
	w := &p.workers[worker]
	first := (item + int(p.now)) % p.viewerItems() * viewersPerItem
	for _, v := range p.viewers[first:min(first+viewersPerItem, len(p.viewers))] {
		v.catchUp()
		w.serve(v)
		w.links = append(w.links, v.link)
	}
	p.network.Flush(worker, w.links)
	clear(w.links)
	w.links = w.links[:0]
}

func (p *Publisher) finish(*tick.Tick) int {
	p.network.Dispatch()
	p.unshare()
	clear(p.moved)
	p.moved = p.moved[:0]
	for i := range p.workers {
		w := &p.workers[i]
		for _, t := range w.made {
			t.spawn.Swap(nil).Release()
		}
		clear(w.made)
		w.made = w.made[:0]
		p.cached = append(p.cached, w.cached...)
		clear(w.cached)
		w.cached = w.cached[:0]
		p.cachedBytes += w.bytes
		w.bytes = 0
	}
	for _, l := range p.open {
		l.finish(p)
	}
	p.sweep()
	return 0
}

const (
	cacheLimit   = 64 << 20
	cacheTicks   = 30 * ticksPerSecond // without a new viewer
	sweptPerTick = 256
)

// sweep drops chunk frames that nobody asked for lately, and any when there are too many.
func (p *Publisher) sweep() {
	for range min(sweptPerTick, len(p.cached)) {
		p.hand = p.hand % len(p.cached)
		c := p.cached[p.hand]
		if c.chunk.frame != nil {
			if p.now-c.chunk.used < cacheTicks && p.cachedBytes <= cacheLimit {
				p.hand++
				continue
			}
			p.evict(c)
		}
		c.chunk.kept = false
		last := len(p.cached) - 1
		p.cached[p.hand] = p.cached[last]
		p.cached[last] = nil
		if p.cached = p.cached[:last]; last == 0 {
			return
		}
	}
}

func (p *Publisher) evict(c *cell) {
	if f := c.chunk.frame; f != nil {
		p.cachedBytes -= int64(cap(f.B))
		f.Release()
		c.chunk.frame = nil
	}
}

// report logs what could not be encoded, at most once per second.
func (p *Publisher) report(err error) {
	last := p.reported.Load()
	if last != 0 && p.now+1-last < ticksPerSecond || !p.reported.CompareAndSwap(last, p.now+1) {
		p.suppressed.Add(1)
		return
	}
	p.log.Errorf("Something could not be sent to the players: %v (%d more were not logged)", err, p.suppressed.Swap(0))
}

func (p *Publisher) levelOf(l *tick.Level) *level {
	for int(l.Index) >= len(p.levels) {
		p.levels = append(p.levels, nil)
	}
	if p.levels[l.Index] == nil {
		lv := newLevel(l)
		lv.veil = p.veilOf(l)
		p.levels[l.Index], p.open, p.byDim[l.Dim.Key] = lv, append(p.open, lv), lv
	}
	return p.levels[l.Index]
}

// RemoveLevel forgets a level that no viewer is in and whose chunks are gone.
func (p *Publisher) RemoveLevel(l *tick.Level) {
	if int(l.Index) >= len(p.levels) || p.levels[l.Index] == nil {
		return
	}
	lv := p.levels[l.Index]
	p.levels[l.Index], p.open = nil, slices.DeleteFunc(p.open, func(o *level) bool { return o == lv })
	if p.byDim[l.Dim.Key] == lv {
		delete(p.byDim, l.Dim.Key)
	}
}

func (p *Publisher) reach(l *tick.Level, id registry.ID) int32 {
	if p.reachOf != nil {
		return p.reachOf(l, id)
	}
	return p.data.Entities[id].TrackRange
}

func (p *Publisher) interval(id registry.ID) uint64 {
	return uint64(max(1, p.data.Entities[id].Interval))
}

func (p *Publisher) orderOf(radius int32) []geom.ChunkPos {
	if p.orders[radius] == nil {
		p.orders[radius] = inOrder(radius)
	}
	return p.orders[radius]
}

// Add makes a viewer of a client in the play state. It sees nothing until it enters a level.
func (p *Publisher) Add(link port.Link, body *entity.Entity, view int32) *Viewer {
	v := &Viewer{p: p, link: link, body: body, rate: firstRate, openLimit: 1, acknowledge: noAck, index: len(p.viewers), heard: p.unsharedBefore + uint64(len(p.shared))}
	v.SetView(view)
	v.sent, v.old = newChunkSet(minView), newChunkSet(minView)
	p.viewers = append(p.viewers, v)
	p.bodies[body.ID] = v
	p.watch(v)
	return v
}

// Remove forgets a viewer without telling its client.
func (p *Publisher) Remove(v *Viewer) {
	if v.index < 0 {
		return
	}
	v.catchUp()
	p.unwatch(v)
	for id := range v.hidden {
		p.unhide(id)
	}
	if v.level != nil {
		v.detach()
	}
	p.chunks.Forget(v.link.ID())
	last := len(p.viewers) - 1
	p.viewers[v.index] = p.viewers[last]
	p.viewers[v.index].reindex(v.index)
	p.viewers[last] = nil
	p.viewers = p.viewers[:last]
	v.index = -1
	if p.bodies[v.body.ID] == v {
		delete(p.bodies, v.body.ID)
	}
}

func (p *Publisher) unhide(id entity.UUID) {
	if p.hidden[id]--; p.hidden[id] == 0 {
		delete(p.hidden, id)
	}
}

// Hidden reports whether anybody hides an entity.
func (p *Publisher) Hidden(id entity.UUID) bool { return p.hidden[id] > 0 }

// Everyone sends m to all viewers.
func (p *Publisher) Everyone(m out.Message) { p.share(shared{frame: p.Frame(m)}) }

// Everywhere sends m to all viewers in a level.
func (p *Publisher) Everywhere(l *tick.Level, m out.Message) {
	p.share(shared{frame: p.Frame(m), to: inLevel, level: p.levelOf(l)})
}

// Flush sends what is queued on a link that is not served any more.
func (p *Publisher) Flush(link port.Link) {
	p.network.Flush(0, []port.Link{link})
	p.network.Dispatch()
}

// Frame encodes a message that the caller queues on several links and then releases. It is nil when the message cannot be encoded
// or the version does not have it.
func (p *Publisher) Frame(m out.Message) *buf.Frame {
	f := p.workers[0].share(m)
	if f != nil && len(f.B) == 0 {
		f.Release()
		return nil
	}
	return f
}

// FrameOn is Frame for one of the workers of the publish phase.
func (p *Publisher) FrameOn(worker int, m out.Message) *buf.Frame { return p.workers[worker].share(m) }

// Watchers calls f with the bodies of all viewers whose clients know e.
func (p *Publisher) Watchers(e *entity.Entity, f func(entity.ID)) {
	l := p.byDim[e.Dim]
	if l == nil {
		return
	}
	t := l.entities[e.ID]
	if t == nil || t.cell == nil || t.cell.watchers == 0 {
		return
	}
	t.watchers.each(p, func(v *Viewer) { f(v.body.ID) })
}

// Entity sends m with the next publish to everyone who sees e, and to the player whose body e is if self is set.
func (p *Publisher) Entity(e *entity.Entity, m out.Message, self bool) {
	var t *tracked
	if l := p.byDim[e.Dim]; l != nil {
		if t = l.entities[e.ID]; t == nil && l.cells[e.Body.Pos.Chunk()] != nil && l.Ents.ByID(e.ID) == e {
			if t = l.track(p, e); t != nil {
				l.early = append(l.early, t)
			}
		}
	}
	w := &p.workers[0]
	switch v := p.bodies[e.ID]; {
	case t != nil && self:
		t.all = w.append(t.all, m)
	case t != nil:
		t.others = w.append(t.others, m)
	case self && v != nil:
		v.Send(m)
	}
}

// Renew makes all clients that show e take it away. With the next publish they get it again.
func (p *Publisher) Renew(l *tick.Level, e *entity.Entity) {
	at, gone := p.levelOf(l), out.RemoveEntities{IDs: []int32{int32(e.ID)}}
	t := at.entities[e.ID]
	if t == nil || t.cell == nil {
		return
	}
	t.watchers.each(p, func(v *Viewer) {
		v.seen.remove(t.slot)
		v.turned = true
		v.Send(&gone)
	})
	t.watchers.words = t.watchers.words[:0]
}

// Push sends the position and speed of e with the next publish, instead of at the usual interval of its type.
func (p *Publisher) Push(e *entity.Entity) {
	if l := p.byDim[e.Dim]; l != nil {
		if t := l.entities[e.ID]; t != nil {
			t.motion.urgent = true
		}
	}
}

// Chunk sends m with the next publish to everyone who has the chunk already.
func (p *Publisher) Chunk(l *tick.Level, at geom.ChunkPos, m out.Message) {
	lv := p.levelOf(l)
	if c := lv.cells[at]; c != nil {
		if b, ok := m.(*out.BlockEntityData); ok {
			if col := l.Blocks.Column(at); c.mask != nil && c.mask.has(b.Pos) || col != nil && col.Changed(b.Pos) {
				return // it comes with the block
			}
		}
		if len(c.events) == 0 {
			lv.loud = append(lv.loud, c)
		}
		c.events = p.workers[0].append(c.events, m)
	}
}

// Hush leaves a block out of the changes of this tick, for clients that find out by themselves what it is now. They hear of its next change,
// and whoever gets the chunk now gets the block as it is.
func (p *Publisher) Hush(l *tick.Level, at geom.BlockPos) {
	lv := p.levelOf(l)
	if s, ok := l.Blocks.Get(at); ok && lv.viewers > 0 {
		lv.hushed = append(lv.hushed, hush{at, s})
	}
}

// Nearby sends m with the next publish to all players within radius blocks, except the one whose body is given. An event of a
// block arrives before the blocks that it changes, because clients play it with what they still have.
func (p *Publisher) Nearby(l *tick.Level, at geom.Vec3, radius float64, except entity.ID, m out.Message) {
	lv := p.levelOf(l)
	if lv.viewers == 0 {
		return
	}
	q := &lv.queued
	from := len(q.sounds)
	q.sounds = p.workers[0].append(q.sounds, m)
	n := nearby{at, radius * radius, except, from, len(q.sounds)}
	switch m.(type) {
	case *out.BlockEvent, *out.BlockChange:
		q.ahead = append(q.ahead, n)
	default:
		q.nearby = append(q.nearby, n)
	}
}

// clientData returns what clients see of a block entity.
func clientData(b *world.BlockEntity) *nbt.Compound {
	if d, ok := b.Data.(interface{ ClientData() *nbt.Compound }); ok {
		return d.ClientData()
	}
	return nil
}
