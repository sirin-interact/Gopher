package recipe

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// told writes a view as one line: page, group, form, inputs with "-" for a gap and "=" in front of exact stacks, and the result.
func (b *Book) told(v *View) string {
	name := func(id registry.ID) string {
		return strings.TrimPrefix(string(b.Items.Name(itemRegistry, id)), "minecraft:")
	}
	var inputs []string
	for i := range v.Inputs {
		c := &v.Inputs[i]
		var fits []string
		for _, id := range c.Items {
			fits = append(fits, name(id))
		}
		for _, x := range c.Exact {
			fits = append(fits, "="+name(x.Item))
		}
		if c.Gap() != (len(fits) == 0) {
			return "wrong gap"
		}
		if c.Gap() {
			fits = []string{"-"}
		}
		inputs = append(inputs, strings.Join(fits, "|"))
	}
	form := [...]string{"shaped", "shapeless", "cooked", "cut", "forged"}[v.Form]
	switch v.Form {
	case Shaped:
		form += fmt.Sprintf(" %dx%d", v.Width, v.Height)
	case Cooked:
		form += fmt.Sprintf(" in %s for %d ticks and %v points", v.At.Item(), v.Ticks, v.Experience)
	}
	line := fmt.Sprintf("%s %q %s: %s", v.Category, v.Group, form, strings.Join(inputs, " "))
	if !v.Result.Empty() {
		line += fmt.Sprintf(" -> %d %s", v.Result.Count, name(v.Result.Item))
	}
	if v.Result.Patch != nil {
		line += "+"
	}
	if v.Quiet {
		line += ", quiet"
	}
	return line
}

func viewData(protocol int32) *registry.Data {
	var specs []itemtest.Spec
	for _, name := range strings.Fields("wood stone coal charcoal iron red_box blue_box red_dye helmet potion arrow map filled_map brick decorated_pot trim") {
		specs = append(specs, itemtest.Spec{Name: name})
	}
	d := itemtest.Data(specs...)
	d.Version.Protocol = protocol
	itemtest.Tag(d, "item", "coals", "coal", "charcoal")
	itemtest.Tag(d, "item", "boxes", "red_box", "blue_box")
	itemtest.Tag(d, "item", "nothing")
	docs := map[string]string{}
	for name, doc := range map[string]string{
		"torch":     `"crafting_shaped","key":{"#":"#coals","|":"wood"},"pattern":["#","|"],"result":{"id":"stone","count":4}`,
		"ring":      `"crafting_shaped","category":"equipment","group":"rings","show_notification":false,"key":{"#":"iron"},"pattern":[" # ","# #"],"result":"iron"`,
		"house":     `"crafting_shapeless","category":"building","ingredients":["wood","#coals"],"result":"stone"`,
		"wire":      `"crafting_shapeless","category":"redstone","ingredients":["iron"],"result":"stone"`,
		"odd":       `"crafting_shapeless","category":7,"group":[1],"ingredients":["iron"],"result":"coal"`,
		"blue_box":  `"crafting_transmute","category":"misc","group":"boxes","input":"#boxes","material":"stone","result":{"id":"blue_box"}`,
		"shine":     `"crafting_transmute","input":"#boxes","material":"stone","result":{"components":{"custom_name":"x"}}`,
		"same":      `"crafting_transmute","input":"red_box","material":"stone","result":{"id":"red_box"}`,
		"copy":      `"crafting_transmute","input":"map","material":"stone","material_count":{"min":2,"max":5},"add_material_count_to_result":true,"result":{}`,
		"dyed":      `"crafting_dye","category":"equipment","target":"helmet","dye":"red_dye","result":{}`,
		"tipped":    `"crafting_imbue","source":"potion","material":"arrow","result":{"id":"arrow","count":8}`,
		"burn":      `"smelting","category":"blocks","ingredient":"wood","result":"coal","cookingtime":200,"experience":0.5`,
		"burn_food": `"smelting","category":"food","ingredient":"wood","result":"coal","cookingtime":200`,
		"burn_any":  `"smelting","ingredient":"wood","result":"coal","cookingtime":200`,
		"blast":     `"blasting","category":"blocks","ingredient":"wood","result":"coal","cookingtime":100`,
		"blast_any": `"blasting","category":"food","ingredient":"wood","result":"coal","cookingtime":100`,
		"smoke":     `"smoking","category":"food","ingredient":"wood","result":"coal","cookingtime":100`,
		"camp":      `"campfire_cooking","category":"food","ingredient":"wood","result":"coal","cookingtime":600`,
		"cut":       `"stonecutting","ingredient":"stone","result":{"id":"brick","count":2}`,
		"better":    `"smithing_transform","base":"iron","addition":"stone","result":"helmet"`,
		"pretty":    `"smithing_trim","template":"trim","base":["iron","helmet"],"addition":"stone","pattern":"coast"`,
		"repair":    `"crafting_special_repairitem"`,
		"map_copy":  `"crafting_special_mapcloning","show_notification":false,"input":"filled_map","material":"map","result":{}`,
		"pot":       `"crafting_decorated_pot","back":"brick","left":"brick","right":"brick","front":"brick","result":"decorated_pot"`,
		"no_input":  `"crafting_shaped","key":{"#":"#nothing","|":"wood"},"pattern":["#|"],"result":"stone"`,
		"no_part":   `"crafting_shapeless","ingredients":["wood","#nothing"],"result":"stone"`,
		"no_box":    `"crafting_transmute","input":"#nothing","material":"stone","result":{"id":"coal"}`,
		"no_dye":    `"crafting_dye","target":"#nothing","dye":"red_dye","result":{}`,
		"no_fuel":   `"smelting","ingredient":"#nothing","result":"coal"`,
		"no_stone":  `"stonecutting","ingredient":"#nothing","result":"coal"`,
		"no_base":   `"smithing_transform","base":"#nothing","result":{"id":"coal"}`,
		"no_add":    `"smithing_transform","base":"iron","addition":"#nothing","result":{"id":"coal"}`,
	} {
		docs["data/my/recipe/"+name+".json"] = `{"type":` + doc + "}"
	}
	docs["data/minecraft/recipe/deep/broken.json"] = "{"
	docs["data/my/tags/item/x.json"] = "{}"
	itemtest.Files(d, docs)
	itemtest.Tag(d, "item", "decorated_pot_ingredients", "brick")
	return d
}

