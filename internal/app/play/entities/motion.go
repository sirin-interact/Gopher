package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/play/places"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// actor is the logic of an entity that moves by itself. act runs on a worker while the world is frozen. It works out
// e.Next and its own next state, which only it may write, and appends what else it wants to happen.
type actor interface {
	act(w *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent
	// settle makes the next state the current one. It runs when the move of the entity takes effect.
	settle(s *Entities, e *entity.Entity)
}

// worker holds the buffers of one goroutine.
type worker struct {
	s      *Entities
	room   *room
	space  *entity.Space
	lucid  lucid
	paths  *path.Finder
	who    path.Walker
	tolls  path.Costs // of a being for which somebody else decides
	now    thought
	guards []geom.Vec3 // players who keep what is in the region at hand awake
	near   []human     // players around that region
	wide   struct {    // those up to wideSight away, as soon as somebody asks
		region tick.RegionKey
		near   []human
		ready  bool
	}
	orbs struct {
		chunk geom.ChunkPos
		near  []human
		ready bool
	}
	every  bool           // near is not known
	trial  bool           // it looks for a place near a trial spawner
	said   sayings        // what holds in all of that region
	tired  [][Herds]int32 // that wanted to wake up in this tick, by level index
	bumped bool           // a vehicle has a collision to report after the workers finish
	sprung bool           // the being at hand has bounced on the shelf mushroom at spring
	spring geom.BlockPos

	places []places.Place   // that somebody looks at
	blocks world.BlockIndex // chests and bells
	spare  []geom.BlockPos  // the room of a way that nobody goes
	gone   []geom.BlockPos  // the way that somebody has just gone to its end

	around, close []flock // players near the region and the chunk where beings appear
	homes         []tenant
	biomes        struct { // of the chunks around the regions, as BiomeBits
		known bool
		list  [(1<<patchShift + 2*strays) * (1<<patchShift + 2*strays)]uint64
	}
	lands struct { // around the chunk
		first geom.ChunkPos
		list  [(2*strays + 1) * (2*strays + 1)]land
		other land
	}

	day    uint64   // the tick in which it worked the last time
	turns  int32    // of the beings at hand, a chunk or a part of a full one, that look for a way
	toll   int32    // places that the last one of them looked at
	looked int      // paths.Looked when they began
	_      [64]byte // keeps the workers out of each other's cache lines
}

type motion struct{ s *Entities }

func (motion) Name() string { return "entities" }

func (m motion) Regions(_ *tick.Tick, dst []tick.RegionKey) []tick.RegionKey {
	m.s.shareOut()
	m.s.drowse()
	m.s.followPlaces()
	for _, r := range m.s.rooms {
		if r == nil {
			continue
		}
		m.s.look(r)
		r.ents.Arrange()
		for p := range r.ents.Chunks() {
			k := tick.RegionKey{Dim: r.Index, X: p.X >> tick.RegionShift, Z: p.Z >> tick.RegionShift}
			if n := len(dst); n == 0 || dst[n-1] != k {
				dst = append(dst, k)
			}
		}
	}
	return dst
}

func (m motion) Compute(_ *tick.Tick, n int, k tick.RegionKey, chunks []geom.ChunkPos, dst []tick.Intent) []tick.Intent {
	w, r := &m.s.workers[n], m.s.rooms[k.Dim]
	w.enter(m.s, r)
	w.gather(k)
	for _, p := range chunks {
		list := r.ents.InChunk(p)
		if len(list) == 0 || !m.s.active(r, p) {
			continue
		}
		for from := 0; from < len(list); from += partSize {
			dst = m.part(w, r, list, from, dst)
		}
	}
	return dst
}

// partSize is how many beings of a chunk one worker moves at a time when the chunk is so full that several share it. Each
// part looks for ways on its own account, as if it were a chunk, so that it comes out the same whether the chunk was
// shared or not. What all beings together may look at in a tick still limits a crowd.
const partSize = 32

func partsOf(beings int) int { return (beings + partSize - 1) / partSize }

// Parts lets the workers share a chunk with a crowd in it, as a farm has.
func (m motion) Parts(_ *tick.Tick, k tick.RegionKey, p geom.ChunkPos) int {
	return partsOf(len(m.s.rooms[k.Dim].ents.InChunk(p)))
}

func (m motion) ComputePart(_ *tick.Tick, n int, k tick.RegionKey, p geom.ChunkPos, part int, dst []tick.Intent) []tick.Intent {
	w, r := &m.s.workers[n], m.s.rooms[k.Dim]
	list := r.ents.InChunk(p)
	if part*partSize >= len(list) || !m.s.active(r, p) {
		return dst
	}
	w.enter(m.s, r)
	w.gather(k)
	return m.part(w, r, list, part*partSize, dst)
}

// part moves the beings of a chunk from one of them on that belong to the same part.
func (m motion) part(w *worker, r *room, list []*entity.Entity, from int, dst []tick.Intent) []tick.Intent {
	some := list[from:min(from+partSize, len(list))]
	w.turns, w.looked = max(m.s.turns, queue(some)), w.paths.Looked
	for _, e := range some {
		if r.ages != nil && e.Age >= r.ages[e.Type] {
			dst = append(dst, removeLater(e.ID, Despawned))
			continue
		}
		before := len(dst)
		if a, ok := e.Logic.(actor); ok && !e.Still {
			w.sprung = false
			if dst = a.act(w, e, dst); w.sprung {
				dst = m.s.bounceLater(r, e, w.spring, dst)
			}
			// Neither metadata field is set on most living beings.
			fields := &m.s.known
			if int(fields.arrows) < len(e.Meta) && e.Meta[fields.arrows] != nil ||
				int(fields.stingers) < len(e.Meta) && e.Meta[fields.stingers] != nil {
				if l := LivingOf(e); l != nil && !l.Dead() {
					dst = m.s.pluckLater(r, e, l, dst)
				}
			}
		}
		// Those that move get older with it, and players in their own turn.
		if (before == len(dst) || dst[before].Kind != tick.MoveEntity) && !isPlayer(e) {
			e.Age++
		}
	}
	return dst
}

// A worker may run the two clocks on its own living being. Only the tick
// goroutine may change the counts or let a listener prevent an arrow falling.
func (s *Entities) pluckLater(r *room, e *entity.Entity, l *Living, dst []tick.Intent) []tick.Intent {
	arrows := falling(e, s.known.arrows, &l.ArrowCooldown)
	stingers := falling(e, s.known.stingers, &l.StingerCooldown)
	if arrows == 0 && stingers == 0 {
		return dst
	}
	return append(dst, tick.Intent{Kind: tick.Custom, Do: func(*tick.Tick) {
		if !s.in(r, e) || LivingOf(e) != l || l.Dead() {
			return
		}
		// A previous listener may have replaced either count or restarted its clock.
		if stingers > 0 && l.StingerCooldown <= 0 && e.Meta[s.known.stingers] == stingers {
			e.SetInt(s.known.stingers, stingers-1)
		}
		if arrows > 0 && l.ArrowCooldown <= 0 && e.Meta[s.known.arrows] == arrows {
			s.lodge(e, arrows-1, false)
		}
	}})
}

// enter makes a worker ready for a level.
func (w *worker) enter(s *Entities, r *room) {
	if w.space == nil {
		w.s, w.space, w.paths = s, s.shapes.Space(r.Blocks), s.terrain.Finder(r.Blocks, r.Dim.MinY)
	}
	if w.day != s.clock {
		w.day = s.clock
		w.paths.Forget() // or it would hold on to chunks that are gone
	}
	w.room, w.space.Blocks, w.space.Beings, w.paths.Blocks, w.paths.Lowest, w.every = r, r.Blocks, r.ents, r.Blocks, r.Dim.MinY, true
	w.space.Border = &r.ends
}

func (s *Entities) active(r *room, p geom.ChunkPos) bool {
	if s.env.Active != nil && !s.env.Active(r.Level, p) {
		return false
	}
	c := r.Blocks.Column(p)
	return c != nil && c.Status == world.Full
}

// moved is the intent that every actor appends for each tick it lives.
func moved(e *entity.Entity) tick.Intent {
	return tick.Intent{Kind: tick.MoveEntity, Local: true, Entity: e.ID}
}

// The workers only check whether this particular move needs a listener. Commit checks again, in order:
// one listener can change what the next one would be asked, or take the being away altogether.
func (s *Entities) airChange(e *entity.Entity) *Mob {
	if s.hears&Breaths != 0 {
		if m := bodyOf(e); m != nil && m.Air != m.inhaled {
			return m
		}
	}
	return nil
}

func (s *Entities) hop(e *entity.Entity) *Mob {
	if s.hears&Hops != 0 {
		if m, ok := e.Logic.(*Mob); ok && m.hopped && (e.Next.Vel.Y > 0 || e.Next.Pos.Y > e.Body.Pos.Y) {
			return m
		}
	}
	return nil
}

func (s *Entities) asksMove(e *entity.Entity) bool {
	return s.hears&Moves != 0 && (e.Next.Pos != e.Body.Pos || e.Next.Rot != e.Body.Rot) && LivingOf(e) != nil && !isPlayer(e)
}

func (s *Entities) applyMove(_ *tick.Tick, l *tick.Level, in *tick.Intent) bool {
	e := l.Ents.ByID(in.Entity)
	if x := missileOf(e); x != nil && !x.told { // whoever hears it is not for workers
		return false
	}
	if s.feeling != nil && drops(e) || entity.ChunkAt(e.Body.Pos) != entity.ChunkAt(e.Next.Pos) {
		return false
	}
	if s.hears&(Moves|Breaths|Hops) != 0 && (s.airChange(e) != nil || s.hop(e) != nil || s.asksMove(e)) {
		return false
	}
	s.settle(e)
	s.rooms[l.Index].ents.Stir() // it has moved, and nobody has told the store where to
	return true
}

func (s *Entities) commitMove(_ *tick.Tick, l *tick.Level, in *tick.Intent) {
	e := l.Ents.ByID(in.Entity)
	if m := s.airChange(e); m != nil {
		air := m.Air
		m.Air = m.inhaled
		if s.setAir(e, &m.Living, air); !alive(e) || s.Level(e) != l {
			return
		}
	}
	if m := s.hop(e); m != nil {
		m.hopped = false
		if s.askHop(e); !alive(e) || s.Level(e) != l {
			return
		}
	}
	if s.asksMove(e) {
		if s.askMove(l, e); !alive(e) || s.Level(e) != l {
			return
		}
	}
	lands := drops(e)
	s.settle(e)
	if l.Ents.Moved(e); lands && s.feeling != nil && s.feeling.Listens(l) {
		s.treads(s.rooms[l.Index], e, noise.HitGround)
	}
	if x := missileOf(e); x != nil && !x.told {
		s.tellShot(e, x, s.shooterOf(e, x))
	}
}

func (s *Entities) settle(e *entity.Entity) {
	e.Body = e.Next
	e.Age++
	if a, ok := e.Logic.(actor); ok {
		a.settle(s, e)
	}
}

// commitRemoval takes an entity out of the world for the reason in the field for block states.
func (s *Entities) commitRemoval(_ *tick.Tick, l *tick.Level, in *tick.Intent) {
	e := l.Ents.ByID(in.Entity)
	if it, ok := e.Logic.(*Item); ok && it.age != ageless && it.age >= thingLife && it.Stack.Count > 0 && !s.env.Listener.Vanishing(e) {
		it.age, it.next.age = 0, 0
		return
	}
	if alive(e) {
		s.exitAs(e, entity.Removal(in.State&(1<<removalBits-1)), exits[in.State>>removalBits])
	}
}

// drift is the state of a loose thing that its motion changes.
type drift struct {
	grip   geom.Vec3 // of the blocks it was in, slows down the next move
	fallen float64
	fire   int32
	age    int32
}

const (
	thingDrag   = float32(0.98)
	buoyancy    = float64(float32(5e-4))
	floatSpeed  = float64(float32(0.06))
	waterDrag   = float64(float32(0.99))
	lavaDrag    = float64(float32(0.95))
	thingLife   = 6000 // ticks
	ageless     = -32768
	restingGap  = 4 // ticks between the moves of a thing that lies still
	restingPace = float64(float32(1e-5))
)

// fluidsAround updates how deep a thing is in fluids and lets the currents pull it.
func (w *worker) fluidsAround(b *entity.Body, eye float32) entity.Immersion {
	im := w.space.Immerse(b, eye)
	im.Push(&b.Vel, w.room.fastLava, false)
	return im
}

// travel moves b through the blocks, or straight on when it is stuck in one. It returns false when it cannot move yet.
func (w *worker) travel(b *entity.Body, d *drift, t *entity.Traits) (entity.Contact, bool) {
	return w.travelBy(b, b.Vel, d, t)
}

// travelBy is travel for a way that differs from the speed.
func (w *worker) travelBy(b *entity.Body, way geom.Vec3, d *drift, t *entity.Traits) (entity.Contact, bool) {
	c, ok := d.travel(w.space, b, way, t)
	if c.Sprung && w.s.resounds(w.room, c.Spring) {
		w.sprung, w.spring = true, c.Spring
	}
	return c, ok
}

func (d *drift) travel(sp *entity.Space, b *entity.Body, way geom.Vec3, t *entity.Traits) (entity.Contact, bool) {
	if d.grip.X*d.grip.X+d.grip.Y*d.grip.Y+d.grip.Z*d.grip.Z > 1e-7 {
		way = geom.Vec3{X: way.X * d.grip.X, Y: way.Y * d.grip.Y, Z: way.Z * d.grip.Z}
		b.Vel, d.grip = geom.Vec3{}, geom.Vec3{}
	}
	t.Fallen = d.fallen
	return sp.MoveBy(b, way, t)
}

// feel is Entities.feel for a thing that wanted to move with a speed and did.
func (w *worker) feel(e *entity.Entity, d *drift, speed geom.Vec3) felt {
	return w.feelFrom(e, d, e.Body.Pos, speed)
}

// feelFrom is feel for a thing that came from somewhere else than its last place.
func (w *worker) feelFrom(e *entity.Entity, d *drift, from, speed geom.Vec3) felt {
	b := &e.Next
	f := w.s.feel(w.space, newWay(b.Size, from, b.Pos, speed), d.fallen)
	if _, ok := e.Logic.(*Boat); ok {
		f.up.top, f.down.top = 0, 0 // see Boat.shaken
	}
	if f.sinks { // blocks hear only of what is still in them after the move
		b.Pos.Y = max(b.Pos.Y, float64(f.portal)-float64(b.Size.Height)+0.01)
	}
	f.brake(b)
	b.Vel.Y = f.carry(b.Vel.Y)
	return f
}

// weightless reports whether nothing pulls a thing down.
func (w *worker) weightless(e *entity.Entity) bool {
	on, _ := e.Meta[w.s.known.noGravity].(bool)
	return on
}

// brake slows down what slides along honey.
func (f *felt) brake(b *entity.Body) {
	if f.slides && !b.OnGround {
		b.Vel = entity.Slide(b.Vel)
	}
}

// harm appends the damage that blocks and fluids do to a thing in this tick and keeps its fire up to date.
func (w *worker) harm(e *entity.Entity, d *drift, im *entity.Immersion, f *felt, dst []tick.Intent) []tick.Intent {
	s := w.s
	d.grip = f.grip
	if f.noticed {
		l, id := w.room.Level, e.ID
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: func(*tick.Tick) { s.weighsOn(l, id) }})
	}
	if f.strung {
		dst = append(dst, w.flies(e, geom.Vec3{X: e.Next.Pos.X - e.Body.Pos.X, Z: e.Next.Pos.Z - e.Body.Pos.Z}))
	}
	dst = w.foams(f, dst)
	if f.caught || f.held {
		d.fallen = 0
	}
	d.fallen += max(e.Body.Pos.Y-e.Next.Pos.Y, 0)
	if e.Next.OnGround || f.wet {
		d.fallen = 0
	} else if im.Lava > 0 {
		d.fallen *= lavaCushion
	}
	dst = w.sear(e, d, f, dst)
	if f.wet {
		d.fire = 0
	}
	return dst
}

