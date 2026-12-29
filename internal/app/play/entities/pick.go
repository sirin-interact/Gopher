package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Pick returns the item that stands for an entity: its egg, what it was put down with, or what a frame shows.
func (s *Entities) Pick(e *entity.Entity) item.Stack {
	switch s.data.Entities[e.Type].Class {
	case "ItemFrame", "GlowItemFrame":
		if st := s.framed(e); !st.Empty() {
			return st.WithCount(1)
		}
	case "ArmorStand":
		return s.one("minecraft:armor_stand")
	case "EndCrystal":
		return s.one("minecraft:end_crystal")
	case "LeashFenceKnotEntity":
		return s.one("minecraft:lead")
	case "MinecartSpawner":
		return s.one("minecraft:minecart")
	}
	for i := range s.data.Items {
		if s.data.Items[i].Entity == e.Type {
			return item.Stack{Item: registry.ID(i), Count: 1}
		}
	}
	return item.Stack{}
}
