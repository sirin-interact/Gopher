package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Feat is something at a block that an advancement can be about.
type Feat uint8

const (
	TargetHit    Feat = iota // by a projectile, n is the signal
	BeaconLit                // n is the number of its layers
	CrafterThrew             // what a recipe makes, of these stacks
	LootFound                // in a container, name is the loot table
)

func (l *level) feat(p pos, s state, what Feat, name key.Key, n int, of []item.Stack) {
	if l.b.env.Feat != nil {
		l.b.env.Feat(l.place(p, s), what, l.b.deed.by, name, n, of)
	}
}
