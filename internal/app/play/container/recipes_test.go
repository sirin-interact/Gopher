package container

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

type heap []item.Stack

func (h *heap) add(x item.Stack) {
	if x.Empty() {
		return
	}
	for i := range *h {
		if item.Same((*h)[i], x) {
			(*h)[i].Count += x.Count
			return
		}
	}
	*h = append(*h, x)
}

func (h heap) equal(o heap) bool {
	if len(h) != len(o) {
		return false
	}
	for _, x := range h {
		ok := false
		for _, y := range o {
			ok = ok || item.Equal(x, y)
		}
		if !ok {
			return false
		}
	}
	return true
}

func everything(p *tester, w *Window) (h heap) {
	for i := range p.Inv.Len() {
		h.add(p.Inv.Get(i))
	}
	for i := range w.Slots {
		if s := &w.Slots[i]; s.Output == nil && s.Inv != p.Inv {
			h.add(s.Get())
		}
	}
	h.add(w.Carried)
	return h
}

func testFill(t *testing.T, b *recipe.Book, rounds int) {
	r := rand.New(rand.NewPCG(77, 5))
	views := b.Views(recipe.Labels(b.Items.Data))
	results := map[Filled]int{}
	made := 0
	for range rounds {
		p := newTester(t, b, nil)
		p.levels, p.rand = 5, r
		v := &views[r.IntN(len(views))]
		if len(v.Inputs) == 0 {
			continue
		}
		var w *Window
		switch r.IntN(5) {
		case 0:
			w = p.Window()
		case 1, 2:
			w = p.CraftingTable(Station{})
		default:
			at := recipe.Station(r.IntN(3))
			if v.Form == recipe.Cooked && r.IntN(3) > 0 && v.At < recipe.Campfire {
				at = v.At
			}
			w = p.Furnace(Station{}, NewFurnace(b, at))
		}
		if w != p.own {
			p.Open(w, text.Plain("x"))
		}
		useful := func() item.Stack {
			in := v.Inputs[r.IntN(len(v.Inputs))]
			if len(in.Items) == 0 || r.IntN(6) == 0 {
				return item.Stack{Item: registry.ID(1 + r.IntN(len(b.Items.Data.Items)-1)), Count: 1}
			}
			x := item.Stack{Item: in.Items[r.IntN(len(in.Items))], Count: 1}
			if r.IntN(8) == 0 {
				x = b.Items.With(x, b.Items.Types.CustomName, "mine")
			}
			return x
		}
		fill := r.IntN(37)
		for i := range inventory.PlayerSize {
			if r.IntN(36) < fill {
				x := useful()
				p.Inv.Set(i, x.WithCount(1+int32(r.IntN(int(b.Items.StackSize(x))))))
			}
		}
		for range 3 {
			before := everything(p, w)
			got := p.Fill(w.ID(), v, r.IntN(2) == 0)
			results[got]++
			after := everything(p, w)
			if !before.equal(after) {
				t.Fatalf("%s: %v before, %v after", v.Name, before, after)
			}
			for i := range w.Slots {
				if x := w.Slots[i].Get(); w.Slots[i].Output == nil && !x.Empty() && x.Count > b.Items.StackSize(x) {
					t.Fatalf("%d in one slot", x.Count)
				}
			}
			if got == Placed && w.crafts != nil {
				c, ok := w.Recipe()
				if !ok {
					t.Errorf("%s was placed and makes nothing", v.Name)
				} else if c.Recipe.Name == v.Name {
					made++
				}
			}
			if r.IntN(3) == 0 {
				p.Inv.Set(r.IntN(36), item.Stack{})
			}
		}
		p.Sync()
	}
	if results[Placed] == 0 || results[Lacking] == 0 || results[NotHere] == 0 || made == 0 {
		t.Errorf("not everything happened: %v, %d made", results, made)
	}
}

func TestFillAtRandom(t *testing.T) { testFill(t, newBook(t, testData()), 20000) }

func TestPackFill(t *testing.T) {
	eachVersion(t, func(p *tester, d *registry.Data) { testFill(p.t.(*testing.T), p.book, 20000) })
}

