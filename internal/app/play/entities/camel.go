package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Camel is what only camels know.
type Camel struct {
	Steed
	Since int64 // time at which it sat down or got up last, below 0 while it sits

	dashes bool // others see it
	tired  bool // from its last dash
}

const (
	camelTop       = 8.203 / 0.09 // blocks per second for each point of speed
	camelRest      = 55           // ticks between two dashes
	camelDashPace  = 1.5          // blocks per tick
	camelDashRise  = 1.5
	camelDashLasts = 20 // ticks
	camelDashSeen  = 6  // at least

	// Start values. Its speed is low, so that its paces have to be high.
	camelStrolls  = 2.0
	camelNeck     = 30 // degrees that it turns its head aside
	camelFollows  = 2.5
	camelFlees    = 4.0
	camelDown     = 40 // ticks to sit down
	camelUp       = 52
	camelSettles  = 400 // ticks that it sits or stands, at least
	camelNear     = 3.4 // blocks from the food at which it stops
	camelForeSeat = 0.5
	camelBackSeat = -0.7
	camelSeatUp   = 2.0
	camelSeatDown = 0.77    // while it sits
	calfSeatUp    = 1.30625 // of calves since 26.2
	calfSeatDown  = 0.45125
	calfShare     = 0.6  // of the seat of a grown one, which it was for the height, too, in 26.1
	calfShareOld  = 0.45 // in 1.21.11
)

func camelKind() *species {
	k := mountable(animal("camel", camelFlees, camelFollows, camelFollows, "minecraft:camel_food"), &riding{seats: 2, seat: camelSeat, holds: steedHolds, pace: camelPace, leaps: camelDashes})
	k.goals = []goal{
		camelFloats(0), mountFears(brainFears(1, camelFlees)), brainBreeds(2, 1, 2), camelComes(3), brainFollows(4, camelFollows, false), brainStrolls(5, camelStrolls, true, camelChooses), camelWaits(6),
		gazes(7, gaze{player: 0.5, aside: 0.4, most: camelNeck}),
	}
	k.costs[path.NearThorns], k.wilful, k.born, k.rejoins = 0, true, camelBorn, camelFollows
	k.nature, k.act = func() nature { return &Camel{Steed: Steed{ever: true}} }, camelLives
	k.wounded = func(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
		if alive(e) && !m.Dead() {
			s.camelRises(e, m, true)
		}
	}
	k.uses = steedUses(steedWays{meals: camelMeals[:], wild: true, same: true})
	k.sound = mountSound("camel", "", horseLoud)
	k.spawns, k.stiff, k.firm = onBlocks("minecraft:camels_spawnable_on"), true, camelNeck
	return k
}

func camelHuskKind() *species {
	k := camelKind()
	k.voice, k.diet, k.breeds, k.gills, k.spawns = "camel_husk", "minecraft:camel_husk_food", false, true, nil // husks bring it
	k.rush = 4
	k.clings = true
	k.uses = steedUses(steedWays{meals: camelHuskMeals[:], wild: true, same: true, bars: func(*Entities, *entity.Entity) bool { return true }})
	k.sound, k.balks = mountSound("camel_husk", "", horseLoud), monsterRides
	k.pairs = func(_, _ *entity.Entity) bool { return false } // not even when its data say that it is in love
	return k
}

func (x *Camel) load(s *Entities, e *entity.Entity, c *nbt.Compound) {
	x.Steed.load(s, e, c)
	x.Since, _ = c.Int64("LastPoseTick")
	if m := e.Logic.(*Mob); m.kind.voice == "camel_husk" && s.modernMounts(e) {
		m.Growth = 0 // none of them is young
	}
}

func (x *Camel) save(s *Entities, c *nbt.Compound) {
	x.Steed.save(s, c)
	c.Put("LastPoseTick", x.Since)
}

func (x *Camel) rereads(s *Entities, fresh nature) {
	x.Steed.rereads(s, fresh)
	x.Since = fresh.(*Camel).Since
}

