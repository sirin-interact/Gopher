package cmds

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// lootLines are part of everyLine, which is cut at every ; and line break. They end with a line break.
const lootLines = `setblock 2 2 2 stone; setblock 3 2 2 glass; setblock 4 2 2 chest; summon lightning_bolt 9 9 9; loot; loot give; loot give Alice loot nonsense; loot give Alice loot {pools:5}
loot give Alice loot {pools:[{rolls:1,entries:[{type:"item",name:"dirt"}]}]}; loot give @a loot chests/simple_dungeon; loot give Nobody loot {}; loot give Alice loot chests/simple_dungeon
loot spawn ~ ~ ~ mine 2 2 2 diamond_pickaxe; loot spawn ~ ~ ~ mine 3 2 2; loot spawn ~ ~ ~ mine 5 5 5; loot spawn ~ ~ ~ mine 100 2 2; loot spawn ~ ~ ~ mine 2 999 2; loot spawn ~ ~ ~ mine 2 2 2 offhand
loot spawn ~ ~ ~ fish gameplay/fishing 1 2 3 fishing_rod; loot spawn ~ ~ ~ fish gameplay/fishing 1 2 3 mainhand; loot spawn ~ ~ ~ kill @e[type=lightning_bolt,limit=1]; loot spawn ~ ~ ~ kill @e
loot insert 4 2 2 loot chests/simple_dungeon; loot insert 5 5 5 loot {}; loot replace block 5 5 5 container.0 loot {}; loot replace block 4 2 2 container.30 loot {}; loot replace block 4 2 2 container.1 5 loot {}
loot replace entity Alice hotbar.5 2 loot {}; loot replace entity Alice hotbar.* loot {}; loot replace entity Alice nonsense loot {}; loot replace entity Alice hotbar.5 -1 loot {}; kill @e[type=lightning_bolt]
`

// lootPool is a pool that gives a number of one item.
func lootPool(name string, count int) string {
	return fmt.Sprintf(`{rolls:1,entries:[{type:"item",name:"%s",modifier:[{type:"set_count",count:%d}]}]}`, name, count)
}

func lootTable(pools ...string) string { return "{pools:[" + strings.Join(pools, ",") + "]}" }

// stoneIf gives a stone when a condition holds.
func stoneIf(condition string) string {
	return `{pools:[{rolls:1,entries:[{type:"item",name:"stone"}],condition:` + condition + `}]}`
}

