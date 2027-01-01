package encounters

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// dragonMist is a cloud that a dragon leaves.
type dragonMist struct {
	power         int8 // of the harm
	radius, grows float32
	lasts         int32
}

var (
	dragonSpat     = dragonMist{power: 1, radius: 3, grows: 4.0 / 600, lasts: 600}
	dragonBreathed = dragonMist{radius: 5, lasts: dragonBreath}
)

const (
	dragonBallLasts = 1200
	dragonBallHigh  = 30 // blocks above the level where they vanish
	dragonBallNear  = 4  // blocks to somebody at whose feet the cloud appears
	dragonBreathAt  = 9  // blocks ahead of its feet
	dragonFeeds     = 32 // blocks around its body to a crystal
	dragonFedEvery  = 10 // ticks
	dragonLooksOdds = 10 // one of so many ticks for a closer crystal
	dragonShock     = 10 // damage when its crystal goes
	dragonCares     = 64 // blocks around a lost crystal
	dragonMistWaits = 20 // ticks
	dragonMistPause = 20 // ticks until somebody is hurt again
	dragonOwner     = "Owner"
	dragonBallPush  = 0.1 // blocks per tick, also the speed that it starts with
	dragonBallDrag  = 0.95
	dragonPushKey   = "acceleration_power"

	version263 = 5023 // version of the data of 26.3
)

// --- fireballs ----------------------------------------------------------------------------------------------------------

// spitDragon sends a fireball to a player.
func (s *Service) spitDragon(l *land, e *entity.Entity, p *entities.Player) {
	ents := s.env.Entities()
	from, to := s.dragonMouth(l, e), p.Body.Pos
	to.Y += float64(p.Body.Size.Height) / 2
	way := to.Minus(from)
	if far := length(way); far > 0 {
		way = way.Times(dragonBallPush / far)
	}
	ball, err := ents.Load(being("minecraft:dragon_fireball", from, yawOf(way)).Put("Motion", nbt.NewList(nbt.Double, way.X, way.Y, way.Z)).
		Put(dragonPushKey, dragonBallPush).Put(dragonOwner, e.UUID.Ints()))
	if err != nil {
		s.env.Warn("A dragon has no fireballs: %v", err)
		return
	}
	ball.Dim = l.Dim.Key
	if !s.ears.Spitting(e, ball) || ball.Removed != entity.Alive || !s.ears.Launching(ball, e) || ball.Removed != entity.Alive || ents.Enter(ball, l.Level) != nil {
		return
	}
	l.balls.add(ball)
	if !s.silent(e) {
		s.happen(l, e.Body.Pos, s.known.dragonShoots, 0)
	}
}

// runBalls moves the fireballs of dragons, but not in the tick in which they were spat.
func (s *Service) runBalls(l *land) {
	for _, e := range l.balls.list {
		if e.Logic == nil && e.Age > 0 && s.here(l, e) {
			s.runBall(l, e, l.balls.mind(e))
		}
	}
}

func (s *Service) runBall(l *land, e *entity.Entity, f *flight) {
	top := float64(l.Dim.MinY+l.Dim.Height()) + dragonBallHigh
	if f.age++; f.age > dragonBallLasts || e.Body.Pos.Y > top && s.data.Version.Data > version263 {
		s.env.Entities().Erase(e, entities.Despawned)
		return
	}
	push, ok := e.Extra.Float64(dragonPushKey)
	if !ok {
		push = dragonBallPush
	}
	if fast := length(e.Body.Vel); fast > 1e-5 {
		e.Body.Vel = e.Body.Vel.Times((1 + push/fast) * dragonBallDrag)
	}
	owner := dragonUUID(e, dragonOwner)
	var spares *entity.Entity
	if s.known.dives {
		spares = l.ents.ByUUID(owner)
	}
	if h, met := s.fly(l, e, f, spares, s.meetsBall); met {
		s.burstBall(l, e, f, &h)
	}
}

