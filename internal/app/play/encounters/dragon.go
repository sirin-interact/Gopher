package encounters

import (
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// What a dragon does, as it is saved and as clients know it.
const (
	dragonCircles int32 = iota
	dragonStrafes
	dragonApproaches
	dragonLands
	dragonTakesOff
	dragonBreathes
	dragonLooks
	dragonRoars
	dragonCharges
	dragonDying // on its last flight
	dragonHovers
)

// Saved keys of a dragon.
const (
	dragonPhaseKey  = "DragonPhase"
	dragonDeathKey  = "DragonDeathTime"
	dragonPatience  = "sitting_damage_received"
	dragonRewardKey = "Gopher.Reward" // experience that its death gives
	dragonHunterKey = "Gopher.Hunter" // the player who has killed it, as long as it flies home
)

const (
	dragonFalls     = 200 // ticks from its death until it is gone
	dragonPays      = 155 // tick of its death from which on it leaves experience
	dragonPaysEvery = 5
	dragonAscends   = 0.1
	dragonLeastHit  = 0.01
	dragonPatient   = 0.25 // of its health that it loses before it leaves its perch
	dragonOnFire    = 20   // ticks that something burns which bounces off
	dragonTooMuch   = 3.4e38
	dragonCalls     = 80 // ticks that it is quiet at least
)

// dragonMind is what a dragon knows until the server stops.
type dragonMind struct {
	known   bool
	phase   int32 // that the ticks belong to
	goal    geom.Vec3
	way     []geom.Vec3 // where it flies to after that
	places  int32       // that it has set out for
	hunt    dragonHunt
	bent    float32     // degrees that its body has just turned, or a tenth of that on its perch, which bends its neck
	heights [11]float64 // where it was before the last ticks, the latest one first
	left    float64     // where its last tick left it
	back    bool        // it flies the other way round
	stuck   bool        // something holds it up that it cannot break
	quiet   int32       // ticks since its last call, from below 0 on
	timer   int32       // ticks in this phase
	passed  int32       // grows since it has been where it charges
	breaths int32
	heals   *entity.Entity // the crystal that heals it
	target  entity.ID
	cloud   entity.ID  // of its breath
	podium  *geom.Vec3 // where it lands for a plugin
}

// newDragon returns nil when somebody objects.
func (s *Service) newDragon(l *land, at geom.Vec3) *entity.Entity {
	e := s.create(l, being("minecraft:ender_dragon", at, s.rand.Float32()*360-180).Put(dragonPhaseKey, dragonCircles), entities.Naturally)
	if e != nil {
		l.dragons.add(e)
	}
	return e
}

// dragonPhase returns what a dragon does. One that was summoned hovers.
func dragonPhase(e *entity.Entity) int32 {
	n, ok := e.Extra.Int32(dragonPhaseKey)
	if !ok || n < 0 || n > dragonHovers {
		return dragonHovers
	}
	return n
}

// dragonUUID returns who is saved under a key.
func dragonUUID(e *entity.Entity, name string) entity.UUID {
	v, _ := e.Extra.Get(name)
	id, _ := entity.ReadUUID(v)
	return id
}

// setDragonPhase lets a dragon do something else unless somebody objects, who may also choose what it does.
func (s *Service) setDragonPhase(e *entity.Entity, phase int32) {
	l := s.landWith(e)
	if l != nil && !s.here(l, e) {
		return
	}
	if was := dragonPhase(e); was != phase {
		now := uint8(phase)
		if !s.ears.Phasing(e, uint8(was), &now) || l != nil && !s.here(l, e) || dragonPhase(e) != was || int32(now) > dragonHovers {
			return
		}
		phase = int32(now)
	}
	extra(e).Put(dragonPhaseKey, phase)
	e.SetInt(s.known.phase, phase)
}

func dragonSits(phase int32) bool {
	return phase == dragonBreathes || phase == dragonLooks || phase == dragonRoars
}

// dragonRests reports whether a dragon does not fly around.
func dragonRests(phase int32) bool { return phase == dragonHovers || dragonSits(phase) }

func (s *Service) runDragons(l *land) {
	for _, e := range l.dragons.list {
		if s.here(l, e) {
			s.leadDragon(l, e, l.dragons.mind(e))
		}
	}
}

func (s *Service) leadDragon(l *land, e *entity.Entity, m *dragonMind) {
	mob, phase := e.Logic.(*entities.Mob), dragonPhase(e)
	mob.Aloof = true
	front := s.dragonFront(l, e)
	// Plugins change only what clients see. A phase that has just changed by itself or by a command counts more.
	fresh := m.known && phase == m.phase || !m.known && !e.Extra.Has(dragonPhaseKey)
	if shown, ok := e.Meta[s.known.phase].(int32); ok && fresh && shown != phase && shown >= 0 && shown <= dragonHovers {
		phase = shown
		s.setDragonPhase(e, phase)
	}
	e.SetInt(s.known.phase, phase)
	if !m.known {
		m.known, m.phase = true, phase
		m.level(e.Body.Pos.Y)
	}
	if !s.active(l, e.Body.Pos) {
		return
	}
	if mob.Dead() {
		s.fadeDragon(l, e, mob)
		return
	}
	if e.Extra.Has(dragonRewardKey) { // somebody has kept it alive
		e.Extra.Delete(dragonRewardKey)
	}
	if mob.Ailing() {
		if s.env.Entities().ClearEffects(e, entities.ByUnknown); !s.lives(l, e) {
			return
		}
	}
	if phase != m.phase {
		if s.beginDragon(l, m, phase); !s.lives(l, e) {
			return
		}
	}
	if mob.Still {
		e.Body.Vel, e.Next.Vel, m.bent = geom.Vec3{}, geom.Vec3{}, 0
		m.level(e.Body.Pos.Y)
		if phase == dragonDying { // it cannot fly home
			s.finishDragon(l, e)
		}
		return
	}
	if !s.known.dives { // clients hear of the head as it was before the body turned
		e.Body.HeadYaw = turned(e.Body.Rot.Yaw, e.Body.HeadYaw, dragonHeadTurn)
	}
	if m.quiet++; s.rand.Int32N(1000) < m.quiet {
		m.quiet = -dragonCalls
		s.dragonSays(l, e, "minecraft:entity.ender_dragon.ambient", 5, s.voice())
	}
	m.timer++
	if s.healDragon(l, e, m, phase); !s.lives(l, e) || dragonPhase(e) != phase {
		return
	}
	if s.thinkDragon(l, e, m, phase); !s.here(l, e) {
		return
	}
	if s.touchDragon(l, e, dragonPhase(e), front); s.lives(l, e) {
		s.crashDragon(l, e, m)
	}
}

// dragonSays lets those around hear a dragon that is not silent.
func (s *Service) dragonSays(l *land, e *entity.Entity, name key.Key, volume, pitch float32) {
	if !s.silent(e) {
		s.play(l, e.Body.Pos, name, volume, pitch)
	}
}

// --- hits ---------------------------------------------------------------------------------------------------------------

// dragonCut returns the damage that is left of most hits.
func dragonCut(points float32) float32 { return points/4 + min(1, points) }

// hitsDragon says whether a hit counts, before anybody else is asked. It may change the hit.
func (s *Service) hitsDragon(l *land, e *entity.Entity, h *entities.Hit) bool {
	k, a, phase := &s.known, s.aim, dragonPhase(e)
	if a.dragon != e.ID {
		a = aim{part: -1}
	}
	if a.ends || h.Type == k.killed && h.Amount >= dragonTooMuch {
		h.Unseen = true
		return true
	}
	p := dragonPlayer(h.By)
	if phase == dragonDying || p == nil && !k.hurtsDragon.has(h.Type) {
		return false
	}
	if dragonSits(phase) && s.dragonDeflects(h) {
		if h.Direct != nil {
			if x, ok := h.Direct.Logic.(*entities.Projectile); ok {
				x.Fire = max(x.Fire, dragonOnFire)
			}
		}
		return false
	}
	if a.whole {
		return true
	}
	mob, part := e.Logic.(*entities.Mob), dragonBody
	if limb := mob.Limb(); limb >= 0 && k.blasts.has(h.Type) {
		part = limb
	} else if a.part >= 0 && a.direct == h.Direct {
		part = a.part
	} else if p != nil && h.Direct == nil && !k.blasts.has(h.Type) && s.env.Entities().Strikes(p, e) { // a client that knows no parts
		s.shapeDragon(l, e)
		closest, far := closestPart(e, s.eyes(p.Entity))
		if far >= s.env.Entities().ReachOf(p) {
			return false
		}
		part = closest
	}
	if part != dragonHead && (part != dragonNeck || !k.wholeNeck) {
		before := float32(0)
		if mob.Pause() > mob.MostPause()/2 { // the hit holds only what is more than the last one
			before = mob.LastHurt()
		}
		h.Amount = dragonCut(h.Amount+before) - dragonCut(before)
	}
	return h.Amount >= dragonLeastHit
}

// dragonDeflects reports whether something does nothing to a dragon on its perch.
func (s *Service) dragonDeflects(h *entities.Hit) bool {
	if s.known.sparesPerched != nil {
		return s.known.sparesPerched.has(h.Type)
	}
	return h.Direct != nil && s.known.arrows.has(h.Direct.Type)
}

func dragonPlayer(e *entity.Entity) *entities.Player {
	if e == nil {
		return nil
	}
	p, _ := e.Logic.(*entities.Player)
	return p
}

// dragonHit is called when nobody objected to a hit.
func (s *Service) dragonHit(l *land, e *entity.Entity, h *entities.Hit) {
	if h.Unseen || !s.lives(l, e) {
		return
	}
	mob := e.Logic.(*entities.Mob)
	if h.Amount >= mob.Health { // it cries when it dies
		return
	}
	l.dragons.mind(e).quiet = -dragonCalls
	if mob.Pause() <= mob.MostPause()/2 {
		s.dragonSays(l, e, "minecraft:entity.ender_dragon.hurt", 5, s.voice())
	}
	if dragonRests(dragonPhase(e)) {
		had, _ := e.Extra.Float64(dragonPatience)
		if had += float64(h.Amount); !(had <= dragonPatient*float64(s.mostHealth(e))) {
			had = 0
			s.setDragonPhase(e, dragonTakesOff)
		}
		extra(e).Put(dragonPatience, float32(had))
	}
}

// --- death --------------------------------------------------------------------------------------------------------------

// dragonDies is the whole answer to whether a dragon dies. next asks everybody else.
func (s *Service) dragonDies(l *land, e *entity.Entity, d *entities.Death, next func() bool) bool {
	phase, killed := dragonPhase(e), d.Source.Type == s.known.killed
	fell := s.aim.ends && s.aim.dragon == e.ID
	ends := fell || !killed && dragonRests(phase)
	if fell || killed {
		d.Unseen, d.Cry.Plays = true, false // everybody hears it
	} else {
		d.Cry.Name, d.Cry.Source, d.Cry.Volume, d.Cry.Pitch = "minecraft:entity.generic.death", hostile, 5, s.voice()
	}
	if !ends && !killed { // it first flies home
		s.env.Entities().SetHealth(e, 1)
		s.setDragonPhase(e, dragonDying)
		s.env.Entities().Fall(e, d.Cry)
		extra(e).Delete(dragonHunterKey)
		life := entities.LivingOf(e)
		if p := dragonPlayer(l.ents.ByID(life.Attacker())); p != nil && life.ByPlayer(e) {
			extra(e).Put(dragonHunterKey, p.UUID.Ints())
			s.env.Feats.Tell(p.Entity, feat.Feat{Kind: "minecraft:player_killed_entity", Entity: e})
		}
		return false
	}
	if d.Experience = 0; ends && s.rule(l, "minecraft:mob_drops") {
		d.Experience = s.worth(l, e)
	}
	if !next() {
		if dragonPhase(e) == dragonDying {
			s.setDragonPhase(e, dragonCircles)
		}
		return false
	}
	if ends {
		extra(e).Put(dragonRewardKey, d.Experience)
		d.Experience = 0
	} else {
		extra(e).Put(dragonDeathKey, int32(dragonFalls-1))
	}
	return true
}

// finishDragon is the last blow at the end of the last flight, the only one that others hear of as a death.
func (s *Service) finishDragon(l *land, e *entity.Entity) {
	ents := s.env.Entities()
	src := ents.Damage(entities.Killed)
	src.By = l.ents.ByUUID(dragonUUID(e, dragonHunterKey))
	s.blowOnDragon(e, src, dragonTooMuch, aim{ends: true})
	if s.lives(l, e) { // whoever kept it alive wants all of it
		s.setDragonPhase(e, dragonCircles)
		ents.SetHealth(e, s.mostHealth(e))
	}
}

// blowOnDragon is damage that we deal ourselves, whatever hurt the dragon just before.
func (s *Service) blowOnDragon(e *entity.Entity, src entities.Source, points float32, how aim) {
	was := s.aim // somebody who hears of one blow may cause another
	how.dragon, how.part = e.ID, -1
	entities.LivingOf(e).SetPause(0)
	s.aim = how
	s.env.Entities().Hurt(e, src, points)
	s.aim = was
}

// fadeDragon is one tick of a dead dragon.
func (s *Service) fadeDragon(l *land, e *entity.Entity, mob *entities.Mob) {
	mob.DeadFor = 1 // or its body goes like any other
	x := extra(e)
	age, _ := x.Int32(dragonDeathKey)
	if !s.known.stays {
		age = min(age, dragonFalls-1)
	}
	age++
	b, at := e.Body, e.Body.Pos
	b.Vel = geom.Vec3{Y: dragonAscends}
	b.Pos.Y += dragonAscends
	if s.move(l, e, b); !s.here(l, e) { // in another land its death goes on with the same tick
		return
	}
	x.Put(dragonDeathKey, age)
	if age == 1 && !s.silent(e) {
		s.everywhere(l, at, s.known.dragonDies)
	}
	reward, _ := x.Int32(dragonRewardKey)
	share := reward / 25 * 2 // 8 of 100, ten times
	if age >= dragonPays && age%dragonPaysEvery == 0 {
		if s.env.Entities().Award(l.Level, e.Body.Pos, share); !s.here(l, e) {
			return
		}
	}
	if age == dragonFalls {
		s.env.Entities().Erase(e, entities.Died)
		s.dragonGone(l, e)
		s.env.Entities().Award(l.Level, e.Body.Pos, reward-10*share)
	}
}
