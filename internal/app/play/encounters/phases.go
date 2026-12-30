package encounters

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// dragonGait is how a dragon moves in a phase.
type dragonGait struct {
	speed float64 // blocks per tick
	turn  float32 // most degrees per tick
	steep bool    // it gets down fast in every version
}

var dragonGaits = [dragonHovers + 1]dragonGait{
	dragonCircles:    {speed: 0.6, turn: 4},
	dragonStrafes:    {speed: 0.6, turn: 4},
	dragonApproaches: {speed: 0.6, turn: 6, steep: true},
	dragonLands:      {speed: 0.6, turn: 8, steep: true},
	dragonTakesOff:   {speed: 0.6, turn: 4, steep: true},
	dragonLooks:      {turn: 3},
	dragonCharges:    {speed: 1.5, turn: 8},
	dragonDying:      {speed: 1, turn: 8, steep: true},
}

const (
	dragonNodes      = 12 // of its ring
	dragonRing       = 60 // blocks from the middle of the ring, as long as there are crystals
	dragonNarrowRing = 30
	dragonLowest     = 73 // y of the ring
	dragonOver       = 10 // blocks that the ring is above its perch, and that its height varies
	dragonThinks     = 4  // nodes between two decisions
	dragonAt         = 10 // blocks to a node that count as reached
	dragonSees       = 150
	dragonRange      = 110 // blocks that it never leaves, inside of the arena

	dragonBehind   = 20 // blocks from its perch where it starts to land
	dragonAbove    = 15
	dragonTouches  = 1.5 // blocks to its perch
	dragonShoots   = 64
	dragonAims     = 5  // ticks
	dragonNarrow   = 10 // degrees
	dragonHeadTurn = 75 // most degrees between its head and its body
	dragonNotices  = 20 // blocks around its perch
	dragonListens  = 25 // ticks on its perch before it roars
	dragonWaits    = 100
	dragonRoarsFor = 40
	dragonExhales  = 10 // ticks until its breath is there
	dragonBreath   = 200
	dragonBreaths  = 4
	dragonReached  = 5 // blocks to where it charges

	dragonGivesUp    = 600 // ticks to land or take off
	dragonLosesPrey  = 400
	dragonChargesFor = 200
	dragonDiesAfter  = 400
)

// thinkDragon is one tick of a dragon that has a will. What it does next begins in the next tick.
func (s *Service) thinkDragon(l *land, e *entity.Entity, m *dragonMind, phase int32) {
	at, perch, calm := e.Body.Pos, s.dragonLanding(l), s.difficulty(l) == peaceful
	next := phase
	switch phase {
	case dragonCircles:
		next = s.circleDragon(l, e, m, perch, calm)
	case dragonStrafes:
		next = s.strafeDragon(l, e, m, calm)
	case dragonApproaches:
		if m.timer == 1 {
			m.goal = s.dragonApproach(l, at, perch)
		}
		if apart(at, m.goal) < dragonAt || m.timer >= dragonGivesUp {
			next = dragonLands
		}
	case dragonLands:
		if m.goal = perch; apart(at, perch) < dragonTouches {
			b := e.Body
			b.Pos, b.Vel = perch, geom.Vec3{}
			s.move(l, e, b)
			m.breaths = 0
			s.setDragonPhase(e, dragonLooks)
			return
		}
		if m.timer >= dragonGivesUp {
			next = dragonTakesOff
		}
	case dragonTakesOff:
		if m.timer == 1 {
			s.nextDragonNode(l, m, perch)
		}
		if apart(at, perch) > dragonAt || m.timer >= dragonGivesUp {
			next = dragonCircles
		}
	case dragonCharges:
		if m.timer == 1 {
			prey := s.people(l, at, dragonSees)
			if len(prey) == 0 {
				next = dragonCircles
				break
			}
			m.goal = prey[0].Body.Pos
		}
		if calm || apart(at, m.goal) < dragonReached || m.timer >= dragonChargesFor {
			next = dragonCircles
		}
	case dragonDying:
		m.goal = perch
		if far := apart(at, perch); far < dragonAt || far > dragonSees || m.timer >= dragonDiesAfter {
			s.finishDragon(l, e)
		}
	case dragonBreathes, dragonLooks, dragonRoars:
		next = s.sitDragon(l, e, m, phase, calm)
	}
	if !s.here(l, e) {
		return
	}
	if next != phase && dragonPhase(e) == phase {
		if s.setDragonPhase(e, next); !s.lives(l, e) {
			return
		}
	}
	s.flyDragon(l, e, m, phase, perch)
}

