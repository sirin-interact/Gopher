// Package feat describes what players do that advancements ask for.
package feat

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Feat is something that a player had a part in. What does not matter stays empty.
type Feat struct {
	Kind       key.Key // the trigger
	Item       item.Stack
	Items      []item.Stack
	Entity     *entity.Entity   // the other one
	Partner    *entity.Entity   // the other parent, or the zombie that somebody was
	Victims    []*entity.Entity // or those who stood by
	At         *geom.BlockPos
	State      *registry.State
	Name       key.Key // recipe or loot table
	Number     *float64
	Durability *float64 // that an item has left
}

// Num is for the numbers of a feat.
func Num(v float64) *float64 { return &v }

// Hear is told of a feat. by may be somebody who is no player, and is ignored then.
type Hear func(by *entity.Entity, f Feat)

// Tell calls h if there is one.
func (h Hear) Tell(by *entity.Entity, f Feat) {
	if h != nil && by != nil {
		h(by, f)
	}
}
