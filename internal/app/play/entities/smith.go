package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// smith knows with what new beings bring enchanted gear.
type smith struct {
	spells *enchant.Table // nil when items have none
	usual  []registry.ID
}

const (
	smithFrom = 5 // levels, and up to so many more in the hardest places
	smithMore = 17
)

func (x *smith) learn(s *Entities) {
	items, ok := s.env.Items.(*item.Catalog)
	if !ok {
		return
	}
	var err error
	if x.spells, err = enchant.Load(items); err != nil {
		s.warn(err)
	}
	x.usual = s.data.TagsOf(enchant.Registry)["minecraft:on_mob_spawn_equipment"]
}

// imbue enchants a piece of gear like a table does, the more the harder a place is.
func (s *Entities) imbue(st item.Stack, harsh float32) item.Stack {
	x := &s.smith
	if x.spells == nil || st.Count <= 0 {
		return st
	}
	levels := smithFrom + s.rand.Int32N(int32(smithMore*harsh)+1)
	return x.spells.Enchant(st, x.spells.Select(s.rand, st, levels, x.usual))
}