// Windows of plugins only look like those of the game, and what they show is not for the player to take.
func TestFillLeavesPlainWindowsAlone(t *testing.T) {
	p := newTest(t)
	views := viewsOf(p)
	for menu, name := range map[key.Key]key.Key{
		"minecraft:furnace": "minecraft:iron", "minecraft:blast_furnace": "minecraft:fast", "minecraft:crafting": "minecraft:stick",
	} {
		v := inventory.New(p.c, 3)
		v.Set(0, p.of("emerald", 1))
		p.Inv.Set(0, p.of("raw_iron", 5))
		p.Inv.Set(1, p.of("oak_planks", 5))
		p.open(p.Plain(menu, Station{}, v))
		before := p.Inv.All()
		if got := p.Fill(p.Window().ID(), views[name], true); got != NotHere || v.Get(0) != p.of("emerald", 1) || !slices.EqualFunc(before, p.Inv.All(), item.Equal) {
			t.Errorf("%s: %d, the window holds %v and the player %v", menu, got, v.All(), p.Inv.All()[:3])
		}
	}
}

func viewsOf(p *tester) map[key.Key]*recipe.View {
	views := map[key.Key]*recipe.View{}
	for _, v := range p.book.Views(recipe.Labels(p.c.Data)) {
		views[v.Name] = &v
	}
	return views
}

// pluginBook has recipes with the shapes and inputs that the recipes of the test data lack.
func pluginBook(t testing.TB) *recipe.Book {
	p := newTest(t)
	of := func(names ...string) (c recipe.Choice) {
		for _, name := range names {
			c.Items = append(c.Items, p.of(name, 1).Item)
		}
		slices.Sort(c.Items)
		return c
	}
	iron, gap, coal := of("iron_ingot"), recipe.Choice{}, of("coal")
	rock := recipe.Choice{Exact: []item.Stack{p.with(p.of("stone", 1), p.c.Types.CustomName, "Rock")}}
	for _, r := range []struct {
		name  key.Key
		width int
		cells []recipe.Choice
	}{
		{"test:bucket", 3, []recipe.Choice{iron, gap, iron, gap, iron, gap}},
		{"test:wide", 3, []recipe.Choice{coal, coal, coal}},
		{"test:high", 1, []recipe.Choice{coal, coal, coal}},
		{"test:four", 0, []recipe.Choice{coal, coal, coal, coal}},
		{"test:five", 0, []recipe.Choice{coal, coal, coal, coal, coal}},
		{"test:choice", 0, []recipe.Choice{of("stone", "oak_planks"), of("stone"), of("stone", "oak_planks")}},
		{"test:sword", 0, []recipe.Choice{of("iron_sword"), coal}},
		{"test:book", 0, []recipe.Choice{of("enchanted_book"), coal}},
		{"test:rock", 0, []recipe.Choice{rock, coal}},
	} {
		if err := p.book.AddCrafting(r.name, r.width, r.cells, p.of("map", 1)); err != nil {
			t.Fatal(err)
		}
	}
	return p.book
}

