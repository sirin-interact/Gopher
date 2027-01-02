package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Mob is the logic of a being that is no player. While the world is frozen others may read its exported fields. The rest
// is its own: its act changes it on a worker, the tick goroutine at any other time.
type Mob struct {
	Living
	inhaled  int32      // air before the present move
	Growth   int32      // ticks until a baby has grown up below 0, until it can breed again above 0
	Love     int32      // ticks in which it looks for a partner
	fed      entity.ID  // who has made it look for a partner
	thriving int32      // ticks in which it still shows that a meal did it good
	dusted   int32      // and that a golden dandelion stopped its growth, or let it go on
	meal     item.Stack // that was used for it
	Stays    bool       // never vanishes by itself
	Still    bool       // has no will of its own
	Dull     bool       // does nothing by itself, but moves when something else moves it
	wild     bool       // it appeared by itself
	shaded   bool       // the sun does it no harm
	Nature   nature     // what only its species has, such as *Sheep, or nil

	InPeace entity.Verdict // whether it vanishes in peaceful worlds

	Calm geom.Vec3 // its speed before the entities of this tick did anything, noted for those that somebody else moves

	Parts []geom.AABB // can be hit instead of its whole body, nil for the usual
	limb  int         // one more than the part that is hurt right now, 0 for none

	kind     *species // nil for beings that only stand there
	bag      Hold     // what it carries, once somebody has asked for it
	reins    reins
	dash     dash
	awake    uint64 // tick until which it does not doze
	swung    uint64 // tick from which on others see it swing again
	mind     mind
	eyes     float32 // height above its feet
	powers   powers
	rest     rest
	ground   entity.Contact // of the last move
	grip     geom.Vec3      // of the blocks it was in
	jumpNext bool           // the next active turn consumes a plugin request
	hopped   bool           // from the ground, and nobody has been asked yet
	strode   gait           // how it wanted to move in the last tick
	went     float64        // steps since the last one that was heard
	dry      bool           // it was out of the water in the last tick
	dives    float32        // how loud its last move is if it has ended in water
	clings   bool           // to a wall
	grasped  int32          // age at which it began to use what it holds
	seated   int32          // age until which it stays down because somebody wants that
	deeds    []deed
	work     func(*tick.Tick) // carries out the deeds
}

// powers are the attributes that every tick needs, for one state of all attributes.
type powers struct {
	known                                 bool
	rev                                   uint32
	gravity, step, speed, sight, airspeed float64
	losses                                losses
}

func (m *Mob) power(k *known) *powers {
	if p := &m.powers; !p.known || p.rev != m.rev {
		*p = powers{true, m.rev, m.Value(k.gravity), m.Value(k.stepHeight), m.Value(k.speed), m.Value(k.followRange), 0, m.losses(k)}
		if k.airspeed != registry.None {
			p.airspeed = m.Value(k.airspeed)
		}
	}
	return &m.powers
}

// rest is the state of a being that stands still, so that it does not have to find out every tick what it stands on.
type rest struct {
	now        bool
	speed      geom.Vec3
	base, here registry.State // of the blocks that carry it and that its feet are in
	hurts      bool           // where it stands, which is no rest
}

// rests reports whether nothing has changed for a being that stood still.
func (t *thought) rests() bool {
	r := &t.m.rest
	if !r.now || t.b.Vel != r.speed || (t.e.Age+int32(t.e.ID))%restingGap == 0 || !t.sleeps && (t.m.fluids.Water > 0 || !t.b.OnGround) {
		return false
	}
	base, _ := t.w.room.Blocks.Get(t.m.ground.Support)
	here, _ := t.w.room.Blocks.Get(blockAt(t.b.Pos))
	return base == r.base && here == r.here
}

// settleDown remembers how a being stands when it does not move.
func (t *thought) settleDown() {
	m, b := t.m, t.b
	dx, dz := b.Pos.X-t.e.Body.Pos.X, b.Pos.Z-t.e.Body.Pos.Z
	m.mind.went += math.Sqrt(dx*dx + dz*dz)
	stands := b.OnGround && m.ground.Supported && m.fluids.Water <= 0 || t.sleeps && (t.atHome() || m.kind.roams >= flies) && b.Vel.Y == 0
	m.rest.now = stands && !m.rest.hurts && !m.ground.Sprung && b.Pos == t.e.Body.Pos && b.Vel.X == 0 && b.Vel.Z == 0 && m.fluids.Lava <= 0 && !m.clings && m.grip == (geom.Vec3{})
	if m.rest.now {
		m.rest.speed = b.Vel
		m.rest.base, _ = t.w.room.Blocks.Get(m.ground.Support)
		m.rest.here, _ = t.w.room.Blocks.Get(blockAt(b.Pos))
		m.rest.now = !t.w.treads(b) && !t.w.space.Drives(m.ground.Support)
	}
}