// looted is a game with Alice, Bob, a cow, a block of dirt and a chest, where dirt and cows leave 5 stone and 3 dirt.
func looted() (*game, *Commands) {
	const pair = `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"stone","functions":[{"function":"set_count","count":5}]}]},
		{"rolls":1,"entries":[{"type":"item","name":"dirt","functions":[{"function":"set_count","count":3}]}]}]}`
	g := gameWith(map[string]string{
		"data/test/loot_table/pair.json": pair, "data/minecraft/loot_table/blocks/dirt.json": pair, "data/minecraft/loot_table/entities/cow.json": pair,
		"data/test/loot_table/loop.json":              `{"pools":[{"rolls":1,"entries":[{"type":"loot_table","value":"test:loop"}]}]}`,
		"data/minecraft/loot_table/blocks/stone.json": `{"pools":5}`,
		"data/minecraft/loot_table/blocks/oak_log.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"stone"}],
			"conditions":[{"condition":"block_state_property","block":"oak_log","properties":{"axis":"z"}}]}]}`,
	})
	g.join("Alice", 0, 0, 0, 4)
	g.join("Bob", 5, 0, 0, 0)
	g.spawn(0, 0, 9, 9, 9)
	c := New(g.env())
	for _, line := range []string{"setblock 2 2 2 dirt", "setblock 4 4 4 chest"} {
		c.Run(c.ConsoleSource(true), line)
	}
	g.console = nil
	return g, c
}

// content lists what is in the slots that are not empty.
func (g *game) content(v *inventory.Inventory) []string {
	var list []string
	for i, s := range v.All() {
		if !s.Empty() {
			list = append(list, fmt.Sprintf("%d: %d %s", i, s.Count, short(g.data.Items[s.Item].Key)))
		}
	}
	return list
}

func TestLootEverywhere(t *testing.T) {
	const stone = ", chat.square_brackets(block.minecraft.stone)"
	for _, from := range []struct{ line, table string }{
		{"loot test:pair", ""}, {"loot " + lootTable(lootPool("stone", 5), lootPool("dirt", 3)), ""}, {"fish test:pair 1 2 3", ""}, {"fish test:pair 1 2 3 stone", ""},
		{"mine 2 2 2", "minecraft:blocks/dirt"}, {"mine 2 2 2 stone", "minecraft:blocks/dirt"}, {"kill @e[type=cow,limit=1]", "minecraft:entities/cow"},
	} {
		for _, to := range []struct {
			line       string
			result     int
			bag, chest []string // of both players
			drops      int
		}{
			{"give @a", 4, []string{"0: 5 stone", "1: 3 dirt"}, nil, 0},
			{"insert 4 4 4", 2, nil, []string{"0: 5 stone", "1: 3 dirt"}, 0},
			{"spawn 1 2 3", 2, nil, nil, 2},
			{"replace block 4 4 4 container.25", 2, nil, []string{"25: 5 stone", "26: 3 dirt"}, 0},
			{"replace block 4 4 4 container.3 1", 1, nil, []string{"3: 5 stone"}, 0},
			{"replace block 4 4 4 container.3 0", 0, nil, nil, 0},
			{"replace entity @a container.7", 4, []string{"7: 5 stone", "8: 3 dirt"}, nil, 0},
			{"replace entity @a hotbar.8 4", 8, []string{"8: 5 stone", "9: 3 dirt"}, nil, 0},
			{"replace entity @e armor.body", 0, nil, nil, 0},
		} {
			g, c := looted()
			line := "loot " + to.line + " " + from.line
			if n, ok := c.Run(c.ConsoleSource(false), line); n != to.result || !ok {
				t.Errorf("%s gives %d %v, want %d", line, n, ok, to.result)
			}
			want := fmt.Sprintf("commands.drop.success.multiple(%d)", to.result)
			switch {
			case to.result == 1 && from.table != "":
				want = "commands.drop.success.single_with_table(5" + stone + ", " + from.table + ")"
			case to.result == 1:
				want = "commands.drop.success.single(5" + stone + ")"
			case from.table != "":
				want = fmt.Sprintf("commands.drop.success.multiple_with_table(%d, %s)", to.result, from.table)
			}
			same(t, line, g.console, want)
			for _, p := range g.online {
				same(t, line+" for "+p.Login(), g.content(p.(*player).bag), to.bag...)
			}
			same(t, line+" in the chest", g.content(g.chest(0, geom.BlockPos{X: 4, Y: 4, Z: 4})), to.chest...)
			equal(t, line+" on the ground", len(g.drops), to.drops)
			for i, d := range g.drops {
				equal(t, "drop", d, drop{item.Stack{Item: d.Item, Count: int32(5 - 2*i)}, geom.Vec3{X: 1.5, Y: 2, Z: 3.5}, d.speed, 10})
				equal(t, "it hops", d.speed.Y == 0.2 && math.Abs(d.speed.X) <= 0.1 && math.Abs(d.speed.Z) <= 0.1 && d.speed.X != 0, true)
			}
		}
	}
}

func TestLootFailures(t *testing.T) {
	g, _ := looted()
	g.data.Version.Protocol = protocol26_4 - 1 // later versions do not even take a table that leads back to itself
	c := New(g.env())
	const broken = "command.failed"
	for line, want := range map[string]string{
		"loot give @e[type=player,name=Carl] loot {}":               "argument.entity.notfound.player",
		"loot replace entity @e[type=pig] hotbar.0 loot {}":         "argument.entity.notfound.entity",
		"loot spawn ~ ~ ~ kill @e[type=pig,limit=1]":                "argument.entity.notfound.entity",
		"loot spawn ~ ~ ~ mine 1 2 3":                               "commands.drop.no_loot_table.block(block.minecraft.air)",
		"loot spawn ~ ~ ~ mine 100 2 3":                             "argument.pos.unloaded",
		"loot spawn ~ ~ ~ mine 1 300 3":                             "argument.pos.outofworld",
		"loot spawn ~ ~ ~ fish {} 100 2 3":                          "argument.pos.unloaded",
		"loot spawn ~ ~ ~ fish {} 1 2 3 mainhand":                   "permissions.requires.entity",
		"loot spawn ~ ~ ~ mine 2 2 2 offhand":                       "permissions.requires.entity",
		"loot insert 100 4 4 loot {}":                               "argument.pos.unloaded",
		"loot spawn 100 2 3 loot test:pair":                         "argument.pos.unloaded",
		"loot insert 2 2 2 loot {}":                                 "commands.item.target.not_a_container(2, 2, 2)",
		"loot replace block 4 -1 4 container.0 loot {}":             "argument.pos.outofworld",
		"loot replace block 1 2 3 container.0 loot {}":              "commands.item.target.not_a_container(1, 2, 3)",
		"loot replace block 4 4 4 container.27 loot {}":             "commands.item.target.no_such_slot(27)",
		"loot replace block 4 4 4 weapon.mainhand 3 loot test:pair": "commands.item.target.no_such_slot(98)",
		"loot spawn ~ ~ ~ loot test:loop":                           broken,
		"loot spawn ~ ~ ~ loot " + lootTable(`{rolls:1,entries:[{type:"loot_table",value:"test:loop"}]}`, lootPool("stone", 1)): broken,
	} {
		g.console = nil
		if n, ok := c.Run(c.ConsoleSource(false), line); n != 0 || ok {
			t.Errorf("%s gives %d %v", line, n, ok)
		}
		if want == broken {
			equal(t, line+" tells the log", len(g.console) == 2 && strings.Contains(g.console[0], "leads back to itself"), true)
			g.console = g.console[1:]
		}
		same(t, line, g.console, want)
	}
	c.Run(c.ConsoleSource(true), "setblock 1 1 1 stone")
	g.says(t, c, "loot spawn ~ ~ ~ mine 1 1 1", "Command /loot spawn ~ ~ ~ mine 1 1 1 failed: loot table minecraft:blocks/stone: pools.rolls.type: want text", broken)
	equal(t, "drops", len(g.drops), 0)

	src := c.ConsoleSource(true)
	c.become(src, g.spawn(5, 0, 0, 0, 0))
	for _, hand := range []string{"mainhand", "offhand"} {
		g.console = nil
		c.Run(src, "loot spawn ~ ~ ~ fish {} 1 2 3 "+hand)
		same(t, hand+" of a lightning bolt", g.console, "commands.drop.no_held_items")
	}
	src.Level = nil
	g.console = nil
	c.Run(src, "loot spawn ~ ~ ~ loot {}")
	same(t, "no world", g.console, "argument.pos.unloaded")
}

// What a table may ask about whoever runs the command, and where.
func TestLootOccasion(t *testing.T) {
	entity := func(who, kind string) string {
		return `{condition:"entity_properties",type:"entity_properties",entity:"` + who + `",predicate:{type:"` + kind + `"}}`
	}
	const (
		sword  = `{condition:"match_tool",type:"match_tool",predicate:{items:"diamond_sword"}}`
		inDirt = `{condition:"location_check",type:"location_check",predicate:{block:{blocks:"dirt"}}}`
	)
	not := func(condition string) string { return `{condition:"inverted",type:"inverted",term:` + condition + `}` }
	g, c := looted()
	alice := g.online[0].(*player)
	alice.bag.Set(0, item.Stack{Item: 4, Count: 1})
	cow := g.levels[0].Ents.ByID(3)
	g.gear[slotKey{cow.ID, command.SlotOffHand}] = item.Stack{Item: 4, Count: 1}
	for _, line := range []string{"setblock 7 7 7 oak_log[axis=z]", "setblock 8 8 8 oak_log[axis=x]"} {
		c.Run(c.ConsoleSource(true), line)
	}
	for _, x := range []struct {
		who  string
		line string
		want int
	}{
		{"Alice", "loot " + stoneIf(entity("this", "player")), 1}, {"cow", "loot " + stoneIf(entity("this", "cow")), 1}, {"", "loot " + stoneIf(entity("this", "cow")), 0},
		{"cow", "fish " + stoneIf(entity("this", "cow")) + " 1 2 3", 1}, {"", "fish " + stoneIf(inDirt) + " 2 2 2", 1}, {"", "loot " + stoneIf(inDirt), 0},
		{"", "fish " + stoneIf(sword) + " 1 2 3", 0}, {"", "fish " + stoneIf(sword) + " 1 2 3 diamond_sword", 1}, {"", "fish " + stoneIf(sword) + " 1 2 3 diamond_sword[damage=5]", 1},
		{"", "fish " + stoneIf(sword) + " 1 2 3 stone", 0}, {"", "fish " + stoneIf(not(sword)) + " 1 2 3 air", 1},
		{"Alice", "fish " + stoneIf(sword) + " 1 2 3 mainhand", 1}, {"Alice", "fish " + stoneIf(sword) + " 1 2 3 offhand", 0},
		{"cow", "fish " + stoneIf(sword) + " 1 2 3 mainhand", 0}, {"cow", "fish " + stoneIf(sword) + " 1 2 3 offhand", 1},
		{"", "mine 7 7 7", 1}, {"", "mine 8 8 8", 0},
	} {
		src := c.ConsoleSource(true)
		switch x.who {
		case "Alice":
			c.become(src, alice.body)
		case "cow":
			c.become(src, cow)
		}
		if n, ok := c.Run(src, "loot spawn 1 2 3 "+x.line); n != x.want || !ok {
			t.Errorf("%s as %q gives %d %v, want %d; %q", x.line, x.who, n, ok, x.want, g.console)
		}
		g.console = nil
	}
}

func TestLootOfTheKilled(t *testing.T) {
	source := func(kind string) string {
		return `{"condition":"damage_source_properties","predicate":{"source_entity":{"type":"` + kind + `"},"direct_entity":{"type":"` + kind + `"}}}`
	}
	const (
		byPlayer = `{"condition":"killed_by_player"}`
		spell    = `{"condition":"damage_source_properties","predicate":{"tags":[{"id":"test:spells","expected":true}]}}`
		cow      = `{"condition":"entity_properties","entity":"this","predicate":{"type":"cow","distance":{"absolute":{"min":1}}}}`
	)
	for _, x := range []struct {
		who, condition string
		want           int
	}{
		{"Alice", source("player"), 1}, {"pig", source("pig"), 1}, {"pig", source("cow"), 0}, {"", source("cow"), 0},
		{"Alice", byPlayer, 1}, {"pig", byPlayer, 0}, {"", byPlayer, 0}, {"", spell, 1}, {"Alice", cow, 1}, {"", cow, 1},
	} {
		g := gameWith(map[string]string{"data/minecraft/loot_table/entities/cow.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"stone"}],"conditions":[` + x.condition + `]}]}`})
		g.data.Tags["minecraft:damage_type"] = map[key.Key][]registry.ID{"test:spells": {0}}
		c := New(g.env())
		src := c.ConsoleSource(true)
		switch x.who {
		case "Alice":
			src = PlayerSource(g.join("Alice", 0, 0, 0, 4), g.levels[0])
		case "pig":
			c.become(src, g.spawn(1, 0, 0, 0, 0))
		}
		g.spawn(0, 0, 9, 9, 9)
		if n, ok := c.Run(src, "loot spawn ~ ~ ~ kill @e[type=cow,limit=1]"); n != x.want || !ok {
			t.Errorf("%s with %s as %q gives %d %v, want %d; %q", "kill", x.condition, x.who, n, ok, x.want, g.console)
		}
	}
}