func TestFill(t *testing.T) {
	b := pluginBook(t)
	x := newTester(t, b, nil)
	views := viewsOf(x)
	c, of, none := b.Items, x.of, item.Stack{}
	row := func(stacks ...item.Stack) []item.Stack { return stacks }
	// full is an inventory in which only what stacks on the given items has a place.
	full := func(stacks ...item.Stack) []item.Stack {
		return append(stacks, slices.Repeat(row(of("map", 64)), inventory.MainSize-len(stacks))...)
	}
	named := func(s item.Stack) item.Stack { return x.with(s, c.Types.CustomName, "Rock") }
	own := func(p *tester) *Window { return p.Window() }
	table := func(p *tester) *Window { return p.CraftingTable(Station{}) }
	oven := func(at recipe.Station) func(p *tester) *Window {
		return func(p *tester) *Window {
			f := NewFurnace(b, at)
			f.Slots.Set(furnaceFuel, of("coal", 7))
			f.Slots.Set(furnaceResult, of("sponge", 3))
			return p.Furnace(Station{}, f)
		}
	}
	for _, v := range []struct {
		what   string
		window func(p *tester) *Window
		recipe key.Key
		all    bool
		have   []item.Stack // of the player, from the first slot on
		in     []item.Stack // the inputs of the window
		want   Filled
		left   []item.Stack // of have, nil when it stays
		now    []item.Stack // the inputs, when something was done
	}{
		{"small grid", own, "minecraft:stick", false, row(of("oak_planks", 5)), nil, Placed, row(of("oak_planks", 3)), row(of("oak_planks", 1), none, of("oak_planks", 1))},
		{"large grid", table, "minecraft:stick", false, row(of("oak_planks", 5)), nil, Placed, row(of("oak_planks", 3)), row(of("oak_planks", 1), none, none, of("oak_planks", 1))},
		{"gaps", table, "test:bucket", false, row(none, of("iron_ingot", 3)), nil, Placed, row(none), row(of("iron_ingot", 1), none, of("iron_ingot", 1), none, of("iron_ingot", 1))},
		{"gaps need no items", table, "test:bucket", false, row(of("iron_ingot", 2), of("coal", 9)), nil, Lacking, nil, nil},
		{"too wide", own, "test:wide", false, row(of("coal", 9)), nil, NotHere, nil, nil},
		{"too high", own, "test:high", false, row(of("coal", 9)), nil, NotHere, nil, nil},
		{"wide", table, "test:wide", false, row(of("coal", 9)), nil, Placed, row(of("coal", 6)), row(of("coal", 1), of("coal", 1), of("coal", 1))},
		{"high", table, "test:high", false, row(of("coal", 9)), nil, Placed, row(of("coal", 6)), row(of("coal", 1), none, none, of("coal", 1), none, none, of("coal", 1))},
		{"four inputs", own, "test:four", false, row(of("coal", 9)), nil, Placed, row(of("coal", 5)), row(of("coal", 1), of("coal", 1), of("coal", 1), of("coal", 1))},
		{"five inputs", own, "test:five", false, row(of("coal", 9)), nil, NotHere, nil, nil},
		{"five inputs in a table", table, "test:five", true, row(of("coal", 11)), nil, Placed, row(of("coal", 1)), slices.Repeat(row(of("coal", 2)), 5)},

		{"something else in the grid", table, "minecraft:stick", false, row(of("oak_planks", 2), of("bread", 9)), row(none, of("bread", 3), of("cake", 1)), Placed,
			row(none, of("bread", 12), of("cake", 1)), row(of("oak_planks", 1), none, none, of("oak_planks", 1))},
		{"nothing for the recipe", table, "minecraft:stick", true, row(of("oak_planks", 1)), row(of("bread", 3), of("bread", 2)), Lacking, row(of("oak_planks", 1), of("bread", 5)), nil},
		{"no place for the grid", table, "minecraft:stick", false, full(of("oak_planks", 9)), row(none, of("bread", 3)), NotHere, nil, row(none, of("bread", 3))},
		{"no place for a part of the grid", table, "minecraft:stick", false, full(of("oak_planks", 9), of("bread", 62)), row(none, of("bread", 3)), NotHere, nil, row(none, of("bread", 3))},
		{"no place even when nothing is lacking", table, "minecraft:cake", false, full(of("oak_planks", 9)), row(of("milk_bucket", 1), of("oak_planks", 1)), NotHere, nil, row(of("milk_bucket", 1), of("oak_planks", 1))},
		{"a full inventory with a place", table, "minecraft:stick", false, full(of("oak_planks", 9), of("bread", 61)), row(none, of("bread", 3)), Placed,
			full(of("oak_planks", 7), of("bread", 64)), row(of("oak_planks", 1), none, none, of("oak_planks", 1))},

		{"one more", own, "minecraft:stick", false, row(of("oak_planks", 3)), row(of("oak_planks", 1), none, of("oak_planks", 1)), Placed, row(of("oak_planks", 1)), row(of("oak_planks", 2), none, of("oak_planks", 2))},
		{"no more left", own, "minecraft:stick", false, row(of("oak_planks", 1)), row(of("oak_planks", 2), none, of("oak_planks", 2)), Placed, nil, row(of("oak_planks", 2), none, of("oak_planks", 2))},
		{"no more in one slot", own, "minecraft:stick", false, row(of("oak_planks", 9)), row(of("oak_planks", 64), none, of("oak_planks", 64)), Placed, nil, row(of("oak_planks", 64), none, of("oak_planks", 64))},
		{"one more than the least", own, "minecraft:stick", false, row(of("oak_planks", 1)), row(of("oak_planks", 5), none, of("oak_planks", 3)), Placed, nil, row(of("oak_planks", 4), none, of("oak_planks", 4))},
		{"the recipe and something else", own, "minecraft:stick", false, row(of("oak_planks", 1)), row(of("oak_planks", 5), of("oak_planks", 1), of("oak_planks", 5)), Placed, row(of("oak_planks", 10)), row(of("oak_planks", 1), none, of("oak_planks", 1))},
		{"elsewhere in the grid", own, "minecraft:stick", false, nil, row(none, of("oak_planks", 5), none, of("oak_planks", 5)), Placed, row(of("oak_planks", 8)), row(of("oak_planks", 1), none, of("oak_planks", 1))},
		{"useless items in the right places", own, "minecraft:stick", false, row(of("oak_planks", 9)), slices.Repeat(row(named(of("oak_planks", 5)), none), 2), Placed,
			row(of("oak_planks", 7), named(of("oak_planks", 10))), row(of("oak_planks", 1), none, of("oak_planks", 1))},

		{"all", own, "minecraft:stick", true, row(of("oak_planks", 7)), nil, Placed, row(of("oak_planks", 1)), row(of("oak_planks", 3), none, of("oak_planks", 3))},
		{"all from many slots", own, "minecraft:stick", true, slices.Repeat(row(of("oak_planks", 50)), 3), nil, Placed, row(none, none, of("oak_planks", 22)), row(of("oak_planks", 64), none, of("oak_planks", 64))},
		{"all with less of one", own, "minecraft:torch", true, row(of("coal", 10), of("stick", 4)), nil, Placed, row(of("coal", 6)), row(of("coal", 4), none, of("stick", 4))},
		{"all of what does not stack", own, "minecraft:cake", true, row(of("milk_bucket", 1), of("milk_bucket", 1), of("oak_planks", 9)), nil, Placed, row(none, of("milk_bucket", 1), of("oak_planks", 8)), row(of("milk_bucket", 1), of("oak_planks", 1))},
		{"all with some in the grid", own, "minecraft:stick", true, row(of("oak_planks", 4)), row(of("oak_planks", 3), none, of("oak_planks", 1)), Placed, row(none), row(of("oak_planks", 4), none, of("oak_planks", 4))},
		{"the only stone goes where nothing else fits", table, "test:choice", false, row(of("stone", 1), of("oak_planks", 2)), nil, Placed, row(none), row(of("oak_planks", 1), of("stone", 1), of("oak_planks", 1))},
		{"the first kind fills the last inputs", table, "test:choice", false, row(of("stone", 2), of("oak_planks", 1)), nil, Placed, row(none), row(of("oak_planks", 1), of("stone", 1), of("stone", 1))},
		{"one kind for each input", table, "test:choice", true, row(of("stone", 5), of("oak_planks", 7)), nil, Placed, row(of("stone", 2), of("oak_planks", 1)), row(of("oak_planks", 3), of("stone", 3), of("oak_planks", 3))},

		{"damaged", own, "test:sword", false, row(c.WithDamage(of("iron_sword", 1), 1), of("coal", 1)), nil, Lacking, nil, nil},
		{"renamed", own, "test:sword", false, row(named(of("iron_sword", 1)), of("coal", 1)), nil, Lacking, nil, nil},
		{"enchanted", own, "test:sword", false, row(x.enchanted("iron_sword", "sharpness", 1), of("coal", 1)), nil, Lacking, nil, nil},
		{"a good one behind bad ones", own, "test:sword", false, row(named(of("iron_sword", 1)), c.WithDamage(of("iron_sword", 1), 1), of("iron_sword", 1), of("coal", 1)), nil, Placed,
			row(named(of("iron_sword", 1)), c.WithDamage(of("iron_sword", 1), 1)), row(of("iron_sword", 1), of("coal", 1))},
		{"other components", own, "test:sword", false, row(x.with(of("iron_sword", 1), c.Types.RepairCost, int32(3)), of("coal", 1)), nil, Placed, row(none), row(x.with(of("iron_sword", 1), c.Types.RepairCost, int32(3)), of("coal", 1))},
		{"a book only stores", own, "test:book", false, row(x.enchanted("enchanted_book", "smite", 1), of("coal", 1)), nil, Placed, row(none), row(x.enchanted("enchanted_book", "smite", 1), of("coal", 1))},
		{"not the exact item", own, "test:rock", false, row(of("stone", 9), of("coal", 1)), nil, Lacking, nil, nil},
		{"the exact item", own, "test:rock", false, row(of("stone", 9), named(of("stone", 2)), of("coal", 1)), nil, Placed, row(of("stone", 9), named(of("stone", 1))), row(named(of("stone", 1)), of("coal", 1))},

		{"furnace", oven(recipe.Furnace), "minecraft:iron", false, row(of("raw_iron", 9)), nil, Placed, row(of("raw_iron", 8)), row(of("raw_iron", 1))},
		{"one more in a furnace", oven(recipe.Furnace), "minecraft:iron", false, row(of("raw_iron", 9)), row(of("raw_iron", 4)), Placed, row(of("raw_iron", 8)), row(of("raw_iron", 5))},
		{"all in a furnace", oven(recipe.Furnace), "minecraft:iron", true, slices.Repeat(row(of("raw_iron", 40)), 2), row(of("wet_sponge", 4)), Placed, row(none, of("raw_iron", 16), of("wet_sponge", 4)), row(of("raw_iron", 64))},
		{"nothing to cook", oven(recipe.Furnace), "minecraft:iron", false, row(of("coal", 9)), row(of("wet_sponge", 4)), Lacking, row(of("coal", 9), of("wet_sponge", 4)), nil},
		{"no place for what cooks", oven(recipe.Furnace), "minecraft:iron", false, full(of("raw_iron", 9)), row(of("wet_sponge", 4)), NotHere, nil, row(of("wet_sponge", 4))},
		{"blast furnace", oven(recipe.BlastFurnace), "minecraft:fast", false, row(of("raw_iron", 1)), nil, Placed, row(none), row(of("raw_iron", 1))},
		{"another oven", oven(recipe.BlastFurnace), "minecraft:iron", false, row(of("raw_iron", 9)), nil, NotHere, nil, nil},
		{"crafting in a furnace", oven(recipe.Furnace), "minecraft:stick", false, row(of("oak_planks", 9)), nil, NotHere, nil, nil},
		{"cooking in a table", table, "minecraft:iron", false, row(of("raw_iron", 9)), nil, NotHere, nil, nil},
		{"cutting", func(p *tester) *Window { return p.Stonecutter(Station{}) }, "minecraft:slab", false, row(of("stone", 9)), nil, NotHere, nil, nil},
		{"forging", func(p *tester) *Window { return p.SmithingTable(Station{}) }, "minecraft:sword", false,
			row(of("netherite_upgrade_smithing_template", 1), of("iron_sword", 1), of("netherite_ingot", 1)), nil, NotHere, nil, nil},
	} {
		t.Run(v.what, func(t *testing.T) {
			p := newTester(t, b, nil)
			w := v.window(p)
			if w != p.own {
				p.open(w)
			}
			var inputs []int
			for i := range w.Slots {
				if s := &w.Slots[i]; s.Output == nil && s.Inv != p.Inv && (w.cooks == nil || i == furnaceInput) {
					inputs = append(inputs, i)
				}
			}
			for i, s := range v.in {
				p.put(inputs[i], s)
			}
			for i, s := range v.have {
				p.Inv.Set(i, s)
			}
			// What a player wears, or holds in the other hand or on the cursor, is not for the recipe.
			p.Inv.Set(inventory.Head, of("iron_helmet", 1))
			p.Inv.Set(inventory.Offhand, of("oak_planks", 64))
			p.SetCursor(of("coal", 2))
			p.Sync()
			before, revs, had := everything(p, w), w.revs(), contents(w)
			if got := p.Fill(w.ID(), views[v.recipe], v.all); got != v.want {
				t.Errorf("got %d, want %d", got, v.want)
			}
			if after := everything(p, w); !before.equal(after) {
				t.Errorf("%v before, %v after", before, after)
			}
			left, now := v.left, v.now
			if left == nil {
				left = v.have
			}
			if v.want == NotHere {
				now = v.in
			}
			for i := range inventory.MainSize {
				if got, want := p.Inv.Get(i), at(left, i); !item.Equal(got, want) {
					t.Errorf("place %d has %+v, want %+v", i, got, want)
				}
			}
			for i, slot := range inputs {
				p.expect("input", slot, at(now, i))
			}
			if w.Carried != of("coal", 2) || p.Inv.Get(inventory.Offhand) != of("oak_planks", 64) {
				t.Errorf("%+v on the cursor and %+v in the other hand", w.Carried, p.Inv.Get(inventory.Offhand))
			}
			changed := uint64(0)
			for i, s := range contents(w) {
				if !item.Equal(s, had[i]) {
					changed++
				}
			}
			if got := w.revs() - revs; got != changed {
				t.Errorf("%d slots were written and %d are different", got, changed)
			}
			p.Sync()
			p.check("filled")
		})
	}
}