// Baby reports whether the being is still small.
func (m *Mob) Baby() bool { return m.Growth < 0 && (m.kind == nil || !m.kind.grown) }

// nature is what makes a species special.
type nature interface {
	load(s *Entities, e *entity.Entity, c *nbt.Compound)
	save(s *Entities, c *nbt.Compound)
	// rereads takes from fresh, which was loaded from new data of the same being, what files have. It goes on with everything else.
	rereads(s *Entities, fresh nature)
	// show brings the look of e up to date.
	show(s *Entities, e *entity.Entity)
}

// deed is something a mob does to the rest of the world. do is a function of the package, never a closure, and runs on the
// tick goroutine.
type deed struct {
	do    func(s *Entities, e *entity.Entity, m *Mob, d *deed)
	other entity.ID
	at    geom.Vec3
	n     float32
	name  key.Key
}

// thought is one mob in one tick on a worker.
type thought struct {
	w     *worker
	e     *entity.Entity
	m     *Mob
	b     *entity.Body // what becomes of it
	mount *entity.Body // of the mob that it steers, nil for none
	under *Mob         // that mob
	dst   []tick.Intent
	gait  gait
	near  *Player // the closest one, nil for nobody
	far   float64 // squared distance to near
	asked bool    // whether near is known
	drift drift   // of a move that is not the usual one
	heat  float32 // of the ground below it, as bear has found it
	yoke  limb    // what its own goals may not use, because a mob steers it

	sleeps bool      // no player is near, so it only looks after its body
	looked bool      // for a way, in the goal that begins
	aimed  bool      // at somebody, in the same way
	found  entity.ID // whom it has aimed at in this tick
	after  entity.ID // whom it looks for a way to
	quiet  bool      // nobody else is asked about its way
}

func (t *thought) plan(d deed) { t.m.deeds = append(t.m.deeds, d) }

func (t *thought) hurt(name key.Key, amount float32) {
	t.m.rest.hurts = true
	t.dst = append(t.dst, hurtLater(t.e.ID, t.w.s.Damage(name).Type, amount))
}

// touched is hurt for a block.
func (t *thought) touched(block geom.BlockPos, name key.Key, amount float32) {
	t.m.rest.hurts = true
	t.dst = append(t.dst, touchedLater(t.e.ID, t.w.s.Damage(name).Type, amount, block))
}

func (m *Mob) bind(s *Entities, l *tick.Level, id entity.ID) {
	s.hurries(m, s.rooms[l.Index])
	m.work = func(*tick.Tick) { s.carryOut(l, id) }
}

func (s *Entities) carryOut(l *tick.Level, id entity.ID) {
	e := l.Ents.ByID(id)
	if e == nil {
		return
	}
	m := bodyOf(e)
	if m == nil {
		return
	}
	// Who was killed or rewritten since it planned them does nothing any more.
	for i := 0; i < len(m.deeds) && alive(e) && bodyOf(e) == m && (!m.Dead() || m.DeadFor > 0); i++ {
		if d := m.deeds[i]; d.do != nil {
			d.do(s, e, m, &d)
		}
	}
	m.deeds = m.deeds[:0]
}

func (m *Mob) act(w *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	if w.room.difficulty == peaceful && w.s.LeavesPeace(e) {
		return append(dst, removeLater(e.ID, Despawned)) // whatever its state is
	}
	if w.s.misfits(e, &m.Living) {
		logic := e.Logic
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: func(*tick.Tick) { w.s.refits(e, logic) }})
	}
	if m.kind == nil {
		m.Calm = e.Body.Vel
	}
	if m.kind == nil && m.pause == 0 && !m.Dead() && len(e.Riders) == 0 && m.attacker == 0 { // or the blame would never end
		t := &w.now
		*t = thought{w: w, e: e, m: m, b: &e.Body, dst: dst}
		t.helpsItself()
		return t.done()
	}
	// Even a dozing mob can have a move to settle without breathing or trying to jump.
	m.inhaled, m.hopped = m.Air, false
	t := &w.now
	*t = thought{w: w, e: e, m: m, b: &e.Next, dst: dst}
	if t.sleeps = m.kind != nil && t.dozes(); !t.sleeps || !t.nap() {
		e.Next = e.Body
		t.dst = append(t.dst, moved(e))
		t.live()
	}
	return t.done()
}

// done returns what comes of a tick.
func (t *thought) done() []tick.Intent {
	if len(t.m.deeds) > 0 {
		t.dst = append(t.dst, tick.Intent{Kind: tick.Custom, Do: t.m.work})
	}
	return t.dst
}