func TestLootWithoutRoom(t *testing.T) {
	g, c := looted()
	alice, chest := g.online[0].(*player), g.chest(0, geom.BlockPos{X: 4, Y: 4, Z: 4})
	for i := range inventory.MainSize {
		alice.bag.Set(i, item.Stack{Item: 3, Count: 64})
	}
	for i := range chestSize {
		chest.Set(i, item.Stack{Item: 3, Count: 64})
	}
	alice.bag.Set(4, item.Stack{Item: 1, Count: 62})
	chest.Set(4, item.Stack{Item: 1, Count: 62})
	g.says(t, c, "loot give Alice loot test:pair", "commands.drop.success.multiple(0)")
	equal(t, "her stones", alice.bag.Get(4).Count, 64)
	alice.bag.Set(inventory.Offhand, item.Stack{Item: 2, Count: 60})
	g.says(t, c, "loot give Alice loot test:pair", "commands.drop.success.single(3, chat.square_brackets(block.minecraft.dirt))")
	equal(t, "her dirt", alice.bag.Get(inventory.Offhand).Count, 63)
	alice.mode = creativeMode
	g.says(t, c, "loot give Alice loot test:pair", "commands.drop.success.multiple(2)")
	equal(t, "her dirt", alice.bag.Get(inventory.Offhand).Count, 64)
	g.says(t, c, "loot give Alice loot "+lootTable(lootPool("stone", 0)), "commands.drop.success.multiple(0)")
	g.says(t, c, "loot insert 4 4 4 loot test:pair", "commands.drop.success.single(2, chat.square_brackets(block.minecraft.stone))")
	g.says(t, c, "loot insert 4 4 4 loot test:pair", "commands.drop.success.single(5, chat.square_brackets(block.minecraft.stone))") // counts, as there are stones
	equal(t, "stones in the chest", chest.Get(4).Count, 64)
	equal(t, "nothing fell down", len(g.drops), 0)
}

