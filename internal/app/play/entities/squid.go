package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	squidLoud   = 0.4
	squidSlow   = 0.1 // least and spread of how far a push gets in a tick
	squidFast   = 0.2
	squidTurns  = 50 // ticks between two directions, on average
	squidRenews = 10 // one of so many rounds changes its pace
	squidSide   = 0.2
	squidUp     = 0.1
	squidGlides = 0.9            // share of its speed that is left after a tick
	squidHolds  = 0.75 * math.Pi // from here to the middle of a round it pushes, before that nothing slows it down
	squidTurn   = 0.1            // share of what is missing that its body turns in a tick
	squidIdle   = 100            // ticks without a player

	squidInk      = 30  // drops
	squidInkFar   = 32  // blocks from which one sees them
	squidInkUp    = 0.5 // blocks above its feet, and one behind it, where they come from
	squidInkLeast = 0.3 // how far they go
	squidInkMore  = 2.0
	squidInkSide  = 0.4  // and as a share of that to each side
	squidFlight   = 10.0 // blocks around whoever hurt it that it leaves
	squidFears    = 100  // ticks
	squidNear     = 5.0  // blocks up to which it is in full haste
	squidHaste    = 3.0
	squidFear     = 20.0

	glowSquidTop  = 30
	glowSquidDark = 100 // ticks after a hit
	glowSquidDims = 10  // the last of them, in which its light comes back
)

// Squid is what squid have. Dark counts for those that glow.
type Squid struct {
	Dark int32 // ticks until it glows as usual

	phase, step float64 // of a round of pushing and gliding, up to 2 pi
	way         geom.Vec3
	leans, led  lean // in this tick and in the one before
	seaDips
}

// lean is how the body of a squid lies in the water, in degrees. Without any tilt it swims straight up.
type lean struct{ yaw, tilt float64 }

func (x *Squid) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Dark = number(c, "DarkTicksRemaining", 0)
}

func (x *Squid) save(_ *Entities, c *nbt.Compound) {
	note(c, "DarkTicksRemaining", x.Dark, x.Dark == 0)
}

func (x *Squid) rereads(_ *Entities, fresh nature) { x.Dark = fresh.(*Squid).Dark }

func (x *Squid) show(s *Entities, e *entity.Entity) {
	s.mark(e, "GlowSquid", "DATA_DARK_TICKS_REMAINING", x.Dark)
}

func squid(voice string) *species {
	return &species{
		goals: []goal{habit("squid_random_movement", 0), habit("squid_flee", 0)},
		voice: voice, loud: squidLoud, calls: 120, worth: 1, heels: -1, nature: func() nature { return &Squid{} }, act: squidActs,
		hooks: hooks{
			roams: swims, airs: dries, moves: squidMoves, spawns: seaUsual,
			born:    func(s *Entities, e *entity.Entity, _ *Mob, b *birth) { s.farmLitter(e, b) },
			wounded: squidInks("minecraft:squid_ink"),
		},
	}
}

func glowSquid() *species {
	k := squid("glow_squid")
	inks := squidInks("minecraft:glow_squid_ink")
	k.wounded = func(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
		inks(s, e, m, h)
		x := m.Nature.(*Squid)
		x.Dark = glowSquidDark
		x.show(s, e)
	}
	k.act = func(t *thought) {
		squidActs(t)
		x := t.m.Nature.(*Squid)
		if x.Dark <= 0 {
			return
		}
		if x.Dark--; x.Dark <= glowSquidDims {
			t.plan(deed{do: glowSquidShines})
		}
	}
	k.spawns = func(w *worker, _ dice, at geom.BlockPos) bool {
		c := w.room.Blocks.Column(at.Chunk())
		return at.Y <= glowSquidTop && c != nil && c.LightValid && c.LightAt(world.Sky, at.X, at.Y, at.Z) == 0 && w.lamps(at) == 0
	}
	return k
}

func squidActs(t *thought) { t.m.Nature.(*Squid).dips(t, seaSplash) }

func glowSquidShines(s *Entities, e *entity.Entity, m *Mob, _ *deed) { m.Nature.(*Squid).show(s, e) }