// helpsItself lets a being that thinks elsewhere, as withers do, pick things up like all others.
func (t *thought) helpsItself() {
	if !t.m.Dead() && !t.w.s.Types.Info(t.e.Type).Is("EnderDragon") {
		t.takesGear()
	}
}

func (t *thought) live() {
	w, e, m, b := t.w, t.e, t.m, t.b
	if m.pause > 0 {
		m.pause--
	}
	if m.Dead() {
		if x, ok := m.Nature.(*Creaking); ok && x.crumbs > 0 {
			t.creakingCrumbles(x)
		} else if m.DeadFor++; m.DeadFor >= deathLasts {
			t.plan(deed{do: rots})
		}
	}
	if m.kind == nil {
		t.helpsItself()
		return
	}
	swaps := !m.Dead() && t.refills()
	if (swaps || m.charms.due(b.Pos)) && !m.Dead() {
		stood := float32(0)
		if b.OnGround {
			stood = 1
		}
		t.plan(deed{do: enchants, at: b.Pos, n: stood})
	}
	if m.Growth == -1 && !w.s.locked(e) && !m.stunted() {
		t.plan(deed{do: growsUp})
	}
	t.thrives()
	if w.room.set.VoidDamage > 0 && w.room.void(b.Pos.Y) {
		t.hurt(belowWorld, w.room.set.VoidDamage)
	}
	if !m.Dead() && !m.kind.lifeless && t.vanishes() {
		t.dst = append(t.dst, removeLater(e.ID, Despawned))
		return
	}
	fixed := m.kind.lifeless && w.s.immovable(e)
	rests := !fixed && t.rests()
	if !rests {
		m.fluids = w.space.Immerse(b, m.eyes)
		if !fixed && (!t.free() || m.kind.drifts && m.kind.moves != nil) { // float pushes the others
			m.fluids.Push(&b.Vel, w.room.fastLava, false)
		}
	}
	if t.splashes(); m.fluids.Water > 0 {
		m.Fallen = 0
	}
	m.rest.hurts = false
	if !m.Dead() {
		t.suffer(rests)
		t.sheds()
	}
	if !fixed {
		b.Vel = halted(b.Vel)
	}
	led := t.led()
	if m.stale() {
		t.plan(deed{do: tellsTraits})
	}
	if m.kind.ever != nil && (!m.Dead() || m.kind.undying) && !t.sleeps {
		m.kind.ever(t)
	}
	switch {
	case t.sleeps:
		t.labors()
		t.startles()
	case m.Dead(), m.kind.lifeless:
	case m.Still && !led:
		t.speak()
	case led:
		t.obeys()
	case m.Dull:
		t.gait.jump = w.room.set.DullSwim && swimming(t) && m.mind.dice.share() < 0.8
	default:
		t.think()
	}
	m.mind.brain.passes()
	if !m.Dead() {
		t.takesGear() // after all else that may fill a hand
	}
	m.strode = t.gait
	if e.Vehicle != 0 {
		t.facesAhead()
		t.bids()
		t.douses(m.fluids.Water > 0)
		if !t.sleeps && !m.Dead() && !m.apart() && !m.kind.ghosts {
			t.cram(w.room.cramming)
		}
		return // it goes where its vehicle goes
	}
	if fixed {
		t.stands()
		return
	}
	if m.Still {
		t.hold()
		return
	}
	t.gait.jump = t.gait.jump || m.jumpNext
	m.Jumping, m.jumpNext = t.gait.jump, false
	if led && t.driven() {
		t.touches()
		return
	}
	if g := &t.gait; rests && g.ahead == 0 && g.side == 0 && !g.jump && b.Vel == m.rest.speed {
		if !b.OnGround {
			w.s.clutches(w.room.Blocks, &m.Living, b.Pos, m.fluids.Water > 0)
		}
		t.crowd()
		return
	}
	more := float32(0)
	if x, ok := m.Nature.(*Slime); ok && m.kind.cube != nil {
		more = m.kind.cube.higher * float32(x.Size)
	}
	m.hopped = m.leap(w.s, w.space, b, &m.ground, m.wades(), more)
	d := drift{grip: m.grip, fallen: m.Fallen}
	speed := b.Vel
	if !t.moves(t.gait, &d) {
		e.Next = e.Body
		return
	}
	w.space.Stick(b, &m.ground, w.s.feet(e, &m.Living))
	f := w.feel(e, &d, speed)
	m.grip = w.s.clutch(&m.Living, &f, m.kind.slips)
	if f.noticed {
		t.plan(deed{do: feelsBlocks})
	}
	if f.strung {
		t.dst = append(t.dst, t.w.flies(e, speed))
	}
	if f.up.top > 0 {
		t.foams(&f.up)
	} else if f.down.top > 0 {
		t.foams(&f.down)
	}
	if m.kind.flutters && !b.OnGround && b.Vel.Y < 0 {
		b.Vel.Y *= flutter
	}
	t.land(&f)
	if m.kind.moved != nil {
		m.kind.moved(t)
	}
	t.bear(&f)
	t.tramps()
	if m.dry {
		m.dives = splashOf(geom.Vec3{X: b.Pos.X - e.Body.Pos.X, Y: b.Pos.Y - e.Body.Pos.Y, Z: b.Pos.Z - e.Body.Pos.Z})
	}
	if t.settleDown(); f.noticed || f.flame+f.embers+f.spines+f.thorns > 0 || t.heat > 0 {
		m.rest.now = false // what hurts it does so in every tick, also blocks that notice it, such as wither roses
	}
	t.crowd()
}