// Only what was dropped counts, not what a plugin refused.
func TestRefusedLoot(t *testing.T) {
	g, c := looted()
	g.refuse = true
	g.says(t, c, "loot spawn 1 2 3 loot "+lootTable(lootPool("stone", 5)), "commands.drop.success.multiple(0)")
}

// leaving is a game in which somebody goes as soon as anybody else gets something.
type leaving struct {
	*game
	who *entity.Entity
	how entity.Removal
}

func (l leaving) Give(p Player, s item.Stack) {
	l.who.Removed = l.how
	l.game.Give(p, s)
}

func (l leaving) SetSlot(e *entity.Entity, n int, s item.Stack) bool {
	l.who.Removed = l.how
	return l.game.SetSlot(e, n, s)
}

// Whoever is gone when it is their turn gets nothing.
func TestLootForTheGone(t *testing.T) {
	g, _ := looted()
	bob, calf := g.online[1].(*player), g.spawn(0, 0, 9, 9, 9)
	env := g.env()
	env.Inventories, env.Slots = leaving{g, bob.body, entity.Quit}, leaving{g, calf, entity.Killed}
	c := New(env)
	g.says(t, c, "loot give @a loot test:pair", "commands.drop.success.multiple(2)")
	same(t, "the bag of Bob", g.content(bob.bag))
	g.says(t, c, "loot replace entity @e[type=cow] weapon.mainhand loot test:pair", "commands.drop.success.multiple(2)")
	equal(t, "what the calf holds", g.gear[slotKey{calf.ID, command.SlotMainHand}], item.Stack{})
}

