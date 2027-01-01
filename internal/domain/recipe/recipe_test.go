package recipe

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func loadPack(pack, bundle string) (*registry.Data, error) {
	return versionpack.Load(versionpack.Options{Pack: pack, Bundle: bundle})
}

func load(t testing.TB, d *registry.Data) (*Book, error) {
	t.Helper()
	c, err := item.NewCatalog(d)
	if err != nil {
		t.Fatal(err)
	}
	table, err := enchant.Load(c)
	if err != nil {
		t.Fatal(err)
	}
	return Load(c, table)
}

func (b *Book) stack(name string, n int32) item.Stack {
	id := b.Items.Item(key.MC(name))
	if id == registry.None {
		panic("no item " + name)
	}
	return item.Stack{Item: id, Count: n}
}

// cells builds a 3x3 grid from names; "" is empty.
func (b *Book) cells(names ...string) []item.Stack {
	out := make([]item.Stack, maxCells)
	for i, n := range names {
		if n != "" {
			out[i] = b.stack(n, 1)
		}
	}
	return out
}

func craft(b *Book, cells []item.Stack) (Crafted, bool) {
	g := NewGrid(3, cells)
	return b.Craft(&g)
}

func smallBook(t testing.TB) *Book {
	d := itemtest.Data(
		itemtest.Spec{Name: "planks"}, itemtest.Spec{Name: "stick"}, itemtest.Spec{Name: "coal"}, itemtest.Spec{Name: "torch"},
		itemtest.Spec{Name: "axe", Durability: 100}, itemtest.Spec{Name: "charcoal"}, itemtest.Spec{Name: "mix"},
		itemtest.Spec{Name: "bucket", Stack: 16}, itemtest.Spec{Name: "milk", Stack: 1, Remainder: "bucket"},
	)
	itemtest.Tag(d, "item", "coals", "coal", "charcoal")
	itemtest.Files(d, map[string]string{
		"data/minecraft/recipe/torch.json":  `{"type":"crafting_shaped","key":{"#":"#coals","|":"stick"},"pattern":[" # "," | "],"result":{"id":"torch","count":4}}`,
		"data/minecraft/recipe/axe.json":    `{"type":"crafting_shaped","key":{"#":"planks","|":"stick"},"pattern":["##","#|"," |"],"result":{"id":"axe"}}`,
		"data/minecraft/recipe/mix.json":    `{"type":"crafting_shapeless","ingredients":["#coals","coal","milk"],"result":"mix"}`,
		"data/minecraft/recipe/repair.json": `{"type":"crafting_special_repairitem"}`,
		"data/minecraft/recipe/burn.json":   `{"type":"smelting","ingredient":"planks","result":{"id":"charcoal"},"experience":0.15}`,
		"data/minecraft/recipe/brew.json":   `{"type":"brewing","input":{"item":"planks"},"reagent":{"item":"charcoal"},"output":{"id":"mix"}}`,
		"data/minecraft/recipe/broken.json": `{"type":"crafting_shaped","key":{"#":"nothing"},"pattern":["#"],"result":{"id":"torch"}}`,
		"data/minecraft/recipe/later.json":  `{"type":"crafting_telepathic"}`,
		"data/minecraft/tags/item/x.json":   `{}`,
	})
	b, err := load(t, d)
	if err == nil {
		t.Fatal("broken recipes were not reported")
	}
	return b
}

