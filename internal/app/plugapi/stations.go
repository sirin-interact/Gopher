package plugapi

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// station is what a click on a block without content opens.
type station struct {
	title string
	open  func(*container.Screen) *container.Window
}

func noShelves() int32 { return 0 }

// stations are the menus that ViewOpenBlock knows. They stay open wherever the player goes.
var stations = map[key.Key]station{
	"minecraft:crafting": {"crafting", func(s *container.Screen) *container.Window { return s.CraftingTable(container.Station{}) }},
	"minecraft:anvil":    {"repair", func(s *container.Screen) *container.Window { return s.Anvil(container.Station{}) }},
	"minecraft:enchantment": {"enchant", func(s *container.Screen) *container.Window {
		return s.EnchantingTable(container.Station{}, noShelves)
	}},
	"minecraft:grindstone":  {"grindstone_title", func(s *container.Screen) *container.Window { return s.Grindstone(container.Station{}) }},
	"minecraft:loom":        {"loom", func(s *container.Screen) *container.Window { return s.Loom(container.Station{}) }},
	"minecraft:smithing":    {"upgrade", func(s *container.Screen) *container.Window { return s.SmithingTable(container.Station{}) }},
	"minecraft:stonecutter": {"stonecutter", func(s *container.Screen) *container.Window { return s.Stonecutter(container.Station{}) }},
}

// ViewOpenBlock returns the number of the window, or -1 when another plugin refused.
func (o ops) ViewOpenBlock(id, menu int32, _ Loc) (int32, error) {
	a := o.api
	p, _, err := a.player(id)
	if err != nil {
		return noView, err
	}
	name := a.data.Reg[menuRegistry].Key(registry.ID(menu))
	x, ok := stations[name]
	if !ok {
		return noView, fmt.Errorf("%w: no block opens %q here", ErrUnsupported, name)
	}
	if p.Dead() {
		return noView, fmt.Errorf("%w: the player is dead", ErrState)
	}
	screen := a.game.Screen(p)
	w := x.open(screen)
	if !screen.Open(w, text.Text{Value: nbt.NewCompound().Put("translate", "container."+x.title)}) || screen.Window() != w {
		return noView, nil
	}
	return w.ID(), nil
}