// The number of slots may be anything, and only those that are there count.
func TestLootSlots(t *testing.T) {
	g, c := looted()
	alice, chest := g.online[0].(*player), g.chest(0, geom.BlockPos{X: 4, Y: 4, Z: 4})
	for i := range chestSize {
		chest.Set(i, item.Stack{Item: 3, Count: 1})
	}
	for i := range inventory.PlayerSize {
		alice.bag.Set(i, item.Stack{Item: 3, Count: 1})
	}
	g.says(t, c, "loot replace block 4 4 4 container.2 3 loot test:pair", "commands.drop.success.multiple(3)")
	equal(t, "behind the stacks", chest.Get(4), item.Stack{})
	equal(t, "behind the count", chest.Get(5).Item, 3)
	g.says(t, c, "loot replace block 4 4 4 container.26 1 loot {}", "commands.drop.success.single(0, chat.square_brackets(block.minecraft.air))")
	g.says(t, c, "loot replace block 4 4 4 container.20 2147483647 loot test:pair", "command.failed")
	same(t, "the end of the chest", g.content(chest)[len(g.content(chest))-2:], "20: 5 stone", "21: 3 dirt")
	g.says(t, c, "loot replace entity Alice armor.feet loot test:pair", "commands.drop.success.multiple(2)")
	same(t, "armour", g.content(alice.bag)[inventory.Feet:inventory.Feet+2], "36: 5 stone", "37: 3 dirt")
	g.says(t, c, "loot replace entity Alice horse.14 2147483647 loot test:pair", "commands.drop.success.multiple(0)")
	// The bag, the hands, the armour, the saddle, the ender chest, the cursor and where she crafts.
	g.says(t, c, "loot replace entity Alice contents 2147483647 loot {}", "commands.drop.success.multiple(76)")
	same(t, "an empty bag", g.content(alice.bag))

	// Neither body armour nor saddle accepts stone.
	many := lootTable(lootPool("stone", 64*600))
	g.says(t, c, "loot replace entity Alice container.0 loot "+many, "commands.drop.success.multiple(74)")
	equal(t, "her helmet", alice.bag.Get(inventory.Head).Count, 64)
}