func TestShaped(t *testing.T) {
	b := smallBook(t)
	for _, at := range []int{0, 1, 2, 3, 5} {
		cells := make([]item.Stack, maxCells)
		cells[at], cells[at+3] = b.stack("charcoal", 5), b.stack("stick", 1)
		got, ok := craft(b, cells)
		if !ok || got.Item != b.stack("torch", 4) || got.Recipe.Name != "minecraft:torch" {
			t.Errorf("torch at %d: %+v %v", at, got, ok)
		}
	}
	if _, ok := craft(b, b.cells("stick", "", "", "coal")); ok {
		t.Error("an upside down torch was accepted")
	}
	if _, ok := craft(b, b.cells("coal", "", "", "stick", "stick")); ok {
		t.Error("a torch with an extra stick was accepted")
	}
	if got, ok := craft(b, b.cells("planks", "planks", "", "planks", "stick", "", "", "stick")); !ok || got.Item.Item != b.stack("axe", 1).Item {
		t.Error("the axe was refused")
	}
	if got, ok := craft(b, b.cells("planks", "planks", "", "stick", "planks", "", "stick")); !ok || got.Item.Item != b.stack("axe", 1).Item {
		t.Error("the mirrored axe was refused")
	}
	if _, ok := craft(b, make([]item.Stack, maxCells)); ok {
		t.Error("an empty grid makes something")
	}
}

func TestShapelessAndLeftovers(t *testing.T) {
	b := smallBook(t)
	cells := b.cells("coal", "", "", "", "milk", "", "charcoal")
	g := NewGrid(3, cells)
	got, ok := b.Craft(&g)
	if !ok || got.Item != b.stack("mix", 1) {
		t.Fatalf("overlapping ingredients: %+v %v", got, ok)
	}
	left := b.Leftovers(got.Recipe, &g)
	for i, s := range left {
		if want := i < g.Width*g.Height && g.Origin(i) == 4; want != (s == b.stack("bucket", 1)) || !want && !s.Empty() {
			t.Errorf("cell %d keeps %+v", i, s)
		}
	}
	if _, ok := craft(b, b.cells("charcoal", "charcoal", "milk")); ok {
		t.Error("two charcoal were taken for coal")
	}
	if n := testing.AllocsPerRun(100, func() {
		g = NewGrid(3, cells)
		b.Craft(&g)
	}); n != 0 {
		t.Errorf("%v allocations for a match", n)
	}
}

func TestRepair(t *testing.T) {
	b := smallBook(t)
	cells := make([]item.Stack, maxCells)
	cells[2], cells[6] = b.Items.WithDamage(b.stack("axe", 1), 80), b.Items.WithDamage(b.stack("axe", 1), 60)
	got, ok := craft(b, cells)
	if !ok || b.Items.Damage(got.Item) != 35 {
		t.Errorf("repaired to damage %d, %v", b.Items.Damage(got.Item), ok)
	}
	cells[2] = b.stack("axe", 1)
	if got, _ = craft(b, cells); got.Item != b.stack("axe", 1) {
		t.Errorf("over-repaired item is %+v", got.Item)
	}
	cells[2], cells[6] = b.Items.With(b.stack("axe", 1), b.Items.Types.Unbreakable, item.Unit{}), b.Items.WithDamage(b.stack("axe", 1), 100)
	if got, _ = craft(b, cells); got.Item != b.stack("axe", 1) {
		t.Errorf("an unbreakable item gives %+v", got.Item)
	}
}

// example picks the first item of every ingredient of a recipe.
func example(e *Entry) []item.Stack {
	cells := make([]item.Stack, maxCells)
	switch r := e.crafter.(type) {
	case *shaped:
		for i, in := range r.cells {
			if in != nil {
				cells[i/r.width*3+i%r.width] = item.Stack{Item: in[0], Count: 1}
			}
		}
	case *shapeless:
		for i, in := range r.parts {
			cells[i] = item.Stack{Item: in[0], Count: 1}
		}
	case *transmute:
		cells[3], cells[7] = item.Stack{Item: r.input[0], Count: 1}, item.Stack{Item: r.material[0], Count: 1}
	}
	return cells
}

