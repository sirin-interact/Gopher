package container

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Hooks tell the progress of a player what was made and paid for. Each may be nil, and must not change what a window shows.
type Hooks struct {
	// May tells whether the player is allowed to craft a recipe.
	May func(recipe key.Key) bool
	// Crafted is told what a recipe of a crafting grid, smithing table or stonecutter used up.
	Crafted func(recipe key.Key, used []item.Stack)
	// Cooked is told the recipes of everything that came out of a furnace since the last time.
	Cooked func(recipes []key.Key)
	// Enchanted is told the levels that the player paid, not those that the offer asked for.
	Enchanted func(made item.Stack, levels int32)
	// Brewed is told about a potion that the player took out of a brewing stand.
	Brewed func(bottle item.Stack)
	// Opened is told that a window has opened in place of the player's own.
	Opened func()
}

// SetHooks replaces who is told what the player makes.
func (s *Screen) SetHooks(h Hooks) {
	s.hooks = h
	s.Relearn()
}

// Relearn looks again at what the player is allowed to craft. What a plugin has made of a grid stays as long as the recipe is the same.
func (s *Screen) Relearn() {
	for _, w := range [...]*Window{s.own, s.open} {
		if w == nil || w.crafts == nil {
			continue
		}
		c := w.crafts
		if made, _ := s.book.CraftIf(&c.grid, s.hooks.May); made.Recipe != c.entry {
			w.again(&c.computed)
		}
	}
}

func (s *Screen) count(kind, name key.Key, n int64) {
	if s.Count != nil {
		s.Count(kind, name, n)
	}
}

// countMade is about a stack that a recipe or a trade has made.
func (s *Screen) countMade(x item.Stack) {
	if !x.Empty() {
		s.count(feat.Crafted, s.book.Items.Name(itemRegistry, x.Item), int64(x.Count))
	}
}

func (s *Screen) crafted(recipe key.Key, used []item.Stack) {
	if s.hooks.Crafted != nil {
		s.hooks.Crafted(recipe, slices.DeleteFunc(used, item.Stack.Empty))
	}
}