// A line that costs too much is cut before it hands anything out.
func TestLootEffort(t *testing.T) {
	big := `{pools:[{rolls:1000,entries:[{type:"empty"}]}]}`
	for line, effort := range map[string]int{
		"loot give @a loot test:pair": 256 + 4*64, "loot spawn 1 2 3 loot test:pair": 256 + 2*64, "loot spawn 1 2 3 mine 2 2 2": 256 + 2*64, "loot insert 4 4 4 loot test:pair": 256 + 2,
		"loot replace block 4 4 4 container.0 loot test:pair": 256 + 2, "loot replace block 4 4 4 container.0 9 loot test:pair": 256 + 9, "loot replace entity @a hotbar.0 9 loot test:pair": 256 + 18,
		"loot spawn 1 2 3 loot " + big: 1000 + 1001*5/drawsPerWork, // it has 47 characters
	} {
		for _, short := range []int{0, 1, 256} {
			g, c := looted()
			src := c.ConsoleSource(false)
			end := c.begin(src)
			c.effort = effort - short
			_, ok := c.Run(src, line)
			end()
			equal(t, line+" is no failure", ok, true)
			equal(t, line+" says something", len(g.console) > 0, true) // which may be too much again
			equal(t, line+" was done", strings.HasPrefix(g.console[0], "commands.drop.success"), short == 0)
			got := len(g.drops) + len(g.content(g.chest(0, geom.BlockPos{X: 4, Y: 4, Z: 4}))) + len(g.content(g.online[1].(*player).bag))
			equal(t, line+" gave something", got > 0, short == 0 && !strings.Contains(line, big))
			g.says(t, c, "loot spawn 1 2 3 loot test:pair", "commands.drop.success.multiple(2)")
		}
	}
}

func TestLootParts(t *testing.T) {
	for name, x := range map[string]struct {
		without func(*Parts, *Env)
		gone    []string
	}{
		"tables":      {func(p *Parts, _ *Env) { p.Loot = nil }, []string{"loot"}},
		"inventories": {func(_ *Parts, e *Env) { e.Inventories = nil }, []string{"loot give", "loot spawn 1 2 3 mine 1 2 3 mainhand"}},
		"block data":  {func(p *Parts, _ *Env) { p.BlockData = nil }, []string{"loot insert", "loot replace block"}},
		"drops":       {func(p *Parts, _ *Env) { p.Drops = nil }, []string{"loot spawn"}},
		"slots":       {func(p *Parts, _ *Env) { p.Slots = nil }, []string{"loot replace entity", "loot spawn 1 2 3 mine 1 2 3 offhand"}},
		"remains":     {func(p *Parts, _ *Env) { p.Remains = nil }, []string{"loot spawn 1 2 3 kill"}},
		"holders":     {func(p *Parts, _ *Env) { p.Slots, p.BlockData = nil, nil }, []string{"loot replace", "loot insert", "loot spawn 1 2 3 mine 1 2 3 offhand"}},
		"takers":      {func(p *Parts, e *Env) { p.Slots, p.BlockData, p.Drops, e.Inventories = nil, nil, nil, nil }, []string{"loot"}},
		"nothing":     {func(*Parts, *Env) {}, nil},
	} {
		g := newGame()
		env := g.env()
		x.without(&env.Parts, &env)
		c := New(env)
		for _, line := range []string{"loot", "loot give", "loot insert", "loot spawn", "loot replace", "loot replace block", "loot replace entity",
			"loot spawn 1 2 3 kill", "loot spawn 1 2 3 mine 1 2 3 mainhand", "loot spawn 1 2 3 mine 1 2 3 offhand"} {
			there := slices.Contains(c.Complete(line[:len(line)-1]), line)
			gone := slices.ContainsFunc(x.gone, func(g string) bool { return line == g || strings.HasPrefix(line, g+" ") })
			equal(t, line+" without "+name, there, !gone)
		}
	}

	// Without a subject the one that was killed is unknown.
	g, _ := looted()
	env := g.env()
	env.Subject = nil
	g.says(t, New(env), "loot spawn 1 2 3 kill @e[type=cow,limit=1]", "commands.drop.success.multiple_with_table(2, minecraft:entities/cow)")
}

