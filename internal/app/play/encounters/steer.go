package encounters

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// dragonSteer is whatever a dragon remembers from earlier ticks.
type dragonSteer struct{}

// dragonHunt is whatever a dragon remembers from earlier ticks of a hunt. It is empty when one begins.
type dragonHunt struct{}

// steerDragon returns a dragon after a tick of flight: where it is, its velocity and where it looks. stuck says whether blocks that it
// cannot break were around its head, neck or body at the end of the last tick.
func (s *Service) steerDragon(b entity.Body, goal geom.Vec3, phase int32, stuck bool, m *dragonSteer) entity.Body {
	way := minus(goal, b.Pos)
	if b.Vel = (geom.Vec3{}); length(way) > 0 {
		b.Vel = times(way, min(1, 0.5/length(way)))
	}
	if math.Hypot(way.X, way.Z) > 0 {
		b.Rot.Yaw = dragonYaw(way)
	}
	b.Pos = plus(b.Pos, b.Vel)
	return b
}

// perchedYaw returns where a dragon on its perch looks after a tick in which it wants to look at a place. That is its own when there
// is nobody to look at.
func (s *Service) perchedYaw(b entity.Body, at geom.Vec3, m *dragonSteer) float32 {
	if way := minus(at, b.Pos); math.Hypot(way.X, way.Z) > 0 {
		return dragonYaw(way)
	}
	return b.Rot.Yaw
}

// dragonClosesIn returns where a dragon flies to when nothing but its prey is left of its way.
func dragonClosesIn(b, prey entity.Body) geom.Vec3 { return prey.Pos }

// dragonShoots reports whether a dragon shoots at its prey in this tick of a hunt.
func (s *Service) dragonShoots(l *land, e *entity.Entity, p *entities.Player, m *dragonHunt) bool {
	return true
}