// dragonLanding returns where a dragon comes down, outside of the End in the middle of the world.
func (s *Service) dragonLanding(l *land) geom.Vec3 {
	if l.end {
		return s.perch(l)
	}
	var at geom.BlockPos
	if c := l.Blocks.Column(at.Chunk()); c != nil {
		at.Y = c.Height(world.MotionBlocking, at.X, at.Z)
	}
	return podiumFoot(at)
}

func (s *Service) dragonCrystals(l *land) int {
	if l.end {
		return len(l.crystals.list)
	}
	return 0
}

// nextDragonNode sends a dragon to the next place on its ring.
func (s *Service) nextDragonNode(l *land, m *dragonMind, perch geom.Vec3) {
	step := int32(1)
	if m.back {
		step = dragonNodes - 1
	}
	m.node = (m.node + step) % dragonNodes
	ring := float64(dragonNarrowRing)
	if s.dragonCrystals(l) > 0 {
		ring = dragonRing
	}
	sin, cos := math.Sincos(float64(m.node) * 2 * math.Pi / dragonNodes)
	m.goal = geom.Vec3{X: perch.X + ring*cos, Y: max(dragonLowest, perch.Y+dragonOver) + s.rand.Float64()*dragonOver, Z: perch.Z + ring*sin}
}

func (s *Service) circleDragon(l *land, e *entity.Entity, m *dragonMind, perch geom.Vec3, calm bool) int32 {
	at := e.Body.Pos
	if m.timer == 1 { // from the closest node on
		m.node = (int32(math.Round(math.Atan2(at.Z-perch.Z, at.X-perch.X)/(2*math.Pi/dragonNodes))) + dragonNodes) % dragonNodes
		s.nextDragonNode(l, m, perch)
		return dragonCircles
	}
	if far := math.Hypot(m.goal.X-at.X, m.goal.Z-at.Z); far >= dragonAt && far <= dragonSees {
		return dragonCircles
	}
	if m.nodes++; m.nodes%dragonThinks == 0 {
		crystals := s.dragonCrystals(l)
		if s.rand.IntN(3+crystals) == 0 {
			return dragonApproaches
		}
		if prey := s.people(l, at, dragonSees); !calm && len(prey) > 0 && s.rand.IntN(2+crystals) == 0 {
			m.target = prey[0].ID
			return dragonStrafes
		}
		if s.rand.IntN(8) == 0 {
			m.back = !m.back
		}
	}
	s.nextDragonNode(l, m, perch)
	return dragonCircles
}

func (s *Service) strafeDragon(l *land, e *entity.Entity, m *dragonMind, calm bool) int32 {
	p := dragonPlayer(l.ents.ByID(m.target))
	if calm || m.timer >= dragonLosesPrey || !s.dragonPrey(l, p) {
		return dragonCircles
	}
	m.goal = p.Body.Pos
	head := s.shapeDragon(l, e)[dragonHead]
	if m.aimed++; apart(e.Body.Pos, p.Body.Pos) > dragonShoots || !dragonFaces(e, p.Body.Pos) || !l.space.Clear(times(plus(head.Min, head.Max), 0.5), s.eyes(p.Entity)) {
		m.aimed = 0
	}
	if m.aimed < dragonAims {
		return dragonStrafes
	}
	s.spitDragon(l, e, p)
	return dragonCircles
}

// dragonPrey reports whether a dragon can hunt a player.
func (s *Service) dragonPrey(l *land, p *entities.Player) bool {
	return p != nil && s.here(l, p.Entity) && !p.Dead() && p.Mode != entities.Spectator
}

func dragonFaces(e *entity.Entity, at geom.Vec3) bool {
	by := math.Remainder(float64(dragonYaw(minus(at, e.Body.Pos))-e.Body.Rot.Yaw), 360)
	return math.Abs(by) <= dragonNarrow
}

