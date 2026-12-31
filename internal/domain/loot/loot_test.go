package loot

import (
	"math/rand/v2"
	"strings"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func loadPack(pack, bundle string) (*registry.Data, error) {
	return versionpack.Load(versionpack.Options{Pack: pack, Bundle: bundle})
}

func tables(t testing.TB, d *registry.Data) *Tables {
	t.Helper()
	c, err := item.NewCatalog(d)
	if err != nil {
		t.Fatal(err)
	}
	e, err := enchant.Load(c)
	if err != nil {
		t.Fatal(err)
	}
	b, err := recipe.Load(c, e)
	if err != nil {
		t.Fatal(err)
	}
	l := New(b)
	l.lines = anyForm // the data for tests is of no version
	return l
}

func newRand() *rand.Rand { return rand.New(rand.NewPCG(7, 11)) }

func (t *Tables) stack(name string, n int32) item.Stack {
	id := t.items.Item(key.MC(name))
	if id == registry.None {
		panic("no item " + name)
	}
	return item.Stack{Item: id, Count: n}
}

// tally rolls a table many times and counts the items.
func tally(t *testing.T, l *Tables, name string, x Context, rolls int) map[string]int {
	t.Helper()
	x.Rand = newRand()
	out := map[string]int{}
	var buf []item.Stack
	var err error
	for range rolls {
		if buf, err = l.Roll(buf[:0], key.MC(name), &x); err != nil {
			t.Fatal(err)
		}
		for _, s := range buf {
			if s.Empty() || s.Count > l.items.StackSize(s) {
				t.Fatalf("%s gave %+v", name, s)
			}
			out[strings.TrimPrefix(string(l.items.Name("minecraft:item", s.Item)), "minecraft:")] += int(s.Count)
		}
	}
	return out
}

func near(have, want, tolerance int) bool { return have >= want-tolerance && have <= want+tolerance }

func TestSmallTables(t *testing.T) {
	d := itemtest.Data(itemtest.Spec{Name: "apple"}, itemtest.Spec{Name: "pearl", Stack: 16}, itemtest.Spec{Name: "sword", Durability: 100}, itemtest.Spec{Name: "stick"})
	itemtest.Tag(d, "item", "fruit", "apple", "stick")
	itemtest.Files(d, map[string]string{
		"data/minecraft/loot_table/weights.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"apple","weight":3},{"type":"item","name":"stick","weight":1,"quality":4}]}]}`,
		"data/minecraft/loot_table/split.json":   `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"pearl","functions":[{"function":"set_count","count":40}]}]}]}`,
		"data/minecraft/loot_table/choice.json": `{"pools":[{"rolls":1,"entries":[{"type":"alternatives","children":[{"type":"item","name":"apple","condition":{"type":"killed_by_player"}},
			{"type":"item","name":"stick"}]}]}]}`,
		"data/minecraft/loot_table/nested.json": `{"pools":[{"rolls":2,"bonus_rolls":1,"entries":[{"type":"loot_table","value":"choice"}]},
			{"rolls":1,"entries":[{"type":"loot_table","value":{"pools":[{"rolls":1,"entries":[{"type":"tag","name":"fruit"}]}]}}]}]}`,
		"data/minecraft/loot_table/worn.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"sword","modifier":[{"type":"set_damage","damage":0.25}]}]}]}`,
		"data/minecraft/loot_table/none.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"apple","modifier":[{"type":"discard"},{"type":"set_count","count":5}]},
			{"type":"item","name":"apple","modifier":{"type":"set_count","count":-1}}]}]}`,
		"data/minecraft/loot_table/raised.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"apple","modifier":[{"type":"set_count","count":0},{"type":"set_count","count":5,"add":true}]}]}]}`,
		"data/minecraft/loot_table/ring.json":   `{"pools":[{"rolls":2,"entries":[{"type":"loot_table","value":"ring"}]},{"rolls":1,"entries":[{"type":"item","name":"stick"}]}]}`,
		"data/minecraft/loot_table/wide.json": `{"pools":[{"rolls":4000,"entries":[{"type":"loot_table","value":{"pools":[{"rolls":4000,"entries":[{"type":"loot_table",
			"value":{"pools":[{"rolls":4000,"entries":[{"type":"empty"}]}]}}]}]}}]}]}`,
		"data/minecraft/loot_table/huge.json":   `{"pools":[{"rolls":2000000000,"entries":[{"type":"item","name":"apple","modifier":{"type":"set_count","count":2000000000}}]}]}`,
		"data/minecraft/loot_table/broken.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"apple","modifier":{"type":"set_color"}}]}]}`,
		"data/minecraft/loot_table/partly.json": `{"pools":[{"rolls":1,"entries":[{"type":"loot_table","value":"broken"}]},{"rolls":1,"entries":[{"type":"item","name":"stick"}]}]}`,
		"data/minecraft/predicate/self.json":    `"self"`,
		"data/minecraft/loot_table/loop.json":   `{"pools":[{"rolls":1,"condition":"self","entries":[]}]}`,
	})
	l := tables(t, d)

	if got := tally(t, l, "weights", Context{}, 4000); !near(got["apple"], 3000, 120) || got["apple"]+got["stick"] != 4000 {
		t.Errorf("weights: %v", got)
	}
	if got := tally(t, l, "weights", Context{Luck: 1}, 4000); !near(got["apple"], 1500, 120) {
		t.Errorf("weights with luck: %v", got)
	}
	l.Lucky = true
	if got := tally(t, l, "weights", Context{}, 4000); !near(got["apple"], 3000, 120) {
		t.Errorf("weights with the other formula and without luck: %v", got)
	}
	l.Lucky = false
	split, err := l.Roll(nil, "minecraft:split", &Context{Rand: newRand()})
	if err != nil || len(split) != 3 || split[0].Count != 16 || split[2].Count != 8 {
		t.Errorf("split: %+v %v", split, err)
	}
	if got := tally(t, l, "choice", Context{ByPlayer: true}, 1); got["apple"] != 1 || got["stick"] != 0 {
		t.Errorf("first alternative: %v", got)
	}
	if got := tally(t, l, "choice", Context{}, 1); got["apple"] != 0 || got["stick"] != 1 {
		t.Errorf("second alternative: %v", got)
	}
	if got := tally(t, l, "nested", Context{ByPlayer: true, Luck: 2}, 1); got["apple"] != 5 || got["stick"] != 1 {
		t.Errorf("nested tables: %v", got)
	}
	worn, _ := l.Roll(nil, "minecraft:worn", &Context{Rand: newRand()})
	if len(worn) != 1 || l.items.Damage(worn[0]) != 75 {
		t.Errorf("worn: %+v", worn)
	}
	if got := tally(t, l, "none", Context{}, 20); len(got) != 0 {
		t.Errorf("an empty stack came back: %v", got)
	}
	if got := tally(t, l, "raised", Context{}, 1); got["apple"] != 5 {
		t.Errorf("a count that was 0 for a while: %v", got)
	}
	if got, err := l.Roll(nil, "minecraft:ring", &Context{Rand: newRand()}); err == nil || len(got) != 1 {
		t.Errorf("a table inside itself gave %+v (%v)", got, err)
	}
	if got := must(t, l, "wide"); len(got) > maxRolls {
		t.Errorf("tables with many rolls inside each other gave %d stacks", len(got))
	}
	if got := len(must(t, l, "huge")); got != maxStacks {
		t.Errorf("a huge table gave %d stacks", got)
	}
	if got, err := l.Roll(nil, "minecraft:raised", &Context{Rand: newRand(), Hoarding: true}); err != nil || len(got) != 1 || got[0].Count != 5 {
		t.Errorf("stacks as large as they come: %+v (%v)", got, err)
	}
	if got, err := l.Roll(nil, "minecraft:partly", &Context{Rand: newRand()}); err == nil || len(got) != 1 {
		t.Errorf("a partly broken table gave %+v (%v)", got, err)
	}
	x, buf := &Context{Rand: newRand(), Luck: 1, ByPlayer: true, Explosion: 2}, make([]item.Stack, 0, 64)
	if n := testing.AllocsPerRun(100, func() {
		buf, _ = l.Roll(buf[:0], "minecraft:nested", x)
		buf, _ = l.Roll(buf, "minecraft:split", x)
	}); n != 0 || len(buf) != 8 {
		t.Errorf("%v allocations for %d stacks", n, len(buf))
	}
	for _, bad := range []key.Key{"minecraft:broken", "minecraft:loop", "minecraft:missing"} {
		if _, err := l.Table(bad); err == nil || !strings.Contains(err.Error(), string(bad)) {
			t.Errorf("%s: %v", bad, err)
		}
	}
	if got, err := l.Roll(nil, "minecraft:empty", &Context{Rand: newRand()}); err != nil || len(got) != 0 {
		t.Errorf("the table without a file gave %+v (%v)", got, err)
	}
	if _, kept := l.loaded["minecraft:missing"]; kept {
		t.Error("the name of a missing table is kept")
	}
}

