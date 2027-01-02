package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	ghastReach   = 64      // blocks to its target
	ghastLevel   = 4       // blocks that its target may be above or below when it notices it
	ghastWarning = 10      // ticks until it opens its mouth
	ghastShot    = 20      // ticks until it shoots
	ghastRest    = 40      // ticks after a shot
	ghastAround  = 16      // blocks on each axis
	ghastPush    = 5.0 / 3 // blocks per tick for each point of its flying speed
	ghastPushes  = 2       // ticks between two pushes, at least
	ghastVary    = 5       // of so many ticks more one is taken by lot
	ghastLook    = 2       // blocks between two places at which it looks whether its way is free
	ghastNear    = 4       // blocks of a way it has chosen that it looks at again before a push
	ghastAhead   = 4       // blocks in front of it where its fireballs start
	ghastAbove   = 0.5
	ghastForce   = 0.1
	ghastOdds    = 20   // one of so many places suits it
	ghastOwnShot = 1000 // damage of its own fireball
	ghastPower   = 1    // of its fireballs, usually

	ghastAirKeeps   = 0.91 // share of its speed that is left after a tick
	ghastWaterKeeps = 0.8
	ghastLavaKeeps  = 0.5
)

func ghastKind() *species {
	return &species{
		goals: []goal{
			habit("random_float_around", walks), habit("ghast_look", looks), habit("ghast_shoot_fireball", 0),
		},
		hunts: []goal{ghastHunts(1)}, act: ghastFlies, voice: "ghast", loud: 5, calls: 80, worth: 5, prowls: true,
		nature: func() nature { return &Ghast{Power: ghastPower} },
		hooks:  hooks{roams: flies, drifts: true, moves: ghastDrifts, spawns: ghastAppears, flock: 1},
	}
}

// Ghast is what only ghasts have.
type Ghast struct {
	Power int8 // of the explosions of its fireballs
	drifter

	charge int32 // ticks that it has seen its target, below 0 after a shot
	open   bool  // its mouth
}

// drifter gets on by a push now and then.
type drifter struct {
	to    geom.Vec3
	roams bool // it is on its way there
	push  int32
}

func (x *Ghast) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Power = int8(min(max(number(c, "ExplosionPower", ghastPower), 0), math.MaxInt8))
}

func (x *Ghast) save(_ *Entities, c *nbt.Compound) {
	note(c, "ExplosionPower", x.Power, x.Power == ghastPower)
}

func (x *Ghast) rereads(_ *Entities, fresh nature) { x.Power = fresh.(*Ghast).Power }

func (*Ghast) show(*Entities, *entity.Entity) {}

func ghastAppears(_ *worker, d dice, _ geom.BlockPos) bool { return d.below(ghastOdds) == 0 }

// ghastHunts makes a ghast hunt players who are about as high as it is.
func ghastHunts(rank int8) goal {
	fits := func(t *thought, p *Player) bool {
		return math.Abs(p.Body.Pos.Y-t.b.Pos.Y) <= ghastLevel && t.sees(p.Entity)
	}
	return goal{
		name: "nearest_attackable", rank: rank, uses: aims, begin: func(t *thought) bool { return t.picksPlayer(ghastReach, nil, fits) },
		stay: func(t *thought) bool { return keeps(t) && t.ghastReaches(t.prey()) }, end: gives,
	}
}

func (t *thought) ghastReaches(o *entity.Entity) bool {
	return between(o.Body.Pos, t.b.Pos) <= ghastReach*ghastReach
}

// ghastFlies lets a ghast drift about and shoot at its target.
func ghastFlies(t *thought) {
	x, o := t.m.Nature.(*Ghast), t.prey()
	if t.may("random_float_around") {
		t.ghastRoams(&x.drifter, t.ghastSpot)
	}
	look := t.b.Vel
	if o != nil {
		look = gunnerWay(t.b.Pos, o)
	}
	if (look.X != 0 || look.Z != 0) && t.may("ghast_look") {
		t.b.Rot.Yaw = turned(geom.Rot{Yaw: yawTo(look)}).Yaw
		t.b.HeadYaw = t.b.Rot.Yaw
	}
	switch {
	case o == nil || !t.may("ghast_shoot_fireball"):
		x.charge = 0
	case t.ghastReaches(o) && t.sees(o):
		switch x.charge++; x.charge {
		case ghastWarning:
			t.plan(deed{do: ghastWarns})
		case ghastShot:
			x.charge = -ghastRest
			t.plan(deed{do: ghastShoots, other: o.ID, at: t.b.Pos})
		}
	case x.charge > 0:
		x.charge--
	}
	if open := x.charge > ghastWarning; open != x.open {
		x.open = open
		t.plan(deed{do: ghastOpens})
	}
}

