package bind

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/sites"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/block/blocktest"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// stocked gives the items of the test version the components of real ones.
func stocked(t *testing.T) *Goods { return stockedWith(t, blocktest.New()) }

func stockedWith(t *testing.T, d *registry.Data) *Goods {
	t.Helper()
	x := itemtest.Data(itemtest.Spec{Name: "pick", Durability: 100}, itemtest.Spec{Name: "disc", Stack: 1, Components: map[string]any{"jukebox_playable": "minecraft:13"}})
	kinds := x.Reg["minecraft:data_component_type"]
	kinds.ByKey["minecraft:tool"] = registry.ID(len(kinds.Keys))
	kinds.Keys = append(kinds.Keys, "minecraft:tool")
	for name, r := range x.Reg {
		if d.Reg[name] == nil || r == kinds {
			d.Reg[name] = r
		}
	}
	plain, pick, disc := x.Items[0].Components, x.Items[1].Components, x.Items[2].Components
	for i := range d.Items {
		d.Items[i].Components = plain
	}
	d.Items[d.ID("minecraft:item", "minecraft:diamond_pickaxe")].Components = pick
	d.Items[d.ID("minecraft:item", "minecraft:music_disc_13")].Components = disc
	d.Enums["DyeColor"] = x.Enums["DyeColor"]
	itemtest.Registry(d, "enchantment", []string{"unbreaking"}, nbt.NewCompound())
	table, err := block.New(d)
	if err != nil {
		t.Fatal(err)
	}
	types, err := entity.NewTypes(d)
	if err != nil {
		t.Fatal(err)
	}
	g, err := NewGoods(table, types, quietLog{t}, 1)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// Whatever else is on an item, it digs as the component says that counts for it, however often somebody asks.
func TestToolsWithOtherComponents(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		g := stocked(t)
		if d.Version.Name != "test" {
			g = openShop(t, d).goods
		}
		read := func(s item.Stack) blocks.Tool {
			if v, ok := g.Items.Get(s, g.tool); ok {
				t, _ := g.readTool(v)
				return t
			}
			return blocks.Tool{Speed: 1}
		}
		types := &g.Items.Types
		own := nbt.NewCompound().Put("default_mining_speed", float32(3)).Put("rules", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("blocks", "minecraft:stone").Put("speed", float32(7))))
		seen := 0
		for id := range registry.ID(len(g.Items.Data.Items)) {
			plain := item.Stack{Item: id, Count: 1}
			if plain.Item == g.Items.Item("minecraft:air") {
				continue
			}
			all := []item.Stack{
				g.Items.With(plain, types.Damage, int32(3)), g.Items.With(plain, types.CustomName, "Pick"), g.Items.With(plain, g.tool, own), g.Items.Without(plain, g.tool), plain,
				g.Items.With(g.Items.Without(plain, g.tool), types.Damage, int32(3)), g.Items.With(g.Items.With(plain, g.tool, own), types.Damage, int32(3)),
			}
			for range 2 {
				for i, s := range all {
					if got, want := g.Tool(s), read(s); !reflect.DeepEqual(got, want) {
						t.Fatalf("%s %d digs like %+v, want %+v", g.Items.Name("minecraft:item", id), i, got, want)
					}
				}
			}
			if len(read(plain).Rules) > 0 {
				seen++
			}
		}
		if d.Version.Name != "test" && seen < 20 {
			t.Errorf("only %d items are tools", seen)
		}
		worn := g.Items.With(item.Stack{Item: g.Items.Item("minecraft:diamond_pickaxe"), Count: 1}, types.Damage, int32(3))
		if n := testing.AllocsPerRun(100, func() { g.Tool(worn) }); n > 0 {
			t.Errorf("a used pickaxe is read %v times for each look", n)
		}
	})
}

// Nearly every block that breaks is one of these.
func TestBlocksWithoutDataTellLootNothing(t *testing.T) {
	g := stocked(t)
	var x loot.Context
	if n := testing.AllocsPerRun(100, func() { g.about(&x, nil) }); n > 0 {
		t.Errorf("%v allocations", n)
	}
	v, ok := x.BlockEntity(g.Items.Types.CustomName)
	if x.BlockData() != nil || v != nil || ok || x.Dynamic("minecraft:sherds") != nil {
		t.Error("there is something about a block without data")
	}
}

