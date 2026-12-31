package progress

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

var bookFiles = map[string]string{
	"data/minecraft/recipe/stick.json": `{"type":"crafting_shaped","group":"wood","key":{"#":"oak_planks"},"pattern":["#","#"],"result":{"id":"stick","count":4}}`,
	"data/minecraft/recipe/torch.json": `{"type":"crafting_shaped","key":{"#":"coal","|":"stick"},"pattern":["#","|"],"result":{"id":"torch","count":4}}`,
	"data/minecraft/recipe/coal.json":  `{"type":"smelting","group":"heat","ingredient":"oak_planks","result":{"id":"coal"},"cookingtime":10}`,
	"data/minecraft/recipe/plank.json": `{"type":"crafting_shapeless","group":"wood","show_notification":false,"ingredients":["stick","stick"],"result":{"id":"oak_planks"}}`,
	"data/minecraft/recipe/fix.json":   `{"type":"crafting_special_repairitem"}`,
}

func (s *scene) entry(name key.Key) *entry { return s.current().byName["minecraft:"+name] }

func (s *scene) item(name key.Key, n int32) item.Stack {
	id := s.env.Items.Item("minecraft:" + name)
	if id == registry.None {
		s.t.Fatalf("no item %s", name)
	}
	return item.Stack{Item: id, Count: n}
}

// addRecipe makes a recipe like a plugin does.
func (s *scene) addRecipe(name, from, to key.Key) {
	s.t.Helper()
	if err := s.env.Recipes.AddCrafting(name, 0, []recipe.Choice{{Items: recipe.Ingredient{s.item(from, 1).Item}}}, s.item(to, 1)); err != nil {
		s.t.Fatal(err)
	}
	s.RecipesChanged()
}

func TestRecipeNumbers(t *testing.T) {
	s := newScene(t, bookFiles, nil)
	if got := s.Recipes(); !slices.Equal(got, []key.Key{"minecraft:coal", "minecraft:fix", "minecraft:plank", "minecraft:stick", "minecraft:torch"}) {
		t.Error(got)
	}
	coal, plank, stick, torch := s.entry("coal"), s.entry("plank"), s.entry("stick"), s.entry("torch")
	if torch.group != 0 || stick.group == 0 || stick.group != plank.group || coal.group == 0 || coal.group == stick.group {
		t.Errorf("groups: coal %d, plank %d, stick %d, torch %d", coal.group, plank.group, stick.group, torch.group)
	}
	if s.entry("fix") != nil || !s.Hidden("minecraft:fix") || s.Hidden("minecraft:coal") || !coal.shown || !stick.shown {
		t.Error("shown:", s.entry("fix"), coal.shown, stick.shown)
	}
	if s.RecipesChanged(); s.entry("stick") != stick {
		t.Error("nothing has changed")
	}
	s.env.Recipes.Remove("minecraft:stick")
	s.addRecipe("minecraft:stick", "coal", "stick")
	if now := s.entry("stick"); now.id <= torch.id || now.group != stick.group || s.entry("torch") != torch {
		t.Errorf("%+v after %+v", now, stick)
	}
	if s.recipes.byID[stick.id] != nil || stick.view.Inputs[0].Items[0] != s.item("oak_planks", 1).Item {
		t.Error("the old entry was used again")
	}
}

// Whatever plugins do, a number means one recipe for ever, and all present ones are found by name and number.
func TestRecipeNumbersAtRandom(t *testing.T) {
	s, r := newScene(t, bookFiles, nil), rand.New(rand.NewPCG(4, 9))
	items, names := []key.Key{"stone", "stick", "coal"}, []key.Key{"minecraft:stick", "my:a", "my:b", "my:c"}
	meaning := map[int32]*recipe.View{}
	for _, e := range s.current().all {
		meaning[e.id] = e.view
	}
	for range 500 {
		name := names[r.IntN(len(names))]
		if s.env.Recipes.Remove(name); r.IntN(3) > 0 {
			s.addRecipe(name, items[r.IntN(3)], items[r.IntN(3)])
		}
		if r.IntN(20) == 0 {
			s.env.Recipes.Restore()
		}
		s.RecipesChanged()
		if r.IntN(3) == 0 {
			continue
		}
		b := s.current()
		views := s.env.Recipes.Views(b.labels)
		if len(b.byID) != len(b.all) || len(b.byName) != len(b.all) || len(b.all) != len(views) {
			t.Fatal(len(b.all), len(b.byID), len(b.byName))
		}
		for i, e := range b.all {
			if !reflect.DeepEqual(e.view, &views[i]) {
				t.Fatalf("%s is still %+v", e.view.Name, e.view)
			}
			if b.byID[e.id] != e || b.byName[e.view.Name] != e {
				t.Fatalf("%s is not found", e.view.Name)
			}
			if before := meaning[e.id]; before == nil {
				meaning[e.id] = e.view
			} else if before != e.view {
				t.Fatalf("%d was %s and is %s", e.id, before.Name, e.view.Name)
			}
		}
	}
}