// dragonApproach returns where a landing starts, on the side that is away from the closest player.
func (s *Service) dragonApproach(l *land, at, perch geom.Vec3) geom.Vec3 {
	way := minus(at, perch)
	if prey := s.people(l, perch, dragonSees); len(prey) > 0 {
		way = minus(perch, prey[0].Body.Pos)
	}
	if far := math.Hypot(way.X, way.Z); far > 0 {
		way = times(way, dragonBehind/far)
	}
	return geom.Vec3{X: perch.X + way.X, Y: perch.Y + dragonAbove, Z: perch.Z + way.Z}
}

// sitDragon is what a dragon does on its perch.
func (s *Service) sitDragon(l *land, e *entity.Entity, m *dragonMind, phase int32, calm bool) int32 {
	if calm {
		return dragonTakesOff
	}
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
		if m.timer == 1 {
			s.dragonSays(l, e, "minecraft:entity.ender_dragon.growl", 2.5, 0.8+s.rand.Float32()*0.3)
		}
		if m.timer >= dragonRoarsFor {
			return dragonBreathes
		}
		return phase
	}
	prey := s.people(l, e.Body.Pos, dragonSees)
	if m.goal = e.Body.Pos; len(prey) > 0 {
		m.goal = prey[0].Body.Pos
	}
	switch {
	case m.timer >= dragonListens && len(prey) > 0 && apart(prey[0].Body.Pos, e.Body.Pos) <= dragonNotices:
		return dragonRoars
	case m.timer < dragonWaits:
		return phase
	case len(prey) > 0:
		return dragonCharges
	}
	return dragonTakesOff
}

// flyDragon moves a dragon towards its goal, as fast and as nimble as its phase lets it be.
func (s *Service) flyDragon(l *land, e *entity.Entity, m *dragonMind, phase int32, perch geom.Vec3) {
	gait, b := dragonGaits[phase], e.Body
	way := minus(m.goal, b.Pos)
	flat := math.Hypot(way.X, way.Z)
	if gait.turn > 0 && flat > 0 {
		b.Rot.Yaw = turned(b.Rot.Yaw, dragonYaw(way), gait.turn)
	}
	m.turns = float32(math.Remainder(float64(b.Rot.Yaw-e.Body.Rot.Yaw), 360))
	b.HeadYaw = turned(b.Rot.Yaw, b.HeadYaw, dragonHeadTurn)
	if gait.speed > 0 || phase == dragonHovers && s.known.drifts {
		m.shove = times(plus(m.shove, minus(b.Vel, m.left)), 0.9)
	} else {
		m.shove = geom.Vec3{}
	}
	if gait.speed == 0 {
		m.speed, m.rise = 0, 0
	} else {
		lift := 0.01
		if gait.steep || s.known.dives {
			lift = 0.1
		}
		fast := gait.speed
		if phase == dragonLands { // or it would circle around a perch that is too close to turn to
			fast = min(fast, max(flat*0.05, 0.1))
		}
		m.speed += (fast - m.speed) * 0.1
		m.rise = (m.rise + min(max(way.Y/max(flat, 1), -gait.speed), gait.speed)*lift) * 0.91
	}
	x, z := dragonAhead(b.Rot.Yaw)
	b.Vel = plus(geom.Vec3{X: x * m.speed, Y: m.rise, Z: z * m.speed}, m.shove)
	to := plus(b.Pos, b.Vel)
	if far := math.Hypot(to.X-perch.X, to.Z-perch.Z); far > dragonRange && far > math.Hypot(b.Pos.X-perch.X, b.Pos.Z-perch.Z) {
		to.X, to.Z, b.Vel.X, b.Vel.Z = b.Pos.X, b.Pos.Z, 0, 0
	}
	from := b.Pos
	if b.Pos = to; !s.move(l, e, b) { // nothing runs there, so it turns around
		b.Pos, b.Vel = from, geom.Vec3{}
		s.move(l, e, b)
		if phase == dragonCircles {
			m.goal = geom.Vec3{X: perch.X, Y: m.goal.Y, Z: perch.Z}
		}
	}
}