func at(row []item.Stack, i int) item.Stack {
	if i < len(row) {
		return row[i]
	}
	return item.Stack{}
}

// contents lists the slots of every inventory that a window shows.
func contents(w *Window) (all []item.Stack) {
	for _, v := range w.sources {
		all = append(all, v.All()...)
	}
	return all
}

func TestFillNeedsTheOpenWindow(t *testing.T) {
	p := newTest(t)
	views := viewsOf(p)
	sticks := views["minecraft:stick"]
	p.Inv.Set(0, p.of("oak_planks", 9))
	for what, fill := range map[string]func() Filled{
		"another window": func() Filled { return p.Fill(1, sticks, false) },
		"without inputs": func() Filled { return p.Fill(0, &recipe.View{Name: "test:special", Form: recipe.Shapeless}, false) },
		"cooked in a fire": func() Filled {
			return p.Fill(0, &recipe.View{Form: recipe.Cooked, At: recipe.Campfire, Inputs: sticks.Inputs[:1]}, false)
		},
		"as a spectator": func() Filled {
			p.spectator = true
			defer func() { p.spectator = false }()
			return p.Fill(0, sticks, false)
		},
	} {
		if got := fill(); got != NotHere || p.Inv.Get(0).Count != 9 {
			t.Errorf("%s: %d, %+v left", what, got, p.Inv.Get(0))
		}
	}
	near := true
	w := p.CraftingTable(Station{Valid: func() bool { return near }})
	p.open(w)
	if got := p.Fill(0, sticks, false); got != NotHere {
		t.Errorf("the window below the open one: %d", got)
	}
	if got := p.Fill(w.ID(), sticks, false); got != Placed || p.Inv.Get(0).Count != 7 {
		t.Errorf("%d, %+v left", got, p.Inv.Get(0))
	}
	near = false
	if got := p.Fill(w.ID(), sticks, false); got != NotHere || p.Window() != p.own {
		t.Errorf("a table that is gone: %d", got)
	}
	p.Sync()
	p.check("the table is gone")
	if p.Inv.Get(0).Count+p.Inv.Get(1).Count != 9 {
		t.Errorf("%+v came back", p.Inv.All()[:2])
	}
}

