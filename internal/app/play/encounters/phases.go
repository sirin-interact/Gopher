package encounters

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	dragonFlips    = 8   // one of so many times it turns round
	dragonTouches  = 1   // blocks to its perch
	dragonHeadTurn = 75  // most degrees between its head and its body
	dragonNotices  = 20  // blocks around its perch
	dragonWatches  = 128 // blocks that it sees from there
	dragonListens  = 25  // ticks on its perch before it roars
	dragonWaits    = 99
	dragonRoarsFor = 40
	dragonExhales  = 10 // ticks until its breath is there
	dragonBreath   = 200
	dragonBreaths  = 4
	dragonPassed   = 10
	dragonLooksTo  = 46  // blocks in front of its head where it takes off to
	dragonLooksUp  = 114 // y of that place

	dragonGivesUp   = 2400 // ticks to land, to take off or to hunt somebody
	dragonDiesAfter = 400
)

// thinkDragon is one tick of a dragon that has a will. What it does next begins at once.
func (s *Service) thinkDragon(l *land, e *entity.Entity, m *dragonMind, phase int32) {
	for range dragonHovers { // it cannot want more than that in a tick
		next := s.wantsDragon(l, e, m, phase)
		if !s.lives(l, e) || dragonPhase(e) != phase {
			return
		}
		if next == phase {
			break
		}
		if s.setDragonPhase(e, next); !s.lives(l, e) || dragonPhase(e) == phase {
			break
		}
		phase = dragonPhase(e)
		s.beginDragon(l, m, phase)
		m.timer++
	}
	if s.lives(l, e) {
		m.climb(e.Body.Pos.Y)
		s.flyDragon(l, e, m, phase)
		m.left = e.Body.Pos.Y
	}
}

// beginDragon is called when a dragon does something else than in the last tick.
func (s *Service) beginDragon(l *land, m *dragonMind, phase int32) {
	if m.phase == dragonBreathes {
		s.endBreath(l, m)
	}
	m.phase, m.timer, m.hunt = phase, 0, dragonHunt{}
}

// wantsDragon returns the phase that a dragon is in from now on, and chooses where it flies to.
func (s *Service) wantsDragon(l *land, e *entity.Entity, m *dragonMind, phase int32) int32 {
	at := e.Body.Pos
	switch phase {
	case dragonCircles:
		return s.circleDragon(l, e, m)
	case dragonStrafes:
		return s.strafeDragon(l, e, m)
	case dragonApproaches:
		if m.timer == 1 {
			s.dragonApproach(l, e, m)
		} else if dragonArrives(e, m) && !s.nextDragonPlace(m) || m.timer >= dragonGivesUp {
			return dragonLands
		}
	case dragonLands:
		if m.goal = s.dragonPerch(l, m); apart(at, m.goal) < dragonTouches {
			m.breaths = 0
			return dragonLooks
		}
		if m.timer >= dragonGivesUp {
			return dragonTakesOff
		}
	case dragonTakesOff:
		if m.timer == 1 {
			s.dragonLeaves(l, e, m)
		} else if apart(at, s.dragonPerch(l, m)) > dragonAt || m.timer >= dragonGivesUp {
			return dragonCircles
		}
	case dragonCharges:
		if m.timer == 1 {
			prey := s.dragonSpots(l, e)
			if all := s.dragonFood(l, at, dragonSees); prey == nil && len(all) > 0 {
				prey = all[0]
			}
			if prey == nil {
				return dragonCircles
			}
			m.goal, m.passed = prey.Body.Pos, 0
		}
		if m.passed >= dragonPassed {
			return dragonCircles
		}
		if m.passed > 0 {
			m.passed++
		}
		if dragonArrives(e, m) { // it goes on for a while, but less the longer it stays there
			m.passed++
		}
	case dragonDying:
		m.goal = s.dragonPerch(l, m)
		if far := apart(at, m.goal); far < dragonAt || far > dragonSees || m.timer >= dragonDiesAfter {
			s.finishDragon(l, e)
		}
	case dragonHovers:
		if m.timer == 1 {
			m.goal = at
		}
	case dragonBreathes, dragonLooks, dragonRoars:
		return s.sitDragon(l, e, m, phase)
	}
	return phase
}

// dragonPerch returns where a dragon lands, which a plugin may have chosen.
func (s *Service) dragonPerch(l *land, m *dragonMind) geom.Vec3 {
	if m.podium != nil {
		return *m.podium
	}
	return s.dragonLanding(l)
}

// dragonLanding returns where a dragon comes down, outside of the End in the middle of the world.
func (s *Service) dragonLanding(l *land) geom.Vec3 {
	var at geom.BlockPos
	if f := l.fight; f != nil && f.portal != nil {
		at = *f.portal
	}
	if c := l.Blocks.Column(at.Chunk()); c != nil {
		at.Y = c.Height(world.MotionBlocking, at.X, at.Z)
	}
	return at.Foot()
}

// dragonCrystals counts the crystals on the spikes. After the fight they do not matter.
func (s *Service) dragonCrystals(l *land) (n int) {
	if l.fight == nil || l.fight.killed {
		return 0
	}
	for _, e := range l.crystals.list {
		if s.here(l, e) && spikeUnder(under(e)) {
			n++
		}
	}
	return n
}

// dragonFood returns those whom a dragon can hunt, the closest first.
func (s *Service) dragonFood(l *land, at geom.Vec3, reach float64) []*entities.Player {
	return slices.DeleteFunc(s.people(l, at, reach), func(p *entities.Player) bool { return p.Mode == entities.Creative })
}