// hold is what remains of a tick for a being without a will of its own: nothing moves it, it does not even fall, and it keeps
// its speed, to which only those that push it add.
func (t *thought) hold() {
	speed := t.b.Vel
	f := t.w.feel(t.e, &drift{}, geom.Vec3{})
	if t.m.grip = t.w.s.clutch(&t.m.Living, &f, t.m.kind.slips); f.noticed {
		t.plan(deed{do: feelsBlocks})
	}
	t.bear(&f)
	t.b.Vel = speed
	t.crowd()
}

// land follows a fall and hurts the being when it ends.
func (t *thought) land(f *felt) {
	m, b := t.m, t.b
	d := geom.Vec3{X: b.Pos.X - t.e.Body.Pos.X, Y: b.Pos.Y - t.e.Body.Pos.Y, Z: b.Pos.Z - t.e.Body.Pos.Z}
	if f.caught {
		m.Fallen = 0
	}
	before := m.Fallen
	if d.Y < 0 {
		m.Fallen -= d.Y
	}
	if f.wet || m.fluids.Water > 0 {
		m.Fallen = 0
	} else if m.fluids.Lava > 0 {
		m.Fallen *= lavaCushion
	}
	t.w.s.clutches(t.w.room.Blocks, &m.Living, b.Pos, f.wet || m.fluids.Water > 0)
	if !b.OnGround {
		return
	}
	if m.Fallen > 0 && m.charms.walks() {
		t.plan(deed{do: enchantsLanding})
	}
	if m.cushion != nil {
		m.Fallen, m.cushion = min(m.Fallen, max(m.cushion.height-b.Pos.Y, 0)), nil
	}
	below := b.Pos
	below.Y -= sole
	state, _ := t.w.room.Blocks.Get(blockAt(below))
	if about := &t.w.s.touches[t.w.s.data.States[state].Block]; about.under || about.hit && m.Fallen > 0 {
		if about.hit && m.Fallen > 0 && t.w.s.hears&Landings == 0 {
			t.plan(deed{do: fallsOn, at: below, n: float32(m.Fallen)})
		}
		if about.under {
			t.plan(deed{do: stepsOn, at: below})
		}
	}
	if m.Fallen > 0 && !m.Dead() {
		if m.kind.falls != nil {
			m.kind.falls(t)
		}
		fell := drop{m.Fallen, m.clung, t.w.s.dustOf(&m.Living, before)}
		if t.w.s.hears&Landings != 0 {
			m.dropped = fell
			t.plan(deed{do: comesToGround, at: below})
		} else if damage, points, on := t.w.s.impact(t.w.space, t.e, b, &m.Living, d); points > 0 {
			if m.dropped = fell; damage == stalagmite {
				t.touched(on, damage, points)
			} else {
				t.hurt(damage, points)
			}
		} else if fell.dust > 0 {
			t.plan(deed{do: raisesDust, n: float32(fell.dust)})
		}
	}
	m.Fallen, m.clung = 0, cling{}
}