// ghastSpot is some place around a ghast.
func (t *thought) ghastSpot() geom.Vec3 {
	some := func() float64 { return (t.m.mind.dice.share()*2 - 1) * ghastAround }
	return plus(t.b.Pos, geom.Vec3{X: some(), Y: some(), Z: some()})
}

// ghastRoams pushes a ghast towards some place, until something is in the way. Without next it stays with the one it has.
func (t *thought) ghastRoams(x *drifter, next func() geom.Vec3) {
	m, b := &t.m.mind, t.b
	if x.push--; x.push > 0 {
		return
	}
	x.push = ghastPushes + m.dice.below(ghastVary)
	sees := float64(ghastNear)
	if next != nil && (!x.roams || between(x.to, b.Pos) < 1) {
		x.to, sees = next(), math.Inf(1)
	}
	d := geom.Vec3{X: x.to.X - b.Pos.X, Y: x.to.Y - b.Pos.Y, Z: x.to.Z - b.Pos.Z}
	n := math.Sqrt(d.Squared())
	if x.roams = n > tiny && t.ghastMay(d, n, sees); x.roams {
		push := ghastPush * t.m.power(&t.w.s.known).airspeed / n
		b.Vel = plus(b.Vel, overlay(d, push, push, push))
	}
}

// ghastMay reports whether nothing is in the way of the whole body, as far as it sees.
func (t *thought) ghastMay(d geom.Vec3, far, sees float64) bool {
	for at := float64(ghastLook); ; at += ghastLook {
		f := min(at/far, 1)
		if !t.w.space.Free(t.b.Size.At(plus(t.b.Pos, overlay(d, f, f, f))), entity.Stance{}) {
			return false
		}
		if f == 1 || at >= sees {
			return true
		}
	}
}

// ghastDrifts moves a ghast by its speed. It is a moves hook.
func ghastDrifts(t *thought, _ gait) bool {
	t.m.Fallen = 0
	traits := entity.Traits{Stance: t.w.s.feet(t.e, &t.m.Living), Drag: float32(airDrag), Living: true}
	if !t.step(&t.drift, &traits, false) {
		return false
	}
	keeps := t.e.Keeps(ghastAirKeeps)
	if t.m.fluids.Water > 0 {
		keeps = ghastWaterKeeps
	} else if t.m.fluids.Lava > 0 {
		keeps = ghastLavaKeeps
	}
	t.b.Vel = overlay(t.b.Vel, keeps, keeps, keeps)
	return true
}

func ghastWarns(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.gunnerEvent(e, "SOUND_GHAST_WARNING")
}

func ghastOpens(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	s.mark(e, "Ghast", "DATA_IS_CHARGING", m.Nature.(*Ghast).open)
}

// ghastShoots lets a fireball begin in front of where the ghast was before it moved in this tick.
func ghastShoots(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	at := plus(d.at, overlay(geom.Rot{Yaw: e.Body.Rot.Yaw}.Direction(), ghastAhead, 0, ghastAhead))
	at.Y += float64(e.Body.Size.Height)/2 + ghastAbove
	shot := s.Shoot(s.Level(e), Shot{Kind: s.Types.ID("minecraft:fireball"), By: e, At: at, Way: gunnerWay(at, o), Force: ghastForce})
	if shot == nil {
		return
	}
	// A listener may have chosen another power.
	if x := shot.Logic.(*Projectile); x.Power == ghastPower {
		x.Power = float32(m.Nature.(*Ghast).Power)
	}
	if alive(e) {
		s.gunnerEvent(e, "SOUND_GHAST_FIREBALL")
	}
}

// ghastFireballLands lets a fireball burst, which kills a ghast when a player has sent it.
func ghastFireballLands(s *Entities, e *entity.Entity, x *Projectile, victim *entity.Entity) {
	if victim != nil {
		src := Source{Type: s.Damage(x.flight.harm).Type, By: s.shooterOf(e, x), Direct: e}
		if s.ghastOwn(victim, &src) {
			s.Hurt(victim, src, ghastOwnShot)
			victim = nil
		}
	}
	blazes(s, e, x, victim)
}

// ghastOwn reports whether a player has sent a fireball back to a ghast. It hurts although ghasts do not burn.
func (s *Entities) ghastOwn(e *entity.Entity, src *Source) bool {
	if _, ok := s.playerOf(src.By); !ok || src.Direct == nil || s.Types.Info(e.Type).Class != "Ghast" {
		return false
	}
	return s.Types.Info(src.Direct.Type).Class == "LargeFireball"
}
