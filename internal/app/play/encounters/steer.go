package encounters

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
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
	dragonRange  = 64 // blocks to its target from which on it shoots
	dragonAims   = 5  // ticks
	dragonNarrow = 10 // degrees
	dragonMisses = 45 // degrees from which on it slows down while it charges
)

// dragonSteer is whatever a dragon remembers from earlier ticks.
type dragonSteer struct {
	flies bool      // it has flown in the last tick
	from  geom.Vec3 // where that began
	left  geom.Vec3 // the velocity that it had then
	shove geom.Vec3 // what is left of the hits that have changed it since
	speed float64   // sideways, blocks per tick
	rise  float64
}

// dragonHunt is whatever a dragon remembers from earlier ticks of a hunt. It is empty when one begins.
type dragonHunt struct {
	aimed int32 // ticks it has faced its target
}

// steerDragon returns a dragon after a tick of flight: where it is, its velocity and where it looks. stuck says whether blocks that it
// cannot break were around its head, neck or body at the end of the last tick.
func (s *Service) steerDragon(b entity.Body, goal geom.Vec3, phase int32, stuck bool, m *dragonSteer) entity.Body {
	gait, way := dragonGaits[phase], minus(goal, b.Pos)
	flat := math.Hypot(way.X, way.Z)
	if gait.turn > 0 && flat > 0 {
		b.Rot.Yaw = turned(b.Rot.Yaw, dragonYaw(way), gait.turn)
	}
	if !m.flies || b.Pos == m.from && b.Vel == (geom.Vec3{}) { // nothing ran where it flew to
		m.left = b.Vel
	}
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
		switch { // or it would circle around a place that is too close to turn to
		case phase == dragonLands:
			fast = min(fast, max(flat*0.05, 0.1))
		case phase == dragonCharges && dragonAside(b, goal) > dragonMisses:
			fast = min(fast, flat*0.1)
		}
		m.speed += (fast - m.speed) * 0.1
		m.rise = (m.rise + min(max(way.Y/max(flat, 1), -gait.speed), gait.speed)*lift) * 0.91
	}
	x, z := dragonAhead(b.Rot.Yaw)
	b.Vel = plus(geom.Vec3{X: x * m.speed, Y: m.rise, Z: z * m.speed}, m.shove)
	m.flies, m.from, m.left = true, b.Pos, b.Vel
	b.Pos = plus(b.Pos, b.Vel)
	return b
}

// dragonAside returns how many degrees a dragon looks past a place.
func dragonAside(b entity.Body, at geom.Vec3) float64 {
	return math.Abs(math.Remainder(float64(dragonYaw(minus(at, b.Pos))-b.Rot.Yaw), 360))
}

// perchedYaw returns where a dragon on its perch looks after a tick in which it wants to look at a place. That is its own when there
// is nobody to look at.
func (s *Service) perchedYaw(b entity.Body, at geom.Vec3, m *dragonSteer) float32 {
	*m = dragonSteer{}
	if way := minus(at, b.Pos); math.Hypot(way.X, way.Z) > 0 {
		return turned(b.Rot.Yaw, dragonYaw(way), dragonGaits[dragonLooks].turn)
	}
	return b.Rot.Yaw
}

// dragonClosesIn returns where a dragon flies to when nothing but its prey is left of its way.
func dragonClosesIn(b, prey entity.Body) geom.Vec3 { return prey.Pos }

// dragonShoots reports whether a dragon shoots at its prey in this tick of a hunt.
func (s *Service) dragonShoots(l *land, e *entity.Entity, p *entities.Player, m *dragonHunt) bool {
	at, head := p.Body.Pos, s.shapeDragon(l, e)[dragonHead]
	if m.aimed++; apart(e.Body.Pos, at) > dragonRange || dragonAside(e.Body, at) > dragonNarrow || !l.space.Clear(times(plus(head.Min, head.Max), 0.5), s.eyes(p.Entity)) {
		m.aimed = 0
	}
	return m.aimed >= dragonAims
}