// suffer is what the place of a being does to it before it moves.
func (t *thought) suffer(rests bool) {
	w, m, b := t.w, t.m, t.b
	if snowed := m.grip == snowGrip; w.s.chilly(t.e, &m.Living, snowed) {
		d := deed{do: chills}
		if snowed {
			d.n = 1
		}
		t.plan(d)
	}
	if !rests && m.kind.roams != passes && w.s.stifled(w.space, b, m.eyes) {
		t.hurt(inWall, 1)
	}
	switch {
	case m.kind.airs != nil && m.kind.airs(t):
	case m.kind.gills || !m.fluids.EyesWet || m.breathesWater(&w.s.known):
		m.Air = min(m.Air+breath, m.MostAir())
	case m.holdsBreath(&w.s.known):
	default:
		if m.Air--; m.Air <= drownsAt {
			m.Air = 0
			t.plan(deed{do: gasps})
			t.hurt(drowning, drownDamage)
		}
	}
	if m.kind.burns && !m.shaded && m.fluids.Water <= 0 && m.grip != snowGrip && !inWeb(m.grip) && w.room.scorch > 0 && m.mind.dice.share() < w.room.scorch && t.grants(w.s.says.burns) {
		if at := b.Pos; w.room.Open(blockAt(geom.Vec3{X: at.X, Y: at.Y + float64(m.eyes), Z: at.Z})) && !w.s.soaked(w.room, b) {
			t.plan(deed{do: feelsTheSun})
		}
	}
	if m.Fire > 0 {
		if w.s.Types.Info(t.e.Type).FireImmune {
			m.Fire = 0
		} else {
			if m.Fire%burnEvery == 0 && m.fluids.Lava <= 0 {
				t.hurt(onFire, 1)
			}
			m.Fire--
		}
	}
	t.turns()
}

// bear is what the blocks do that a being got into.
func (t *thought) bear(f *felt) {
	w, m, b := t.w, t.m, t.b
	if t.heat = 0; b.OnGround {
		t.heat = w.s.heat(w.space, b.Pos)
	}
	if m.Dead() {
		return
	}
	info := w.s.Types.Info(t.e.Type)
	if !info.FireImmune {
		switch {
		case f.lavas > 0:
			t.kindle(lavaFire, f.lava)
			t.touched(f.lava, inLava, lavaDamage)
		case f.flame > 0:
			t.kindle(flameFire, f.fire)
			t.touched(f.fire, inFire, f.flame)
		}
		if f.embers > 0 {
			t.touched(f.ember, campfire, f.embers)
		}
		if t.heat > 0 {
			t.touched(soleAt(b.Pos), hotFloor, t.heat)
		}
	}
	if f.spines > 0 {
		t.touched(f.spine, cactus, f.spines)
	}
	if f.thorns > 0 && max(math.Abs(b.Pos.X-t.e.Body.Pos.X), math.Abs(b.Pos.Z-t.e.Body.Pos.Z)) >= scratches {
		t.touched(f.thorn, berryBush, f.thorns)
	}
	if t.douses(f.wet || f.snowed) && f.snowed {
		t.plan(deed{do: meltsSnow, at: middle(f.snow)})
	}
}

// douses puts out the flames on a being that is wet, or that rain falls on. It reports whether there were any.
func (t *thought) douses(wet bool) bool {
	if t.m.Fire <= 0 || t.m.Dead() || !wet && !t.w.s.soaked(t.w.room, t.b) {
		return false
	}
	t.m.Fire = 0
	t.plan(deed{do: fizzles})
	return true
}

const sole = 0.2 // how far below the feet the block is that carries somebody

func soleAt(feet geom.Vec3) geom.BlockPos {
	return blockAt(geom.Vec3{X: feet.X, Y: feet.Y - sole, Z: feet.Z})
}

const (
	sunFire     = 8 * 20
	helmetsLast = 777 // protocol from which on enchantments make a helmet last longer in the sun
)

// feelsTheSun burns those who cannot stand it. A helmet protects them until it breaks.
func feelsTheSun(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	place := Head
	if m.kind != nil && m.kind.shade != 0 {
		place = m.kind.shade
	}
	helmet := m.Gear[place]
	if helmet.Count <= 0 {
		s.Ignite(e, sunFire)
		return
	}
	points := s.rand.Int32N(2)
	if s.data.Version.Protocol >= helmetsLast {
		points = s.wearOf(helmet, points)
	} else if !s.env.Items.Damageable(helmet) {
		return
	}
	left, broke, ok := s.scratches(e, m, place, helmet, points)
	if !ok || left == helmet {
		return
	}
	s.rearm(e, m, place, left)
	if broke {
		s.shatter(e, place)
	}
}

func (t *thought) kindle(ticks int32, from geom.BlockPos) {
	if t.m.Fire < ticks {
		t.plan(deed{do: catchesFire, n: float32(ticks), at: from.Corner()})
	}
}

// speak calls from time to time.
func (t *thought) speak() {
	m := &t.m.mind
	if t.m.kind.calls <= 0 {
		return
	}
	if m.quiet++; m.quiet > 0 && m.dice.below(1000) < m.quiet {
		m.quiet = -t.m.kind.calls
		if t.heard(t.m.kind.loud) {
			t.plan(deed{do: speaks})
		}
	}
}

func speaks(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.call(e, "ambient") }

// tellsTraits shows changed attributes to clients, which move what their players ride by them.
func tellsTraits(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if list := m.news(false); list != nil {
		s.show(e, &out.Attributes{ID: int32(e.ID), Values: list})
	}
}