func TestToolsAreReadInBothForms(t *testing.T) {
	g := stocked(t)
	d := g.table.Data
	ore, dirt := d.ID("minecraft:block", "minecraft:gold_ore"), d.ID("minecraft:block", "minecraft:dirt")
	saved := nbt.NewCompound().Put("rules", nbt.NewList(nbt.CompoundKind,
		nbt.NewCompound().Put("blocks", "minecraft:gold_ore").Put("speed", float32(8)).PutBool("correct_for_drops", true),
		nbt.NewCompound().Put("blocks", "#minecraft:dirt").PutBool("correct_for_drops", false),
	)).Put("damage_per_block", int32(2)).PutBool("can_destroy_blocks_in_creative", false)
	sent := []byte{2, 2, byte(ore), 1, 0x41, 0, 0, 0, 1, 1, 0}
	if ore > 127 {
		sent = []byte{2, 2, byte(ore)&127 | 128, byte(ore >> 7), 1, 0x41, 0, 0, 0, 1, 1, 0}
	}
	tag := "minecraft:dirt"
	sent = append(append(sent, byte(len(tag))), tag...)
	sent = append(sent, 0, 1, 0, 0x3F, 0x80, 0, 0, 2, 0)
	for name, form := range map[string]any{"saved": saved, "sent": item.Opaque(sent)} {
		tool, err := g.readTool(form)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(tool.Rules) != 2 || tool.Rules[0].Speed != 8 || tool.Rules[0].Drops != 1 || tool.Rules[1].Drops != -1 || tool.Speed != 1 || tool.Wear != 2 || !tool.Gentle {
			t.Errorf("%s: %+v", name, tool)
		}
		if s := d.Blocks[ore].Default; !g.table.In(s, tool.Rules[0].Blocks) || g.table.In(s, tool.Rules[1].Blocks) || !g.table.In(d.Blocks[dirt].Default, tool.Rules[1].Blocks) {
			t.Errorf("%s: the rules hold for other blocks", name)
		}
	}
	for n := range sent {
		if _, err := g.sentTool(sent[:n]); err == nil {
			t.Errorf("a tool cut after %d bytes is read", n)
		}
	}
}

func FuzzTool(f *testing.F) {
	f.Add([]byte{1, 0, 1, 'a', 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1})
	f.Add([]byte{0xFF, 0xFF, 0xFF, 0xFF, 7, 0xFF, 0xFF, 0xFF, 0xFF, 7})
	d := blocktest.New()
	table, err := block.New(d)
	if err != nil {
		f.Fatal(err)
	}
	g := &Goods{Items: &item.Catalog{Data: d}, table: table}
	f.Fuzz(func(_ *testing.T, b []byte) { _, _ = g.sentTool(b) })
}

func TestToolsWearOut(t *testing.T) {
	g := stocked(t)
	pick := item.Stack{Item: g.table.Data.ID("minecraft:item", "minecraft:diamond_pickaxe"), Count: 1}
	uses := 0
	for ; !pick.Empty() && uses < 1000; uses++ {
		pick = g.Worn(pick, g.Wear(pick, 1))
	}
	if uses != 100 {
		t.Errorf("the pickaxe broke after %d uses, want 100", uses)
	}
	dirt := item.Stack{Item: g.table.Data.ID("minecraft:item", "minecraft:dirt"), Count: 5}
	if g.Wear(dirt, 3) != 0 {
		t.Error("dirt wears out")
	}
}