// burstBall lets a fireball leave a cloud where it has hit something.
func (s *Service) burstBall(l *land, e *entity.Entity, f *flight, h *entities.Impact) {
	if !s.ears.Striking(e, h) {
		if h.Entity != nil {
			f.struck = append(f.struck, h.Entity.ID)
		} else if s.here(l, e) { // there is no way through a block
			s.env.Entities().Erase(e, entities.HitTarget)
		}
		return
	}
	if !s.here(l, e) {
		return
	}
	at, owner := h.At, dragonUUID(e, dragonOwner)
	near := s.near(l, at, dragonBallNear, func(o *entity.Entity) bool { return entities.LivingOf(o) != nil && s.meetsBall(o) })
	if len(near) > 0 {
		at = near[0].Body.Pos
	}
	var heard int32
	if !s.silent(e) {
		heard = 1
	}
	c := s.leaveMist(l, at, owner, dragonSpat, func(c *entity.Entity) bool { return s.ears.Splitting(e, c, near) })
	if s.here(l, e) {
		s.env.Entities().Erase(e, entities.HitTarget)
	}
	if c != nil {
		s.happen(l, at, s.known.fireballSplashes, heard)
	}
}

// IsBall reports whether an entity is the fireball of a dragon that flies around.
func (s *Service) IsBall(e *entity.Entity) bool {
	l := s.landWith(e)
	return l != nil && e.Type == s.known.fireball && e.Logic == nil && s.here(l, e)
}

// HitBall lets such a fireball hit somebody from where it is.
func (s *Service) HitBall(e, o *entity.Entity) bool {
	l := s.landWith(e)
	if !s.IsBall(e) || e == o || !s.here(l, o) {
		return false
	}
	s.burstBall(l, e, l.balls.mind(e), &entities.Impact{Entity: o, At: e.Body.Pos})
	return true
}

// CanHitBall reports whether such a fireball hits somebody who is in its way. It hits nobody before it has left its dragon.
func (s *Service) CanHitBall(e, o *entity.Entity) bool {
	l := s.landWith(e)
	if !s.IsBall(e) || e == o || !s.here(l, o) {
		return false
	}
	f := l.balls.mind(e)
	return (f.away || l.ents.ByUUID(dragonUUID(e, dragonOwner)) == nil) && s.meetsBall(o) && !slices.Contains(f.struck, o.ID)
}

// meetsBall reports whether a fireball does not fly through an entity.
func (s *Service) meetsBall(o *entity.Entity) bool {
	switch o.Logic.(type) {
	case *entities.Cart, *entities.Boat:
		return true
	}
	life, p := entities.LivingOf(o), dragonPlayer(o)
	return life != nil && !life.Dead() && (p == nil || p.Mode != entities.Spectator)
}

// --- clouds -------------------------------------------------------------------------------------------------------------

// leaveMist returns nil when somebody objects.
func (s *Service) leaveMist(l *land, at geom.Vec3, owner entity.UUID, x dragonMist, ask func(*entity.Entity) bool) *entity.Entity {
	harm := nbt.NewCompound().Put("id", "minecraft:instant_damage").Put("amplifier", x.power).Put("duration", int32(1))
	c := being("minecraft:area_effect_cloud", at, 0).Put(dragonOwner, owner.Ints()).Put("potion_contents", nbt.NewCompound().Put("custom_effects", nbt.NewList(nbt.CompoundKind, harm))).
		Put("Radius", x.radius).Put("RadiusPerTick", x.grows).Put("RadiusOnUse", float32(0)).Put("Duration", x.lasts).Put("WaitTime", int32(dragonMistWaits)).Put("ReapplicationDelay", int32(dragonMistPause)).
		Put("custom_particle", nbt.NewCompound().Put("type", "minecraft:dragon_breath"))
	ents := s.env.Entities()
	e, err := ents.Load(c)
	if err != nil {
		s.env.Warn("A dragon leaves no cloud: %v", err)
		return nil
	}
	if e.Dim = l.Dim.Key; !ask(e) || e.Removed != entity.Alive {
		return nil
	}
	if ok, err := ents.Introduce(e, l.Level, entities.ByDefault); !ok || err != nil {
		return nil
	}
	return e
}