func TestTablesAreShared(t *testing.T) {
	d := itemtest.Data(itemtest.Spec{Name: "apple"}, itemtest.Spec{Name: "sword", Durability: 100})
	itemtest.Files(d, map[string]string{
		"data/minecraft/loot_table/outer.json": `{"pools":[{"rolls":3,"entries":[{"type":"loot_table","value":"inner"},{"type":"item","name":"sword"}]}]}`,
		"data/minecraft/loot_table/inner.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"sword","modifier":[{"type":"set_damage","damage":{"type":"uniform","min":0,"max":1}},
			{"type":"set_components","components":{"custom_name":"x"}}]}]}]}`,
	})
	l := tables(t, d)
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			x := &Context{Rand: newRand()}
			for range 200 {
				if got, err := l.Roll(nil, "minecraft:outer", x); err != nil || len(got) != 3 {
					t.Errorf("%d items (%v)", len(got), err)
				}
			}
		})
	}
	group.Wait()
}

func must(t *testing.T, l *Tables, name string) []item.Stack {
	t.Helper()
	got, err := l.Roll(nil, key.MC(name), &Context{Rand: newRand()})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

type mob struct {
	kind       registry.ID
	hand       item.Stack
	flags      map[string]bool
	components map[key.Key]any
	details    map[string]any
	mount      Entity
}

func (m mob) Type() registry.ID { return m.kind }
func (m mob) Vehicle() Entity   { return m.mount }
func (m mob) Equipment(slot string) item.Stack {
	if slot == "mainhand" {
		return m.hand
	}
	return item.Stack{}
}
func (m mob) Flag(name string) bool        { return m.flags[name] }
func (m mob) Component(name key.Key) any   { return m.components[name] }
func (m mob) Detail(kind, name string) any { return m.details[kind+"/"+name] }

type place struct {
	state registry.State
	biome registry.ID
}

func (p place) Block(geom.BlockPos) (registry.State, bool) { return p.state, true }
func (p place) Biome(geom.BlockPos) registry.ID            { return p.biome }
func (place) Open(geom.BlockPos) bool                      { return true }

func TestPackTables(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		l := tables(t, d)
		stone := registry.State(1)
		contexts := []*Context{
			{Rand: newRand()},
			{Rand: newRand(), Luck: 2, Explosion: 3, ByPlayer: true, State: &stone, World: place{}, Tool: l.stack("shears", 1), Damage: true,
				This: mob{}, Attacker: mob{}, Direct: mob{}, Dynamic: func(key.Key) []item.Stack { return []item.Stack{l.stack("brick", 1)} },
				BlockEntity: func(registry.ID) (any, bool) { return nil, false }},
		}
		n := 0
		const dir = "data/minecraft/loot_table/"
		for _, path := range d.Dir(dir) {
			n++
			id := key.MC(strings.TrimSuffix(strings.TrimPrefix(path, dir), ".json"))
			for _, x := range contexts {
				for range 3 {
					if _, err := l.Roll(nil, id, x); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
		if n < 1300 {
			t.Errorf("only %d tables", n)
		}
	})
}

func TestPackDrops(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		l := tables(t, d)
		c := l.items
		state := func(block string, properties ...string) *registry.State {
			b := &d.Blocks[c.ID("minecraft:block", key.MC(block))]
			for s := b.First; ; s++ {
				ok := true
				for i := 0; i < len(properties); i += 2 {
					v, _ := property(d, s, properties[i])
					ok = ok && v == properties[i+1]
				}
				if ok {
					return &s
				}
			}
		}
		pick := l.stack("diamond_pickaxe", 1)
		with := func(s item.Stack, name string, level int32) item.Stack {
			return l.enchantments.Enchant(s, []enchant.Level{{ID: c.ID(enchant.Registry, key.MC(name)), Level: level}})
		}
		silk, fortune := with(pick, "silk_touch", 1), with(pick, "fortune", 3)

		for _, v := range []struct {
			what, table string
			x           Context
			rolls       int
			item        string
			want, slack int
		}{
			{"stone", "blocks/stone", Context{Tool: pick, State: state("stone")}, 50, "cobblestone", 50, 0},
			{"stone with silk touch", "blocks/stone", Context{Tool: silk, State: state("stone")}, 50, "stone", 50, 0},
			{"diamond ore", "blocks/diamond_ore", Context{Tool: pick, State: state("diamond_ore")}, 100, "diamond", 100, 0},
			{"diamond ore with fortune", "blocks/diamond_ore", Context{Tool: fortune, State: state("diamond_ore")}, 4000, "diamond", 8800, 350},
			{"half a slab", "blocks/oak_slab", Context{State: state("oak_slab", "type", "top")}, 10, "oak_slab", 10, 0},
			{"both slabs", "blocks/oak_slab", Context{State: state("oak_slab", "type", "double")}, 10, "oak_slab", 20, 0},
			{"the upper half of a door", "blocks/oak_door", Context{State: state("oak_door", "half", "upper")}, 10, "oak_door", 0, 0},
			{"dirt in an explosion", "blocks/dirt", Context{State: state("dirt"), Explosion: 4}, 4000, "dirt", 1000, 110},
			{"leaves with shears", "blocks/oak_leaves", Context{State: state("oak_leaves"), Tool: l.stack("shears", 1)}, 10, "oak_leaves", 10, 0},
			{"saplings", "blocks/oak_leaves", Context{State: state("oak_leaves")}, 8000, "oak_sapling", 400, 80},
			{"ripe wheat", "blocks/wheat", Context{State: state("wheat", "age", "7")}, 10, "wheat", 10, 0},
			{"young wheat", "blocks/wheat", Context{State: state("wheat", "age", "6")}, 10, "wheat", 0, 0},
			{"blaze by itself", "entities/blaze", Context{This: mob{}}, 50, "blaze_rod", 0, 0},
			{"blaze by a player", "entities/blaze", Context{This: mob{}, ByPlayer: true}, 4000, "blaze_rod", 2000, 130},
			{"a burning cow", "entities/cow", Context{This: mob{flags: map[string]bool{"is_on_fire": true}}}, 50, "beef", 0, 0},
		} {
			if got := tally(t, l, v.table, v.x, v.rolls)[v.item]; !near(got, v.want, v.slack) {
				t.Errorf("%s: %d %s, want %d", v.what, got, v.item, v.want)
			}
		}

		looting := mob{hand: with(l.stack("diamond_sword", 1), "looting", 3)}
		plain, more := tally(t, l, "entities/cow", Context{This: mob{}}, 3000), tally(t, l, "entities/cow", Context{This: mob{}, Attacker: looting}, 3000)
		if !near(plain["beef"], 6000, 200) || !near(more["beef"], 10500, 400) {
			t.Errorf("cows gave %v, and %v with looting", plain, more)
		}
		word := "condition"
		if c.Data.Version.Protocol >= 777 {
			word = "type"
		}
		n := parse(t, `{"`+word+`":"random_chance_with_enchanted_bonus","enchantment":"looting","unenchanted_chance":1,"enchanted_chance":
			{"type":"fraction","numerator":1,"denominator":{"type":"linear","base":2,"per_level_above_first":1}}}`)
		lucky, often := l.When(n), 0
		for x := (&Context{Rand: newRand(), This: mob{}, Attacker: looting}); x.effort < 4000; x.effort++ {
			if lucky(x) {
				often++
			}
		}
		if n.Err() != nil || !near(often, 1000, 150) || !lucky(&Context{Rand: newRand(), This: mob{}}) {
			t.Errorf("one of four comes %d times in 4000 (%v)", often, n.Err())
		}
		flesh := tally(t, l, "entities/zombie", Context{This: mob{}, Attacker: looting}, 6000)
		if !near(flesh["rotten_flesh"], 15000, 600) {
			t.Errorf("zombies gave %v with looting", flesh)
		}
		red := mob{components: map[key.Key]any{"minecraft:sheep/color": "red"}, details: map[string]any{"sheep/sheared": false}}
		if got := tally(t, l, "entities/sheep", Context{This: red}, 20); got["red_wool"] != 20 || got["white_wool"] != 0 {
			t.Errorf("a red sheep gave %v", got)
		}
		small := mob{details: map[string]any{"cube_mob/size": int32(1)}}
		if got := tally(t, l, "entities/slime", Context{This: small}, 200); got["slime_ball"] < 100 {
			t.Errorf("small slimes gave %v", got)
		}
		jungle := place{biome: c.ID("minecraft:worldgen/biome", "minecraft:jungle")}
		if got := tally(t, l, "gameplay/fishing/junk", Context{World: jungle}, 2000); got["bamboo"] == 0 {
			t.Errorf("no bamboo in the jungle: %v", got)
		}
		if got := tally(t, l, "gameplay/fishing/junk", Context{World: place{biome: jungle.biome + 1000}}, 2000); got["bamboo"] != 0 {
			t.Error("bamboo everywhere")
		}
		open := mob{details: map[string]any{"fishing_hook/in_open_water": true}}
		if got := tally(t, l, "gameplay/fishing", Context{This: open}, 3000); got["saddle"] == 0 || got["cod"] < 1000 {
			t.Errorf("fishing gave %v", got)
		}

		box := Context{Rand: newRand(), State: state("red_shulker_box"), BlockEntity: func(id registry.ID) (any, bool) { return "Box", id == c.Types.CustomName }}
		drops, err := l.Roll(nil, "minecraft:blocks/red_shulker_box", &box)
		if err != nil || len(drops) != 1 {
			t.Fatalf("a shulker box gave %v (%v)", drops, err)
		}
		if name, _ := c.PlainName(drops[0]); name != "Box" {
			t.Errorf("the box lost its name: %+v", drops)
		}
		nest := Context{Rand: newRand(), Tool: silk, State: state("bee_nest", "honey_level", "5"), BlockEntity: func(registry.ID) (any, bool) { return nil, false }}
		drops, _ = l.Roll(nil, "minecraft:blocks/bee_nest", &nest)
		if len(drops) != 1 {
			t.Fatalf("a bee nest gave %v", drops)
		}
		if v, _ := c.Get(drops[0], c.Types.BlockState); !nbt.Equal(v, nbt.NewCompound().Put("honey_level", "5")) {
			t.Errorf("a full nest became %v", v)
		}

		enchanted := 0
		for range 200 {
			drops, err = l.Roll(drops[:0], "minecraft:chests/end_city_treasure", &Context{Rand: nest.Rand})
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range drops {
				if len(l.enchantments.Attached(s)) > 0 {
					enchanted++
				}
			}
		}
		if enchanted < 100 {
			t.Errorf("only %d enchanted items in 200 end city chests", enchanted)
		}
	})
}

func TestTrades(t *testing.T) {
	d := itemtest.Data(itemtest.Spec{Name: "emerald"}, itemtest.Spec{Name: "pearl", Stack: 16}, itemtest.Spec{Name: "apple"})
	itemtest.Files(d, map[string]string{
		"data/minecraft/trade_set/small.json":     `{"amount":5,"trades":["dear","free","half"]}`,
		"data/minecraft/villager_trade/dear.json": `{"wants":{"id":"pearl","count":40},"additional_wants":{"id":"emerald","count":99},"gives":{"id":"apple"},"max_uses":0,"xp":-3}`,
		"data/minecraft/villager_trade/free.json": `{"wants":{"id":"emerald","count":0},"gives":{"id":"apple"}}`,
		"data/minecraft/villager_trade/half.json": `{"wants":{"id":"emerald"},"additional_wants":{"id":"pearl","count":0},"gives":{"id":"apple"}}`,
	})
	l := tables(t, d)
	offers, err := l.Offers("minecraft:small", &Context{Rand: newRand()})
	want := item.Offer{First: l.stack("pearl", 16), Second: l.stack("emerald", 64), Result: l.stack("apple", 1), MaxUses: 1}
	if err != nil || len(offers) != 1 || offers[0] != want {
		t.Errorf("offers %+v (%v), want %+v", offers, err, want)
	}
}

func TestPackTrades(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		l := tables(t, d)
		c := l.items
		r := newRand()
		n := 0
		const dir = "data/minecraft/trade_set/"
		for _, path := range d.Dir(dir) {
			n++
			set := key.MC(strings.TrimSuffix(strings.TrimPrefix(path, dir), ".json"))
			for _, kind := range []string{"plains", "desert", "jungle", "savanna", "snow", "swamp", "taiga"} {
				villager := mob{components: map[key.Key]any{"minecraft:villager/variant": "minecraft:" + kind}}
				offers, err := l.Offers(set, &Context{Rand: r, This: villager})
				if err != nil {
					t.Fatal(err)
				}
				for i := range offers {
					o := &offers[i]
					price := o.Price(c)
					if price.Empty() || o.Result.Empty() || o.MaxUses < 1 || price.Count > c.StackSize(price) || !o.Pays(c, price, o.Second) {
						t.Errorf("%s offers %+v", set, *o)
					}
				}
			}
		}
		if n != 68 {
			t.Errorf("%d trade sets, want 68", n)
		}
		farmer, err := l.Offers("minecraft:farmer/level_1", &Context{Rand: r, This: mob{}})
		if err != nil || len(farmer) != 2 {
			t.Errorf("a farmer offers %+v (%v)", farmer, err)
		}
		books := 0
		for range 50 {
			offers, _ := l.Offers("minecraft:librarian/level_1", &Context{Rand: r, This: mob{}})
			for _, o := range offers {
				if o.Result.Item == l.stack("enchanted_book", 1).Item {
					books++
					if len(l.enchantments.Stored(o.Result)) != 1 || o.First.Count < 5 || o.Second.Item != l.stack("book", 1).Item {
						t.Errorf("a librarian offers %+v", o)
					}
				}
			}
		}
		if books == 0 {
			t.Error("no librarian sells enchanted books")
		}
	})
}

func BenchmarkRoll(b *testing.B) {
	d := itemtest.Data(itemtest.Spec{Name: "apple"})
	itemtest.Files(d, map[string]string{"data/minecraft/loot_table/apple.json": `{"pools":[{"rolls":1,"condition":{"type":"survives_explosion"},"entries":[{"type":"item","name":"apple"}]}]}`})
	l := tables(b, d)
	x, buf := Context{Rand: newRand()}, make([]item.Stack, 0, 4)
	b.ReportAllocs()
	for b.Loop() {
		buf, _ = l.Roll(buf[:0], "minecraft:apple", &x)
	}
}