func TestContentTravelsWithTheItem(t *testing.T) {
	g := stocked(t)
	dirt := g.table.Data.ID("minecraft:item", "minecraft:dirt")
	v := g.Inventory(27)
	v.Set(4, item.Stack{Item: dirt, Count: 7})
	box := g.Items.With(item.Stack{Item: dirt, Count: 1}, g.Items.Types.Container, g.contentOf(v))
	chest := g.table.Data.ID(entityTypes, "minecraft:chest")
	data := g.Imprint(box, chest, false)
	items, ok := data.List("Items")
	if !ok {
		t.Fatalf("the block gets %v", data)
	}
	again := g.Inventory(27)
	if again.Read(items); again.Get(4) != (item.Stack{Item: dirt, Count: 7}) {
		t.Errorf("slot 4 holds %v", again.Get(4))
	}
	if g.Imprint(item.Stack{Item: dirt, Count: 1}, chest, false) != nil {
		t.Error("a plain item leaves a mark")
	}
}

// Blocks that break, tables that somebody asks and chests know where they are.
func TestLootKnowsItsPlace(t *testing.T) {
	d := version()
	itemtest.Files(d, map[string]string{"data/a/loot_table/here.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"dirt"}],
		"conditions":[{"condition":"location_check","predicate":{"dimension":"overworld","smokey":true}}]}]}`})
	goods := stockedWith(t, d)
	g := newGame(t, d)
	for _, smoke := range []bool{false, true} {
		if smoke {
			g.put(block.Next(at, geom.Down), "campfire")
		}
		drops := goods.Roll(g.level, nil, "a:here", &blocks.Broken{Pos: at})
		sample, err := goods.Sample(g.level, at, "a:here", 0, loot.Context{})
		chest := goods.Inventory(1)
		goods.Fill(blocks.Place{Level: g.level, Pos: at}, "a:here", 0, nil, chest)
		if len(drops) == 1 != smoke || len(sample) == 1 != smoke || chest.Get(0).Empty() == smoke || err != nil {
			t.Errorf("smoke %v: %v drops, %v given, %v in the chest, %v", smoke, drops, sample, chest.Get(0), err)
		}
	}
}

// A seed of its own counts more than the sequence of a table, and whoever asks for a block gets to know what is in it.
func TestLootAsksForMore(t *testing.T) {
	d := version()
	itemtest.Files(d, map[string]string{
		"data/a/loot_table/named.json":  `{"random_sequence":"a:b","pools":[{"rolls":1,"entries":[{"type":"item","name":"dirt"},{"type":"item","name":"stone"}]}]}`,
		"data/a/loot_table/copied.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"dirt","functions":[{"function":"copy_components","source":"block_entity","include":["container"]}]}]}]}`,
	})
	goods := stockedWith(t, d)
	g := newShop(t, goods)
	asked := 0
	goods.Loot.Sequence = func(key.Key) enchant.Rand {
		asked++
		return enchant.NewSeeded(1)
	}
	goods.Roll(g.level, nil, "a:named", &blocks.Broken{Pos: at})
	for seed, want := range []int{2, 2} {
		if _, err := goods.Sample(g.level, at, "a:named", int64(seed), loot.Context{}); err != nil || asked != want {
			t.Errorf("with the seed %d the sequence was asked %d times, want %d; %v", seed, asked, want, err)
		}
	}
	goods.Fill(blocks.Place{Level: g.level, Pos: at}, "a:named", 5, nil, goods.Inventory(1))
	if asked != 2 {
		t.Error("a chest with a seed asked for the sequence")
	}

	g.put(at, "chest")
	g.fill(at, 3, "dirt", 7)
	x := &loot.Context{World: sites.Site{Level: g.level, Data: d}}
	goods.Loot.Block(x, at)
	list, err := goods.Loot.Roll(nil, "a:copied", x)
	if err != nil || len(list) != 1 {
		t.Fatalf("%v, %v", list, err)
	}
	v, _ := goods.Items.Get(list[0], goods.Items.Types.Container)
	if inside, _ := v.(*nbt.List); inside == nil || inside.Len() != 1 {
		t.Errorf("a chest with dirt leaves %v", v)
	}
}