// breatheDragon lets the breath of a dragon sink to the ground when it is time, or finds the one from before a restart.
func (s *Service) breatheDragon(l *land, e *entity.Entity, m *dragonMind) {
	at, low := e.Body.Pos, e.Body.Pos.Y
	x, z := dragonAhead(e.Body.Rot.Yaw)
	at = at.Plus(geom.Vec3{X: x * dragonBreathAt, Y: 1, Z: z * dragonBreathAt})
	if ground, ok := l.space.Trace(at, geom.Vec3{X: at.X, Y: float64(l.Dim.MinY), Z: at.Z}); ok {
		low = ground.At.Y
	}
	if at.Y = low; !s.active(l, at) {
		return
	}
	mine := func(o *entity.Entity) bool {
		c, ok := o.Logic.(*entities.Cloud)
		return ok && c.Owner == e.UUID && c.Fades == 0
	}
	if old := s.near(l, at, dragonBreathAt, mine); len(old) > 0 {
		m.cloud, m.timer = old[0].ID, old[0].Age+dragonExhales
		return
	}
	if m.timer < dragonExhales {
		return
	}
	if c := s.leaveMist(l, at, e.UUID, dragonBreathed, func(c *entity.Entity) bool { return s.ears.Flaming(e, c) }); c != nil {
		m.cloud = c.ID
	}
}

func (s *Service) endBreath(l *land, m *dragonMind) {
	if c := l.ents.ByID(m.cloud); c != nil {
		s.env.Entities().Erase(c, entities.Despawned)
	}
	m.cloud = 0
}

// --- crystals -----------------------------------------------------------------------------------------------------------

// healDragon lets the closest crystal heal a dragon.
func (s *Service) healDragon(l *land, e *entity.Entity, m *dragonMind, phase int32) {
	if phase == dragonDying {
		m.heals = nil
		return
	}
	reach := entity.Grow(e.Body.Box(), dragonFeeds, dragonFeeds, dragonFeeds)
	if m.heals != nil && (!s.here(l, m.heals) || !entity.Overlap(reach, m.heals.Body.Box())) {
		m.heals = nil
	}
	if m.heals == nil || s.rand.IntN(dragonLooksOdds) == 0 {
		for _, o := range l.crystals.list {
			if s.here(l, o) && entity.Overlap(reach, o.Body.Box()) && (m.heals == nil || apart(o.Body.Pos, e.Body.Pos) < apart(m.heals.Body.Pos, e.Body.Pos)) {
				m.heals = o
			}
		}
	}
	if m.heals != nil && s.now%dragonFedEvery == 0 {
		s.env.Entities().Heal(e, 1, "ENDER_CRYSTAL")
	}
}

// shockDragon is what a dragon suffers when it loses the crystal that heals it. by may be nil.
func (s *Service) shockDragon(e, by *entity.Entity) {
	src := s.env.Entities().Damage("minecraft:explosion")
	src.By = by
	s.blowOnDragon(e, src, dragonShock, aim{whole: true})
}

// crystalLost hurts the dragon of the fight when a crystal healed it. One that broke by a hit makes all dragons of the End angry, too.
func (s *Service) crystalLost(l *land, crystal *entity.Entity, c crystalMind) {
	for _, e := range l.dragons.list {
		m := l.dragons.mind(e)
		lost := m.heals == crystal
		if lost {
			m.heals = nil
			if l.fight != nil && l.fight.dragon == e.UUID {
				s.shockDragon(e, c.by)
			}
		}
		if c.struck && (lost || l.end) && s.lives(l, e) {
			s.angerDragon(l, e, m, crystal.Body.Pos, c.by)
		}
	}
}

// angerDragon sets a dragon on whoever has broken a crystal, or on the closest player.
func (s *Service) angerDragon(l *land, e *entity.Entity, m *dragonMind, at geom.Vec3, by *entity.Entity) {
	phase, p := dragonPhase(e), dragonPlayer(by)
	if s.difficulty(l) == peaceful || phase > dragonTakesOff && phase != dragonCharges {
		return
	}
	if !s.dragonPrey(l, p) {
		prey := s.dragonFood(l, at, dragonCares)
		if len(prey) == 0 {
			return
		}
		p = prey[0]
	}
	m.target, m.timer, m.hunt = p.ID, 0, dragonHunt{}
	s.setDragonPhase(e, dragonStrafes)
}