func TestPackRecipes(t *testing.T) {
	recipes := map[string]int{"1.21.11": 1470, "26.1.2": 1515, "26.2": 1585, "26.3": 2042, "26.4.1": 2107}
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		b, err := load(t, d)
		if err != nil {
			t.Fatal(err)
		}
		cooked := map[*Cooking]bool{}
		for i := range b.cooking {
			for _, list := range b.cooking[i] {
				for _, r := range list {
					cooked[r] = true
				}
			}
		}
		brewed := 0
		if b.brewsFiled {
			for _, rows := range b.brews {
				brewed += len(rows)
			}
		}
		if n := len(b.crafting) + len(cooked) + len(b.cutting) + len(b.smithing) + brewed; n != recipes[d.Version.Name] {
			t.Errorf("%d recipes, want %d", n, recipes[d.Version.Name])
		}
		for _, e := range b.crafting {
			var want item.Stack
			switch r := e.crafter.(type) {
			case *shaped:
				want = r.result
			case *shapeless:
				want = r.result
			case *transmute:
				if want = r.result.from(b.Items, item.Stack{Item: r.input[0], Count: 1}); r.addCount {
					want.Count++
				} else if want.Item == r.input[0] {
					continue
				}
			default:
				continue
			}
			got, ok := craft(b, example(e))
			if !ok || !item.Equal(got.Item, want) {
				t.Errorf("%s makes %+v by %+v, want %+v", e.Name, got.Item, got.Recipe, want)
			}
		}
		for _, r := range d.Brewing {
			in := item.Stack{Item: r.Container, Count: 1}
			potion, result := "minecraft:awkward", "minecraft:awkward"
			if r.Potion != registry.None {
				potion, result = string(d.Reg["minecraft:potion"].Keys[r.Potion]), ""
			}
			if r.ResultPotion != registry.None {
				result = string(d.Reg["minecraft:potion"].Keys[r.ResultPotion])
			}
			got, ok := b.Brew(b.withPotion(in, potion), item.Stack{Item: r.Reagent, Count: 1})
			if !ok || got.Item != r.Result || result != "" && b.Potion(got) != result {
				t.Errorf("brewing %s of %s: %+v %v", potion, d.Items[r.Container].Key, got, ok)
			}
		}
		sets := b.Sets()
		if len(sets["minecraft:furnace_input"]) < 60 || len(sets["minecraft:smithing_template"]) != 19 || b.brewsFiled != (len(sets["minecraft:brewing_reagent"]) > 0) {
			t.Errorf("property sets: %d", len(sets))
		}
		if f, ok := b.Fuel(b.stack("coal", 1)); !ok || f.Ticks != 1600 || f.FastTicks != 800 {
			t.Errorf("coal burns %+v", f)
		}
		blast := b.Cook(BlastFurnace, b.stack("iron_ore", 1))
		if f, _ := b.Fuel(b.stack("coal", 1)); blast == nil || float32(blast.Ticks)/f.FastSpeed != 100 {
			t.Errorf("a blast furnace cooks %+v", blast)
		}
		if !b.Bottle(b.stack("glass_bottle", 1)) || !b.Bottle(b.stack("lingering_potion", 1)) || b.Bottle(b.stack("stone", 1)) {
			t.Error("wrong bottles")
		}
	})
}