// Hives with honey and light blocks keep the state of their block in the item.
func TestStateTravelsWithTheItem(t *testing.T) {
	eachShop(t, func(t *testing.T, g *shop) {
		at := geom.BlockPos{X: 1, Y: 1, Z: 2}
		for _, c := range []struct{ item, state, property, want string }{
			{"beehive", `{honey_level:"5"}`, "honey_level", "5"}, {"oak_log", `{axis:"x"}`, "axis", "x"}, {"oak_log", `{axis:"up",lit:"true"}`, "axis", "y"},
		} {
			saved, err := nbt.Parse(fmt.Sprintf(`{id:"minecraft:%s",count:1,components:{"minecraft:block_state":%s}}`, c.item, c.state))
			if err != nil {
				t.Fatal(err)
			}
			st, err := g.goods.Items.Decode(saved.(*nbt.Compound))
			if err != nil {
				t.Fatal(err)
			}
			g.blocks.Set(g.level, at, block.Air, false)
			g.me.SetHeld(false, st)
			g.blocks.UseOn(g.me, &in.UseOn{Pos: geom.BlockPos{X: 1, Z: 2}, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}})
			s, _ := g.world.Get(at)
			if got, _ := g.d.BlockOf(s).Value(s, c.property); g.name(at) != "minecraft:"+c.item || got != c.want {
				t.Errorf("%s%s becomes %s with %s=%s", c.item, c.state, g.name(at), c.property, got)
			}
		}
	})
}

func TestSeedsDecideWhatOmensThereAre(t *testing.T) {
	eachShop(t, func(t *testing.T, g *shop) {
		roll := func(seed int64) (all string) {
			for _, st := range g.goods.Roll(g.level, nil, "minecraft:spawners/trial_chamber/items_to_drop_when_ominous", &blocks.Broken{Pos: at, Seed: seed}) {
				all += nbt.Sorted(g.goods.Items.Encode(st))
			}
			return all
		}
		kinds := map[string]bool{}
		for seed := int64(1); seed <= 100; seed++ {
			first := roll(seed)
			g.goods.Roll(g.level, nil, "minecraft:blocks/gravel", &blocks.Broken{Pos: at})
			if again := roll(seed); again != first || !strings.Contains(first, "minecraft:lingering_potion") {
				t.Fatalf("a seed gives %s and then %s", first, again)
			}
			kinds[first] = true
		}
		if len(kinds) < 20 {
			t.Errorf("only %d different omens", len(kinds))
		}
	})
}

