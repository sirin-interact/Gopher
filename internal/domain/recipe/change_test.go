package recipe

import (
	"errors"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func (b *Book) some(names ...string) (c Choice) {
	for _, n := range names {
		c.Items = append(c.Items, b.stack(n, 1).Item)
	}
	c.Items = union([]Ingredient{c.Items})
	return c
}

// named returns an item with a component that others of its kind lack.
func (b *Book) named(name string) item.Stack {
	s := b.stack(name, 1)
	return b.Items.With(s, b.Items.Types.CustomName, "special")
}

func TestAddedCrafting(t *testing.T) {
	b := smallBook(t)
	want := func(what, item string, cells ...string) {
		t.Helper()
		got, ok := craft(b, b.cells(cells...))
		if ok != (item != "") || ok && got.Item.Item != b.stack(item, 1).Item {
			t.Errorf("%s makes %+v, %v", what, got.Item, ok)
		}
	}
	corner := []Choice{b.some("stick"), b.some("coal"), {}, b.some("stick")}
	if err := b.AddCrafting("my:corner", 2, corner, b.stack("mix", 1)); err != nil {
		t.Fatal(err)
	}
	want("the added shape", "mix", "", "stick", "coal", "", "", "stick")
	want("the shape in a mirror", "mix", "coal", "stick", "", "stick")
	want("a hole in the wrong place", "", "stick", "", "", "coal", "stick")
	if err := b.AddCrafting("my:corner", 2, corner, b.stack("mix", 1)); !errors.Is(err, ErrTaken) {
		t.Errorf("twice the same name: %v", err)
	}
	if err := b.AddCrafting("minecraft:torch", 0, []Choice{b.some("stick")}, b.stack("mix", 1)); !errors.Is(err, ErrTaken) {
		t.Errorf("the name of the game: %v", err)
	}

	if err := b.AddCrafting("my:torch", 1, []Choice{b.some("charcoal"), b.some("stick")}, b.stack("mix", 2)); err != nil {
		t.Fatal(err)
	}
	want("an added recipe before one of the game", "mix", "charcoal", "", "", "stick")
	want("the recipe of the game", "torch", "coal", "", "", "stick")
	if !b.Remove("my:torch") || b.Remove("my:torch") {
		t.Error("a recipe goes not at all, or twice")
	}
	want("what the added recipe hid", "torch", "charcoal", "", "", "stick")

	for _, x := range []struct {
		width int
		cells []Choice
	}{{0, nil}, {4, make([]Choice, 4)}, {2, []Choice{b.some("stick")}}, {1, make([]Choice, 4)}, {0, make([]Choice, 10)}, {2, make([]Choice, 4)}, {0, make([]Choice, 1)}} {
		if err := b.AddCrafting("my:odd", x.width, x.cells, b.stack("mix", 1)); err == nil {
			t.Errorf("%d cells in rows of %d are accepted", len(x.cells), x.width)
		}
	}
	if err := b.AddCrafting("my:odd", 1, corner[:1], item.Stack{}); err == nil {
		t.Error("a recipe for nothing is accepted")
	}
}

// TestExactChoices tells items by their components. One stack can fit two places, so a greedy choice would fail.
func TestExactChoices(t *testing.T) {
	b := smallBook(t)
	special := b.named("coal")
	if err := b.AddCrafting("my:exact", 0, []Choice{b.some("coal"), {Exact: []item.Stack{special}}}, b.stack("mix", 1)); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		cells []item.Stack
		want  bool
	}{
		{[]item.Stack{special, b.stack("coal", 1), {}, {}}, true},
		{[]item.Stack{b.stack("coal", 1), {}, {}, special}, true},
		{[]item.Stack{special, special, {}, {}}, true},
		{[]item.Stack{b.stack("coal", 1), b.stack("coal", 1), {}, {}}, false},
	} {
		g := NewGrid(2, x.cells)
		if _, ok := b.Craft(&g); ok != x.want {
			t.Errorf("%+v fits: %v", x.cells, ok)
		}
	}
}

