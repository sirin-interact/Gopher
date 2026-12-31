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

	camelSitsLeast = 40 // ticks
	camelSitsMost  = 140

	// Start values. Its speed is low, so that its paces have to be high.
	camelStrolls  = 2.0
	camelFollows  = 2.5
	camelFlees    = 4.0
	camelDown     = 40 // ticks to sit down
	camelUp       = 52
	camelStands   = 80  // ticks between two rests, at least
	camelOdds     = 400 // one of so many looks, two ticks apart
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
	k.goals[1], k.goals[6], k.costs[path.NearThorns] = mountPanics(1, camelFlees), stroll(5, camelStrolls), 0
	k.goals = append(k.goals[:4:4], append([]goal{camelSits(4)}, k.goals[4:]...)...)
	k.nature, k.act = func() nature { return &Camel{Steed: Steed{ever: true}} }, camelLives
	k.wounded = func(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
		mountWounded(s, e, m, h)
		if alive(e) && !m.Dead() {
			s.camelRises(e, m, true)
		}
	}
	k.uses = steedUses(steedWays{meals: camelMeals[:], wild: true})
	k.sound = mountSound("camel", "", horseLoud)
	k.spawns = onBlocks("minecraft:camels_spawnable_on")
	return k
}

func camelHuskKind() *species {
	k := camelKind()
	k.voice, k.diet, k.breeds, k.gills, k.spawns = "camel_husk", "minecraft:camel_husk_food", false, true, nil // husks bring it
	k.clings = true
	uses := steedUses(steedWays{meals: camelHuskMeals[:], wild: true})
	k.uses = func(s *Entities, c *click) (done, swings bool) {
		if s.ownEgg(c) && s.modernMounts(c.e) {
			return true, false
		}
		return uses(s, c)
	}
	k.sound, k.balks = mountSound("camel_husk", "", horseLoud), monsterRides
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
	note(c, "LastPoseTick", x.Since, x.Since == 0)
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

// camelSits makes a camel sit down now and then, and get up again.
func camelSits(rank int8) goal {
	busy := func(t *thought) bool { return t.m.Nature.(*Camel).busy(t.w.s.now(t.w.room.Level, t.e)) }
	settled := func(t *thought) int64 { return t.m.Nature.(*Camel).settled(t.w.s.now(t.w.room.Level, t.e)) }
	return goal{rank: rank, uses: walks | jumps, begin: func(t *thought) bool {
		if busy(t) {
			return true
		}
		if !t.b.OnGround || t.m.fluids.Water > 0 || len(t.e.Riders) > 0 || t.w.room.leads[t.e.ID] != nil || settled(t) < camelStands || t.m.mind.dice.below(camelOdds) != 0 {
			return false
		}
		t.plan(deed{do: camelLiesDown})
		return true
	}, stay: busy, run: func(t *thought) {
		if t.m.Nature.(*Camel).Since < 0 && t.e.Age >= t.m.seated && settled(t) >= int64(camelSitsLeast+t.m.mind.dice.below(camelSitsMost-camelSitsLeast)) {
			t.plan(deed{do: camelGetsUp})
		}
	}}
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
	size, _ := s.Types.Size(e.Type, s.Types.Pose("standing"), m.Baby())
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