// The whole chain runs on real versions: items, tools, loot, recipes, entities and blocks.
func TestRealVersions(t *testing.T) {
	eachShop(t, func(t *testing.T, g *shop) {
		d, me, goods, table, screen := g.d, g.me, g.goods, g.goods.table, g.screen
		ticks := func(tool, text string) int {
			g.hold(tool)
			return int(1/g.blocks.Speed(me, g.state(text)) + 0.99)
		}
		// Known times to dig, in ticks.
		for _, c := range []struct {
			tool, text string
			want       int
		}{
			{"", "stone", 150}, {"wooden_pickaxe", "stone", 23}, {"stone_pickaxe", "stone", 12}, {"iron_pickaxe", "stone", 8}, {"diamond_pickaxe", "stone", 6},
			{"golden_pickaxe", "stone", 4}, {"iron_pickaxe", "obsidian", 834}, {"diamond_pickaxe", "obsidian", 188}, {"iron_shovel", "dirt", 3},
			{"iron_axe", "oak_log", 10}, {"shears", "cobweb", 8}, {"iron_sword", "cobweb", 8}, {"stone_pickaxe", "diamond_ore", 75},
		} {
			if got := ticks(c.tool, c.text); got != c.want {
				t.Errorf("%q digs %s in %d ticks, want %d", c.tool, c.text, got, c.want)
			}
		}

		for _, c := range []struct {
			tool, text, want string
			n                int32
		}{
			{"iron_pickaxe", "stone", "cobblestone", 1}, {"", "stone", "", 0}, {"iron_pickaxe", "diamond_ore", "diamond", 1},
			{"stone_pickaxe", "diamond_ore", "", 0}, {"", "oak_door[half=lower]", "oak_door", 1}, {"", "snow[layers=3]", "", 0},
			{"wooden_shovel", "snow[layers=3]", "snowball", 3}, {"", "oak_slab[type=double]", "oak_slab", 2},
		} {
			g.clean()
			g.hold(c.tool)
			g.blocks.Set(g.level, at, g.state(c.text), false)
			g.dig(at)
			got := g.lying()
			if c.n == 0 && len(got) != 0 || c.n > 0 && (len(got) != 1 || got[c.want] != c.n) {
				t.Errorf("%q gets %v from %s, want %d %s", c.tool, got, c.text, c.n, c.want)
			}
		}

		// Whatever breaks, its loot table works.
		for s := range registry.State(len(d.States)) {
			goods.Drops(g.level, nil, &blocks.Broken{Pos: at, State: s, By: me.Body()})
		}
		if len(goods.complains) != 0 {
			t.Errorf("loot tables that do not work: %v", goods.complains)
		}

		// Windows show what the blocks hold.
		me.SetHeld(false, item.Stack{})
		for text, slots := range map[string]int{
			"chest": 27, "barrel": 27, "shulker_box": 27, "hopper": 5, "dispenser": 9, "furnace": 3, "brewing_stand": 5, "crafting_table": 10, "anvil": 3, "enchanting_table": 2,
		} {
			g.blocks.Set(g.level, at, g.state(text), true)
			g.blocks.UseOn(me, &in.UseOn{Pos: at, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}})
			if w := screen.Window(); len(w.Slots) != slots+36 {
				t.Errorf("the window of %s has %d slots, want %d", text, len(w.Slots), slots+36)
			}
			g.blocks.Set(g.level, at, block.Air, true)
			if screen.Sync(); screen.Window().Kind != "" {
				t.Errorf("the window of %s stays open", text)
			}
		}
		g.put(at, "barrel")
		g.blocks.UseOn(me, &in.UseOn{Pos: at, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}})
		if s, _ := g.world.Get(at); !table.Is(s, block.Open) {
			t.Error("the barrel is shut while somebody looks into it")
		}
		screen.Close(container.ByPlugin)
		if s, _ := g.world.Get(at); table.Is(s, block.Open) {
			t.Error("the barrel stays open")
		}

		// A shulker box takes its content along.
		g.blocks.Set(g.level, at, g.state("shulker_box"), true)
		g.fill(at, 3, "apple", 9)
		g.hold("iron_pickaxe")
		g.clean()
		if !g.blocks.BreakAt(g.level, at, true, nil) {
			t.Fatal("the box does not break")
		}
		var box item.Stack
		n := 0
		for e := range g.items() {
			box = g.hands.Beings.Stack(e)
			n++
		}
		if n != 1 {
			t.Fatalf("%d stacks lie around", n)
		}
		me.SetHeld(false, box)
		g.blocks.UseOn(me, &in.UseOn{Pos: geom.BlockPos{X: 1, Z: 2}, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}})
		if g.name(at) != "minecraft:shulker_box" || g.held(at, 3) != 9 {
			t.Errorf("%s holds %d apples again", g.name(at), g.held(at, 3))
		}

		// One that nobody has opened still knows its loot, unless the owner does not want that.
		for _, forgetful := range []bool{false, true} {
			g.goods.Decided = func(*tick.Level) *blocks.Settings { return &blocks.Settings{Forgetful: forgetful} }
			g.blocks.Set(g.level, at, g.state("shulker_box"), true)
			g.blocks.SetEntityData(g.level, at, nbt.NewCompound().Put("LootTable", "minecraft:chests/igloo_chest").Put("LootTableSeed", int64(7)))
			g.clean()
			g.blocks.BreakAt(g.level, at, true, nil)
			for e := range g.items() {
				loot, _ := g.goods.Items.Get(g.hands.Beings.Stack(e), g.goods.Items.Types.ContainerLoot)
				about, _ := loot.(*nbt.Compound)
				if table, _ := about.String("loot_table"); (table == "minecraft:chests/igloo_chest") == forgetful {
					t.Errorf("forgetful %v: the box has the loot %v", forgetful, loot)
				}
			}
		}
		g.goods.Decided = nil

		// Two hoppers feed a furnace, a third one empties it.
		f := geom.BlockPos{X: -4, Y: 3, Z: 4}
		g.put(f, "furnace[facing=north]")
		g.put(block.Next(f, geom.Up), "hopper[facing=down]")
		g.put(block.Next(f, geom.East), "hopper[facing=west]")
		g.put(block.Next(f, geom.Down), "hopper[facing=down]")
		g.put(block.Far(f, geom.Down, 2), "chest")
		g.fill(block.Next(f, geom.Up), 0, "iron_ore", 3)
		g.fill(block.Next(f, geom.East), 0, "coal", 1)
		for range 700 {
			g.tick()
		}
		if got := g.held(block.Far(f, geom.Down, 2), 0); got != 3 {
			t.Errorf("%d bars arrived, want 3", got)
		}
	})
}