// Every recipe that the book of a version can place makes what it shows.
func TestPackFillsEveryRecipe(t *testing.T) {
	eachVersion(t, func(p *tester, d *registry.Data) {
		var crafted key.Key
		var used []item.Stack
		var known key.Key
		p.SetHooks(Hooks{May: func(name key.Key) bool { return name == known }, Crafted: func(name key.Key, items []item.Stack) { crafted, used = name, items }})
		done := map[recipe.Form]int{}
		for _, v := range p.book.Views(recipe.Labels(d)) {
			if len(v.Inputs) == 0 || v.Form == recipe.Cooked && v.At == recipe.Campfire {
				continue
			}
			known = v.Name // a special one that makes the same does not stand in the way
			p.Inv.Clear()
			parts := 0
			for _, c := range v.Inputs {
				if !c.Gap() {
					p.Inv.Give(item.Stack{Item: c.Items[0], Count: 1}, 0)
					parts++
				}
			}
			w := p.CraftingTable(Station{})
			if v.Form == recipe.Cooked {
				w = p.Furnace(Station{}, NewFurnace(p.book, v.At))
			}
			p.Open(w, text.Plain("x"))
			want := Placed
			if v.Form == recipe.Cut || v.Form == recipe.Forged {
				want = NotHere
			}
			if got := p.Fill(w.ID(), &v, true); got != want {
				p.t.Errorf("%s: %d, want %d", v.Name, got, want)
			}
			if done[v.Form]++; want == NotHere {
				continue
			}
			if v.Form == recipe.Cooked {
				if r := p.book.Cook(v.At, w.Slots[furnaceInput].Get()); r == nil || !item.Equal(r.Result, v.Result) {
					p.t.Errorf("%s cooks %+v", v.Name, r)
				}
				continue
			}
			made := w.Slots[0].Get()
			w.Click(inventory.Click{Slot: 0, Mode: inventory.QuickMove})
			// The colour of what is dyed is not shown.
			if crafted != v.Name || len(used) != parts || made.Item != v.Result.Item || made.Count != v.Result.Count {
				p.t.Errorf("%s makes %+v by %s of %d items, want %+v of %d", v.Name, made, crafted, len(used), v.Result, parts)
			}
		}
		if len(done) != 5 {
			p.t.Errorf("only %v", done)
		}
	})
}