func TestViews(t *testing.T) {
	want := map[key.Key]string{
		"my:torch":    `crafting_misc "" shaped 1x2: coal|charcoal wood -> 4 stone`,
		"my:ring":     `crafting_equipment "rings" shaped 3x2: - iron - iron - iron -> 1 iron, quiet`,
		"my:house":    `crafting_building_blocks "" shapeless: wood coal|charcoal -> 1 stone`,
		"my:wire":     `crafting_redstone "" shapeless: iron -> 1 stone`,
		"my:odd":      `crafting_misc "" shapeless: iron -> 1 coal`,
		"my:blue_box": `crafting_misc "boxes" shapeless: red_box stone -> 1 blue_box`,
		"my:shine":    `crafting_misc "" shapeless: red_box|blue_box stone -> 1 red_box+`,
		"my:copy": `crafting_misc "" shapeless: map stone stone -> 3 map, crafting_misc "" shapeless: map stone stone stone -> 4 map, ` +
			`crafting_misc "" shapeless: map stone stone stone stone -> 5 map, crafting_misc "" shapeless: map stone stone stone stone stone -> 6 map`,
		"my:dyed":      `crafting_equipment "" shapeless: helmet red_dye -> 1 helmet`,
		"my:tipped":    `crafting_misc "" shaped 3x3: arrow arrow arrow arrow potion arrow arrow arrow arrow -> 8 arrow`,
		"my:burn":      `furnace_blocks "" cooked in furnace for 200 ticks and 0.5 points: wood -> 1 coal`,
		"my:burn_food": `furnace_food "" cooked in furnace for 200 ticks and 0 points: wood -> 1 coal`,
		"my:burn_any":  `furnace_misc "" cooked in furnace for 200 ticks and 0 points: wood -> 1 coal`,
		"my:blast":     `blast_furnace_blocks "" cooked in blast_furnace for 100 ticks and 0 points: wood -> 1 coal`,
		"my:blast_any": `blast_furnace_misc "" cooked in blast_furnace for 100 ticks and 0 points: wood -> 1 coal`,
		"my:smoke":     `smoker_food "" cooked in smoker for 100 ticks and 0 points: wood -> 1 coal`,
		"my:camp":      `campfire "" cooked in campfire for 600 ticks and 0 points: wood -> 1 coal`,
		"my:cut":       `stonecutter "" cut: stone -> 2 brick`,
		"my:better":    `smithing "" forged: - iron stone -> 1 helmet`,
		"my:pretty":    `smithing "" forged: trim iron|helmet stone -> 1 iron`,
	}
	for _, protocol := range []int32{774, 775, 776, 777, 779} {
		d := viewData(protocol)
		b, err := load(t, d)
		if err == nil || strings.Count(err.Error(), "\n") != 0 {
			t.Fatalf("%d: want only the broken file, got %v", protocol, err)
		}
		check := func(when string, views []View) {
			t.Helper()
			got := map[key.Key]string{}
			for i := range views {
				told := b.told(&views[i])
				for k := range views[i].More {
					told += ", " + b.told(&views[i].More[k])
				}
				got[views[i].Name] = told
			}
			for name := range want {
				if got[name] != want[name] {
					t.Errorf("%d %s: %s is %s, want %s", protocol, when, name, got[name], want[name])
				}
				delete(got, name)
			}
			if len(got) != 0 {
				t.Errorf("%d %s: also %v", protocol, when, got)
			}
			if !slices.IsSortedFunc(views, func(x, y View) int { return strings.Compare(string(x.Name), string(y.Name)) }) {
				t.Errorf("%d %s: not by name", protocol, when)
			}
		}
		views := b.Views(Labels(d))
		check("read", views)
		for name := range Labels(d) {
			b.Remove(name)
		}
		check("kept", views)
		if left := b.Views(Labels(d)); len(left) != 0 {
			t.Errorf("%d: %d views without recipes", protocol, len(left))
		}
	}
}

