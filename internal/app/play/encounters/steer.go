package encounters

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const (
	dragonPower  = 0.06  // blocks per tick that it gains in each tick of flight
	dragonGlides = 0.95  // of its speed over ground that it keeps while it flies to where it looks
	dragonSkids  = 0.075 // less of that when it flies across
	dragonSinks  = 0.91  // of its speed up or down that it keeps
	dragonHeld   = 0.8   // of its way that is left between blocks that it cannot break

	dragonSwings = 0.8 // of its last turn that it goes on with
	dragonTurns  = 3.5 // most degrees that it adds to that in a tick while it stands in the air
	dragonBanks  = 5   // the same while it lands, at any speed
	dragonWide   = 50  // degrees to its goal from which on it turns as fast as it can
)

const (
	dragonRange  = 64       // blocks to its target from which on it shoots
	dragonAims   = 5        // ticks
	dragonNarrow = 9.5      // degrees
	dragonUnder  = 0.6      // blocks below the feet of its prey that it flies to
	dragonAbove  = 1.0 / 80 // blocks above that for each one over ground
)

// dragonHunt is whatever a dragon remembers from earlier ticks of a hunt. It is empty when one begins.
type dragonHunt struct {
	seen int32 // ticks it has seen its target, less those in which it did not
}

// dragonSteep returns how many blocks up or down for each one over ground a dragon heeds at the most.
func dragonSteep(phase int32) float64 {
	switch phase {
	case dragonLands:
		return 1.5
	case dragonCharges, dragonDying:
		return 3
	}
	return 0.6
}

// steerDragon returns a dragon after a tick of flight: where it is, its velocity and where it looks.
func (s *Service) steerDragon(b entity.Body, goal geom.Vec3, phase int32, m *dragonMind) entity.Body {
	way, v := minus(goal, b.Pos), b.Vel
	flat, far := math.Hypot(way.X, way.Z), length(way)
	x, z := dragonAhead(b.Rot.Yaw)
	m.bent *= dragonSwings
	if flat > 0 {
		lift, most := 0.01, float64(dragonBanks)
		if s.known.dives {
			lift = 0.1
		}
		if phase != dragonLands {
			fast := 1 + math.Hypot(v.X, v.Z)
			most = dragonTurns / (fast * fast)
		}
		steep := dragonSteep(phase)
		v.Y += lift * min(max(way.Y/flat, -steep), steep)
		m.bent += float32(most * min(max(yawFrom(b.Rot.Yaw, way)/dragonWide, -1), 1))
	}
	look := geom.Vec3{X: x, Y: v.Y, Z: z}
	look = times(look, 1/length(look))
	b.Rot.Yaw = turned(b.Rot.Yaw, b.Rot.Yaw+m.bent, 180)

	power, facing := dragonPower, 0.0
	if far > 0 {
		facing = dot(look, way) / far
	}
	power *= 1 - 2/(far*far+1)*min((1-facing)/1.5, 1) // less close to a goal that it does not face
	x, z = dragonAhead(b.Rot.Yaw)
	v.X, v.Z = v.X+x*power, v.Z+z*power
	went := v
	if m.stuck {
		went = times(v, dragonHeld)
	}
	b.Pos = plus(b.Pos, went)
	kept := dragonGlides
	if fast := length(v); fast > 0 {
		kept -= dragonSkids * (1 - dot(look, v)/fast)
	}
	b.Vel = geom.Vec3{X: v.X * kept, Y: v.Y * dragonSinks, Z: v.Z * kept}
	return b
}

func dot(a, b geom.Vec3) float64 { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }

// yawFrom returns how many degrees a dragon with this yaw has to turn until it looks along a way. To look right behind it turns left.
func yawFrom(yaw float32, way geom.Vec3) float64 {
	by := math.Remainder(float64(dragonYaw(way)-yaw), 360)
	if by == 180 {
		return -180
	}
	return by
}

// dragonAside returns how many degrees a dragon looks past a place.
func dragonAside(b entity.Body, at geom.Vec3) float64 {
	return math.Abs(yawFrom(b.Rot.Yaw, minus(at, b.Pos)))
}

const (
	dragonFaces    = 9.5  // degrees past somebody up to which a dragon on its perch does not turn to them
	dragonPeers    = 0.07 // of the degrees to somebody right at its head that it adds to its swing
	dragonPeersFor = 100  // degrees
	dragonPerched  = 10   // times that it turns as far as in the air with the same swing
)

// perchedYaw returns where a dragon on its perch looks after a tick in which it wants to look at a place. It sees that from the middle
// of its head, and turns the faster the closer that is.
func (s *Service) perchedYaw(b entity.Body, at geom.Vec3, head geom.AABB, m *dragonMind) float32 {
	if at == b.Pos || dragonAside(b, at) <= dragonFaces {
		return b.Rot.Yaw
	}
	way := minus(at, times(plus(head.Min, head.Max), 0.5))
	far := math.Hypot(way.X, way.Z) + 1
	aside := min(max(yawFrom(b.Rot.Yaw, way), -dragonPeersFor), dragonPeersFor)
	m.bent = m.bent*dragonSwings + float32(dragonPeers*aside/(far*far))
	return turned(b.Rot.Yaw, b.Rot.Yaw+dragonPerched*m.bent, 180)
}

// dragonClosesIn returns where a dragon flies to when nothing but its prey is left of its way.
func dragonClosesIn(b, prey entity.Body) geom.Vec3 {
	at := prey.Pos
	at.Y += math.Hypot(at.X-b.Pos.X, at.Z-b.Pos.Z)*dragonAbove - dragonUnder
	return at
}

// dragonShoots reports whether a dragon shoots at its prey in this tick of a hunt.
func (s *Service) dragonShoots(l *land, e *entity.Entity, p *entities.Player, m *dragonHunt) bool {
	at := p.Body.Pos
	if apart(e.Body.Pos, at) >= dragonRange || !l.space.Clear(s.eyes(e), s.eyes(p.Entity)) {
		m.seen = max(m.seen-1, 0)
		return false
	}
	m.seen++
	return m.seen >= dragonAims && dragonAside(e.Body, at) < dragonNarrow
}