// The book can change the held item before the client hears of it. What it drops then is missing from its own count.
func TestDropBehindTheBook(t *testing.T) {
	p := newTest(t)
	p.Inv.Set(0, p.of("oak_planks", 5))
	p.put(1, p.of("oak_planks", 1))
	p.Sync()
	if got := p.Fill(0, viewsOf(p)["minecraft:torch"], false); got != Lacking || p.Inv.Get(0).Count != 6 {
		t.Fatalf("%d, %+v", got, p.Inv.Get(0))
	}
	p.inv[0].Split(1)
	p.DropHeld(false)
	p.Sync()
	p.check("dropped")
}

// quickest returns how long f takes when nothing else is in the way.
func quickest(f func()) time.Duration {
	best := time.Hour
	for range 8 {
		start := time.Now()
		f()
		best = min(best, time.Since(start))
	}
	return best
}

// Many large items that are almost the same do not make a click in the book expensive.
func TestFillWithLargeItems(t *testing.T) {
	p := newTest(t)
	coal := recipe.Choice{Items: recipe.Ingredient{p.of("coal", 1).Item}}
	if err := p.book.AddCrafting("test:nine", 3, slices.Repeat([]recipe.Choice{coal}, 9), p.of("map", 1)); err != nil {
		t.Fatal(err)
	}
	large := func(last int) item.Stack {
		data := compound()
		for i := range 5000 {
			data.Put(strconv.Itoa(i), int32(1))
		}
		return p.with(p.of("coal", 1), p.c.ID("minecraft:data_component_type", "minecraft:custom_data"), data.Put("4999", int32(last)))
	}
	for i := range inventory.MainSize {
		p.Inv.Set(i, large(i))
	}
	w := p.CraftingTable(Station{})
	p.open(w)
	before, v := everything(p, w), viewsOf(p)["test:nine"]
	click := quickest(func() {
		if got := p.Fill(w.ID(), v, true); got != Placed {
			t.Fatal(got)
		}
	})
	a, b := large(1), large(2)
	ten := quickest(func() {
		for range 10 {
			item.Same(a, b)
		}
	})
	if click > ten {
		t.Errorf("a click takes %v, and to compare two of the items ten times %v", click, ten)
	}
	if after := everything(p, w); !before.equal(after) {
		t.Error("other items than before")
	}
}
