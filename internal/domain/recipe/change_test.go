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

func TestAddedRecipesWithExactItems(t *testing.T) {
	b := smallBook(t)
	special, plain := b.named("stick"), b.stack("stick", 1)
	exactly := Choice{Exact: []item.Stack{special}}

	if err := b.AddCutting(Cutting{Name: "my:cut", Exact: exactly.Exact, Result: b.stack("mix", 1)}); err != nil {
		t.Fatal(err)
	}
	if !b.Cuttable(special) || b.Cuttable(plain) {
		t.Error("the stonecutter takes the wrong stick")
	}
	if list := b.Cut(nil, plain); len(list) != 1 || list[0].Fits(plain) || !list[0].Fits(special) {
		t.Errorf("clients offer it for every stick: %v", list)
	}

	forge := Smithing{Name: "my:forge", Exact: [3][]item.Stack{nil, exactly.Exact, nil}, Addition: b.some("coal").Items, Result: Result{Item: b.stack("mix", 1).Item, Count: 1}}
	if err := b.AddSmithing(forge); err != nil {
		t.Fatal(err)
	}
	if out, _ := b.Forge(item.Stack{}, special, b.stack("coal", 1)); out.Item != b.stack("mix", 1).Item {
		t.Errorf("the special stick becomes %+v", out)
	}
	if out, _ := b.Forge(item.Stack{}, plain, b.stack("coal", 1)); !out.Empty() {
		t.Errorf("the plain stick becomes %+v", out)
	}
	if !b.FitsSmithing(1, special) || b.FitsSmithing(1, plain) {
		t.Error("the smithing table takes the wrong stick")
	}

	if err := b.AddTransmute("my:turn", exactly, b.some("coal"), Result{Item: b.stack("mix", 1).Item, Count: 1}); err != nil {
		t.Fatal(err)
	}
	got, ok := craft(b, []item.Stack{b.stack("coal", 1), {}, special, {}})
	if name, _ := b.Items.Get(got.Item, b.Items.Types.CustomName); !ok || got.Item.Item != b.stack("mix", 1).Item || name != "special" {
		t.Errorf("the turned stick is %+v", got.Item)
	}
	if got, ok := craft(b, []item.Stack{b.stack("coal", 1), {}, plain, {}}); ok && got.Recipe.Name == "my:turn" {
		t.Error("the plain stick is turned as well")
	}
}

func TestBrewingOfPlugins(t *testing.T) {
	b := smallBook(t)
	asked := 0
	dust := Choice{Test: func(s item.Stack) bool { asked++; return b.Items.Has(s, b.Items.Types.CustomName) }}
	if err := b.AddMix(Mix{Name: "my:brew", Input: b.some("stick"), Reagent: dust, Result: b.stack("mix", 1)}); err != nil {
		t.Fatal(err)
	}
	if err := b.AddMix(Mix{Name: "my:brew", Input: b.some("stick"), Reagent: b.some("coal"), Result: b.stack("mix", 1)}); !errors.Is(err, ErrTaken) {
		t.Errorf("twice the same name: %v", err)
	}
	if !b.Bottle(b.stack("stick", 1)) || !b.Reagent(b.named("coal")) || b.Reagent(b.stack("coal", 1)) || asked == 0 {
		t.Error("the brewing stand takes the wrong items")
	}
	if out, ok := b.Brew(b.stack("stick", 1), b.named("coal")); !ok || out.Item != b.stack("mix", 1).Item {
		t.Errorf("it brews %+v", out)
	}
	if !b.RemoveMix("my:brew") || b.RemoveMix("my:brew") || b.Bottle(b.stack("stick", 1)) {
		t.Error("a brewing recipe goes not at all, or twice")
	}
}

func TestRecipesOfTheGameComeBack(t *testing.T) {
	b := smallBook(t)
	if err := b.Return("minecraft:torch"); err == nil {
		t.Error("a recipe came back that was never gone")
	}
	if !b.Remove("minecraft:torch") || b.Has("minecraft:torch") {
		t.Fatal("the recipe is still there")
	}
	if err := b.Return("minecraft:torch"); err != nil || !b.Has("minecraft:torch") {
		t.Errorf("the recipe is gone for good: %v", err)
	}
	if got, ok := craft(b, b.cells("coal", "", "", "stick")); !ok || got.Recipe.Name != "minecraft:torch" {
		t.Errorf("it makes %+v", got.Item)
	}
}

func TestBrewingOfTheGameGoes(t *testing.T) {
	b := smallBook(t)
	brews := func() bool {
		_, ok := b.Brew(b.withPotion(b.stack("planks", 1), "minecraft:water"), b.stack("charcoal", 1))
		return ok
	}
	if !brews() || !b.Has("minecraft:brew") {
		t.Fatal("nothing brews")
	}
	if !b.Remove("minecraft:brew") || b.Remove("minecraft:brew") || brews() || b.Reagent(b.stack("charcoal", 1)) {
		t.Error("the recipe is still there")
	}
	if b.Renew(smallBook(t)); brews() {
		t.Error("new datapacks bring it back")
	}
	if err := b.Return("minecraft:brew"); err != nil || !brews() {
		t.Errorf("it is gone for good: %v", err)
	}
	b.Remove("minecraft:brew")
	if b.Restore(); !brews() {
		t.Error("the next plugin host does not begin with it")
	}
}