func TestLootCompletion(t *testing.T) {
	g, c := looted()
	src := PlayerSource(g.online[0], g.levels[0])
	for line, want := range map[string]string{
		"/loot ": "give insert replace spawn", "/loot replace ": "block entity", "/loot give @a ": "fish kill loot mine", "/loot spawn ~ ~ ~ ": "fish kill loot mine",
		"/loot replace entity @s hotbar.0 ": "fish kill loot mine", "/loot replace block 1 2 3 container.0 5 ": "fish kill loot mine",
		"/loot give @a loot ":       "minecraft:blocks/dirt minecraft:blocks/oak_log minecraft:blocks/stone minecraft:entities/cow test:loop test:pair",
		"/loot give @a loot test:p": "test:pair", "/loot give @a fish pa": "test:pair", "/loot give @a mine 1 2 3 ma": "mainhand", "/loot give @a mine 1 2 3 minecraft:dia": "minecraft:diamond_sword",
		"/loot give @a fish test:pair 1 2 3 o": "offhand", "/loot give @a kill Al": "Alice", "/loot replace entity @s weapon.o": "weapon.offhand",
	} {
		_, list := c.Suggest(src, line)
		var got []string
		for _, s := range list {
			got = append(got, s.Text)
		}
		slices.Sort(got)
		if !strings.Contains(strings.Join(got, " "), want) || len(strings.Fields(want)) > 1 && len(got) != len(strings.Fields(want)) {
			t.Errorf("%s: %q, want %q", line, got, want)
		}
	}
	tree := c.Tree(src, false)
	asks := map[string]bool{}
	for _, line := range describe(tree, child(tree, "loot"), "loot", nil) {
		path, rest, _ := strings.Cut(line, ": ")
		asks[path] = strings.Contains(rest, "asks true")
	}
	for path, want := range map[string]bool{"loot/give/players/loot/loot_table": true, "loot/spawn/targetPos/fish/loot_table": true, "loot/replace/entity/entities/slot/count/loot/loot_table": true, "loot/replace/entity/entities/slot": false} {
		got, there := asks[path]
		equal(t, path, [2]bool{got, there}, [2]bool{want, true})
	}
	bob := PlayerSource(g.online[1], g.levels[0])
	c.Run(bob, "loot give @s loot test:pair")
	same(t, "a player without rights", g.online[1].(*player).said(), "command.unknown.command", "loot give @s loot test:paircommand.context.here")
}

func TestLootOfEveryVersion(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		alice := g.join("Alice", 0, 0, 0, 4)
		run := func(src *Source, line string) int {
			t.Helper()
			g.console = nil
			n, ok := c.Run(src, line)
			if !ok {
				t.Errorf("%s fails: %q", line, g.console)
			}
			return n
		}
		console := c.ConsoleSource(false)
		if n := run(console, "loot give Alice loot chests/simple_dungeon"); n == 0 || len(g.content(alice.bag)) == 0 {
			t.Errorf("a dungeon gives %d stacks and %q", n, g.content(alice.bag))
		}
		alice.bag.Clear()
		if n := run(console, "loot give Alice fish gameplay/fishing 1 2 3 fishing_rod"); n != 1 {
			t.Errorf("fishing gives %d stacks", n)
		}
		run(console, "setblock 2 2 2 stone")
		for tool, want := range map[string]string{"": "Cobblestone", " diamond_pickaxe": "Cobblestone", ` diamond_pickaxe[enchantments={silk_touch:1}]`: "Stone"} {
			run(console, "loot spawn 1 2 3 mine 2 2 2"+tool)
			same(t, "stone with"+tool, g.console, "Dropped 1 ["+want+"] from loot table minecraft:blocks/stone")
		}
		run(console, "loot spawn 1 2 3 kill @e[type=player,limit=1]")

		for _, name := range c.fileNames("loot_table", ".json") {
			if _, err := g.tables.Table(name); err != nil {
				t.Error(err)
			}
		}
		for i := range g.data.Blocks {
			if b := &g.data.Blocks[i]; b.Loot != "" {
				if _, err := g.tables.Table(b.Loot); err != nil {
					t.Errorf("%s: %v", b.Key, err)
				}
			}
		}

		bolt := c.ConsoleSource(true)
		c.become(bolt, g.spawn(g.data.Reg["minecraft:entity_type"].ByKey["minecraft:lightning_bolt"], 0, 0, 0, 0))
		g.console = nil
		c.Run(bolt, "loot spawn 1 2 3 mine 2 2 2 mainhand")
		same(t, "a tool of a lightning bolt", g.console, "Entity can't hold any items")
	})
}

// The game fills what is there before it trips over the end of a container, and then no store hears of it.
func TestLootBeyondTheEnd(t *testing.T) {
	g, c := looted()
	chest := g.chest(0, geom.BlockPos{X: 4, Y: 4, Z: 4})
	g.setScore("a", "kills", 5)
	for _, line := range []string{"container.26 loot test:pair", "container.26 2 loot " + lootTable(lootPool("stone", 5))} {
		chest.Set(26, item.Stack{})
		g.says(t, c, "execute store result score a kills run loot replace block 4 4 4 "+line, "command.failed")
		same(t, line, g.content(chest), "26: 5 stone")
	}
	equal(t, "what was stored", g.kills("a"), 5)
	g.says(t, c, "loot replace block 4 4 4 container.25 loot test:pair", "commands.drop.success.multiple(2)")
}

