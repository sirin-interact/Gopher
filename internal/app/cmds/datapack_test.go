package cmds

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// packFolder keeps datapacks in memory.
type packFolder struct{ packs []Pack }

func (s *packFolder) Known() []Pack                                { return s.packs }
func (s *packFolder) Find(done func([]Pack, error))                { done(s.packs, nil) }
func (s *packFolder) Make(_ string, _ text.Text, done func(error)) { done(nil) }

func (s *packFolder) Use(names []string, done func(error)) {
	for i := range s.packs {
		s.packs[i].Enabled = slices.Contains(names, s.packs[i].Name)
	}
	done(nil)
}

func TestDatapacksWithFeatures(t *testing.T) {
	g := newGame()
	g.data.Features = []key.Key{"minecraft:vanilla", "minecraft:minecart_improvements"}
	env := g.env()
	env.Packs = &packFolder{[]Pack{
		{Name: "vanilla", Source: port.OfGame, Enabled: true},
		{Name: "file/plain", Source: port.OfWorld, Enabled: true, Features: []key.Key{"minecraft:vanilla"}},
		{Name: "file/carts", Source: port.OfWorld, Features: []key.Key{"minecraft:minecart_improvements"}},
		{Name: "file/trades", Source: port.OfWorld, Enabled: true, Features: []key.Key{"minecraft:minecart_improvements", "minecraft:trade_rebalance"}},
		{Name: "minecart_improvements", Source: port.Experiment, Features: []key.Key{"minecraft:minecart_improvements"}},
		{Name: "trade_rebalance", Source: port.Experiment, Features: []key.Key{"minecraft:trade_rebalance"}},
	}}
	c := New(env)
	const pack = "chat.square_brackets(pack.nameAndSource)"
	g.says(t, c, "datapack list", "commands.datapack.list.enabled.success(2, "+pack+", "+pack+")", "commands.datapack.list.available.success(2, "+pack+", "+pack+")")
	g.says(t, c, `datapack enable "file/trades"`, "commands.datapack.enable.failed.no_flags(file/trades, minecraft:trade_rebalance)")
	g.says(t, c, "datapack enable trade_rebalance", "commands.datapack.enable.failed.no_flags(trade_rebalance, minecraft:trade_rebalance)")
	g.says(t, c, "datapack enable minecart_improvements", "commands.datapack.modify.enable("+pack+")")
	g.says(t, c, `datapack enable "file/carts"`, "commands.datapack.modify.enable("+pack+")")
	g.says(t, c, "datapack list available", "commands.datapack.list.available.none")
}
