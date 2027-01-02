package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/loot"
)

// smith knows with what new beings bring enchanted gear.
type smith struct {
	spells *enchant.Table // nil when items have none
	*loot.Smith
}

// The files that say what the gear of beings gets.
const (
	ofMonster  = "mob_spawn_equipment"
	ofPillager = "pillager_spawn_crossbow"
	ofEnderman = "enderman_loot_drop"
)

func (x *smith) learn(s *Entities) {
	items, ok := s.env.Items.(*item.Catalog)
	if !ok {
		return
	}
	var err error
	if x.spells, err = enchant.Load(items); err != nil {
		s.warn(err)
		return
	}
	if x.Smith, err = loot.NewSmith(items, x.spells, ofMonster, ofPillager, ofEnderman); err != nil {
		s.warn(err)
	}
}

// imbue enchants a piece of gear as a file says, mostly the more the harder a place is.
func (s *Entities) imbue(of string, st item.Stack, harsh float32) item.Stack {
	if s.smith.Smith == nil {
		return st
	}
	return s.smith.Enchant(s.rand, of, st, harsh)
}