func TestAddedCooking(t *testing.T) {
	b := smallBook(t)
	planks, special := b.stack("planks", 1), b.named("planks")
	if err := b.AddCooking(Furnace, Cooking{Name: "my:burn", Exact: []item.Stack{special}, Result: b.stack("torch", 1), Ticks: 5}); err != nil {
		t.Fatal(err)
	}
	if err := b.AddCooking(Furnace, Cooking{Name: "my:warm", Input: Ingredient{b.stack("axe", 1).Item}, Result: b.stack("mix", 1), Ticks: 5}); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct {
		in   item.Stack
		want string
	}{{special, "my:burn"}, {planks, "minecraft:burn"}, {b.stack("axe", 1), "my:warm"}} {
		if r := b.Cook(Furnace, x.in); r == nil || string(r.Name) != x.want {
			t.Errorf("%+v is cooked by %+v, want %s", x.in, r, x.want)
		}
	}
	if b.Cook(Smoker, special) != nil {
		t.Error("another station cooks it as well")
	}
	if b.Cooking("my:burn") == nil || len(b.Sets()["minecraft:furnace_input"]) != 2 {
		t.Errorf("inputs %v", b.Sets()["minecraft:furnace_input"])
	}
	b.Remove("minecraft:burn")
	b.Remove("my:warm")
	if b.Cook(Furnace, planks) != nil || b.Cook(Furnace, special) == nil || b.Cooking("minecraft:burn") != nil {
		t.Error("removing one recipe took the wrong one")
	}
	for _, r := range []Cooking{{Name: "a:a", Ticks: 5, Result: planks}, {Name: "a:b", Input: Ingredient{planks.Item}, Result: planks}, {Name: "a:c", Input: Ingredient{planks.Item}, Ticks: 5}} {
		if err := b.AddCooking(Furnace, r); err == nil {
			t.Errorf("%+v is accepted", r)
		}
	}
}

func TestRestore(t *testing.T) {
	b := smallBook(t)
	b.Restore()
	planks, coal, stick := b.stack("planks", 1), b.stack("coal", 1), b.stack("stick", 1)
	crafts := func(s item.Stack) key.Key {
		g := NewGrid(1, []item.Stack{s})
		c, ok := b.Craft(&g)
		if !ok {
			return ""
		}
		return c.Recipe.Name
	}
	burn, before := *b.Cook(Furnace, planks), crafts(coal)
	for range 2 {
		if !b.Remove("minecraft:burn") {
			t.Fatal("a recipe of the game is missing")
		}
		if err := errors.Join(b.AddCooking(Furnace, Cooking{Name: "minecraft:burn", Input: Ingredient{planks.Item}, Result: coal, Ticks: 1}),
			b.AddCrafting("my:craft", 1, []Choice{b.some("coal")}, stick), b.AddCutting(Cutting{Name: "my:cut", Input: Ingredient{coal.Item}, Result: stick}),
			b.AddSmithing(Smithing{Name: "my:forge", Base: Ingredient{coal.Item}, Result: Result{Item: stick.Item, Count: 1}})); err != nil {
			t.Fatal(err)
		}
		if got := crafts(coal); got != "my:craft" {
			t.Errorf("coal makes %q", got)
		}
		b.Restore()
		if got := b.Cook(Furnace, planks); got == nil || got.Ticks != burn.Ticks || crafts(coal) != before || b.Cuttable(coal) || b.FitsSmithing(1, coal) {
			t.Error("the recipes are not those of the game")
		}
	}
}

func TestAddedCuttingAndSmithing(t *testing.T) {
	b := smallBook(t)
	planks, coal := b.stack("planks", 1), b.stack("coal", 1)
	if err := b.AddCutting(Cutting{Name: "my:cut", Input: Ingredient{planks.Item}, Result: b.stack("stick", 3)}); err != nil {
		t.Fatal(err)
	}
	offered := b.Cuttings()
	if list := b.Cut(nil, planks); len(list) != 1 || list[0].Result.Count != 3 {
		t.Errorf("a stonecutter offers %+v", list)
	}
	if err := b.AddSmithing(Smithing{Name: "my:forge", Base: Ingredient{planks.Item}, Addition: Ingredient{coal.Item}, Result: Result{Item: registry.None, Count: 2}}); err != nil {
		t.Fatal(err)
	}
	if s, r := b.Forge(item.Stack{}, planks, coal); r == nil || s.Item != planks.Item || s.Count != 2 {
		t.Errorf("a smithing table makes %+v", s)
	}
	if !b.Remove("my:cut") || !b.Remove("my:forge") || b.Cuttable(planks) || b.FitsSmithing(1, planks) {
		t.Error("a recipe is left")
	}
	if len(offered) != 1 || offered[0].Name != "my:cut" {
		t.Error("a list that somebody holds has changed")
	}
	if b.AddCutting(Cutting{Name: "my:cut", Result: coal}) == nil || b.AddSmithing(Smithing{Name: "my:forge"}) == nil {
		t.Error("recipes without an input are accepted")
	}
}