func TestPackSpecials(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		b, err := load(t, d)
		if err != nil {
			t.Fatal(err)
		}
		c := b.Items
		check := func(what string, cells []item.Stack, count int32, name, want string) {
			t.Helper()
			got, ok := craft(b, cells)
			expect, err := nbt.Parse(want)
			if err != nil {
				t.Fatal(err)
			}
			if !ok || got.Item.Item != b.stack(name, 1).Item || got.Item.Count != count || !nbt.Equal(c.EncodePatch(got.Item.Patch), expect) {
				t.Errorf("%s: %s, want %d %s %s", what, nbt.Format(c.Encode(got.Item)), count, name, want)
			}
		}
		with := func(s item.Stack, components string) item.Stack {
			v, err := nbt.Parse(components)
			if err != nil {
				t.Fatal(err)
			}
			if s, err = c.WithSaved(s, v.(*nbt.Compound)); err != nil {
				t.Fatal(err)
			}
			return s
		}

		check("rocket", b.cells("paper", "gunpowder", "gunpowder"), 3, "firework_rocket", `{"minecraft:fireworks":{flight_duration:2b}}`)
		check("star", b.cells("gunpowder", "red_dye", "diamond", "fire_charge", "blue_dye"), 1, "firework_star",
			`{"minecraft:firework_explosion":{shape:large_ball,colors:[11743532,2437522],has_trail:1b}}`)
		cells := b.cells("", "white_dye")
		cells[5] = with(b.stack("firework_star", 1), `{firework_explosion:{shape:star,colors:[I;1]}}`)
		check("fade", cells, 1, "firework_star", `{"minecraft:firework_explosion":{shape:star,colors:[1],fade_colors:[15790320]}}`)
		check("red helmet", b.cells("leather_helmet", "red_dye"), 1, "leather_helmet", `{"minecraft:dyed_color":11546150}`)
		check("orange boots", b.cells("leather_boots", "red_dye", "yellow_dye"), 1, "leather_boots", `{"minecraft:dyed_color":14123825}`)

		cells = slices.Repeat([]item.Stack{b.stack("arrow", 1)}, maxCells)
		cells[4] = with(b.stack("lingering_potion", 1), `{potion_contents:{potion:poison}}`)
		check("tipped arrows", cells, 8, "tipped_arrow", `{"minecraft:potion_contents":{potion:"minecraft:poison"}}`)
		cells = b.cells("map", "map", "", "", "", "", "map")
		cells[8] = with(b.stack("filled_map", 1), `{map_id:3}`)
		check("map copies", cells, 4, "filled_map", `{"minecraft:map_id":3}`)
		cells = slices.Repeat([]item.Stack{b.stack("paper", 1)}, maxCells)
		cells[4] = with(b.stack("filled_map", 1), `{map_id:3}`)
		if got, ok := craft(b, cells); ok {
			t.Errorf("a map that cannot grow becomes %+v", got)
		}
		b.Grows = func(s item.Stack) bool { return item.Equal(s, cells[4]) }
		check("a larger map", cells, 1, "filled_map", `{"minecraft:map_id":3,"minecraft:map_post_processing":scale}`)
		cells[0] = item.Stack{}
		if got, ok := craft(b, cells); ok {
			t.Errorf("seven sheets make %+v", got)
		}

		cells = b.cells("writable_book", "writable_book")
		cells[2] = with(b.stack("written_book", 1), `{written_book_content:{title:"T",author:"A",generation:1}}`)
		check("book copies", cells, 2, "written_book", `{"minecraft:written_book_content":{title:{raw:"T"},author:"A",generation:2}}`)
		g := NewGrid(3, cells)
		made, _ := b.Craft(&g)
		if left := b.Leftovers(made.Recipe, &g); !item.Equal(left[2], cells[2]) || !left[0].Empty() {
			t.Errorf("the original book is gone: %+v", left)
		}
		cells[2] = with(cells[2], `{written_book_content:{title:"T",author:"A",generation:2}}`)
		if _, ok := craft(b, cells); ok {
			t.Error("a copy of a copy was copied")
		}

		patterns := `"minecraft:banner_patterns":[{pattern:"minecraft:creeper",color:red}]`
		banner := with(b.stack("white_banner", 1), "{"+patterns+"}")
		cells = b.cells("white_banner", "")
		cells[1] = banner
		check("banner copy", cells, 1, "white_banner", "{"+patterns+"}")
		cells[0] = with(cells[0], `{custom_name:"x"}`)
		g = NewGrid(3, cells)
		made, _ = b.Craft(&g)
		if left := b.Leftovers(made.Recipe, &g); !left[0].Empty() || !item.Equal(left[1], banner) {
			t.Errorf("banner leftovers: %+v", left[:2])
		}
		cells = b.cells("shield")
		cells[1] = banner
		check("shield", cells, 1, "shield", "{"+patterns+`,"minecraft:base_color":white}`)

		pot := `{"minecraft:pot_decorations":{back:{id:"minecraft:brick"},left:{id:"minecraft:angler_pottery_sherd"},right:{id:"minecraft:brick"},front:{id:"minecraft:brick"}}}`
		if d.Version.Protocol < 777 {
			pot = `{"minecraft:pot_decorations":["minecraft:brick","minecraft:angler_pottery_sherd","minecraft:brick","minecraft:brick"]}`
		}
		check("pot", b.cells("", "brick", "", "angler_pottery_sherd", "", "brick", "", "brick"), 1, "decorated_pot", pot)
		cells = b.cells("", "brick", "", "angler_pottery_sherd", "", "brick", "", "brick")
		cells[3] = with(b.stack("angler_pottery_sherd", 7), `{custom_name:"A",max_stack_size:5,"!rarity":{}}`)
		cells[7] = with(b.stack("brick", 1), `{rarity:"common"}`) // as all of them
		if d.Version.Protocol >= 777 {                            // the official 26.3 and 26.4.1 keep all but the count
			pot = `{"minecraft:pot_decorations":{back:{id:"minecraft:brick"},left:{id:"minecraft:angler_pottery_sherd",components:{"minecraft:custom_name":"A","minecraft:max_stack_size":5,"!minecraft:rarity":{}}},right:{id:"minecraft:brick"},front:{id:"minecraft:brick"}}}`
		}
		check("pot with a name on a side", cells, 1, "decorated_pot", pot)
		cells = b.cells("", "white_dye")
		cells[0] = with(b.stack("red_shulker_box", 1), `{custom_name:"Box"}`)
		check("shulker box", cells, 1, "white_shulker_box", `{"minecraft:custom_name":"Box"}`)

		worn := with(b.stack("diamond_sword", 1), `{damage:9,custom_name:"x"}`)
		if got, _ := b.Forge(b.stack("netherite_upgrade_smithing_template", 1), worn, b.stack("netherite_ingot", 1)); got.Item != b.stack("netherite_sword", 1).Item || c.Damage(got) != 9 {
			t.Errorf("forged %+v", got)
		}
		plate := b.stack("iron_chestplate", 1)
		trimmed, _ := b.Forge(b.stack("coast_armor_trim_smithing_template", 1), plate, b.stack("gold_ingot", 1))
		if v, _ := c.Get(trimmed, c.Types.Trim); !nbt.Equal(v, nbt.NewCompound().Put("material", "minecraft:gold").Put("pattern", "minecraft:coast")) {
			t.Errorf("trimmed %+v", trimmed)
		}
		if again, _ := b.Forge(b.stack("coast_armor_trim_smithing_template", 1), trimmed, b.stack("gold_ingot", 1)); !again.Empty() {
			t.Error("the same trim was put on twice")
		}
		if b.FitsSmithing(0, plate) || !b.FitsSmithing(1, plate) || !b.FitsSmithing(2, b.stack("gold_ingot", 1)) || b.FitsSmithing(2, b.stack("stone", 1)) {
			t.Error("wrong smithing slots")
		}
	})
}

func TestDyeColors(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		var dyes struct {
			Name     []string
			Texture  []int32 `json:"texture_color"`
			Firework []int32 `json:"firework_color"`
		}
		itemtest.Table(t, d, "dye", &dyes)
		if len(dyes.Name) != len(colors) {
			t.Errorf("%d dyes", len(dyes.Name))
		}
		for i, name := range dyes.Name {
			if want := (dyeColors{dyes.Texture[i], dyes.Firework[i]}); colors[name] != want {
				t.Errorf("%s is %+v, want %+v", name, colors[name], want)
			}
		}
	})
}

func BenchmarkCraft(b *testing.B) {
	book := smallBook(b)
	cells := book.cells("planks", "planks", "", "planks", "stick", "", "", "stick")
	b.ReportAllocs()
	var g Grid
	for b.Loop() {
		g = NewGrid(3, cells)
		if _, ok := book.Craft(&g); !ok {
			b.Fatal("no match")
		}
	}
}