func rots(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if x, ok := m.Nature.(interface {
		divide(*Entities, *entity.Entity)
	}); ok {
		x.divide(s, e)
	}
	if alive(e) {
		s.farewell(e, &m.Living)
	}
	if !alive(e) {
		return
	}
	s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.poof})
	s.exit(e, entity.Killed)
}

func gasps(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.drowning})
}

func catchesFire(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	from := d.at.Block()
	s.IgniteBy(e, int32(d.n), Spark{Block: &from})
}

const (
	watchEvery = 4   // ticks between two looks for the nearest player
	boredAfter = 600 // ticks without a player close by
	vanishOdds = 800 / watchEvery
	hastyFor   = 3  // ticks of others that one counts for those that vanish sooner
	hastyLight = 12 // from that on monsters do

	staysRest = 5023 // the version of data since which those that never vanish rest without players, too
)

// vanishes decides whether a being that nobody needs any longer goes away. It also counts how long it has been alone.
func (t *thought) vanishes() bool {
	if (t.e.Age+int32(t.e.ID))%watchEvery != 0 {
		return false
	}
	m, info := t.m, t.w.s.Types.Info(t.e.Type)
	p, far := t.nearest()
	about, up := &t.w.room.groups[info.Category], t.w.room.heights[info.Category]
	near := p != nil && far < sq(about.Stay)
	if p != nil && !t.w.room.round {
		near = !t.w.room.beyond(p, t.e.Body.Pos, about.Stay, up[0])
	}
	if near {
		m.mind.idle = 0
		return false
	}
	switch {
	case t.w.s.data.Version.Data < staysRest && m.remains(t.e):
		m.mind.idle = 0
	case m.Still && t.w.s.herds[t.e.Type] == Raiders:
		m.mind.idle += (hastyFor - 1) * watchEvery
	case t.hasty(info):
		m.mind.idle += hastyFor * watchEvery
	default:
		m.mind.idle += watchEvery
	}
	if p == nil || about.Persistent && !m.jockeyed() || m.remains(t.e) || t.tied() || t.pampered() {
		return false
	}
	return t.forsaken(p, far) || m.mind.idle > boredAfter && m.mind.dice.below(vanishOdds) == 0 && !patrolling(t.e)
}

// forsaken reports whether the closest player is too far away for a being to stay. far is squared.
func (t *thought) forsaken(p *Player, far float64) bool {
	r, category := t.w.room, t.w.s.Types.Info(t.e.Type).Category
	if r.round {
		return far > sq(r.groups[category].Vanish)
	}
	return r.beyond(p, t.e.Body.Pos, r.groups[category].Vanish, r.heights[category][1])
}

// tamed reports whether a being is a pet, whoever has tamed it. What is tame from birth is none.
func (m *Mob) tamed() bool {
	x, ok := m.Nature.(pet)
	if !ok {
		return false
	}
	h, ok := m.Nature.(interface{ self() *Steed })
	return x.pet().owned() || ok && h.self().Tamed && !h.self().ever
}

// hasty reports whether time without players counts more for a being: for raiders and vexes always, for other monsters in the light.
func (t *thought) hasty(info *registry.EntityType) bool {
	return t.w.s.herds[t.e.Type] == Raiders || info.Class == "Vex" || info.Is("Monster") && t.w.room.brightness(blockAt(t.e.Body.Pos)) >= hastyLight
}

// jockeyed reports whether a being is a chicken that came with a rider, so that it vanishes like a monster.
func (m *Mob) jockeyed() bool { x, ok := m.Nature.(*Chicken); return ok && x.Ridden }

// remains reports whether a being never vanishes, whatever its species does.
func (m *Mob) remains(e *entity.Entity) bool {
	return m.exempt(e) || m.tamed() || m.kind != nil && m.kind.stays != nil && m.kind.stays(m)
}

// exempt reports whether a being that never vanishes does not fill the limits either.
func (m *Mob) exempt(e *entity.Entity) bool {
	x, ok := m.Nature.(*Enderman)
	poured, _ := e.Extra.Bool(savedBucket)
	return m.Stays || poured || e.Vehicle != 0 || ok && x.Carries != 0 || m.kind != nil && m.kind.exempt && m.kind.stays(m)
}

const leadFrees = 4671 // the last version of data in which beings vanish although they are on a lead

// tied reports whether a being is on a lead that keeps it from vanishing.
func (t *thought) tied() bool {
	return t.w.s.data.Version.Data > leadFrees && t.w.room.leadOf(t.e) != nil
}

