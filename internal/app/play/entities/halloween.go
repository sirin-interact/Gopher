package entities

import (
	"time"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	pumpkinShare = 0.25 // of zombies and skeletons at Halloween
	lanternShare = 0.1  // of the pumpkins
)

// masks puts pumpkins on the heads of zombies and skeletons that appear at Halloween. They never drop them.
func (s *Entities) masks(e *entity.Entity, m *Mob) {
	info, today := &s.data.Entities[e.Type], time.Now
	if !info.Is("Zombie") && !info.Is("AbstractSkeleton") || m.Gear[Head].Count > 0 {
		return
	}
	if s.env.Today != nil {
		today = s.env.Today
	}
	if _, month, day := today().Date(); month != time.October || day != 31 || s.rand.Float64() >= pumpkinShare {
		return
	}
	name := key.Key("minecraft:carved_pumpkin")
	if s.rand.Float64() < lanternShare {
		name = "minecraft:jack_o_lantern"
	}
	m.Gear[Head] = s.one(name)
	chances, _ := e.Extra.Compound("drop_chances")
	if chances = chances.Clone(); chances == nil {
		chances = nbt.NewCompound()
	}
	e.Extra.Put("drop_chances", chances.Put(gearNames[Head], float32(0)))
}
