package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// ominousPatterns are the layers of the banner of captains, from the lowest on.
var ominousPatterns = [...][2]string{
	{"cyan", "rhombus"}, {"light_gray", "stripe_bottom"}, {"gray", "stripe_center"}, {"light_gray", "border"},
	{"black", "stripe_middle"}, {"light_gray", "half_horizontal"}, {"light_gray", "circle"}, {"black", "border"},
}

func (s *Entities) ominousBanner() item.Stack {
	layers := nbt.NewList(nbt.CompoundKind)
	for _, x := range ominousPatterns {
		layers.Append(nbt.NewCompound().Put("color", x[0]).Put("pattern", "minecraft:"+x[1]))
	}
	st := s.with(s.one("minecraft:white_banner"), "minecraft:banner_patterns", layers)
	st = s.with(st, "minecraft:item_name", nbt.NewCompound().Put("translate", "block.minecraft.ominous_banner"))
	st = s.with(st, "minecraft:rarity", "uncommon")
	return s.with(st, "minecraft:tooltip_display", nbt.NewCompound().Put("hidden_components", nbt.NewList(nbt.String, "minecraft:banner_patterns")))
}

// crown gives a captain its banner, which it always drops. It may still vanish.
func (s *Entities) crown(e *entity.Entity) {
	m, ok := e.Logic.(*Mob)
	if !ok {
		return
	}
	banner, stays := s.ominousBanner(), m.Stays
	if banner.Count > 0 && !item.Same(m.Gear[Head], banner) {
		s.equip(e, m, Head, banner)
		m.Stays = stays
	}
}

// detail is what loot tables ask about a raider. In a raid nobody counts as a captain.
func (x *Raider) detail(kind, name string) any {
	if kind == "raider" && name == "is_captain" {
		return x.Leads && !x.Active
	}
	return nil
}