// pampered reports whether a being has a name and is of a kind that stays because of that. For all others a name tag says so, and not the name.
func (t *thought) pampered() bool {
	if t.e.Meta[t.w.s.known.customName] == nil {
		return false
	}
	info := t.w.s.Types.Info(t.e.Type)
	return info.Is("AbstractFish") || info.Is("Axolotl")
}

func sq(v int32) float64 { return float64(v) * float64(v) }

// nearest returns the closest living player who is no spectator, and the squared distance.
func (t *thought) nearest() (*Player, float64) {
	if !t.asked {
		t.asked, t.far = true, math.Inf(1)
		for _, reach := range [...]float64{nearSight, wideSight, math.Inf(1)} {
			if t.meets(t.w.humans(reach)); t.far <= reach*reach {
				break
			}
		}
	}
	return t.near, t.far
}

// heard reports whether anybody hears a sound of a being. Those whom beings do not notice hear them, too.
func (t *thought) heard(loud float32) bool {
	reach := sq(int32(soundReach * max(loud, 1)))
	_, far := t.nearest()
	return far < reach || slices.ContainsFunc(t.w.room.unseen, func(at geom.Vec3) bool { return between(at, t.e.Body.Pos) < reach })
}

// meets finds out whether one of some players is closer than all before.
func (t *thought) meets(list []human) {
	best := -1
	for i := range list {
		if d := between(list[i].at, t.e.Body.Pos); d < t.far {
			best, t.far = i, d
		}
	}
	if best >= 0 {
		t.near = t.w.room.players[list[best].who]
	}
}

const (
	leastApart = 0.01
	shove      = float64(float32(0.05)) // of each of a pair to both, but a player only gives way
	mostPushes = 8                      // beings that push one in a tick
	crampedHit = 6
)

// crowd pushes a being away from those it overlaps, and hurts it where too many are in one place.
func (t *thought) crowd() {
	if t.sleeps || t.m.Dead() || t.m.apart() || t.m.transfixed() {
		return
	}
	budges, known := false, false // known is set as soon as it matters
	others, vessels, most, pushed := int32(0), int32(0), t.w.room.cramming, t.w.room.set.Pushes
	ghost := t.m.kind.ghosts
	if ghost {
		most = 0
	}
	t.w.room.ents.Around(t.b.Box(), func(o *entity.Entity) bool {
		if o == t.e {
			return true
		}
		dies := dying(o)
		stands := dies || pushes(o)
		ship := !stands && isVessel(o)
		if !ship && !stands || !t.w.s.shoves(t.e, o) {
			return true
		}
		if ship && most > 0 { // they push by themselves
			vessels++
			return others < pushed || others+vessels < most
		}
		if !stands || o.Vehicle == t.e.ID || t.e.Vehicle != 0 && o.Vehicle == t.e.Vehicle {
			return true
		}
		m, _ := o.Logic.(*Mob)
		if ghost && (m == nil || m.kind == nil || m.kind.ghosts) {
			return true
		}
		if others++; others <= pushed && !known {
			budges, known = t.w.s.budges(t.w.room, t.e, t.m, t.b), true
		}
		if others <= pushed && budges && (isPlayer(o) || !t.w.room.set.OnlyPlayersPush) {
			strength := pushOf(o)
			if ghost || dies || m != nil && m.kind != nil && m.kind.ghosts {
				strength = shove // only one of them pushes
			}
			if t.w.s.hears&Clashes != 0 {
				t.plan(deed{do: clashes, other: o.ID, n: float32(strength)})
			} else {
				at, to := t.b.Pos, o.Body.Pos
				if m != nil && !dies { // o has not moved yet: they push each other once after the first of them has moved, and once after both
					strength /= 2
					at = t.e.Body.Pos
					t.b.Vel = plus(t.b.Vel, apart(at, to, strength))
					if t.e.ID < o.ID && !t.m.Still {
						at = plus(at, t.e.Body.Vel)
					} else if t.e.ID > o.ID && !m.Still {
						to = plus(to, o.Body.Vel)
					}
				}
				t.b.Vel = plus(t.b.Vel, apart(at, to, strength))
			}
		}
		return others < pushed || others+vessels < most
	})
	if others+vessels >= most {
		t.cram(most)
	}
}

// cram hurts a being now and then while as many others as most are in its place.
func (t *thought) cram(most int32) {
	if most > 0 && t.m.mind.dice.below(4) == 0 && t.w.s.cramped(t.w.room, t.e, t.b.Box(), most) {
		t.hurt(cramming, crampedHit)
	}
}