// sear appends the damage of the blocks that a thing was in, of which each hurts on its own, and sets it on fire.
func (w *worker) sear(e *entity.Entity, d *drift, f *felt, dst []tick.Intent) []tick.Intent {
	if f.lavas > 0 {
		d.fire = max(d.fire, lavaFire)
	}
	if f.flames > 0 {
		d.fire = max(d.fire, flameFire)
	}
	for _, by := range [...]struct {
		damage key.Key
		amount float32
		blocks int
	}{{inLava, lavaDamage, f.lavas}, {inFire, f.flame, f.flames}, {cactus, f.spines, f.prickles}} {
		if by.blocks == 0 {
			continue
		}
		hit := hurtLater(e.ID, w.s.Damage(by.damage).Type, by.amount)
		switch by.damage {
		case cactus:
			hit = touchedLater(e.ID, w.s.Damage(by.damage).Type, by.amount, f.spine)
		case inFire:
			hit = touchedLater(e.ID, w.s.Damage(by.damage).Type, by.amount, f.fire)
		case inLava:
			hit = touchedLater(e.ID, w.s.Damage(by.damage).Type, by.amount, f.lava)
		}
		if !isVessel(e) {
			hit.Amount = float64(by.amount * float32(by.blocks))
			dst = append(dst, hit)
			continue
		}
		for range by.blocks {
			dst = append(dst, hit)
		}
	}
	return dst
}