func (x *Camel) show(s *Entities, e *entity.Entity) {
	x.Steed.show(s, e)
	pose := s.Types.Pose("standing")
	if x.Since < 0 {
		pose = s.Types.Pose("sitting")
	}
	s.mark(e, "Camel", "LAST_POSE_CHANGE_TICK", x.Since)
	s.mark(e, "Camel", "DASH", x.dashes)
	s.poses(e, e.Logic.(*Mob), pose)
}

// camelBorn lets a new camel stand for a while before it sits down.
func camelBorn(s *Entities, e *entity.Entity, m *Mob, b *birth) {
	m.Nature.(*Camel).Since = max(s.now(b.level, e)-camelUp, 1)
}

// camelSeat puts the second rider behind the first one.
func camelSeat(s *Entities, e *entity.Entity, m *Mob, place int) geom.Vec3 {
	seat, sits := geom.Vec3{Y: camelSeatUp, Z: camelForeSeat}, m.Nature.(*Camel).Since < 0
	if place > 0 {
		seat.Z = camelBackSeat
	}
	if sits {
		seat.Y = camelSeatDown
	}
	if !m.Baby() {
		return seat
	}
	if !s.modernMounts(e) {
		return times(seat, calfShareOld)
	}
	if seat = times(seat, calfShare); s.has("minecraft:sulfur_cube") {
		if seat.Y = calfSeatUp; sits {
			seat.Y = calfSeatDown
		}
	}
	return seat
}

func camelPace(s *Entities, e *entity.Entity, m *Mob) float64 {
	x := m.Nature.(*Camel)
	if x.Since < 0 {
		return 0
	}
	pace := mountPace(m.Value(s.known.speed) * camelTop)
	if e.Age < x.rested-camelRest+camelDashLasts {
		return max(pace, camelDashPace)
	}
	return pace
}

func camelDashes(s *Entities, e *entity.Entity, m *Mob, x *ridden, _ float64) {
	c := m.Nature.(*Camel)
	if c.Since < 0 {
		return
	}
	x.rise, x.rested, c.dashes, c.tired = camelDashRise, e.Age+camelRest, true, true
	c.show(s, e)
	name, volume, _ := m.kind.sound(m, "dash")
	s.play(e, name, volume, s.voice(), true)
	s.noise(e, noise.Action)
}

func camelRests(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	s.play(e, key.Key("minecraft:entity."+m.kind.voice+".dash_ready"), 1, 1, true)
}

// settled returns for how many ticks a camel has been sitting or standing. A time still to come, from another world, was long ago.
func (x *Camel) settled(now int64) int64 {
	if ticks := now - max(x.Since, -x.Since); ticks >= 0 {
		return ticks
	}
	return math.MaxInt64
}

// busy reports whether a camel sits, or is on its way up.
func (x *Camel) busy(now int64) bool { return x.Since < 0 || x.Since > 0 && x.settled(now) < camelUp }

func camelLives(t *thought) {
	horseLives(t)
	x, now := t.m.Nature.(*Camel), t.w.s.now(t.w.room.Level, t.e)
	if x.dashes && t.b.OnGround && t.e.Age >= x.rested-camelRest+camelDashSeen {
		x.dashes = false
		t.plan(deed{do: showsItself})
	}
	if x.tired && t.e.Age >= x.rested {
		x.tired = false
		t.plan(deed{do: camelRests})
	}
	if x.Since < 0 && x.settled(now) >= camelDown && t.e.Age >= t.m.seated && t.camelWantsUp() {
		t.plan(deed{do: camelGetsUp})
	}
	if x.busy(now) {
		t.halt()
		t.m.mind.want = steering{}
		if t.b.OnGround {
			t.b.Vel.X, t.b.Vel.Z = 0, 0
		}
	}
}

func (t *thought) camelWantsUp() bool {
	if t.walking() || t.m.fluids.Water > 0 {
		return true
	}
	if l := t.w.room.leads[t.e.ID]; l != nil && l.holder != nil && between(l.holder.Body.Pos, t.b.Pos) > leadPulls*leadPulls {
		return true
	}
	return t.led() && t.player(t.e.Riders[0]).wants&WantsAhead != 0
}

