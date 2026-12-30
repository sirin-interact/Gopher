package encounters

import (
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
	dragonSpat     = dragonMist{power: 1, radius: 3, grows: 2.0 / 600, lasts: 600}
	dragonBreathed = dragonMist{radius: 5, lasts: dragonBreath}
)

const (
	dragonBallLasts = 1200
	dragonBallNear  = 4  // blocks to somebody at whose feet the cloud appears
	dragonBreathAt  = 5  // blocks ahead of its head
	dragonBreathLow = 16 // blocks that the breath sinks down at most
	dragonFeeds     = 32 // blocks around its body to a crystal
	dragonFedEvery  = 10 // ticks
	dragonLooksOdds = 10 // one of so many ticks for a closer crystal
	dragonShock     = 10 // damage when its crystal goes
	dragonCares     = 64 // blocks around a lost crystal
	dragonMistWaits = 10 // ticks
	dragonMistPause = 20 // ticks until somebody is hurt again
	dragonOwner     = "Owner"
)

// --- fireballs ----------------------------------------------------------------------------------------------------------

// spitDragon sends a fireball to a player.
func (s *Service) spitDragon(l *land, e *entity.Entity, from geom.Vec3, p *entities.Player) {
	ents := s.env.Entities()
	to := p.Body.Pos
	to.Y += float64(p.Body.Size.Height) / 2
	way := minus(to, from)
	if far := length(way); far > 0 {
		way = times(way, 1/far)
	}
	ball, err := ents.Load(being("minecraft:dragon_fireball", from, yawOf(way)).Put("Motion", nbt.NewList(nbt.Double, way.X, way.Y, way.Z)).Put(dragonOwner, uuidInts(e.UUID)))
	if err != nil {
		s.env.Warn("A dragon has no fireballs: %v", err)
		return
	}
	ball.Dim = l.Dim.Key
	if !s.ears.Launching(ball, e) || ball.Removed != entity.Alive || ents.Enter(ball, l.Level) != nil {
		return
	}
	l.balls.add(ball)
	if !s.silent(e) {
		s.happen(l, e.Body.Pos, s.known.dragonShoots, 0)
	}
}

// runBalls moves the fireballs of dragons.
func (s *Service) runBalls(l *land) {
	for _, e := range l.balls.list {
		if e.Logic == nil && s.here(l, e) {
			s.runBall(l, e, l.balls.mind(e))
		}
	}
}

func (s *Service) runBall(l *land, e *entity.Entity, f *flight) {
	if f.age++; f.age > dragonBallLasts {
		s.env.Entities().Erase(e, entities.Despawned)
		return
	}
	owner := dragonUUID(e, dragonOwner)
	h, met := s.fly(l, e, f, l.ents.ByUUID(owner), s.meetsBall)
	if !met {
		return
	}
	if !s.ears.Striking(e, &h) {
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
	at := h.At
	if near := s.near(l, at, dragonBallNear, func(o *entity.Entity) bool { return entities.LivingOf(o) != nil && s.meetsBall(o) }); len(near) > 0 {
		at = near[0].Body.Pos
	}
	s.env.Entities().Erase(e, entities.HitTarget)
	s.happen(l, at, s.known.fireballSplashes, 0)
	s.leaveMist(l, at, owner, dragonSpat)
}

// meetsBall reports whether a fireball does not fly through an entity.
func (s *Service) meetsBall(o *entity.Entity) bool {
	switch o.Logic.(type) {
	case *entities.Cart, *entities.Boat:
		return true
	}
	life, p := entities.LivingOf(o), dragonPlayer(o)
	return life != nil && !life.Dead() && o.Type != s.known.dragon && (p == nil || p.Mode != entities.Spectator)
}

// --- clouds -------------------------------------------------------------------------------------------------------------

func (s *Service) leaveMist(l *land, at geom.Vec3, owner entity.UUID, x dragonMist) *entity.Entity {
	harm := nbt.NewCompound().Put("id", "minecraft:instant_damage").Put("amplifier", x.power).Put("duration", int32(1))
	c := being("minecraft:area_effect_cloud", at, 0).Put(dragonOwner, uuidInts(owner)).Put("potion_contents", nbt.NewCompound().Put("custom_effects", nbt.NewList(nbt.CompoundKind, harm))).
		Put("Radius", x.radius).Put("RadiusPerTick", x.grows).Put("RadiusOnUse", float32(0)).Put("Duration", x.lasts).Put("WaitTime", int32(dragonMistWaits)).Put("ReapplicationDelay", int32(dragonMistPause)).
		Put("custom_particle", nbt.NewCompound().Put("type", "minecraft:dragon_breath"))
	ents := s.env.Entities()
	e, err := ents.Load(c)
	if err != nil {
		s.env.Warn("A dragon leaves no cloud: %v", err)
		return nil
	}
	if ents.Enter(e, l.Level) != nil {
		return nil
	}
	return e
}

// breatheDragon lets the breath of a dragon sink to the ground, or finds the one from before a restart.
func (s *Service) breatheDragon(l *land, e *entity.Entity, m *dragonMind) {
	at := dragonMouth(&e.Body)
	x, z := dragonAhead(e.Body.Rot.Yaw)
	at.X, at.Z = at.X+x*dragonBreathAt, at.Z+z*dragonBreathAt
	low := e.Body.Pos.Y
	if ground, ok := l.space.Trace(at, geom.Vec3{X: at.X, Y: at.Y - dragonBreathLow, Z: at.Z}); ok {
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
		m.cloud, m.timer = old[0].ID, old[0].Age+1
		return
	}
	if c := s.leaveMist(l, at, e.UUID, dragonBreathed); c != nil {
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

// healDragon lets the closest crystal heal a dragon, and hurts it when that one is gone.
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

// crystalLost hurts the dragon that a crystal healed. One that broke by a hit makes all dragons of the End angry, too.
func (s *Service) crystalLost(l *land, crystal *entity.Entity, c crystalMind) {
	for _, e := range l.dragons.list {
		m := l.dragons.mind(e)
		lost := m.heals == crystal
		if lost {
			m.heals = nil
			s.shockDragon(e, c.by)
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
		prey := s.people(l, at, dragonCares)
		if len(prey) == 0 {
			return
		}
		p = prey[0]
	}
	m.target, m.timer, m.aimed = p.ID, 0, 0
	s.setDragonPhase(e, dragonStrafes)
}