// Jostle returns the push that a being gets from those that it touches at b, for one that is moved from elsewhere.
func (s *Entities) Jostle(e *entity.Entity, b *entity.Body) (push geom.Vec3) {
	r := s.roomOf(e)
	if r == nil || e.Vehicle != 0 || len(e.Riders) > 0 || r.set.Pushes <= 0 {
		return push
	}
	var touched []*entity.Entity
	r.ents.Around(b.Box(), func(o *entity.Entity) bool {
		if o != e && pushes(o) && (isPlayer(o) || !r.set.OnlyPlayersPush) && s.shoves(e, o) {
			touched = append(touched, o)
		}
		return int32(len(touched)) < r.set.Pushes
	})
	for _, o := range touched {
		if alive(o) && s.clash(e, o) {
			push = plus(push, apart(b.Pos, o.Body.Pos, 2*shove)) // a player does not lean into those that are moved from elsewhere
		}
	}
	return push
}

// cramp hurts a player where too many beings are in one place. Its client moves it out of their way.
func (s *Entities) cramp(r *room, p *Player) {
	if p.Mode != Spectator && s.cramped(r, p.Entity, p.Body.Box(), s.mostAround(r)) && s.rand.IntN(4) == 0 {
		s.Hurt(p.Entity, s.Damage(cramming), crampedHit)
	}
}

// mostAround returns how many beings may be where a player is, 0 for any number.
func (s *Entities) mostAround(r *room) int32 {
	if !r.set.CrampedPlayers {
		return 0
	}
	return s.env.Rules.Rule(r.Level, "minecraft:max_entity_cramming")
}

// cramped reports whether so many others are where a being is, such as what it sits in. Those who ride or hold on to a ladder do not count.
func (s *Entities) cramped(r *room, e *entity.Entity, box geom.AABB, most int32) bool {
	if most <= 0 {
		return false
	}
	others := int32(0)
	count := func(o *entity.Entity) bool {
		if o != e && o.Vehicle == 0 && (isVessel(o) || pushes(o) && !s.hangs(r, o)) && s.shoves(e, o) {
			others++
		}
		return others < most
	}
	if isPlayer(e) { // between whose turns others move
		r.ents.Near(box, count)
	} else {
		r.ents.Around(box, count)
	}
	return others >= most
}

// hangs reports whether somebody is on a ladder or the like. Spiders do not count as such.
func (s *Entities) hangs(r *room, e *entity.Entity) bool {
	return !r.set.CrampedClimbers && s.climbable(r.Blocks, blockAt(e.Body.Pos)) != nil && !s.Types.Info(e.Type).Is("Spider")
}

// apart returns the push that something at a gets from something at b.
func apart(a, b geom.Vec3, strength float64) geom.Vec3 {
	x, z := a.X-b.X, a.Z-b.Z
	far := max(math.Abs(x), math.Abs(z))
	if far < leastApart {
		return geom.Vec3{}
	}
	far = math.Sqrt(far)
	f := min(1/far, 1) / far * strength
	return geom.Vec3{X: x * f, Z: z * f}
}

// pushOf returns how strongly a being pushes others. A player pushes half as much, and gets the other half itself. So does one with a rider.
func pushOf(by *entity.Entity) float64 {
	if isPlayer(by) || len(by.Riders) > 0 {
		return shove
	}
	return 2 * shove
}

// budges reports whether others can push a being, whose body is b in this tick.
func (s *Entities) budges(r *room, e *entity.Entity, m *Mob, b *entity.Body) bool {
	return len(e.Riders) == 0 && !m.transfixed() && !(m.kind.lifeless && s.immovable(e)) && !s.holdsOn(r, m, b)
}

// transfixed reports whether the look of somebody keeps a being in its place.
func (m *Mob) transfixed() bool { x, ok := m.Nature.(*Creaking); return ok && x.held }

// pushes reports whether an entity stands in the way of beings.
func pushes(e *entity.Entity) bool {
	switch l := e.Logic.(type) {
	case *Player:
		return l.Mode != Spectator && !l.Dead()
	case *Mob:
		return !l.Dead() && !l.apart()
	case *Mannequin:
		return !l.Dead() && !l.apart()
	}
	return false
}

// dying reports whether a mob dies, which is in the way of beings until it is gone.
func dying(e *entity.Entity) bool {
	m, ok := e.Logic.(*Mob)
	return ok && m.Dead() && !m.apart()
}

func (m *Mob) stunted() bool { return m.kind != nil && m.kind.stunts }

func (m *Mob) settle(s *Entities, e *entity.Entity) {
	if !m.Dead() {
		s.flame(e, m.Fire > 0)
	}
	s.tellAir(e, &m.Living)
	if m.Love > 0 {
		m.Love--
	}
	if m.Growth > 0 {
		m.Growth--
	} else if m.Growth < -1 && !s.locked(e) && !m.stunted() {
		m.Growth++
	}
}