// smoulder is what fire did to a thing since the last tick.
func (w *worker) smoulder(e *entity.Entity, d *drift, im *entity.Immersion, dst []tick.Intent) []tick.Intent {
	if d.fire <= 0 {
		return dst
	}
	if d.fire%burnEvery == 0 && im.Lava <= 0 {
		dst = append(dst, hurtLater(e.ID, w.s.Damage(onFire).Type, 1))
	}
	d.fire--
	return dst
}

func (d *drift) grow(e *entity.Entity, dst []tick.Intent) []tick.Intent {
	return d.growTo(thingLife, e, dst)
}

// growTo makes a thing one tick older and ends it when its time has come.
func (d *drift) growTo(life int32, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	if d.age != ageless {
		d.age++
	}
	if d.age >= life {
		dst = append(dst, removeLater(e.ID, Despawned))
	}
	return dst
}

func overlay(v geom.Vec3, x, y, z float64) geom.Vec3 {
	return geom.Vec3{X: v.X * x, Y: v.Y * y, Z: v.Z * z}
}

// escape points a thing that is stuck in a block to the nearest way out.
func (w *worker) escape(e *entity.Entity, b *entity.Body) {
	box := b.Box()
	at := geom.Vec3{X: b.Pos.X, Y: (box.Min.Y + box.Max.Y) / 2, Z: b.Pos.Z}
	p := blockAt(at)
	in := geom.Vec3{X: at.X - float64(p.X), Y: at.Y - float64(p.Y), Z: at.Z - float64(p.Z)}
	best, way := math.Inf(1), geom.Up
	for _, side := range [...]struct {
		face geom.Face
		next geom.BlockPos
		gap  float64
	}{
		{geom.North, geom.BlockPos{X: p.X, Y: p.Y, Z: p.Z - 1}, in.Z},
		{geom.South, geom.BlockPos{X: p.X, Y: p.Y, Z: p.Z + 1}, 1 - in.Z},
		{geom.West, geom.BlockPos{X: p.X - 1, Y: p.Y, Z: p.Z}, in.X},
		{geom.East, geom.BlockPos{X: p.X + 1, Y: p.Y, Z: p.Z}, 1 - in.X},
		{geom.Up, geom.BlockPos{X: p.X, Y: p.Y + 1, Z: p.Z}, 1 - in.Y},
	} {
		if side.gap < best && !w.space.Solid(side.next) {
			best, way = side.gap, side.face
		}
	}
	speed := float64(roll(e, 0)*0.2 + 0.1)
	b.Vel = overlay(b.Vel, 0.75, 0.75, 0.75)
	switch way {
	case geom.North:
		b.Vel.Z = -speed
	case geom.South:
		b.Vel.Z = speed
	case geom.West:
		b.Vel.X = -speed
	case geom.East:
		b.Vel.X = speed
	default:
		b.Vel.Y = speed
	}
}

// roll returns a number from 0 to 1 that depends on the entity and its age only, so that it is the same on any worker.
func roll(e *entity.Entity, n uint64) float32 {
	x := uint64(uint32(e.ID))<<32 | uint64(uint32(e.Age))
	x = (x ^ n*0x9E3779B97F4A7C15) + 0x9E3779B97F4A7C15
	x = (x ^ x>>30) * 0xBF58476D1CE4E5B9
	x = (x ^ x>>27) * 0x94D049BB133111EB
	return float32((x^x>>31)>>40) / (1 << 24)
}
