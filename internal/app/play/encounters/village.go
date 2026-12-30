package encounters

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	villageReach = 64 // blocks to a villager
	villageWidth = 2  // sections to each side of a raid that may hold its village
)

// inVillage reports whether a villager lives around a place that has a bed, a bell or a place to work up to reach sections away.
func (s *Service) inVillage(l *land, at geom.BlockPos, reach int32) bool {
	lives, middle := false, block.Middle(at)
	l.ents.InBox(entity.Grow(geom.AABB{Min: middle, Max: middle}, villageReach, villageReach, villageReach), func(e *entity.Entity) bool {
		lives = s.isVillager(e) && apart(e.Body.Pos, middle) <= villageReach
		return !lives
	})
	return lives && s.villageHome(l, at, reach)
}

func (s *Service) isVillager(e *entity.Entity) bool {
	return e.Type == s.known.villager && !entities.LivingOf(e).Dead()
}

func (s *Service) villageHome(l *land, at geom.BlockPos, reach int32) bool {
	x, y, z := at.X>>4, (at.Y-l.Dim.MinY)>>4+1, at.Z>>4 // section 0 is below the world
	for cx := x - reach; cx <= x+reach; cx++ {
		for cz := z - reach; cz <= z+reach; cz++ {
			c := l.Blocks.Column(geom.ChunkPos{X: cx, Z: cz})
			if c == nil {
				continue
			}
			for i := max(y-reach, 1); i <= min(y+reach, int32(l.Dim.Sections)); i++ {
				if s.villageIn(c, int(i)) {
					return true
				}
			}
		}
	}
	return false
}

func (s *Service) villageIn(c *world.Column, section int) bool {
	home := func(state uint16) bool { return s.known.homes.has(s.data.States[state].Block) }
	packed := c.Blocks(section)
	if packed.Bits == 0 {
		return home(packed.Single)
	}
	if packed.Palette != nil && !slices.ContainsFunc(packed.Palette, home) {
		return false
	}
	for cell := range world.Volume { // a palette may name what is gone
		if home(uint16(c.StateAt(section, cell))) {
			return true
		}
	}
	return false
}

// villageMiddle returns the place itself where no villagers are, or where their middle is outside of the village.
func (s *Service) villageMiddle(l *land, at geom.BlockPos) geom.BlockPos {
	list := s.near(l, block.Middle(at), villageReach, s.isVillager)
	if len(list) == 0 {
		return at
	}
	var sum geom.Vec3
	for _, e := range list {
		sum = plus(sum, e.Body.Pos)
	}
	if middle := block.At(times(sum, 1/float64(len(list)))); s.inVillage(l, middle, villageWidth) {
		return middle
	}
	return at
}