// Functions may leave nothing of a stack, which still counts where it has a place.
func TestLootOfNothing(t *testing.T) {
	const air = "chat.square_brackets(block.minecraft.air)"
	g, c := looted()
	chest := g.chest(0, geom.BlockPos{X: 4, Y: 4, Z: 4})
	chest.Set(3, item.Stack{Item: 1, Count: 1})
	none := " loot " + lootTable(lootPool("stone", 0))
	g.says(t, c, "loot spawn 1 2 3"+none, "commands.drop.success.single(0, "+air+")")
	g.says(t, c, "loot spawn 1 2 3 loot "+lootTable(lootPool("stone", -4), lootPool("dirt", 1)), "commands.drop.success.multiple(2)")
	equal(t, "drops", len(g.drops), 1)
	g.says(t, c, "loot insert 4 4 4"+none, "commands.drop.success.multiple(0)")
	g.says(t, c, "loot replace block 4 4 4 container.3"+none, "commands.drop.success.single(0, "+air+")")
	equal(t, "the slot", chest.Get(3), item.Stack{})
	g.says(t, c, `loot spawn 1 2 3 loot {pools:[{rolls:1,entries:[{type:"empty"}]}]}`, "commands.drop.success.multiple(0)")
}

// Whoever keeps the block entities tells the tables what is in one.
func TestLootOfBlockEntities(t *testing.T) {
	g, c := looted()
	g.install(map[string]string{"data/minecraft/loot_table/blocks/chest.json": `{"pools":[{"rolls":1,"entries":[{"type":"dynamic","name":"content"}]}]}`})
	g.tables.Block = func(x *loot.Context, at geom.BlockPos) {
		x.Dynamic = func(key.Key) []item.Stack { return []item.Stack{g.chest(0, at).Get(0)} }
	}
	g.chest(0, geom.BlockPos{X: 4, Y: 4, Z: 4}).Set(0, item.Stack{Item: 2, Count: 7})
	g.says(t, c, "loot spawn 1 2 3 mine 4 4 4", "commands.drop.success.single_with_table(7, chat.square_brackets(block.minecraft.dirt), minecraft:blocks/chest)")
}

// A bookshelf loses what is no book without a word, and nothing gets at the book of a lectern.
func TestBooksInBlocks(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		one := "1 slot(s)"
		if g.data.Version.Protocol < 777 { // 26.3
			one = "a slot"
		}
		for _, line := range []string{"setblock 1 1 1 chiseled_bookshelf", "setblock 2 1 1 lectern"} {
			c.Run(c.ConsoleSource(true), line)
		}
		shelf := g.chest(0, geom.BlockPos{X: 1, Y: 1, Z: 1})
		for _, x := range []struct {
			item, name string
			kept       int32
		}{{"book", "Book", 1}, {"stone 3", "Stone", 1}, {"air", "Air", 0}, {"stone 3", "Stone", 0}, {"writable_book", "Book and Quill", 1}} {
			answers(t, g, c, []said{{line: "item replace block 1 1 1 container.0 with " + x.item, says: "Replaced " + one + " at 1, 1, 1 with [" + x.name + "]", result: 1}})
			equal(t, "books after "+x.item, shelf.Get(0).Count, x.kept)
		}
		for _, line := range []string{"item replace block 2 1 1 container.0 with book", "loot insert 2 1 1 loot {}"} {
			answers(t, g, c, []said{{line: line, says: "Target position 2, 1, 1 is not a container", fails: true}})
		}
	})
}

// A being with the name of a loot table that is not there leaves nothing, which is no failure.
func TestUnknownRemains(t *testing.T) {
	g := newGame()
	env := g.env()
	g.spawn(0, 0, 1, 2, 3)
	table, there := key.Key("x:unknown"), false
	env.Remains = func(*entity.Entity) (key.Key, bool) { return table, there }
	c := New(env)
	const line = "loot spawn 1 2 3 kill @e[type=cow,limit=1]"
	g.says(t, c, line, "commands.drop.success.multiple_with_table(0, x:unknown)")
	table = ""
	g.says(t, c, line, "commands.drop.no_loot_table.entity(entity.minecraft.cow)")
}
