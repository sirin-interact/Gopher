package encounters

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const (
	villageReach = 64 // blocks to what counts for the middle of a village
	villageStray = 2  // sections that the center of a raid may move at once
)

// inVillage reports whether villagers have claimed something up to reach sections away from a place, to each side, up and down.
func (s *Service) inVillage(l *land, at geom.BlockPos, reach int32) bool {
	return s.env.Entities().Places(l.Level).Village(at, reach)
}

func (s *Service) isVillager(e *entity.Entity) bool {
	return e.Type == s.known.villager && !entities.LivingOf(e).Dead()
}

// villageMiddle returns the middle of all that is claimed around a place, or the place itself.
func (s *Service) villageMiddle(l *land, at geom.BlockPos) geom.BlockPos {
	if middle, ok := s.env.Entities().Places(l.Level).Middle(at, villageReach); ok {
		return middle
	}
	return at
}

// villageBeside returns the middle of the section closest to a place that is in a village.
func (s *Service) villageBeside(l *land, from geom.BlockPos) (at geom.BlockPos, ok bool) {
	closest := math.Inf(1)
	for x := int32(-villageStray); x <= villageStray; x++ {
		for y := int32(-villageStray); y <= villageStray; y++ {
			for z := int32(-villageStray); z <= villageStray; z++ {
				p := geom.BlockPos{X: (from.X>>4+x)<<4 + 8, Y: (from.Y>>4+y)<<4 + 8, Z: (from.Z>>4+z)<<4 + 8}
				if far := apart(block.Middle(p), block.Middle(from)); far < closest && s.inVillage(l, p, 1) {
					at, closest, ok = p, far, true
				}
			}
		}
	}
	return at, ok
}