// dragonSpots returns the closest of those whom a dragon can hunt and sees, nil if there is none.
func (s *Service) dragonSpots(l *land, e *entity.Entity) *entities.Player {
	eyes := s.eyes(e)
	for _, p := range s.dragonFood(l, e.Body.Pos, dragonSees) {
		if to := s.eyes(p.Entity); apart(eyes, to) <= dragonWatches && l.space.Clear(eyes, to) {
			return p
		}
	}
	return nil
}

func (s *Service) circleDragon(l *land, e *entity.Entity, m *dragonMind) int32 {
	if m.timer > 1 && !dragonArrives(e, m) {
		return dragonCircles
	}
	if m.timer > 1 && s.nextDragonPlace(m) {
		return dragonCircles
	}
	if m.timer > 1 {
		crystals := s.dragonCrystals(l)
		if s.rand.IntN(3+crystals) == 0 {
			return dragonApproaches
		}
		if prey := s.dragonFood(l, s.dragonPerch(l, m), dragonSees); len(prey) > 0 && s.wantsPrey(l, m, prey[0], crystals) {
			m.target = prey[0].ID
			return dragonStrafes
		}
	}
	s.roundDragon(l, e, m)
	return dragonCircles
}

// wantsPrey reports whether a dragon hunts somebody. The closer they are to where it lands the more often it does.
func (s *Service) wantsPrey(l *land, m *dragonMind, p *entities.Player, crystals int) bool {
	return s.rand.IntN(2+crystals) == 0 || apart(p.Body.Pos, s.dragonPerch(l, m)) < dragonNotices && s.rand.IntN(2) == 0
}

func (s *Service) strafeDragon(l *land, e *entity.Entity, m *dragonMind) int32 {
	p, at := dragonPlayer(l.ents.ByID(m.target)), e.Body.Pos
	if m.timer >= dragonGivesUp || !s.dragonPrey(l, p) {
		return dragonCircles
	}
	to := p.Body.Pos
	if m.timer <= 1 {
		ring := s.dragonRing(l)
		last := geom.Vec3{X: math.Floor(to.X), Y: math.Floor(to.Y), Z: math.Floor(to.Z)}
		m.way = append(ring.way(ring.closest(at), ring.closest(to)), last)
		s.nextDragonPlace(m)
	} else {
		if len(m.way) == 0 {
			m.goal = dragonClosesIn(e.Body, p.Body)
		}
		if dragonArrives(e, m) && !s.nextDragonPlace(m) {
			s.roundDragon(l, e, m)
		}
	}
	if !s.dragonShoots(l, e, p, &m.hunt) {
		return dragonStrafes
	}
	s.spitDragon(l, e, p)
	return dragonCircles
}

// dragonPrey reports whether a dragon can hunt a player.
func (s *Service) dragonPrey(l *land, p *entities.Player) bool {
	return p != nil && s.here(l, p.Entity) && !p.Dead() && p.Mode != entities.Spectator && p.Mode != entities.Creative
}

// dragonApproach leads a dragon to where its landing starts, on the side that is away from the closest player.
func (s *Service) dragonApproach(l *land, e *entity.Entity, m *dragonMind) {
	ring, perch := s.dragonRing(l), s.dragonPerch(l, m)
	to := 0
	if ring.first > 0 {
		to = dragonOuter + dragonInner
	}
	if prey := s.dragonFood(l, perch, dragonSees); len(prey) > 0 {
		way := perch.Minus(prey[0].Body.Pos)
		if far := math.Hypot(way.X, way.Z); far > 0 {
			to = ring.closest(geom.Vec3{X: perch.X + way.X/far*dragonLooksTo, Y: dragonLooksUp, Z: perch.Z + way.Z/far*dragonLooksTo})
		}
	}
	m.way = ring.way(ring.closest(e.Body.Pos), to)
	s.nextDragonPlace(m)
}

// dragonLeaves lets a dragon take off to where its head looks.
func (s *Service) dragonLeaves(l *land, e *entity.Entity, m *dragonMind) {
	ring, perch := s.dragonRing(l), s.dragonPerch(l, m)
	x, z := dragonAhead(e.Body.HeadYaw)
	to := ring.closest(geom.Vec3{X: perch.X + x*dragonLooksTo, Y: dragonLooksUp, Z: perch.Z + z*dragonLooksTo})
	m.way = ring.way(ring.closest(e.Body.Pos), to)
	s.nextDragonPlace(m)
}

// sitDragon is what a dragon does on its perch.
func (s *Service) sitDragon(l *land, e *entity.Entity, m *dragonMind, phase int32) int32 {
	switch phase {
	case dragonBreathes:
		if m.timer == 1 || m.timer == dragonExhales {
			s.breatheDragon(l, e, m)
		}
		if m.timer < dragonBreath {
			return phase
		}
		if m.breaths++; m.breaths >= dragonBreaths {
			return dragonTakesOff
		}
		return dragonLooks
	case dragonRoars:
		if m.timer > dragonRoarsFor {
			return dragonBreathes
		}
		return phase
	}
	prey := s.dragonFood(l, e.Body.Pos, dragonSees)
	near := len(prey) > 0 && apart(prey[0].Body.Pos, e.Body.Pos) <= dragonNotices
	if m.goal = e.Body.Pos; near {
		m.goal = prey[0].Body.Pos
	}
	switch {
	case near && m.timer > dragonListens:
		return dragonRoars
	case m.timer <= dragonWaits:
		return phase
	case s.dragonSpots(l, e) != nil:
		return dragonCharges
	}
	return dragonTakesOff
}
