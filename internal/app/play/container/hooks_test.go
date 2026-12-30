package container

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// ways are all clicks that take something out of a slot. The last two go on until nothing is left.
var ways = []struct {
	name   string
	button int
	mode   in.ClickMode
	all    bool
}{
	{"click", 0, in.Pickup, false}, {"right click", 1, in.Pickup, false}, {"number key", 3, in.Swap, false}, {"other hand", 40, in.Swap, false},
	{"drop", 0, in.Throw, false}, {"shift click", 0, in.QuickMove, true}, {"drop all", 1, in.Throw, true},
}

// diary writes down what the hooks of a player say.
type diary struct{ lines []string }

func (d *diary) hooks(p *tester) Hooks {
	note := func(format string, args ...any) { d.lines = append(d.lines, fmt.Sprintf(format, args...)) }
	return Hooks{
		Crafted: func(name key.Key, used []item.Stack) { note("crafted %s of %s", name, p.list(used)) },
		Cooked:  func(names []key.Key) { note("cooked %v", names) },
		Enchanted: func(made item.Stack, levels int32) {
			note("enchanted %s %t for %d", p.list([]item.Stack{made}), len(p.book.Enchantments.On(made)) > 0, levels)
		},
		Brewed: func(bottle item.Stack) { note("brewed %s", p.book.Potion(bottle)) },
	}
}

func (d *diary) expect(t testing.TB, what string, want ...string) {
	t.Helper()
	if !slices.Equal(d.lines, want) {
		t.Errorf("%s: heard %q, want %q", what, d.lines, want)
	}
	d.lines = nil
}

func (p *tester) list(stacks []item.Stack) (names []string) {
	for _, s := range stacks {
		names = append(names, fmt.Sprintf("%d %s", s.Count, p.c.Name(itemRegistry, s.Item)))
	}
	return names
}

func (p *tester) press(button int32) {
	p.Button(in.ContainerButton{Container: p.Window().ID(), Button: button})
	p.Sync()
}

// maker is a window with something to take.
type maker struct {
	name   string
	open   func(p *tester)
	slot   int
	most   int // how often it can be made
	says   string
	output bool // is made by taking it
}

func makers(p *tester) []maker {
	fill := func(p *tester, first int, stacks ...item.Stack) {
		for i, s := range stacks {
			p.put(first+i, s)
		}
	}
	none, planks := item.Stack{}, p.of("oak_planks", 3)
	return []maker{
		{"own grid", func(p *tester) { fill(p, 1, none, planks, none, p.of("oak_planks", 2)) }, 0, 2,
			"crafted minecraft:stick of [1 minecraft:oak_planks 1 minecraft:oak_planks]", true},
		{"crafting table", func(p *tester) {
			p.open(p.CraftingTable(Station{}))
			fill(p, 5, p.of("coal", 3), none, none, p.of("stick", 5))
		}, 0, 3, "crafted minecraft:torch of [1 minecraft:coal 1 minecraft:stick]", true},
		{"something stays in the grid", func(p *tester) {
			p.open(p.CraftingTable(Station{}))
			fill(p, 1, p.of("milk_bucket", 1), none, planks)
		}, 0, 1, "crafted minecraft:cake of [1 minecraft:milk_bucket 1 minecraft:oak_planks]", true},
		{"smithing table", func(p *tester) {
			p.open(p.SmithingTable(Station{}))
			fill(p, 0, p.of("netherite_upgrade_smithing_template", 3), p.of("iron_sword", 1), p.of("netherite_ingot", 2))
		}, 3, 1, "crafted minecraft:sword of [1 minecraft:netherite_upgrade_smithing_template 1 minecraft:iron_sword 1 minecraft:netherite_ingot]", true},
		{"nothing but a base", func(p *tester) {
			p.open(p.SmithingTable(Station{}))
			fill(p, 0, none, p.of("bread", 4))
		}, 3, 4, "crafted test:bare of [1 minecraft:bread]", true},
		{"stonecutter", func(p *tester) {
			p.open(p.Stonecutter(Station{}))
			fill(p, 0, p.of("stone", 3))
			p.press(int32(slices.IndexFunc(p.book.Cuttings(), func(c recipe.Cutting) bool { return c.Name == "minecraft:slab" })))
		}, 1, 3, "crafted minecraft:slab of [1 minecraft:stone]", true},
		{"furnace", func(p *tester) {
			f := NewFurnace(p.book, recipe.Furnace)
			f.Slots.Set(furnaceInput, p.of("raw_iron", 4))
			f.Slots.Set(furnaceFuel, p.of("coal", 1))
			for range 45 {
				f.Tick()
			}
			p.open(p.Furnace(Station{}, f))
		}, furnaceResult, 1, "cooked [minecraft:iron]", false},
		{"brewing stand", func(p *tester) {
			b := NewBrewing(p.book)
			b.Slots.Set(1, p.potion("potion", "awkward"))
			p.open(p.BrewingStand(Station{}, b))
		}, 1, 1, "brewed minecraft:awkward", false},
	}
}