// squidMoves lets a squid drift in pushes. On land it lies still, whoever hits it.
func squidMoves(t *thought, _ gait) bool {
	m, b, x := t.m, t.b, t.m.Nature.(*Squid)
	idle := t.sleeps || m.Dull || !t.may("squid_random_movement") && !t.may("squid_flee")
	if !idle {
		x.turns(t)
	}
	if m.fluids.Water <= 0 {
		if t.w.room.leadOf(t.e) == nil {
			b.Vel.X, b.Vel.Z = 0, 0
		}
		return t.stride(gait{}, &t.drift)
	}
	m.Fallen = 0
	traits := entity.Traits{Stance: t.w.s.feet(t.e, &m.Living), Drag: float32(airDrag), Living: true}
	if !t.step(&t.drift, &traits, false) {
		return false
	}
	if idle || m.Dead() || x.phase >= math.Pi {
		b.Vel = overlay(b.Vel, squidGlides, squidGlides, squidGlides)
	} else if x.phase >= squidHolds {
		b.Vel = x.way
	}
	b.Rot = geom.Rot{Yaw: b.Rot.Yaw + (float32(-math.Atan2(b.Vel.X, b.Vel.Z)*180/math.Pi)-b.Rot.Yaw)*squidTurn}
	tilt := math.Atan2(math.Hypot(b.Vel.X, b.Vel.Z), b.Vel.Y) * 180 / math.Pi
	x.led, x.leans = x.leans, lean{float64(b.Rot.Yaw), x.leans.tilt + (tilt-x.leans.tilt)*squidTurn}
	b.HeadYaw = b.Rot.Yaw + min(max(between180(b.HeadYaw-b.Rot.Yaw), -mostHeadTurn), mostHeadTurn)
	return true
}

// turns goes on with the round of a squid and picks where it swims.
func (x *Squid) turns(t *thought) {
	d := &t.m.mind.dice
	if t.m.Dead() {
		x.way = geom.Vec3{}
		return
	}
	if x.step == 0 {
		x.step = squidSlow + d.share()*(squidFast-squidSlow)
	}
	if x.phase += x.step; x.phase >= 2*math.Pi {
		x.phase = 0
		if d.below(squidRenews) == 0 {
			x.step = 0
		}
		if x.way != (geom.Vec3{}) {
			t.plan(deed{do: squidPulses})
		}
	}
	switch away, flees := t.squidFlees(); {
	case flees && t.may("squid_flee"):
		x.way = away
	case t.m.mind.idle >= squidIdle || !t.may("squid_random_movement"):
		x.way = geom.Vec3{}
	case x.way == (geom.Vec3{}) || d.below(squidTurns) == 0:
		sin, cos := math.Sincos(2 * math.Pi * d.share())
		x.way = geom.Vec3{X: cos * squidSide, Y: (2*d.share() - 1) * squidUp, Z: sin * squidSide}
	}
}

// squidFlees returns the way from whoever hurt a squid.
func (t *thought) squidFlees() (geom.Vec3, bool) {
	if t.m.attacker == 0 || t.e.Age-t.m.blamedAt > squidFears {
		return geom.Vec3{}, false
	}
	o := t.w.room.ents.ByID(t.m.attacker)
	if o == nil {
		return geom.Vec3{}, false
	}
	far := math.Sqrt(between(t.b.Pos, o.Body.Pos))
	if far >= squidFlight {
		return geom.Vec3{}, false
	}
	pace := (squidHaste - max(far-squidNear, 0)/squidNear) / squidFear
	return geom.Vec3{X: (t.b.Pos.X - o.Body.Pos.X) * pace, Z: (t.b.Pos.Z - o.Body.Pos.Z) * pace}, true
}

func squidPulses(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.emit(e, "SQUID_ANIM_SYNCH") }

// squidInks lets a squid that somebody hurts in the water squirt ink behind it. It is a wounded hook.
func squidInks(ink key.Key) func(*Entities, *entity.Entity, *Mob, *Hit) {
	return func(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
		if m.fluids.Water <= 0 || h.By == nil {
			return
		}
		s.call(e, "squirt")
		x := m.Nature.(*Squid)
		sin, cos := math.Sincos(x.led.yaw * math.Pi / 180)
		tilts, up := math.Sincos(x.led.tilt * math.Pi / 180)
		back := geom.Vec3{X: tilts * sin, Y: -up, Z: -tilts * cos}
		side, over := geom.Vec3{X: cos, Z: sin}, geom.Vec3{X: up * sin, Y: tilts, Z: -up * cos}
		at := plus(e.Body.Pos, geom.Vec3{X: back.X, Y: back.Y + squidInkUp, Z: back.Z})
		for range squidInk {
			far := squidInkLeast + s.rand.Float64()*squidInkMore
			a, b := (2*s.rand.Float64()-1)*squidInkSide, (2*s.rand.Float64()-1)*squidInkSide
			way := func(back, side, over float64) float32 { return float32((back + a*side + b*over) * far) }
			s.env.Audience.Near(s.Level(e), at, squidInkFar, nil, &out.Particles{
				Type: s.data.ID("minecraft:particle_type", ink), At: at, Speed: 0.1,
				Spread: [3]float32{way(back.X, side.X, over.X), way(back.Y, side.Y, over.Y), way(back.Z, side.Z, over.Z)},
			})
		}
	}
}