// The recipe book must not show what no grid can make.
func TestMaterialCount(t *testing.T) {
	for _, c := range []struct {
		count string
		shown int // stones, 0 for a mistake
	}{
		{"1", 1}, {"8", 8}, {"{}", 1}, {`{"min":1,"max":8}`, 1}, {`{"min":2,"max":2}`, 2}, {`{"max":4}`, 1},
		{"0", 0}, {"-3", 0}, {"9", 0}, {"12", 0}, {`{"min":0,"max":4}`, 0}, {`{"min":1,"max":9}`, 0}, {`{"min":2,"max":1}`, 0}, {`{"min":1,"max":0}`, 0}, {`{"min":3}`, 0},
	} {
		d := itemtest.Data(itemtest.Spec{Name: "map"}, itemtest.Spec{Name: "stone"}, itemtest.Spec{Name: "coal"})
		itemtest.Files(d, map[string]string{
			"data/my/recipe/heap.json": `{"type":"crafting_transmute","input":"map","material":"stone","material_count":` + c.count + `,"result":{"id":"coal"}}`,
		})
		b, err := load(t, d)
		views := b.Views(Labels(d))
		if c.shown == 0 {
			if err == nil || !strings.Contains(err.Error(), "material_count: want a range within 1 and 8") || len(views) != 0 {
				t.Errorf("%s: %d views, %v", c.count, len(views), err)
			}
			continue
		}
		if err != nil || len(views) != 1 || len(views[0].Inputs) != 1+c.shown {
			t.Errorf("%s: %+v, %v", c.count, views, err)
			continue
		}
		cells := make([]item.Stack, maxCells)
		for i, in := range views[0].Inputs {
			cells[i] = item.Stack{Item: in.Items[0], Count: 1}
		}
		if got, ok := craft(b, cells); !ok || got.Item != views[0].Result {
			t.Errorf("%s: what the book shows gives %+v", c.count, got.Item)
		}
	}
}

// Recipes of plugins have no label, unless they replace one of the game.
func TestAddedViews(t *testing.T) {
	for _, protocol := range []int32{776, 777} {
		d := viewData(protocol)
		b, _ := load(t, d)
		labels := Labels(d)
		for name := range labels {
			b.Remove(name)
		}
		stone, special := b.stack("stone", 2), Choice{Exact: []item.Stack{b.named("coal")}}
		wood := b.some("wood")
		if err := errors.Join(
			b.AddCrafting("a:shaped", 2, []Choice{wood, {}, special, wood}, stone),
			b.AddCrafting("a:shapeless", 0, []Choice{wood, special}, stone),
			b.AddCrafting("my:pot", 0, []Choice{wood}, stone),
			b.AddCrafting("my:ring", 1, []Choice{wood}, stone),
			b.AddCooking(Smoker, Cooking{Name: "a:smoked", Exact: special.Exact, Result: stone, Ticks: 5}),
			b.AddCooking(BlastFurnace, Cooking{Name: "a:blasted", Input: wood.Items, Exact: special.Exact, Result: stone, Ticks: 5}),
			b.AddCutting(Cutting{Name: "a:cut", Input: wood.Items, Result: stone}),
			b.AddSmithing(Smithing{Name: "a:forged", Base: wood.Items, Result: Result{Item: registry.None, Count: 1}}),
		); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, v := range b.Views(labels) {
			got = append(got, string(v.Name)+" "+b.told(&v))
		}
		if want := []string{
			`a:blasted blast_furnace_misc "" cooked in blast_furnace for 5 ticks and 0 points: wood|=coal -> 2 stone`,
			`a:cut stonecutter "" cut: wood -> 2 stone`,
			`a:forged smithing "" forged: - wood - -> 1 wood`,
			`a:shaped crafting_misc "" shaped 2x2: wood - =coal wood -> 2 stone`,
			`a:shapeless crafting_misc "" shapeless: wood =coal -> 2 stone`,
			`a:smoked smoker_food "" cooked in smoker for 5 ticks and 0 points: =coal -> 2 stone`,
			`my:pot crafting_misc "" shapeless: wood -> 2 stone`,
			`my:ring crafting_equipment "rings" shaped 1x1: wood -> 2 stone, quiet`,
		}; !slices.Equal(got, want) {
			t.Errorf("%d: got %s", protocol, strings.Join(got, "\n"))
		}
	}
}