// bareBook has a smithing recipe that leaves places empty, as plugins and datapacks can add it.
func bareBook(t testing.TB) *recipe.Book {
	b := newBook(t, testData())
	id := func(name string) registry.ID { return b.Items.Item(key.MC(name)) }
	if err := b.AddSmithing(recipe.Smithing{Name: "test:bare", Base: recipe.Ingredient{id("bread")}, Result: recipe.Result{Item: id("shulker_box"), Count: 1}}); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestHooksHearOfEachItemOnce(t *testing.T) {
	b := bareBook(t)
	for _, m := range makers(newTester(t, b, nil)) {
		for _, way := range ways {
			t.Run(m.name+"/"+way.name, func(t *testing.T) {
				p, d := newTester(t, b, nil), diary{}
				p.SetHooks(d.hooks(p))
				m.open(p)
				p.Sync()
				d.expect(t, "before")
				p.click(m.slot, way.button, way.mode)
				n := 1
				if way.all {
					n = m.most
				}
				d.expect(t, "taken", slices.Repeat([]string{m.says}, n)...)
			})
		}
	}
}

func TestHooksHearOnlyWhatHappened(t *testing.T) {
	b := bareBook(t)
	for _, m := range makers(newTester(t, b, nil)) {
		if !m.output {
			continue
		}
		t.Run(m.name, func(t *testing.T) {
			j, d := &judge{}, diary{}
			p := newTester(t, b, j)
			p.SetHooks(d.hooks(p))
			m.open(p)
			p.SetCursor(p.of("lapis_lazuli", 1))
			p.Sync()
			p.click(m.slot, 0, in.Pickup)
			p.SetCursor(item.Stack{})
			p.creative = true
			p.click(m.slot, 2, in.Clone)
			p.SetCursor(item.Stack{})
			j.clicking = func(*Window, inventory.Click, inventory.Action) bool { return false }
			p.click(m.slot, 0, in.QuickMove)
			j.clicking = nil
			for i := range inventory.MainSize {
				p.Inv.Set(i, p.of("map", 64))
			}
			p.Sync()
			p.click(m.slot, 0, in.QuickMove)
			d.expect(t, "a full cursor, a copy, a refusal and a full inventory")
		})
	}
}

func TestCookedHook(t *testing.T) {
	p, d := newTest(t), diary{}
	paid := int32(-1)
	h := d.hooks(p)
	cooked := h.Cooked
	h.Cooked = func(names []key.Key) { cooked(names); paid = p.reward }
	p.SetHooks(h)
	f := NewFurnace(p.book, recipe.Furnace)
	p.open(p.Furnace(Station{}, f))
	cook := func(name string, n int32) {
		f.Slots.Set(furnaceInput, p.of(name, n))
		f.Slots.Set(furnaceFuel, p.of("lava_bucket", 1))
		for range 10*n + 1 {
			f.Tick()
		}
		p.Sync()
	}
	cook("raw_iron", 4)
	p.click(furnaceResult, 1, in.Pickup)
	d.expect(t, "half of it", "cooked [minecraft:iron]")
	if paid != 0 || p.reward != 2 {
		t.Errorf("%d experience before the hook and %d after it", paid, p.reward)
	}
	p.SetCursor(item.Stack{})
	p.click(furnaceResult, 0, in.Pickup)
	d.expect(t, "the other half")
	p.SetCursor(item.Stack{})
	cook("wet_sponge", 1)
	f.Slots.Take(furnaceResult, 1)
	d.expect(t, "a hopper")
	cook("raw_iron", 1)
	p.click(furnaceResult, 0, in.QuickMove)
	d.expect(t, "everything since the last time", "cooked [minecraft:iron minecraft:sponge]")
	p.click(furnaceInput, 0, in.Pickup)
	p.click(furnaceFuel, 0, in.QuickMove)
	d.expect(t, "other slots")
}

func TestBrewedHook(t *testing.T) {
	p, d := newTest(t), diary{}
	p.SetHooks(d.hooks(p))
	b := NewBrewing(p.book)
	p.open(p.BrewingStand(Station{}, b))
	for i, s := range []item.Stack{p.potion("potion", "water"), p.potion("splash_potion", "awkward"), p.of("glass_bottle", 1), p.of("nether_wart", 3), p.of("blaze_powder", 2)} {
		b.Slots.Set(i, s)
	}
	p.Sync()
	p.click(2, 0, in.QuickMove)
	p.click(brewReagent, 0, in.QuickMove)
	p.click(brewFuel, 0, in.QuickMove)
	d.expect(t, "no potion")
	p.SetCursor(p.potion("potion", "awkward"))
	p.click(0, 0, in.Pickup)
	d.expect(t, "exchanged for the one on the cursor", "brewed minecraft:water")
	b.Slots.Take(0, 1)
	d.expect(t, "a hopper")
	p.click(1, 0, in.QuickMove)
	d.expect(t, "a splash potion", "brewed minecraft:awkward")
	for protocol, want := range map[int32][]string{anyPotion - 1: nil, anyPotion: {"brewed "}} {
		p.c.Data.Version.Protocol = protocol
		b.Slots.Set(0, p.with(p.of("potion", 1), p.c.Types.PotionContents, compound("custom_color", int32(5))))
		p.Sync()
		p.click(0, 0, in.QuickMove)
		d.expect(t, "a potion without a name", want...)
	}
}

func TestEnchantedHook(t *testing.T) {
	p, d := newTest(t), diary{}
	p.SetHooks(d.hooks(p))
	p.seed = 12345
	table := func(name string, lapis int32) {
		p.levels = 30
		p.open(p.EnchantingTable(Station{}, func() int32 { return 15 }))
		p.put(0, p.of(name, 1))
		p.put(1, p.of("lapis_lazuli", lapis))
		p.Sync()
	}
	table("iron_sword", 2)
	for _, n := range []int32{-1, 2, 3} {
		p.press(n)
	}
	d.expect(t, "too little lapis or no such offer")
	p.press(1)
	d.expect(t, "the second offer", "enchanted [1 minecraft:iron_sword] true for 2")
	p.press(0)
	d.expect(t, "enchanted already")
	table("book", 3)
	p.press(2)
	d.expect(t, "a book", "enchanted [1 minecraft:enchanted_book] true for 3")
	table("iron_sword", 0)
	p.creative, p.levels = true, 0
	p.press(0)
	d.expect(t, "for free", "enchanted [1 minecraft:iron_sword] true for 1")
}

func TestMay(t *testing.T) {
	p, d := newTest(t), diary{}
	knows, asked := map[key.Key]bool{}, []key.Key(nil)
	h := d.hooks(p)
	h.May = func(name key.Key) bool { asked = append(asked, name); return knows[name] }
	sticks := p.of("stick", 4)
	p.put(2, p.of("oak_planks", 2))
	p.put(4, p.of("oak_planks", 2))
	p.Sync()
	p.expect("without hooks", 0, sticks)
	p.SetHooks(h)
	p.Sync()
	p.check("new hooks")
	p.expect("not known", 0, item.Stack{})
	for _, way := range ways {
		p.click(0, way.button, way.mode)
	}
	if _, ok := p.Window().Recipe(); ok || p.at(2).Count != 2 || p.at(4).Count != 2 || len(p.dropped) > 0 {
		t.Errorf("a recipe that is not known used %+v and %+v", p.at(2), p.at(4))
	}
	d.expect(t, "not known")
	knows["minecraft:stick"] = true
	p.expect("nobody has looked again", 0, item.Stack{})
	p.Relearn()
	p.Sync()
	p.check("learned")
	p.expect("learned", 0, sticks)
	if slices.ContainsFunc(asked, func(name key.Key) bool { return name != "minecraft:stick" }) {
		t.Errorf("asked for %v", asked)
	}

	own := p.Window()
	p.open(p.CraftingTable(Station{}))
	p.put(5, p.of("coal", 1))
	p.put(8, p.of("stick", 1))
	p.Sync()
	p.expect("another recipe", 0, item.Stack{})
	knows["minecraft:torch"], knows["minecraft:stick"] = true, false
	p.Relearn()
	p.Sync()
	p.check("the table")
	p.expect("the table", 0, p.of("torch", 4))
	if got := own.Slots[ownResult].Get(); !got.Empty() {
		t.Errorf("the window below still offers %+v", got)
	}
	p.leave()
	p.open(p.SmithingTable(Station{}))
	p.put(0, p.of("netherite_upgrade_smithing_template", 1))
	p.put(1, p.of("iron_sword", 1))
	p.put(2, p.of("netherite_ingot", 1))
	p.Relearn()
	p.Sync()
	p.expect("only crafting has limits", 3, p.of("netherite_sword", 1))
}

// A plugin can put something into the place of a result where no recipe makes anything. Taking it uses the inputs, and no recipe.
func TestHooksWithoutRecipe(t *testing.T) {
	for _, c := range []struct {
		name  string
		open  func(p *tester) *Window
		input int
	}{
		{"own grid", func(p *tester) *Window { return p.Window() }, 1},
		{"crafting table", func(p *tester) *Window { return p.CraftingTable(Station{}) }, 5},
		{"smithing table", func(p *tester) *Window { return p.SmithingTable(Station{}) }, 1},
		{"stonecutter", func(p *tester) *Window { return p.Stonecutter(Station{}) }, 0},
	} {
		for _, n := range []int32{0, 3} {
			t.Run(fmt.Sprintf("%s with %d", c.name, n), func(t *testing.T) {
				p, d := newTest(t), diary{}
				p.SetHooks(d.hooks(p))
				w := c.open(p)
				if w != p.Window() {
					p.open(w)
				}
				if n > 0 {
					p.put(c.input, p.of("stone", n))
				}
				result := slices.IndexFunc(w.Slots, func(s inventory.Slot) bool { return s.Output != nil })
				if !w.Replace(result, p.of("bread", 2)) {
					t.Fatal("no place for a result")
				}
				p.click(result, 0, in.Pickup)
				if w.Carried != p.of("bread", 2) || p.at(c.input).Count != max(n-1, 0) || !p.at(result).Empty() {
					t.Errorf("took %+v, left %+v and %+v", w.Carried, p.at(c.input), p.at(result))
				}
				d.expect(t, "no recipe")
			})
		}
	}
}

// Two recipes fit the same grid, and the player gets what it knows.
func TestMayWithTwoRecipes(t *testing.T) {
	p, d := newTest(t), diary{}
	planks := recipe.Choice{Items: recipe.Ingredient{p.of("oak_planks", 1).Item}}
	if err := p.book.AddCrafting("my:sticks", 1, []recipe.Choice{planks, planks}, p.of("stick", 9)); err != nil {
		t.Fatal(err)
	}
	h, knows := d.hooks(p), map[key.Key]bool{}
	h.May = func(name key.Key) bool { return knows[name] }
	p.SetHooks(h)
	for _, c := range []struct {
		knows []key.Key
		makes int32
		by    string
	}{{nil, 0, ""}, {[]key.Key{"minecraft:stick"}, 4, "minecraft:stick"}, {[]key.Key{"my:sticks"}, 9, "my:sticks"}, {[]key.Key{"minecraft:stick", "my:sticks"}, 9, "my:sticks"}} {
		clear(knows)
		for _, name := range c.knows {
			knows[name] = true
		}
		p.Inv.Clear()
		p.put(2, p.of("oak_planks", 1))
		p.put(4, p.of("oak_planks", 1))
		p.Relearn()
		p.Sync()
		if made := p.at(0); made.Count != c.makes {
			t.Errorf("%v makes %+v", c.knows, made)
		}
		if p.click(0, 0, in.QuickMove); c.makes > 0 {
			d.expect(t, "taken", "crafted "+c.by+" of [1 minecraft:oak_planks 1 minecraft:oak_planks]")
		}
	}
}

// cook is a plugin that hears of every new result of a grid.
type cook struct {
	judge
	asked int
}

func (c *cook) Making(*Window, *item.Stack, bool) { c.asked++ }

// Learning a recipe that has nothing to do with the grid neither asks a plugin again nor takes away what it has made.
func TestRelearnKeepsWhatPluginsMade(t *testing.T) {
	c, knows := &cook{}, map[key.Key]bool{"minecraft:stick": true}
	p := newTester(t, newBook(t, testData()), c)
	p.SetHooks(Hooks{May: func(name key.Key) bool { return knows[name] }})
	bread := p.of("bread", 3)
	for _, open := range []func(){func() {}, func() { p.open(p.CraftingTable(Station{})) }} {
		open()
		below := p.Window().crafts.width + 1
		for _, grid := range [][2]item.Stack{{p.of("oak_planks", 2), p.of("oak_planks", 2)}, {p.of("stone", 1), {}}} {
			p.put(1, grid[0])
			p.put(below, grid[1])
			p.Sync()
			p.Window().Replace(ownResult, bread)
			before := c.asked
			knows["minecraft:torch"] = !knows["minecraft:torch"]
			p.Relearn()
			p.Sync()
			p.expect("another recipe", ownResult, bread)
			if c.asked != before {
				t.Errorf("asked %d times more", c.asked-before)
			}
		}
	}
	p.put(1, p.of("oak_planks", 2))
	p.put(4, p.of("oak_planks", 2))
	p.Sync()
	p.Window().Replace(ownResult, bread)
	delete(knows, "minecraft:stick")
	p.Relearn()
	p.expect("this recipe", ownResult, item.Stack{})
}

// Hooks are called when everything is paid for, so whatever a window loses there, no item does.
func TestHooksThatCloseTheWindow(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	b := bareBook(t)
	enchanter := maker{name: "enchanting table", open: func(p *tester) {
		p.levels = 30
		p.open(p.EnchantingTable(Station{}, func() int32 { return 15 }))
		p.put(0, p.of("iron_sword", 1))
		p.put(1, p.of("lapis_lazuli", 9))
	}}
	next := map[string]func(p *tester){
		"close":  func(p *tester) { p.Close(ByPlugin) },
		"open":   func(p *tester) { p.Open(p.CraftingTable(Station{}), text.Plain("x")) },
		"reopen": func(p *tester) { p.Open(p.Window(), text.Plain("x")) },
	}
	for _, m := range append(makers(newTester(t, b, nil)), enchanter) {
		for what, do := range next {
			for _, way := range ways {
				if what == "reopen" && m.name == "own grid" {
					continue // it is always open
				}
				t.Run(m.name+"/"+what+"/"+way.name, func(t *testing.T) {
					p := newTester(t, b, nil)
					heard := 0
					hear := func() { heard++; do(p) }
					p.SetHooks(Hooks{
						Crafted: func(key.Key, []item.Stack) { hear() }, Cooked: func([]key.Key) { hear() },
						Enchanted: func(item.Stack, int32) { hear() }, Brewed: func(item.Stack) { hear() },
					})
					m.open(p)
					p.Sync()
					g := newRoom(t, r, b, nil)
					g.players[0], g.chest[0] = p, inventory.New(b.Items, 0)
					if v := p.Window().Slots[0].Inv; v != nil {
						g.chest[0] = v // what a block holds is there without its window too
					}
					before := g.worth()
					lapis := 0
					if m.name == enchanter.name {
						lapis = 2
						p.press(1)
					} else {
						p.click(m.slot, way.button, way.mode)
					}
					p.Sync()
					p.check("afterwards")
					if after := g.worth(); heard != 1 || before-lapis != after {
						t.Errorf("heard %d times, everything was worth %d and is worth %d now", heard, before, after)
					}
				})
			}
		}
	}
}

func TestRandomPlayWithHooks(t *testing.T) {
	seeds := uint64(16)
	if testing.Short() {
		seeds = 3
	}
	filled, heard := map[Filled]int{}, map[string]int{}
	for seed := range seeds {
		r := rand.New(rand.NewPCG(seed, 11))
		g := testRoom(t, r)
		g.nested = seed%2 == 1
		views := g.book.Views(recipe.Labels(g.book.Items.Data))
		knows := func(key.Key) bool { return r.IntN(4) > 0 }
		for _, p := range g.players {
			hear := func(what string) { heard[what]++; g.interrupt(p) }
			p.SetHooks(Hooks{
				May: knows, Crafted: func(key.Key, []item.Stack) { hear("crafted") }, Cooked: func([]key.Key) { hear("cooked") },
				Enchanted: func(item.Stack, int32) { hear("enchanted") }, Brewed: func(item.Stack) { hear("brewed") },
			})
		}
		left := 1500
		playedOut(g, func() bool {
			p := g.players[r.IntN(len(g.players))]
			before := g.worth()
			filled[p.Fill(p.Window().ID(), &views[r.IntN(len(views))], r.IntN(2) == 0)]++
			if after := g.worth(); after != before {
				t.Fatalf("seed %d: the book made %d of %d", seed, after, before)
			}
			if r.IntN(10) == 0 {
				p.Relearn()
			}
			g.next("fill")
			left--
			return left >= 0
		})
	}
	if len(filled) != 3 || len(heard) != 4 {
		t.Errorf("not everything happened: %v, %v", filled, heard)
	}
}

// The names of recipes and potions are those that advancements ask for.
func TestPackHooks(t *testing.T) {
	eachVersion(t, func(p *tester, d *registry.Data) {
		t, say := p.t, diary{}
		p.SetHooks(say.hooks(p))
		for i := range 4 {
			p.put(1+i, p.of("oak_planks", 1))
		}
		p.click(0, 0, in.QuickMove)
		say.expect(t, "crafting", "crafted minecraft:crafting_table of [1 minecraft:oak_planks 1 minecraft:oak_planks 1 minecraft:oak_planks 1 minecraft:oak_planks]")

		p.put(1, p.of("paper", 1))
		p.put(2, p.of("gunpowder", 1))
		p.click(0, 0, in.QuickMove)
		say.expect(t, "a special recipe", "crafted minecraft:firework_rocket of [1 minecraft:paper 1 minecraft:gunpowder]")

		p.open(p.SmithingTable(Station{}))
		for _, v := range []struct{ template, base, addition, want string }{
			{"netherite_upgrade_smithing_template", "diamond_sword", "netherite_ingot", "netherite_sword_smithing"},
			{"coast_armor_trim_smithing_template", "iron_boots", "diamond", "coast_armor_trim_smithing_template_smithing_trim"},
		} {
			p.put(0, p.of(v.template, 1))
			p.put(1, p.of(v.base, 1))
			p.put(2, p.of(v.addition, 1))
			p.click(3, 0, in.QuickMove)
			say.expect(t, "smithing", fmt.Sprintf("crafted minecraft:%s of [1 minecraft:%s 1 minecraft:%s 1 minecraft:%s]", v.want, v.template, v.base, v.addition))
		}

		p.open(p.Stonecutter(Station{}))
		p.put(0, p.of("stone", 1))
		choices := p.book.Cut(nil, p.of("stone", 1))
		p.press(int32(len(choices)) - 1)
		p.click(1, 0, in.QuickMove)
		say.expect(t, "cutting", fmt.Sprintf("crafted %s of [1 minecraft:stone]", choices[len(choices)-1].Name))

		for _, v := range []struct {
			at          recipe.Station
			input, want string
		}{
			{recipe.Furnace, "raw_iron", "iron_ingot_from_smelting_raw_iron"}, {recipe.BlastFurnace, "raw_iron", "iron_ingot_from_blasting_raw_iron"},
			{recipe.Smoker, "beef", "cooked_beef_from_smoking"},
		} {
			f := NewFurnace(p.book, v.at)
			f.Slots.Set(furnaceInput, p.of(v.input, 1))
			f.Slots.Set(furnaceFuel, p.of("coal", 1))
			for range usualCookTicks {
				f.Tick()
			}
			p.open(p.Furnace(Station{}, f))
			p.click(furnaceResult, 0, in.QuickMove)
			say.expect(t, "cooking", "cooked [minecraft:"+v.want+"]")
		}

		b := NewBrewing(p.book)
		b.Slots.Set(0, p.potion("potion", "water"))
		b.Slots.Set(brewReagent, p.of("nether_wart", 1))
		b.Slots.Set(brewFuel, p.of("blaze_powder", 1))
		for !b.Tick().Done {
		}
		p.open(p.BrewingStand(Station{}, b))
		p.click(0, 0, in.QuickMove)
		say.expect(t, "brewing", "brewed minecraft:awkward")

		p.levels = 30
		p.open(p.EnchantingTable(Station{}, func() int32 { return 15 }))
		p.put(0, p.of("diamond_sword", 1))
		p.put(1, p.of("lapis_lazuli", 3))
		p.press(2)
		say.expect(t, "enchanting", "enchanted [1 minecraft:diamond_sword] true for 3")
	})
}