// camelComes is brainTempted for a being that looks in every tick whether it is close enough.
func camelComes(rank int8) goal {
	g := brainTempted(rank, camelFollows, camelNear)
	run := g.run
	g.each, g.run = true, func(t *thought) {
		if t.feeder() != nil {
			run(t)
		}
	}
	return g
}

// camelFloats keeps a camel at the surface like staysAfloat, but it notices in every tick how deep it is.
func camelFloats(rank int8) goal {
	g := staysAfloat(rank)
	floats, ever := g.run, func(*thought) bool { return true }
	g.uses, g.begin, g.stay, g.run = 0, ever, ever, func(t *thought) {
		if swimming(t) {
			floats(t)
		}
	}
	return g
}

const ( // places of goals in the list of camels
	camelLoves   = 2
	camelTempted = 3
)

// camelWaits lets a camel that stands before food or beside its mate sit down after a pause.
func camelWaits(rank int8) goal {
	return goal{name: "random_sitting", rank: rank, begin: func(t *thought) bool {
		x, brain := t.m.Nature.(*Camel), &t.m.mind.brain
		if t.m.mind.goals&(1<<camelTempted|1<<camelLoves) == 0 || t.walking() || brain.muses > 0 {
			return false
		}
		brain.muses = t.brainPause()
		if x.Since >= 0 && x.settled(t.w.s.now(t.w.room.Level, t.e)) >= camelSettles && t.m.mind.dice.below(3) == 0 {
			t.camelSits()
		}
		return false
	}}
}

// camelSits lets a camel sit down unless something keeps it on its feet.
func (t *thought) camelSits() {
	if t.b.OnGround && t.m.fluids.Water <= 0 && len(t.e.Riders) == 0 && t.w.room.leads[t.e.ID] == nil {
		t.plan(deed{do: camelLiesDown})
	}
}

// camelChooses lets a camel sit down, get up or do nothing after a pause, or returns true for a walk.
func camelChooses(t *thought) bool {
	x, now, d := t.m.Nature.(*Camel), t.w.s.now(t.w.room.Level, t.e), &t.m.mind.dice
	settled := x.settled(now) >= camelSettles
	switch {
	case x.Since < 0:
		if settled && t.e.Age >= t.m.seated && d.below(2) == 0 {
			t.plan(deed{do: camelGetsUp})
		}
		return false
	case x.busy(now):
		return false
	case !settled:
		return d.below(2) == 0
	}
	lot := d.below(5)
	if lot == 0 {
		t.camelSits()
	}
	return lot >= 3
}

func camelLiesDown(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Camel)
	if x.Since < 0 || !s.env.Listener.Sitting(e, true) || !alive(e) {
		return
	}
	m = e.Logic.(*Mob) // which may have been rewritten
	x = m.Nature.(*Camel)
	x.Since = -max(s.now(s.Level(e), e), 1)
	x.show(s, e)
	s.play(e, key.Key("minecraft:entity."+m.kind.voice+".sit"), horseLoud, s.voice(), true)
}

func camelGetsUp(s *Entities, e *entity.Entity, m *Mob, _ *deed) { s.camelRises(e, m, false) }

// camelRises lets a camel get up where it has room. One that was hurt does so at once.
func (s *Entities) camelRises(e *entity.Entity, m *Mob, hurries bool) {
	x := m.Nature.(*Camel)
	size, _ := s.built(e, s.Types.Pose("standing"), m.Baby())
	if x.Since >= 0 || !s.roomOf(e).space.Free(entity.Grow(size.At(e.Body.Pos), -boxMargin, -boxMargin, -boxMargin), entity.Stance{}) {
		return
	}
	may := s.env.Listener.Sitting(e, false)
	if !alive(e) {
		return
	}
	m = e.Logic.(*Mob) // which may have been rewritten
	if x = m.Nature.(*Camel); !may {
		m.seated = e.Age + seatHolds
		return
	}
	x.Since = max(s.now(s.Level(e), e), 1)
	if hurries {
		x.Since = max(x.Since-camelUp, 1)
	}
	x.show(s, e)
	if !hurries {
		s.play(e, key.Key("minecraft:entity."+m.kind.voice+".stand"), horseLoud, s.voice(), true)
	}
}