// guest is a player who only looks at windows.
type guest struct{ *hall }

func (*guest) Drop(item.Stack)      {}
func (*guest) Held() int            { return 0 }
func (*guest) Creative() bool       { return false }
func (*guest) Spectator() bool      { return false }
func (*guest) Levels() int32        { return 0 }
func (*guest) AddLevels(int32)      {}
func (*guest) Reward(int32)         {}
func (*guest) Rand() enchant.Rand   { return enchant.NewSeeded(1) }
func (*guest) EnchantSeed() int32   { return 1 }
func (*guest) SetEnchantSeed(int32) {}

func (g *game) screens(screen *container.Screen) {
	g.hands.Windows = &Screens{
		Blocks: g.blocks, Ents: g.ents, Log: quietLog{g.t}, Of: func(*entities.Player) *container.Screen { return screen }, Rest: g.windows,
	}
}

// What an item is good for can be in the stack instead of the item.
func TestComponentsDecideWhatStacksDo(t *testing.T) {
	eachShop(t, func(t *testing.T, g *shop) {
		stack := func(name, components string) item.Stack {
			t.Helper()
			saved, err := nbt.Parse(fmt.Sprintf(`{id:"minecraft:%s",count:1,components:{%s}}`, name, components))
			if err != nil {
				t.Fatal(err)
			}
			st, err := g.goods.Items.Decode(saved.(*nbt.Compound))
			if err != nil {
				t.Fatal(err)
			}
			return st
		}

		me := g.me.Body().Logic.(*entities.Player)

		// Not the name but a component tells what blocks attacks.
		for _, c := range []struct {
			name, components string
			want             bool
		}{{"shield", "", true}, {"shield", `"!blocks_attacks":{}`, false}, {"stick", "blocks_attacks:{}", true}, {"stick", "", false}} {
			if got := g.goods.Parries(stack(c.name, c.components)); got != c.want {
				t.Errorf("%s with {%s} blocks attacks: %v", c.name, c.components, got)
			}
		}

		// A lock keeps those out who do not hold its key.
		opened := func() bool {
			g.click(at)
			open := g.screen.Window().Kind != ""
			g.screen.Close(container.ByPlugin)
			return open
		}
		g.me.SetHeld(false, stack("chest", `lock:{items:"minecraft:stick"}`))
		g.click(geom.BlockPos{X: at.X, Y: at.Y - 1, Z: at.Z})
		if g.name(at) != "minecraft:chest" {
			t.Fatalf("%s was placed", g.name(at))
		}
		for name, want := range map[string]bool{"": false, "apple": false, "stick": true} {
			g.hall.near = nil
			if g.hold(name); opened() != want {
				t.Errorf("the chest opens for %q: %v", name, !want)
			}
			if want {
				continue
			}
			if len(g.hall.near) != 1 {
				t.Fatalf("a locked chest sounds like %+v", g.hall.near)
			}
			if x, _ := g.hall.near[0].(out.Sound); x.Name != "minecraft:block.chest.locked" || x.At != block.Middle(at) {
				t.Errorf("a locked chest sounds like %+v", g.hall.near)
			}
		}
		g.world.Column(at.Chunk()).Entity(at).Extra.Put("lock", nbt.NewCompound())
		if g.hold(""); !opened() {
			t.Error("a lock without a condition keeps a chest shut")
		}
		g.world.Column(at.Chunk()).Entity(at).Extra.Put("lock", "nonsense")
		if opened() {
			t.Error("a broken lock is open")
		}
		me.Mode = entities.Spectator
		if g.hold(""); !opened() {
			t.Error("the chest is locked for spectators")
		}
		me.Mode = entities.Survival

		types := &g.goods.Items.Types
		if types.CookingFuel == registry.None {
			return
		}
		for _, c := range []struct {
			components string
			want       registry.Fuel
			burns      bool
		}{
			{`cooking_fuel:{burn_time:300,speed_multiplier:4}`, registry.Fuel{Ticks: 300, FastTicks: 300, Speed: 4, FastSpeed: 4}, true},
			{`cooking_fuel:{burn_time:"cooking/time_wood_blocks",speed_multiplier:"cooking/speed_default"}`, registry.Fuel{Ticks: 300, FastTicks: 150, Speed: 1, FastSpeed: 2}, true},
			{`cooking_fuel:{burn_time:"cooking/time_wood_blocks",speed_multiplier:0.5}`, registry.Fuel{Ticks: 300, FastTicks: 150, Speed: 0.5, FastSpeed: 0.5}, true},
			{`cooking_fuel:{burn_time:"my:own",speed_multiplier:1}`, registry.Fuel{Speed: 1, FastSpeed: 1}, false},
			{``, registry.Fuel{}, false},
		} {
			fuel, burns := g.goods.Book.Fuel(stack("dirt", c.components))
			if fuel.Item = 0; fuel != c.want || burns != c.burns {
				t.Errorf("dirt with %s: %+v %v", c.components, fuel, burns)
			}
		}
		if _, burns := g.goods.Book.Fuel(stack("coal", `"!cooking_fuel":{}`)); burns {
			t.Error("coal burns without its component")
		}
		if fuel, ok := g.goods.Book.BrewingFuel(stack("dirt", `brewing_fuel:{uses:3,speed_multiplier:2}`)); !ok || fuel.Uses != 3 || fuel.Speed != 2 {
			t.Errorf("dirt in a brewing stand: %+v %v", fuel, ok)
		}

		g.put(at, "composter")
		g.me.SetHeld(false, stack("dirt", `compostable:{layers:3}`))
		g.click(at)
		g.shows(at, "level", "3")
		g.me.SetHeld(false, stack("wheat", `"!compostable":{}`))
		g.click(at)
		g.shows(at, "level", "3")

		g.put(at, "oak_log")
		g.me.SetHeld(false, stack("stick", `block_transformer:"axe"`))
		g.click(at)
		if g.name(at) != "minecraft:stripped_oak_log" {
			t.Errorf("a stick that works as an axe leaves %s", g.name(at))
		}

		boots, dirt, stick := g.goods.Dispense(stack("iron_boots", "")), g.goods.Dispense(stack("dirt", "")), g.goods.Dispense(stack("stick", `equippable:{slot:"feet"}`))
		if types.DispenseBehavior == registry.None {
			if !reflect.DeepEqual(stick.Kinds, boots.Kinds) || reflect.DeepEqual(stick.Kinds, dirt.Kinds) {
				t.Errorf("dispensers do %+v with a stick for the feet", stick)
			}
			if tnt := g.goods.Dispense(stack("tnt", `equippable:{slot:"feet"}`)); !reflect.DeepEqual(tnt, g.goods.Dispense(stack("tnt", ""))) {
				t.Errorf("dispensers do %+v with TNT for the feet", tnt)
			}
			return
		}
		if !reflect.DeepEqual(stick, dirt) {
			t.Errorf("dispensers do %+v with a stick for the feet", stick)
		}
		arrow, dirt := g.goods.Dispense(stack("arrow", `dispense_behavior:"default"`)), g.goods.Dispense(stack("dirt", `dispense_behavior:"tnt"`))
		if !reflect.DeepEqual(arrow, g.goods.Dispense(stack("dirt", ""))) || !reflect.DeepEqual(dirt, g.goods.Dispense(stack("tnt", ""))) {
			t.Errorf("dispensers do %+v with an arrow and %+v with dirt", arrow, dirt)
		}
	})
}