func TestRecipeWithoutResult(t *testing.T) {
	s := newScene(t, map[string]string{
		"data/minecraft/recipe/none.json": `{"type":"crafting_shapeless","ingredients":["coal","coal"],"result":"air"}`,
	}, nil)
	s.addRecipe("my:a", "coal", "stick")
	p := s.join("Alice", nil)
	if n := s.Learn(p.Entity, s.Recipes()); n != 2 || len(s.warned) != 1 {
		t.Errorf("learned %d, warned %v", n, s.warned)
	}
	s.turns(1, p)
	if got := taken[*out.RecipeBook](p); len(got) != 2 || len(got[1].Added) != 1 || got[1].Added[0].Recipe.Name != "my:a" {
		t.Errorf("%+v", got)
	}
}

func TestLimitedCrafting(t *testing.T) {
	for _, c := range []struct {
		protocol, rule int32
		recipe         key.Key
		want           bool
	}{
		{776, 0, "minecraft:torch", true}, {776, 1, "minecraft:torch", false}, {776, 1, "minecraft:stick", true},
		{776, 1, "minecraft:fix", true}, {777, 0, "minecraft:fix", true}, {777, 1, "minecraft:fix", true},
		{777, 1, "minecraft:torch", false}, {777, 1, "minecraft:stick", true}, {777, 1, "my:unknown", false},
	} {
		s := newScene(t, bookFiles, func(e *Env) { e.Items.Data.Version.Protocol = c.protocol })
		p := s.join("Alice", nil)
		s.rules["minecraft:limited_crafting"] = c.rule
		s.Learn(p.Entity, []key.Key{"minecraft:stick"})
		if got := s.may(s.players[p.ID], c.recipe); got != c.want {
			t.Errorf("%d, rule %d, %s: %v", c.protocol, c.rule, c.recipe, got)
		}
		if s.Learn(p.Entity, []key.Key{"minecraft:fix"}) != 0 || !s.may(s.players[p.ID], "minecraft:fix") {
			t.Errorf("%d: learned a special recipe", c.protocol)
		}
		p.Dim = "my:gone"
		if !s.may(s.players[p.ID], "minecraft:torch") {
			t.Error("there is no rule without a level")
		}
	}
}

// Every version knows the names of the special recipes, as long as there are such recipes.
func TestNamesOfSpecialRecipes(t *testing.T) {
	for _, protocol := range []int32{776, 777} {
		s := newScene(t, bookFiles, func(e *Env) { e.Items.Data.Version.Protocol = protocol })
		want := []key.Key{"minecraft:coal", "minecraft:fix", "minecraft:plank", "minecraft:stick", "minecraft:torch"}
		if got := s.Recipes(); !slices.Equal(got, want) {
			t.Errorf("%d: %v", protocol, got)
		}
		if !s.HasRecipe("minecraft:fix") || !s.HasRecipe("minecraft:coal") || s.HasRecipe("my:unknown") {
			t.Errorf("%d: other recipes than in the list", protocol)
		}
		s.env.Recipes.Remove("minecraft:fix")
		if s.RecipesChanged(); s.HasRecipe("minecraft:fix") {
			t.Errorf("%d: a recipe that was removed is there", protocol)
		}
		if got := s.Recipes(); !slices.Equal(got, slices.Delete(want, 1, 2)) {
			t.Errorf("%d: %v after one was removed", protocol, got)
		}
	}
}

// What is in the grid already becomes possible as soon as the player knows how, and impossible again.
func TestLearnWithFullGrid(t *testing.T) {
	s, p, _ := reading(t)
	s.rules["minecraft:limited_crafting"] = 1
	w := p.screen.Window()
	for _, i := range []int{0, 2} {
		w.Slots[1].Inv.Set(i, s.item("oak_planks", 1))
	}
	for i, change := range []func(){func() {}, func() { s.Learn(p.Entity, []key.Key{stick}) }, func() { s.Forget(p.Entity, []key.Key{stick}) }} {
		change()
		if got := w.Slots[0].Get(); got.Empty() != (i != 1) {
			t.Errorf("step %d: %v", i, got)
		}
	}
}
