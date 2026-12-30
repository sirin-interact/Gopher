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
	squidSlow   = 0.1 // least and spread of how far a push gets in a tick
	squidFast   = 0.2
	squidTurns  = 50 // ticks between two directions, on average
	squidRenews = 10 // one of so many rounds changes its pace
	squidSide   = 0.2
	squidUp     = 0.1
	squidGlides = 0.9 // share of its speed that is left after a tick
	squidStarts = 0.3 // share of the way to its speed that a push gets it in a tick
	squidIdle   = 100 // ticks without a player

	squidInk    = 30
	squidInkFar = 32   // blocks from which one sees ink
	squidRise   = 0.08 // blocks per tick after a hit
	squidRises  = 5    // ticks
	squidFlight = 10.0 // blocks around whoever hurt it that it leaves
	squidFears  = 100  // ticks

	glowSquidTop  = 30
	glowSquidDark = 100 // ticks after a hit
	glowSquidDims = 10  // the last of them, in which its light comes back
)

// Squid is what squid have. Dark counts for those that glow.
type Squid struct {
	Dark int32 // ticks until it glows as usual

	phase, step float64 // of a round of pushing and gliding, up to 2 pi
	way         geom.Vec3
	rises       int32
}

func (x *Squid) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Dark = number(c, "DarkTicksRemaining", 0)
}

func (x *Squid) save(_ *Entities, c *nbt.Compound) {
	note(c, "DarkTicksRemaining", x.Dark, x.Dark == 0)
}

func (x *Squid) show(s *Entities, e *entity.Entity) {
	s.mark(e, "GlowSquid", "DATA_DARK_TICKS_REMAINING", x.Dark)
}

func squid(voice string, loud float32) *species {
	return &species{
		voice: voice, loud: loud, calls: 120, worth: 1, nature: func() nature { return &Squid{} },
		hooks: hooks{
			roams: swims, airs: dries, moves: squidMoves, spawns: seaBetween(seaBottom, seaTop),
			born:    func(s *Entities, e *entity.Entity, _ *Mob, b *birth) { s.farmLitter(e, b) },
			wounded: squidInks("minecraft:squid_ink"),
		},
	}
}

func glowSquid() *species {
	k := squid("glow_squid", 1)
	inks := squidInks("minecraft:glow_squid_ink")
	k.wounded = func(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
		inks(s, e, m, h)
		x := m.Nature.(*Squid)
		x.Dark = glowSquidDark
		x.show(s, e)
	}
	k.act = func(t *thought) {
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

func glowSquidShines(s *Entities, e *entity.Entity, m *Mob, _ *deed) { m.Nature.(*Squid).show(s, e) }

// squidMoves lets a squid drift in pushes. On land it lies still, whoever hits it.
func squidMoves(t *thought, _ gait) bool {
	m, b, x := t.m, t.b, t.m.Nature.(*Squid)
	if m.fluids.Water <= 0 {
		if t.w.room.leadOf(t.e) == nil {
			b.Vel.X, b.Vel.Z = 0, 0
		}
		return t.stride(gait{}, &t.drift)
	}
	m.Fallen = 0
	idle := t.sleeps || m.mind.rule.lame()
	if !idle {
		x.turns(t)
	}
	if x.phase < math.Pi && !m.Dead() && !idle {
		push := func(now, want float64) float64 { return now + (want-now)*squidStarts }
		b.Vel = geom.Vec3{X: push(b.Vel.X, x.way.X), Y: push(b.Vel.Y, x.way.Y), Z: push(b.Vel.Z, x.way.Z)}
	} else {
		b.Vel = overlay(b.Vel, squidGlides, squidGlides, squidGlides)
	}
	if x.rises > 0 {
		x.rises--
		b.Vel.Y = squidRise
	}
	b.Vel.Y = min(b.Vel.Y, m.fluids.Water-surfaceSlip)
	traits := entity.Traits{Stance: t.w.s.feet(t.e, &m.Living), Drag: float32(airDrag), Living: true}
	if !t.step(&t.drift, &traits, false) {
		return false
	}
	t.seaTurns(x.way, seaTurn)
	return true
}

// turns goes on with the round of a squid and picks where it swims.
func (x *Squid) turns(t *thought) {
	d := &t.m.mind.dice
	if t.m.Dead() || t.m.Still || t.m.Dull {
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
	case flees:
		x.way = away
	case t.m.mind.idle >= squidIdle:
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
	d := geom.Vec3{X: t.b.Pos.X - o.Body.Pos.X, Y: t.b.Pos.Y - o.Body.Pos.Y, Z: t.b.Pos.Z - o.Body.Pos.Z}
	far := math.Sqrt(d.X*d.X + d.Y*d.Y + d.Z*d.Z)
	if far > squidFlight || far < boxMargin {
		return geom.Vec3{}, false
	}
	return geom.Vec3{X: d.X / far * squidSide, Y: d.Y / far * squidUp, Z: d.Z / far * squidSide}, true
}

func squidPulses(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.emit(e, "SQUID_ANIM_SYNCH") }

// squidInks lets a squid that is hurt in the water squirt ink behind it. It is a wounded hook.
func squidInks(ink key.Key) func(*Entities, *entity.Entity, *Mob, *Hit) {
	return func(s *Entities, e *entity.Entity, m *Mob, _ *Hit) {
		if m.fluids.Water <= 0 {
			return
		}
		sin, cos := math.Sincos(float64(e.Body.Rot.Yaw) * math.Pi / 180)
		half := float64(e.Body.Size.Width) / 2
		at := plus(e.Body.Pos, geom.Vec3{X: sin * half, Y: float64(e.Body.Size.Height) / 2, Z: -cos * half})
		m.Nature.(*Squid).rises = squidRises
		s.call(e, "squirt")
		s.env.Audience.Near(s.Level(e), at, squidInkFar, nil, &out.Particles{
			Type: s.data.ID("minecraft:particle_type", ink), At: at, Spread: [3]float32{0.2, 0.2, 0.2}, Speed: 0.1, Count: squidInk,
		})
	}
}
