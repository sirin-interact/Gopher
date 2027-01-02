package chunks

import (
	"cmp"
	"crypto/sha256"
	"slices"
	"time"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

type state uint8

const (
	vacant state = iota
	loading
	loaded
	leaving // out of the world, but its newest image is not on disk yet
	failed
)

// chunk is a place that somebody asked for.
type chunk struct {
	pos      geom.ChunkPos
	state    state
	active   bool
	works    bool  // its blocks run, those of an active one do as well
	near     uint8 // finished chunks in the 3x3 around it, valid while it is loaded
	mobs     bool  // its file holds entities
	stale    bool  // it is in Service.stale, unless it was saved since then
	raw      bool  // its generator has left something to do
	reported bool  // a failure is in the log
	loads    int32 // holders
	creators int32 // holders that want it generated if need be
	ticks    int32
	ring     int32  // holders of its blocks
	index    int    // in level.loaded
	leaves   uint64 // tick at which it goes if nobody has come back
	column   *world.Column
	request  *request
	last     *write            // its newest image, until it is on disk
	herd     [sha256.Size]byte // stands for the entities in its file or on their way there, all zero while nobody knows
	waiting  []waiter
}

type waiter struct {
	create bool
	done   func(error)
}

type region struct {
	key    tick.RegionKey
	chunks int
	index  int
}

// Ticket keeps the chunks around a place loaded, and those closer to it running.
type Ticket struct {
	s     *Service
	level *level
	area
	waits   []*chunk      // those of its chunks that were not loaded when it moved last
	modest  bool          // it only loads what is there already
	metered bool          // it is for a player, who gets only so many new chunks in a second
	paid    time.Duration // when the next one may be made, belongs to the loader
}

type area struct {
	at             geom.ChunkPos
	radius, active int32
}

// works is how far away blocks run: one chunk farther than everything else.
func (a area) works() int32 {
	if a.active < 0 {
		return -1
	}
	return a.active + 1
}

func within(p, at geom.ChunkPos, radius int32) bool {
	x, z := int(p.X-at.X), int(p.Z-at.Z)
	return max(x, -x, z, -z) <= int(radius)
}

// around calls f for the chunks at most radius away, the closest first, with their squared distance.
func around(at geom.ChunkPos, radius int32, f func(p geom.ChunkPos, rank int)) {
	if radius >= 0 {
		f(at, 0)
	}
	for d := int32(1); d <= radius; d++ {
		for i := -d; i < d; i++ {
			rank := int(d*d + i*i)
			f(geom.ChunkPos{X: at.X + i, Z: at.Z - d}, rank)
			f(geom.ChunkPos{X: at.X + d, Z: at.Z + i}, rank)
			f(geom.ChunkPos{X: at.X - i, Z: at.Z + d}, rank)
			f(geom.ChunkPos{X: at.X - d, Z: at.Z - i}, rank)
		}
	}
}

// outside calls f for the chunks at most radius away from at, but not for those at most except away from old. It looks at no others, so
// a step costs as much as the chunks that come and go.
func outside(at geom.ChunkPos, radius int32, old geom.ChunkPos, except int32, f func(p geom.ChunkPos)) {
	r, e, middleX, middleZ := int(radius), int(except), int(old.X-at.X), int(old.Z-at.Z)
	for z := -r; z <= r; z++ {
		left, right := -r, -r // what lies between is left out
		if middleZ-e <= z && z <= middleZ+e {
			left, right = min(max(middleX-e, -r), r+1), min(max(middleX+e+1, -r), r+1)
		}
		for x := -r; x < left; x++ {
			f(geom.ChunkPos{X: at.X + int32(x), Z: at.Z + int32(z)})
		}
		for x := right; x <= r; x++ {
			f(geom.ChunkPos{X: at.X + int32(x), Z: at.Z + int32(z)})
		}
	}
}

// Ticket loads the chunks up to radius away. Those up to active away run, and the blocks of those around them; -1 means none. What
// runs needs its neighbours, so radius is at least active+2 then.
func (s *Service) Ticket(l *tick.Level, at geom.ChunkPos, radius, active int) *Ticket {
	t := &Ticket{s: s, level: s.of(l), area: area{at: at, radius: -1, active: -1}}
	t.Resize(radius, active)
	return t
}

// Move costs little when the new place is close to the old one.
func (t *Ticket) Move(at geom.ChunkPos) {
	if at != t.at {
		t.set(area{at, t.radius, t.active})
	}
}

func (t *Ticket) Resize(radius, active int) {
	t.set(area{t.at, int32(radius), int32(active)})
}

// Release lets go of all chunks. The ticket may be used again.
func (t *Ticket) Release() { t.set(area{t.at, -1, -1}) }

func (t *Ticket) set(now area) {
	was, s, lv, create := t.area, t.s, t.level, !t.modest
	if now.active >= 0 {
		now.radius = max(now.radius, now.works()+1)
	}
	if t.area = now; lv.closed.Load() {
		return
	}
	t.waits = slices.DeleteFunc(t.waits, func(c *chunk) bool { return c.state == loaded || !within(c.pos, now.at, now.radius) })
	outside(now.at, now.radius, was.at, was.radius, func(p geom.ChunkPos) {
		c := lv.get(p)
		s.hold(lv, c, create)
		if c.state != loaded {
			t.waits = append(t.waits, c)
		}
	})
	count := func(at, old area, by int32) {
		outside(at.at, at.works(), old.at, old.works(), func(p geom.ChunkPos) {
			c := lv.chunks[p]
			c.ring += by
			lv.refresh(c)
		})
		outside(at.at, at.active, old.at, old.active, func(p geom.ChunkPos) {
			c := lv.chunks[p]
			c.ticks += by
			lv.refresh(c)
		})
	}
	count(now, was, 1)
	count(was, now, -1)
	var idle []*request
	outside(was.at, was.radius, now.at, now.radius, func(p geom.ChunkPos) {
		if c := lv.chunks[p]; s.leave(lv, c, create) {
			idle = append(idle, c.request)
		}
	})
	if len(t.waits)+len(idle) > 0 {
		for _, r := range s.loads.follow(t, idle) {
			s.forget(r)
		}
	}
}

// Viewers holds a ticket for every player.
type Viewers struct {
	s          *Service
	simulation func(*tick.Level) int
	tickets    map[uint32]*Ticket
}

// Viewers returns a set of tickets whose chunks run up to the simulation distance of their level, unless a viewer has its own.
func (s *Service) Viewers(simulation func(*tick.Level) int) *Viewers {
	v := &Viewers{s: s, simulation: simulation, tickets: map[uint32]*Ticket{}}
	s.viewers = append(s.viewers, v)
	return v
}

// View replaces what a player asked for before. It never adds or removes chunks at once. With makes unset only those come that
// have been made before. Who sees only a few still keeps as many running.
func (v *Viewers) View(viewer uint32, l *tick.Level, center geom.ChunkPos, radius, alive int32, makes bool) {
	old, active := v.tickets[viewer], cmp.Or(int(alive), v.simulation(l))
	v.s.sight.asked = max(v.s.sight.asked, radius, int32(active))
	if most := v.s.sight.most; most > 0 {
		radius, active = min(radius, most), min(active, int(most))
	}
	if old != nil && old.level.Level == l && old.modest != makes {
		old.set(area{center, radius, int32(active)})
		v.s.land(old)
		return
	}
	t := &Ticket{s: v.s, level: v.s.of(l), area: area{at: center, radius: -1, active: -1}, metered: true, modest: !makes}
	t.Resize(int(radius), active)
	v.tickets[viewer] = t
	if old != nil {
		old.Release()
	}
	v.s.land(t)
}

func (v *Viewers) Forget(viewer uint32) {
	if t := v.tickets[viewer]; t != nil {
		t.Release()
		delete(v.tickets, viewer)
	}
}

func (lv *level) get(p geom.ChunkPos) *chunk {
	c := lv.chunks[p]
	if c == nil {
		c = &chunk{pos: p}
		lv.chunks[p] = c
	}
	return c
}

// hold counts another holder. It reports whether the chunk has a request, which the loader has to hear about.
func (s *Service) hold(lv *level, c *chunk, create bool) bool {
	c.loads++
	if create {
		c.creators++
	}
	switch c.state {
	case vacant:
		s.ask(lv, c)
	case leaving:
		s.writes.hasten(c.last, usual)
	case failed:
		if create && c.creators == 1 { // it may have failed only because nobody wanted it made
			s.ask(lv, c)
		}
	}
	return c.state == loading
}

func (s *Service) release(lv *level, c *chunk, create bool) {
	if s.leave(lv, c, create) && s.loads.drop(c.request) {
		s.forget(c.request)
	}
}

// leave counts a holder out. It reports whether the chunk has a request that nobody needs any more.
func (s *Service) leave(lv *level, c *chunk, create bool) bool {
	c.loads--
	if create {
		c.creators--
	}
	if c.loads > 0 {
		return false
	}
	switch c.state {
	case vacant, failed:
		delete(lv.chunks, c.pos)
	case loaded:
		s.linger(lv, c)
	}
	return c.state == loading
}

// forget follows the loader, which has dropped a request.
func (s *Service) forget(r *request) {
	s.loading--
	delete(r.level.chunks, r.chunk.pos)
}

// refresh starts or stops a chunk whose tickets or neighbours have changed.
func (lv *level) refresh(c *chunk) {
	c.works = c.ring > 0 && c.near == 9 && c.state == loaded
	active := c.works && c.ticks > 0
	if active == c.active {
		return
	}
	c.active, c.column.Awake = active, active
	k := tick.RegionKey{Dim: lv.Index, X: c.pos.X >> tick.RegionShift, Z: c.pos.Z >> tick.RegionShift}
	r := lv.regions[k]
	if active {
		if r == nil {
			r = &region{key: k, index: len(lv.busy)}
			lv.regions[k] = r
			lv.busy = append(lv.busy, r)
		}
		r.chunks++
		return
	}
	if r.chunks--; r.chunks == 0 {
		delete(lv.regions, k)
		last := lv.busy[len(lv.busy)-1]
		lv.busy[r.index], last.index = last, r.index
		lv.busy[len(lv.busy)-1] = nil
		lv.busy = lv.busy[:len(lv.busy)-1]
	}
}

// settle counts c in or out for the chunks around it, itself included.
func (lv *level) settle(c *chunk, in bool) {
	if c.column.Status != world.Full {
		return
	}
	around(c.pos, 1, func(p geom.ChunkPos, _ int) {
		n := lv.chunks[p]
		if n == nil || n.state != loaded || n.column.Status != world.Full {
			return
		}
		if !in {
			n.near--
		} else {
			n.near++
			if n != c {
				c.near++
			}
		}
		lv.refresh(n)
	})
	lv.refresh(c)
}

// Active reports whether the blocks and entities of a chunk run: a ticket wants it, and all chunks around it are loaded.
// Workers may call it.
func (s *Service) Active(l *tick.Level, p geom.ChunkPos) bool {
	lv := s.of(l)
	c := lv.chunks[p]
	return c != nil && c.active && !lv.resting
}

// Works is Active for the blocks alone: for their scheduled ticks and events and for block entities.
func (s *Service) Works(l *tick.Level, p geom.ChunkPos) bool {
	lv := s.of(l)
	c := lv.chunks[p]
	return c != nil && c.works && !lv.resting
}

// Rest lets the blocks and entities of a whole level stand still, or go on.
func (s *Service) Rest(l *tick.Level, on bool) { s.of(l).resting = on }

// SetMakeRate changes how many new chunks one player gets in a second at most, 0 for no limit.
func (s *Service) SetMakeRate(perSecond float64) { s.loads.setPace(perSecond) }

// Regions appends the regions with active chunks, in no particular order.
func (s *Service) Regions(l *tick.Level, dst []tick.RegionKey) []tick.RegionKey {
	if s.of(l).resting {
		return dst
	}
	for _, r := range s.of(l).busy {
		dst = append(dst, r.key)
	}
	return dst
}