// Measured at official servers: clients go through a tag in the order of its files, and through a list as it is written.
func TestViewsListIngredientsAsTheirFiles(t *testing.T) {
	d := itemtest.Data(itemtest.Spec{Name: "stone"}, itemtest.Spec{Name: "dirt"}, itemtest.Spec{Name: "apple"}, itemtest.Spec{Name: "bread"})
	itemtest.Tag(d, "item", "some", "dirt", "apple", "bread")
	id := func(name string) registry.ID { return d.ID(itemRegistry, key.MC(name)) }
	d.Renew(&registry.Fresh{Order: map[key.Key]map[key.Key][]registry.ID{itemRegistry: {"minecraft:some": {id("bread"), id("dirt"), id("apple")}}}})
	itemtest.Files(d, map[string]string{
		"data/my/recipe/a.json": `{"type":"crafting_shapeless","ingredients":["#some","stone"],"result":"stone"}`,
		"data/my/recipe/b.json": `{"type":"crafting_shaped","key":{"#":["bread","stone","apple"]},"pattern":["##"],"result":"stone"}`,
		"data/my/recipe/c.json": `{"type":"smelting","ingredient":["stone","dirt"],"result":"stone"}`,
		"data/my/recipe/d.json": `{"type":"stonecutting","ingredient":"#some","result":{"id":"stone"}}`,
	})
	b, err := load(t, d)
	if err != nil {
		t.Fatal(err)
	}
	want := map[key.Key]string{"my:a": "bread dirt apple, ", "my:b": "bread stone apple, bread stone apple, ", "my:c": ", ", "my:d": "bread dirt apple, "}
	fresh, err := load(t, d)
	if err != nil {
		t.Fatal(err)
	}
	views := b.Views(Labels(d))
	b.Renew(fresh)
	views = append(views, b.Views(Labels(d))...)
	seen := 0
	for _, v := range views {
		got := ""
		for _, c := range v.Inputs {
			if !slices.IsSorted(c.Items) {
				t.Errorf("%s looks for %v, which is not sorted", v.Name, c.Items)
			}
			var names []string
			for _, id := range c.Listed {
				names = append(names, strings.TrimPrefix(string(b.Items.Name(itemRegistry, id)), "minecraft:"))
			}
			got += strings.Join(names, " ") + ", "
		}
		if v.Name == "my:a" {
			got = strings.TrimSuffix(got, ", ") // the stone
		}
		if got != want[v.Name] {
			t.Errorf("%s lists %q, want %q", v.Name, got, want[v.Name])
		}
		seen++
	}
	if seen != 2*len(want) {
		t.Errorf("%d views, want %d", seen, 2*len(want))
	}
}

func TestPackViews(t *testing.T) {
	shown := map[string]int{"1.21.11": 1458, "26.1.2": 1491, "26.2": 1561, "26.3": 1739, "26.4.1": 1791}
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		b, err := load(t, d)
		if err != nil {
			t.Fatal(err)
		}
		categories, views := d.Reg["minecraft:recipe_book_category"], map[key.Key]View{}
		used, n := map[string]int{}, 0
		for _, v := range b.Views(Labels(d)) {
			if _, twice := views[v.Name]; twice {
				t.Errorf("%s twice", v.Name)
			}
			views[v.Name] = v
			if used[v.Category]++; v.Category == "" {
				continue
			}
			n++
			if _, ok := categories.ByKey[key.MC(v.Category)]; !ok || v.Result.Empty() || len(v.Inputs) == 0 {
				t.Errorf("%s: %+v", v.Name, v)
			}
		}
		if n != shown[d.Version.Name] {
			t.Errorf("%d recipes in the book, want %d", n, shown[d.Version.Name])
		}
		for _, path := range d.Dir("data/") {
			if !strings.Contains(path, "/advancement/recipes/") {
				continue
			}
			doc, _ := d.Files(path)
			f, _ := datafile.Parse(doc)
			for _, r := range f.Field("rewards").Field("recipes").List() {
				if views[r.Key()].Name == "" {
					t.Errorf("no view of %s", r.Key())
				}
			}
		}
		if len(used) < len(categories.Keys) {
			t.Errorf("categories %v of %v", used, categories.Keys)
		}
	})
}
