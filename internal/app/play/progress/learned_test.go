package progress

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	coal  key.Key = "minecraft:coal"
	fix   key.Key = "minecraft:fix"
	plank key.Key = "minecraft:plank"
	stick key.Key = "minecraft:stick"
	torch key.Key = "minecraft:torch"
)

// librarian is a listener of the recipe book. Functions that are nil allow everything.
type librarian struct {
	Quiet
	discovering func(p *entities.Player, recipe key.Key, toast *bool) bool
	choosing    func(p *entities.Player, recipe *key.Key, all *bool) bool
	configured  []in.RecipeBook
}

func (l *librarian) Discovering(p *entities.Player, recipe key.Key, toast *bool) bool {
	return l.discovering == nil || l.discovering(p, recipe, toast)
}

func (l *librarian) Choosing(p *entities.Player, recipe *key.Key, all *bool) bool {
	return l.choosing == nil || l.choosing(p, recipe, all)
}

func (l *librarian) Configured(_ *entities.Player, book uint8, open, filtering bool) {
	l.configured = append(l.configured, in.RecipeBook{Book: book, Open: open, Filtering: filtering})
}

// reading is a scene with some recipes, and one player who has been greeted.
func reading(t testing.TB) (*scene, *person, *librarian) {
	l := &librarian{}
	s := newScene(t, bookFiles, func(e *Env) { e.Listener = l })
	p := s.join("Alice", nil)
	s.turns(1, p)
	p.got = nil
	return s, p, l
}

// page is a recipe that the client was told about, with t for toast and n for new.
func page(r out.BookRecipe) string {
	name := string(r.Recipe.Name)
	if r.Toast {
		name += " t"
	}
	if r.New {
		name += " n"
	}
	return name
}

func pages(m *out.RecipeBook) (list []string) {
	for _, r := range m.Added {
		list = append(list, page(r))
	}
	return list
}

func TestLearn(t *testing.T) {
	s, p, l := reading(t)
	var asked []key.Key
	l.discovering = func(_ *entities.Player, recipe key.Key, toast *bool) bool {
		if asked = append(asked, recipe); recipe == coal {
			*toast = false
		}
		return recipe != torch
	}
	if n := s.Learn(p.Entity, []key.Key{stick, "my:unknown", torch, stick, coal, plank, fix}); n != 4 {
		t.Errorf("learned %d", n)
	}
	if want := []key.Key{stick, torch, coal, plank, fix}; !slices.Equal(asked, want) {
		t.Errorf("asked about %v", asked)
	}
	for name, want := range map[key.Key]bool{stick: true, torch: false, coal: true, fix: true, "my:unknown": false} {
		if s.Knows(p.Entity, name) != want {
			t.Errorf("%s: want %v", name, want)
		}
	}
	if len(p.got) != 0 {
		t.Error("told in the middle of the tick")
	}
	s.turns(1, p)
	got := taken[*out.RecipeBook](p)
	if want := []string{"minecraft:coal n", "minecraft:plank n", "minecraft:stick t n"}; len(got) != 1 || got[0].Reset || !slices.Equal(pages(got[0]), want) {
		t.Errorf("%+v", got)
	}
	if n := s.Learn(p.Entity, []key.Key{stick, fix}); n != 0 {
		t.Errorf("learned %d again", n)
	}
	if s.turns(1, p); len(p.got) != 0 {
		t.Errorf("told %v", p.got)
	}
	stranger := s.beings.NewPlayer(p.UUID, "Bob", p.inv, entities.Survival)
	if s.Learn(stranger.Entity, []key.Key{stick}) != 0 || s.Forget(stranger.Entity, []key.Key{stick}) != 0 || s.Knows(stranger.Entity, stick) || s.Learn(nil, nil) != 0 {
		t.Error("somebody who is not here has a book")
	}
}

// A listener may do anything while it is asked about a recipe.
func TestDiscoveringListener(t *testing.T) {
	for _, c := range []struct {
		name string
		do   func(s *scene, p *entities.Player, recipe key.Key) bool
		n    int
		want []key.Key
	}{
		{"kicks", func(s *scene, p *entities.Player, recipe key.Key) bool {
			if recipe == torch {
				s.Service.Leave(p)
			}
			return true
		}, 1, nil},
		{"teaches the same", func(s *scene, p *entities.Player, recipe key.Key) bool {
			s.Learn(p.Entity, []key.Key{recipe})
			return true
		}, 3, []key.Key{coal, stick, torch}},
		{"teaches all", func(s *scene, p *entities.Player, recipe key.Key) bool {
			s.Learn(p.Entity, s.Recipes())
			return recipe != coal
		}, 1, []key.Key{fix, plank, stick, torch}},
		{"takes the last one away", func(s *scene, p *entities.Player, recipe key.Key) bool {
			s.Forget(p.Entity, []key.Key{stick})
			return true
		}, 3, []key.Key{coal, torch}},
		{"removes the recipe", func(s *scene, p *entities.Player, recipe key.Key) bool {
			if recipe == torch {
				s.env.Recipes.Remove(torch)
				s.RecipesChanged()
			}
			return true
		}, 2, []key.Key{coal, stick}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, p, l := reading(t)
			l.discovering = func(p *entities.Player, recipe key.Key, _ *bool) bool { return c.do(s, p, recipe) }
			n := s.Learn(p.Entity, []key.Key{stick, torch, coal})
			var got []key.Key
			for _, name := range s.Recipes() {
				if s.Knows(p.Entity, name) {
					got = append(got, name)
				}
			}
			if n != c.n || !slices.Equal(got, c.want) {
				t.Errorf("%d learned, knows %v", n, got)
			}
			s.turns(2, p)
		})
	}
}

// What the client is told in one tick always ends with what the player knows.
func TestForget(t *testing.T) {
	for _, c := range []struct {
		known []key.Key // before the tick
		steps string    // + learns the stick and - forgets it
		lost  bool
		added bool
	}{
		{[]key.Key{stick}, "-", true, false},
		{nil, "+-", false, false},
		{[]key.Key{stick}, "-+", true, true},
		{[]key.Key{stick}, "-+-", true, false},
		{nil, "+-+", false, true},
	} {
		s, p, _ := reading(t)
		s.Learn(p.Entity, append(c.known, fix))
		s.turns(1, p)
		p.got = nil
		for _, step := range c.steps {
			n := 0
			if step == '+' {
				n = s.Learn(p.Entity, []key.Key{stick})
			} else {
				n = s.Forget(p.Entity, []key.Key{stick, "my:unknown", stick, torch})
			}
			if n != 1 {
				t.Errorf("%s: %d changed", c.steps, n)
			}
		}
		if s.Forget(p.Entity, []key.Key{fix}) != 1 { // the client never heard of it
			t.Error("the special recipe stays")
		}
		s.turns(1, p)
		var lost, added bool
		for _, m := range p.got {
			switch m := m.(type) {
			case *out.RecipesLost:
				lost = !added && slices.Equal(m.IDs, []int32{s.entry("stick").id})
			case *out.RecipeBook:
				added = !m.Reset && slices.Equal(pages(m), []string{"minecraft:stick t n"})
			}
		}
		if lost != c.lost || added != c.added || s.Knows(p.Entity, stick) != c.added {
			t.Errorf("%s: lost %v, added %v: %v", c.steps, lost, added, p.got)
		}
	}
}

// Recipes have an advancement that teaches them, and that is done as soon as somebody knows them.
func TestForgetWhatWasJustLearned(t *testing.T) {
	files, all := map[string]string{}, []key.Key{}
	for i := range mostGrants + 50 {
		name := fmt.Sprintf("a:r%03d", i)
		files["data/a/recipe/"+name[2:]+".json"] = `{"type":"crafting_shapeless","ingredients":["coal"],"result":{"id":"stick"}}`
		files["data/a/advancement/"+name[2:]+".json"] = `{"criteria":{"known":{"trigger":"recipe_unlocked","conditions":{"recipe":"` + name + `"}},
			"found":{"trigger":"inventory_changed","conditions":{"items":[{"items":"coal"}]}}},"requirements":[["known","found"]],"rewards":{"recipes":["` + name + `"]}}`
		all = append(all, key.Key(name))
	}
	for wait := range 4 {
		s := newScene(t, files, nil)
		p := s.join("Alice", nil)
		n := s.Learn(p.Entity, all)
		s.turns(wait, p)
		if lost := s.Forget(p.Entity, all); n != len(all) || lost != n || len(s.warned) > 0 {
			t.Fatalf("%d learned, %d forgotten, %v", n, lost, s.warned)
		}
		s.turns(3, p)
		p.inv.Set(0, s.item("coal", 1)) // too late, the advancements are done
		s.turns(3, p)
		if n := len(s.players[p.ID].learned.known); n != 0 {
			t.Errorf("after %d ticks between: %d came back", wait, n)
		}
	}
}

// Whoever takes a recipe away has the last word, no matter what else would teach it in this tick.
func TestForgetWhileEarning(t *testing.T) {
	cook := func(s *scene, p *person) { s.hooks(s.players[p.ID]).Cooked([]key.Key{stick}) }
	grant := func(s *scene, p *person) { s.Grant(p.Entity, "a:a", "", true) }
	for _, c := range []struct {
		name, taker, rewards string
		do                   func(*scene, *person)
	}{
		{"a command after smelting", "", `{}`, cook},
		{"the function of an advancement about smelting", "run", `{"function":"a:f"}`, cook},
		{"a function after the recipe", "run", `{"recipes":["stick"],"function":"a:f"}`, grant},
		{"a gift after the recipe", "give", `{"recipes":["stick"],"loot":["a:egg"]}`, grant},
		{"a listener", "done", `{"recipes":["stick"]}`, grant},
		{"a listener after a command", "done", `{}`, func(s *scene, p *person) { s.Learn(p.Entity, []key.Key{stick}); grant(s, p) }},
		{"a command before a recipe that leads to this one", "", `{"recipes":["torch"]}`, func(s *scene, p *person) {
			s.Learn(p.Entity, []key.Key{stick})
			s.turns(1, p)
			cook(s, p)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var s *scene
			var p *person
			lost := 0
			at := func(taker string) {
				if taker == c.taker {
					lost += s.Forget(p.Entity, []key.Key{stick})
				}
			}
			u := &umpire{done: func(_ *entities.Player, a key.Key, _ **text.Text) {
				if a == "a:a" {
					at("done")
				}
			}}
			s = newScene(t, map[string]string{
				"data/a/advancement/a.json":                     `{"criteria":{"x":{"trigger":"recipe_crafted","conditions":{"recipe_id":"stick"}}},"rewards":` + c.rewards + `}`,
				"data/a/loot_table/egg.json":                    `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"egg"}]}]}`,
				"data/a/advancement/torch.json":                 `{"criteria":{"x":{"trigger":"recipe_unlocked","conditions":{"recipe":"torch"}}},"rewards":{"recipes":["stick"]}}`,
				"data/minecraft/recipe/stick.json":              bookFiles["data/minecraft/recipe/stick.json"],
				"data/minecraft/recipe/torch.json":              bookFiles["data/minecraft/recipe/torch.json"],
				"data/minecraft/advancement/recipes/stick.json": `{"criteria":{"known":{"trigger":"recipe_unlocked","conditions":{"recipe":"stick"}}},"rewards":{"recipes":["stick"]}}`,
			}, func(e *Env) {
				u.sits(e)
				e.Run = func(*entities.Player, key.Key) { at("run") }
				e.Give = func(*entities.Player, item.Stack) { at("give") }
			})
			p = s.join("Alice", nil)
			c.do(s, p)
			at("")
			if s.turns(3, p); lost != 1 || s.Knows(p.Entity, stick) || len(s.warned) > 0 {
				t.Errorf("took %d, knows it afterwards: %v, %v", lost, s.Knows(p.Entity, stick), s.warned)
			}
			s.sound(p)
		})
	}
}

// Forget only grants what still counts, to somebody who is still here.
func TestForgetSettles(t *testing.T) {
	files, pair := maps.Clone(bookFiles), []key.Key{stick, torch}
	for _, name := range pair {
		files["data/a/advancement/"+string(name[10:])+".json"] = `{"criteria":{"x":{"trigger":"recipe_unlocked","conditions":{"recipe":"` + string(name) + `"}}},"rewards":{"recipes":["` + string(name) + `"]}}`
	}
	asked, u := 0, &umpire{}
	s := newScene(t, files, u.sits)
	p := s.join("Alice", nil)
	s.Learn(p.Entity, pair)
	if s.Revoke(p.Entity, "a:stick", ""); s.Forget(p.Entity, pair) != 2 || s.Has(p.Entity, "a:stick", "") || !s.Has(p.Entity, "a:torch", "") {
		t.Error("what was revoked is granted again, or the other one is not")
	}
	p = s.join("Bob", nil)
	s.Learn(p.Entity, pair)
	u.granting = func(p *entities.Player, _ key.Key, _ string) bool { asked++; s.Service.Leave(p); return true }
	if s.Forget(p.Entity, pair) != 0 || asked != 1 {
		t.Errorf("asked %d times about somebody who left", asked)
	}
}

// What teaches no recipe waits for its turn, and nobody is asked about what is done already.
func TestForgetSettlesOnlyRecipes(t *testing.T) {
	files := maps.Clone(bookFiles)
	files["data/a/advancement/both.json"] = goal(`,"rewards":{"recipes":["stick"]}`, "x y")
	files["data/a/advancement/other.json"] = goal(`,"rewards":{"experience":1}`, "x")
	var asked []string
	u := &umpire{granting: func(_ *entities.Player, a key.Key, c string) bool {
		asked = append(asked, string(a)+" "+c)
		return true
	}}
	s := newScene(t, files, u.sits)
	p := s.join("Alice", nil)
	for at := range s.tree.criteria {
		s.players[p.ID].meet(int32(at))
	}
	if n := s.Forget(p.Entity, []key.Key{stick}); n != 1 || !slices.Equal(asked, []string{"a:both x"}) {
		t.Errorf("%d forgotten, asked about %q", n, asked)
	}
}

func recipeNames(names ...any) *nbt.List { return nbt.NewList(nbt.String, names...) }

func savedRecipes(s *scene, p *person) *nbt.Compound {
	c := nbt.NewCompound().Put("recipeBook", "old").Put("other", int32(1))
	s.Write(p.Player, c)
	book, _ := c.Compound("recipeBook")
	return book
}

func TestSavedRecipes(t *testing.T) {
	const kept = `"minecraft:gone","minecraft:stick","minecraft:torch","my:gone"`
	saved := nbt.NewCompound().Put("recipeBook", nbt.NewCompound().
		Put("recipes", recipeNames("torch", "my:gone", "minecraft:stick", "minecraft:gone", "torch", "")).
		Put("toBeDisplayed", recipeNames("minecraft:stick", "my:gone", "minecraft:coal")).
		PutBool("isFilteringCraftable", true).PutBool("isSmokerGuiOpen", true).Put("isFurnaceGuiOpen", "yes"))
	before := saved.Clone()
	s := newScene(t, bookFiles, nil)
	p := s.join("Alice", saved)
	if !nbt.Equal(saved, before) {
		t.Error("what was loaded is different")
	}
	if len(p.got) != 2 {
		t.Fatalf("%v", p.got)
	}
	if m, ok := p.got[0].(*out.RecipeSettings); !ok || m.Books != [4]out.BookState{{Filtering: true}, {}, {}, {Open: true}} {
		t.Errorf("%+v", p.got[0])
	}
	if m, ok := p.got[1].(*out.RecipeBook); !ok || !m.Reset || !slices.Equal(pages(m), []string{"minecraft:stick n", "minecraft:torch"}) {
		t.Errorf("%+v", p.got[1])
	}
	first := savedRecipes(s, p)
	want := nbt.NewCompound().
		Put("recipes", recipeNames("minecraft:gone", "minecraft:stick", "minecraft:torch", "my:gone")).
		Put("toBeDisplayed", recipeNames("minecraft:stick", "my:gone"))
	for _, name := range []string{"isGuiOpen", "isFilteringCraftable", "isFurnaceGuiOpen", "isFurnaceFilteringCraftable", "isBlastingFurnaceGuiOpen",
		"isBlastingFurnaceFilteringCraftable", "isSmokerGuiOpen", "isSmokerFilteringCraftable"} {
		want.PutBool(name, name == "isFilteringCraftable" || name == "isSmokerGuiOpen")
	}
	if !nbt.Equal(first, want) {
		t.Errorf("saved %v", first)
	}
	if savedRecipes(s, p) != first {
		t.Error("saved again without a change")
	}
	alone, nobody := nbt.NewCompound(), nbt.NewCompound()
	s.WriteBook(p.Entity, alone)
	s.WriteBook(&entity.Entity{ID: -1}, nobody)
	if !nbt.Equal(alone, nbt.NewCompound().Put("recipeBook", first)) || nobody.Len() != 0 {
		t.Errorf("alone %v, and %v of nobody", alone, nobody)
	}
	changes := map[string]func(){
		"learn":    func() { s.Learn(p.Entity, []key.Key{coal}) },
		"forget":   func() { s.Forget(p.Entity, []key.Key{torch}) },
		"seen":     func() { s.Seen(p.Player, in.RecipeSeen{Display: s.entry("stick").id}) },
		"settings": func() { s.Settings(p.Player, in.RecipeBook{Book: 2, Open: true}) },
	}
	for name, change := range changes {
		last := savedRecipes(s, p)
		content := last.Clone()
		change()
		if now := savedRecipes(s, p); now == last || nbt.Equal(now, last) || !nbt.Equal(last, content) {
			t.Errorf("%s: %v after %v", name, now, last)
		}
	}
	// The same player comes back.
	last := savedRecipes(s, p)
	s.Service.Leave(p.Player)
	p = s.join("Alice", nbt.NewCompound().Put("recipeBook", last))
	if again := savedRecipes(s, p); !nbt.Equal(again, last) {
		t.Errorf("%v instead of %v", again, last)
	}
}

func TestDamagedRecipeBook(t *testing.T) {
	for _, saved := range []*nbt.Compound{
		nil, nbt.NewCompound(), nbt.NewCompound().Put("recipeBook", "x"), nbt.NewCompound().Put("recipeBook", recipeNames("minecraft:stick")),
		nbt.NewCompound().Put("recipeBook", nbt.NewCompound().Put("recipes", "minecraft:stick").Put("toBeDisplayed", recipeNames("minecraft:stick"))),
		nbt.NewCompound().Put("recipeBook", nbt.NewCompound().Put("recipes", nbt.NewList(nbt.Int, int32(3)))),
	} {
		s := newScene(t, bookFiles, nil)
		p := s.join("Alice", saved)
		if got := taken[*out.RecipeBook](p); len(got) != 1 || !got[0].Reset || len(got[0].Added) != 0 {
			t.Errorf("%v: %+v", saved, got)
		}
		if s.Learn(p.Entity, []key.Key{stick}) != 1 {
			t.Errorf("%v: cannot learn", saved)
		}
	}
}

// A client hears only of those changes that concern what the player knows.
func TestChangedRecipes(t *testing.T) {
	s, p, _ := reading(t)
	s.Learn(p.Entity, []key.Key{stick, torch, plank, fix})
	s.turns(1, p)
	s.Seen(p.Player, in.RecipeSeen{Display: s.entry("stick").id})
	last := map[key.Key]int32{}
	news := func(about string, lost []key.Key, added ...string) {
		t.Helper()
		var ids, want []int32
		for _, name := range lost {
			want = append(want, last[name])
		}
		for _, e := range s.current().all {
			last[e.view.Name] = e.id
		}
		p.got = nil
		s.turns(1, p)
		var got []string
		for _, m := range p.got {
			switch m := m.(type) {
			case *out.RecipesLost:
				ids = append(ids, m.IDs...)
			case *out.RecipeBook:
				if got = append(got, pages(m)...); m.Reset {
					t.Errorf("%s: everything again", about)
				}
				for _, r := range m.Added {
					if r.ID != last[r.Recipe.Name] {
						t.Errorf("%s: %s is %d", about, r.Recipe.Name, r.ID)
					}
				}
			}
		}
		slices.Sort(ids)
		if slices.Sort(want); !slices.Equal(ids, want) || !slices.Equal(got, added) {
			t.Errorf("%s: lost %v, want %v, and got %v, want %v", about, ids, want, got, added)
		}
	}
	news("learned before", nil)
	s.RecipesChanged()
	news("the same recipes", nil)
	s.addRecipe("my:a", "coal", "stick")
	s.env.Recipes.Remove(coal)
	news("unknown ones", nil)

	for _, name := range []key.Key{fix, plank, torch} {
		s.env.Recipes.Remove(name)
	}
	s.Learn(p.Entity, []key.Key{"my:a"})
	s.env.Recipes.Remove("my:a")
	s.addRecipe("my:a", "coal", "torch")
	news("two are gone, and a new one has changed", []key.Key{plank, torch}, "my:a t n")
	if s.Knows(p.Entity, torch) || s.Forget(p.Entity, []key.Key{torch}) != 0 {
		t.Error("knows what does not exist")
	}
	gone := last[torch]
	s.addRecipe(torch, "coal", "torch")
	if !s.Knows(p.Entity, torch) {
		t.Error("a recipe that came back is forgotten")
	}
	s.Place(p.Player, in.Recipe{Display: gone}) // the client does not know yet
	news("one is back", nil, "minecraft:torch n")
	if last[torch] <= gone {
		t.Error("a number was used again")
	}

	s.env.Recipes.Remove(stick)
	s.addRecipe(stick, "coal", "stick")
	s.current()
	s.env.Recipes.Remove(stick)
	s.addRecipe(stick, "coal", "torch")
	news("changed twice", []key.Key{stick}, "minecraft:stick")

	s.Learn(p.Entity, []key.Key{coal})
	s.env.Recipes.Restore()
	s.RecipesChanged()
	s.Learn(p.Entity, []key.Key{coal})
	s.Forget(p.Entity, []key.Key{stick})
	news("as in the beginning", []key.Key{"my:a", stick, torch}, "minecraft:coal t n", "minecraft:plank n", "minecraft:torch n")
}

// inGrid returns how many items are in each place of the grid that is open.
func inGrid(p *person) (counts [4]int32) {
	for i := range counts {
		counts[i] = p.screen.Window().Slots[1+i].Get().Count
	}
	return counts
}

func belongings(p *person) map[registry.ID]int32 {
	n := map[registry.ID]int32{}
	for i := range p.inv.Len() {
		x := p.inv.Get(i)
		n[x.Item] += x.Count
	}
	for i := range 4 {
		x := p.screen.Window().Slots[1+i].Get()
		n[x.Item] += x.Count
	}
	delete(n, 0)
	return n
}

func TestPlace(t *testing.T) {
	type clicks []in.Recipe
	ids := map[key.Key]int32{coal: 0, fix: 1, plank: 2, stick: 3, torch: 4} // by name, from 0
	for _, c := range []struct {
		name     string
		clicks   clicks
		choosing func(s *scene, p *entities.Player, recipe *key.Key, all *bool) bool
		grid     [4]int32
		ghost    key.Key
	}{
		{name: "one", clicks: clicks{{Display: ids[stick]}}, grid: [4]int32{1, 0, 1}},
		{name: "one more", clicks: clicks{{Display: ids[stick]}, {Display: ids[stick]}}, grid: [4]int32{2, 0, 2}},
		{name: "all", clicks: clicks{{Display: ids[stick], All: true}}, grid: [4]int32{5, 0, 5}},
		{name: "lacking", clicks: clicks{{Display: ids[torch]}}, ghost: torch},
		{name: "the last ghost", clicks: clicks{{Display: ids[torch]}, {Display: ids[plank]}}, ghost: plank},
		{name: "a ghost that is gone", clicks: clicks{{Display: ids[torch]}, {Display: ids[stick]}}, grid: [4]int32{1, 0, 1}},
		{name: "a ghost in place of items", clicks: clicks{{Display: ids[stick]}, {Display: ids[torch]}}, ghost: torch},
		{name: "furnace", clicks: clicks{{Display: ids[coal]}}},
		{name: "special", clicks: clicks{{Display: ids[fix]}}},
		{name: "no such recipe", clicks: clicks{{Display: 99}, {Display: -1}}},
		{name: "another window", clicks: clicks{{Container: 3, Display: ids[stick]}}},
		{name: "refused", clicks: clicks{{Display: ids[stick]}},
			choosing: func(*scene, *entities.Player, *key.Key, *bool) bool { return false }},
		{name: "changed", clicks: clicks{{Display: ids[torch]}}, grid: [4]int32{5, 0, 5},
			choosing: func(_ *scene, _ *entities.Player, recipe *key.Key, all *bool) bool {
				*recipe, *all = stick, true
				return true
			}},
		{name: "changed to nothing", clicks: clicks{{Display: ids[torch]}},
			choosing: func(_ *scene, _ *entities.Player, recipe *key.Key, all *bool) bool {
				*recipe = "my:unknown"
				return true
			}},
		{name: "changed to an unknown one", clicks: clicks{{Display: ids[torch]}}, grid: [4]int32{1, 0, 1},
			choosing: func(s *scene, p *entities.Player, recipe *key.Key, all *bool) bool {
				s.Forget(p.Entity, []key.Key{stick})
				*recipe = stick
				return true
			}},
		{name: "kicked", clicks: clicks{{Display: ids[stick]}, {Display: ids[torch]}},
			choosing: func(s *scene, p *entities.Player, _ *key.Key, _ *bool) bool { s.Service.Leave(p); return true }},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, p, l := reading(t)
			s.Learn(p.Entity, s.Recipes())
			s.turns(1, p)
			p.got = nil
			p.inv.Set(12, s.item("oak_planks", 10))
			before := belongings(p)
			if c.choosing != nil {
				l.choosing = func(p *entities.Player, recipe *key.Key, all *bool) bool { return c.choosing(s, p, recipe, all) }
			}
			for _, m := range c.clicks {
				s.Place(p.Player, m)
			}
			s.turns(2, p)
			if got := inGrid(p); got != c.grid {
				t.Errorf("grid %v, want %v", got, c.grid)
			}
			if after := belongings(p); !reflect.DeepEqual(before, after) {
				t.Errorf("%v became %v", before, after)
			}
			var ghosts []key.Key
			for _, m := range taken[*out.GhostRecipe](p) {
				ghosts = append(ghosts, m.Recipe.Name)
			}
			if c.ghost == "" && len(ghosts) > 0 || c.ghost != "" && !slices.Equal(ghosts, []key.Key{c.ghost}) {
				t.Errorf("ghosts %v, want %q", ghosts, c.ghost)
			}
		})
	}
}

// A click only does something in a window that the recipe is for.
func TestPlaceInWindows(t *testing.T) {
	for _, c := range []struct {
		window string
		recipe key.Key
		want   []int32 // in the places where items go
	}{
		{"own", "my:wide", []int32{0, 0, 0, 0}}, {"own", stick, []int32{10, 0, 10, 0}}, {"own", coal, []int32{0, 0, 0, 0}},
		{"table", "my:wide", []int32{6, 6, 6, 0}}, {"table", stick, []int32{10, 0, 0, 10}}, {"table", coal, []int32{0, 0, 0, 0}},
		{"furnace", "my:wide", []int32{0}}, {"furnace", stick, []int32{0}}, {"furnace", coal, []int32{20}},
	} {
		s, p, _ := reading(t)
		wood := recipe.Choice{Items: recipe.Ingredient{s.item("oak_planks", 1).Item}}
		if err := s.env.Recipes.AddCrafting("my:wide", 3, []recipe.Choice{wood, wood, wood}, s.item("egg", 1)); err != nil {
			t.Fatal(err)
		}
		s.RecipesChanged()
		s.Learn(p.Entity, s.Recipes())
		first := 1
		switch c.window {
		case "table":
			p.screen.Open(p.screen.CraftingTable(container.Station{}), text.Plain("x"))
		case "furnace":
			first = 0
			p.screen.Open(p.screen.Furnace(container.Station{}, container.NewFurnace(s.env.Recipes, recipe.Furnace)), text.Plain("x"))
		}
		p.inv.Set(5, s.item("oak_planks", 20))
		w := p.screen.Window()
		s.Place(p.Player, in.Recipe{Container: w.ID(), Display: s.current().byName[c.recipe].id, All: true})
		sum := p.inv.Get(5).Count
		for i, want := range c.want {
			got := w.Slots[first+i].Get().Count
			if sum += got; got != want {
				t.Errorf("%s in %s: %d in place %d, want %d", c.recipe, c.window, got, i, want)
			}
		}
		if sum != 20 {
			t.Errorf("%s in %s: 20 became %d", c.recipe, c.window, sum)
		}
		if s.turns(1, p); len(taken[*out.GhostRecipe](p)) != 0 {
			t.Errorf("%s in %s: a ghost", c.recipe, c.window)
		}
	}
}

// Nothing happens in a window that is closed by now.
func TestPlaceAndClose(t *testing.T) {
	s, p, l := reading(t)
	s.Learn(p.Entity, []key.Key{stick, torch})
	s.turns(1, p)
	p.inv.Set(5, s.item("oak_planks", 20))
	open := func() int32 {
		p.screen.Open(p.screen.CraftingTable(container.Station{}), text.Plain("x"))
		return p.screen.Window().ID()
	}
	s.Place(p.Player, in.Recipe{Container: open(), Display: s.entry("torch").id})
	p.screen.Close(container.ByPlugin)
	if s.turns(1, p); len(taken[*out.GhostRecipe](p)) != 0 {
		t.Error("a ghost")
	}
	l.choosing = func(*entities.Player, *key.Key, *bool) bool { p.screen.Close(container.ByPlugin); return true }
	s.Place(p.Player, in.Recipe{Container: open(), Display: s.entry("stick").id})
	if got := p.inv.Get(5).Count; got != 20 || inGrid(p) != [4]int32{} {
		t.Errorf("%d left, grid %v", got, inGrid(p))
	}
}

func TestPlaceUnlearned(t *testing.T) {
	s, p, l := reading(t)
	l.choosing = func(*entities.Player, *key.Key, *bool) bool { t.Error("asked"); return true }
	p.inv.Set(0, s.item("oak_planks", 10))
	s.Place(p.Player, in.Recipe{Display: s.entry("stick").id})
	if got := inGrid(p); got != [4]int32{} {
		t.Error(got)
	}
}

// Every click is answered at once, up to a limit in each tick. Of those above it the last one is answered at its end.
func TestManyClicks(t *testing.T) {
	s, p, l := reading(t)
	s.Learn(p.Entity, []key.Key{stick, torch, plank})
	s.turns(1, p)
	var asked []key.Key
	l.choosing = func(_ *entities.Player, recipe *key.Key, _ *bool) bool { asked = append(asked, *recipe); return true }
	click := func(names ...string) {
		for _, name := range names {
			s.Place(p.Player, in.Recipe{Display: s.entry(key.Key(name)).id})
		}
	}
	expect := func(about string, want ...key.Key) {
		t.Helper()
		if !slices.Equal(asked, want) {
			t.Errorf("%s: %v were chosen, want %v", about, asked, want)
		}
		asked = nil
	}
	click("torch")
	expect("one click", torch)
	click("plank", "stick")
	expect("others in the same tick", plank, stick)
	p.got = nil
	s.turns(1, p)
	expect("the end of the tick")
	if got := taken[*out.GhostRecipe](p); len(got) != 1 || got[0].Recipe.Name != stick {
		t.Errorf("ghosts %+v", got)
	}
	click(slices.Repeat([]string{"plank"}, mostClicks)...)
	expect("as many as possible", slices.Repeat([]key.Key{plank}, mostClicks)...)
	for range 3 {
		click("torch", "stick")
		expect("and more")
		s.turns(1, p)
		expect("the end of that tick", stick)
		click(slices.Repeat([]string{"plank"}, mostClicks-1)...)
		expect("the last one counts for the next tick", slices.Repeat([]key.Key{plank}, mostClicks-1)...)
	}
	s.turns(1, p)
	asked = nil
	s.turns(1, p)
	expect("a tick without a click")
	click("stick")
	expect("a click after a pause", stick)
	s.turns(1, p)
	expect("a tick without a second click")

	click(slices.Repeat([]string{"stick"}, mostClicks+1)...)
	p.Health, asked = 0, nil
	s.turns(1, p)
	expect("somebody who died meanwhile")

	p.Health = 20
	s.turns(1, p)
	click(slices.Repeat([]string{"stick"}, mostClicks+1)...)
	l.choosing = func(p *entities.Player, _ *key.Key, _ *bool) bool { s.Service.Leave(p); return true }
	l.discovering = func(*entities.Player, key.Key, *bool) bool { t.Error("asked about somebody who left"); return true }
	s.players[p.ID].made([]key.Key{coal})
	s.turns(1, p)
}

func TestUsedRecipesAreLearned(t *testing.T) {
	s, p, l := reading(t)
	st, asked := s.players[p.ID], 0
	l.discovering = func(_ *entities.Player, recipe key.Key, _ *bool) bool { asked++; return recipe != torch }
	p.inv.Set(0, s.item("oak_planks", 64))
	for i := range 2 {
		p.screen.Window().Slots[1+2*i].Inv.Set(2*i, s.item("oak_planks", 20))
	}
	p.screen.Click(in.Click{Slot: 0, Mode: in.ClickMode(inventory.QuickMove)})
	for range 3 {
		s.hooks(st).Cooked([]key.Key{torch, "my:unknown"})
	}
	if s.Knows(p.Entity, stick) || asked != 0 {
		t.Error("learned in the middle of a click")
	}
	if want := []key.Key{stick, torch}; !slices.Equal(st.learned.used, want) {
		t.Errorf("%v are kept until the end of the tick, want %v", st.learned.used, want)
	}
	s.turns(3, p)
	if !s.Knows(p.Entity, stick) || s.Knows(p.Entity, torch) || asked != 2 {
		t.Errorf("asked %d times", asked)
	}
	if got := taken[*out.RecipeBook](p); len(got) != 1 || !slices.Equal(pages(got[0]), []string{"minecraft:stick t n"}) {
		t.Errorf("%+v", got)
	}
	// Somebody who leaves in the middle hears nothing more.
	s.Learn(p.Entity, []key.Key{plank})
	l.discovering = func(p *entities.Player, _ key.Key, _ *bool) bool { s.Service.Leave(p); return true }
	s.RecipesChanged()
	s.addRecipe("my:a", "coal", "stick")
	st.made([]key.Key{coal, torch})
	if s.turns(1, p); len(p.got) != 0 {
		t.Errorf("told %v", p.got)
	}
}

// Somebody who is thrown out for what it learns hears nothing of what it has earned meanwhile.
func TestLeavingWhileLearning(t *testing.T) {
	l, files := &librarian{}, maps.Clone(bookFiles)
	files["data/a/advancement/a.json"] = goal(drawn, "x")
	s := newScene(t, files, func(e *Env) { e.Listener = l })
	p := s.join("Alice", nil)
	s.turns(1, p)
	l.discovering = func(q *entities.Player, _ key.Key, _ *bool) bool {
		s.Grant(q.Entity, "a:a", "", true)
		s.Service.Leave(q)
		return true
	}
	s.players[p.ID].made([]key.Key{stick})
	p.got = nil
	if s.turns(1, p); len(p.got) != 0 {
		t.Errorf("told %v", p.got)
	}
}

// Somebody who leaves in the middle must not have an advancement for ever whose recipe it never got.
func TestEarningWhileLearning(t *testing.T) {
	files := maps.Clone(bookFiles)
	files["data/a/advancement/a.json"] = goal(`,"rewards":{"experience":1,"recipes":["stick"]}`, "x")
	for _, c := range []struct{ leaves, refuses bool }{{true, false}, {false, false}, {false, true}} {
		l := &librarian{}
		s := newScene(t, files, func(e *Env) { e.Listener = l })
		p := s.join("Alice", nil)
		saved := nbt.NewCompound()
		l.discovering = func(q *entities.Player, _ key.Key, _ *bool) bool {
			s.Grant(q.Entity, "a:a", "", true)
			if s.Write(q, saved); c.leaves {
				s.Service.Leave(q)
			}
			return !c.refuses
		}
		s.Learn(p.Entity, []key.Key{stick})
		l.discovering = nil
		if !c.leaves {
			if s.turns(1, p); !s.Has(p.Entity, "a:a", "") || s.Knows(p.Entity, stick) == c.refuses || p.XP.Total != 1 {
				t.Errorf("%+v: earned %v, learned %v, %d points", c, s.Has(p.Entity, "a:a", ""), s.Knows(p.Entity, stick), p.XP.Total)
			}
			s.Service.Leave(p.Player)
		}
		p = s.join("Alice", saved)
		if s.Has(p.Entity, "a:a", "") || s.Knows(p.Entity, stick) {
			t.Errorf("%+v: the save in the middle has the advancement: %v, the recipe: %v", c, s.Has(p.Entity, "a:a", ""), s.Knows(p.Entity, stick))
		}
	}
}

// What a listener grants while it is asked about a recipe is paid before the player can leave.
func TestPaidAfterLearning(t *testing.T) {
	files := maps.Clone(bookFiles)
	files["data/a/advancement/a.json"] = goal(`,"rewards":{"experience":1}`, "x")
	for name, learn := range map[string]func(*scene, *person){
		"learn": func(s *scene, p *person) { s.Learn(p.Entity, []key.Key{stick}) },
		"turn":  func(s *scene, p *person) { s.players[p.ID].made([]key.Key{stick}); s.turns(1, p) },
		"forget": func(s *scene, p *person) {
			s.players[p.ID].made([]key.Key{stick})
			s.Forget(p.Entity, []key.Key{torch})
		},
	} {
		l := &librarian{}
		s := newScene(t, files, func(e *Env) { e.Listener = l })
		p := s.join("Alice", nil)
		l.discovering = func(q *entities.Player, _ key.Key, _ *bool) bool { return s.Grant(q.Entity, "a:a", "", true) }
		learn(s, p)
		points, saved := p.XP.Total, nbt.NewCompound()
		s.Write(p.Player, saved)
		s.Service.Leave(p.Player)
		if p = s.join("Alice", saved); points != 1 || !s.Has(p.Entity, "a:a", "") || !s.Knows(p.Entity, stick) {
			t.Errorf("%s: %d points, the save has the advancement: %v, the recipe: %v", name, points, s.Has(p.Entity, "a:a", ""), s.Knows(p.Entity, stick))
		}
	}
}

func TestSettingsAndSeen(t *testing.T) {
	s, p, l := reading(t)
	s.Learn(p.Entity, []key.Key{stick, torch})
	s.turns(1, p)
	p.got = nil
	for _, m := range []in.RecipeBook{{Book: 3, Open: true}, {Book: 0, Open: true, Filtering: true}, {Book: 3, Filtering: true}, {Book: 4, Open: true}} {
		s.Settings(p.Player, m)
	}
	if want := []in.RecipeBook{{Book: 3, Open: true}, {Book: 0, Open: true, Filtering: true}, {Book: 3, Filtering: true}}; !slices.Equal(l.configured, want) {
		t.Errorf("%+v", l.configured)
	}
	for _, id := range []int32{s.entry("stick").id, s.entry("coal").id, 99, -1} {
		s.Seen(p.Player, in.RecipeSeen{Display: id})
	}
	if len(p.got) != 0 {
		t.Errorf("answered %v", p.got)
	}
	saved := savedRecipes(s, p)
	s.Service.Leave(p.Player)
	s.Settings(p.Player, in.RecipeBook{Open: true})
	s.Seen(p.Player, in.RecipeSeen{})
	s.Place(p.Player, in.Recipe{})
	p = s.join("Alice", nbt.NewCompound().Put("recipeBook", saved))
	if m := p.got[0].(*out.RecipeSettings); m.Books != [4]out.BookState{{Open: true, Filtering: true}, {}, {}, {Filtering: true}} {
		t.Errorf("%+v", m)
	}
	if m := p.got[1].(*out.RecipeBook); !slices.Equal(pages(m), []string{"minecraft:stick", "minecraft:torch n"}) {
		t.Errorf("%v", pages(m))
	}
}

// After a reload clients get the whole book again, in the tick after it and without anything popping up.
func TestBookAfterNewData(t *testing.T) {
	s := newScene(t, bookFiles, nil)
	p := s.join("Alice", nil)
	s.Learn(p.Entity, []key.Key{stick, torch})
	s.Settings(p.Player, in.RecipeBook{Open: true})
	s.turns(1, p)
	take := s.Prepare(s.env.Items, s.env.Loot)
	p.got = nil
	take()
	s.turns(1, p)
	if len(p.got) != 3 { // the advancements come last
		t.Fatalf("told %+v", p.got)
	}
	if m, ok := p.got[0].(*out.RecipeSettings); !ok || !m.Books[0].Open {
		t.Errorf("the state of the books: %+v", p.got[0])
	}
	if m, ok := p.got[1].(*out.RecipeBook); !ok || !m.Reset || len(m.Added) != 2 || m.Added[0].Toast {
		t.Errorf("the book: %+v", p.got[1])
	}
	p.got = nil
	if s.turns(2, p); len(p.got) != 0 {
		t.Errorf("told again: %+v", p.got)
	}
}

func TestLearnBeforeJoining(t *testing.T) {
	s := newScene(t, bookFiles, nil)
	p := &person{inv: inventory.New(s.env.Items, inventory.PlayerSize)}
	p.Player = s.beings.NewPlayer([16]byte{1}, "Alice", p.inv, entities.Survival)
	s.Load(p.Player, nil)
	if s.Learn(p.Entity, []key.Key{stick, torch}) != 2 || s.Forget(p.Entity, []key.Key{torch}) != 1 {
		t.Error("cannot learn")
	}
	s.Place(p.Player, in.Recipe{Display: s.entry("stick").id})
	p.Player.Client = p
	p.screen = container.NewScreen(s.env.Recipes, p, p.inv, nil)
	s.beings.Join(p.Player, entities.Place{Level: s.level})
	s.Join(p.Player, p.screen)
	if m, ok := p.got[1].(*out.RecipeBook); !ok || !slices.Equal(pages(m), []string{"minecraft:stick n"}) {
		t.Errorf("%+v", p.got)
	}
	s.turns(1, p)
	if got := taken[*out.RecipeBook](p); len(got) != 1 {
		t.Errorf("%d books", len(got))
	}
}

func TestShowRecipesWithoutChanges(t *testing.T) {
	s, p, _ := reading(t)
	st := s.players[p.ID]
	if n := testing.AllocsPerRun(100, func() { s.showRecipes(st) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

// Somebody learns every recipe of a version, and then crafts with a click in the book what only a player who knows it may craft.
func TestPackRecipeBook(t *testing.T) {
	counts := map[string]int{"1.21.11": 1458, "26.1.2": 1491, "26.2": 1561, "26.3": 1739, "26.4.1": 1791}
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		inspect := inspector(t, d)
		s := sceneOf(t, d, nil)
		s.rules["minecraft:limited_crafting"] = 1
		p := s.join("Alice", nil)
		open := p.screen.CraftingTable(container.Station{})
		for i := range 4 {
			open.Slots[1+i%2+3*(i/2)].Inv.Set(i%2+3*(i/2), s.item("oak_planks", 1))
		}
		if x := open.Slots[0].Get(); !x.Empty() {
			t.Errorf("made %v without knowing how", x)
		}
		all := s.Recipes()
		known := s.Learn(p.Entity, all)
		if (known == len(all)) != (d.Version.Protocol >= 777) || len(s.warned) != 0 {
			t.Errorf("learned %d of %d, warned %v", known, len(all), s.warned)
		}
		s.turns(1, p)
		var book []out.BookRecipe
		for _, m := range p.got {
			inspect(m)
			if m, ok := m.(*out.RecipeBook); ok {
				book = append(book, m.Added...)
			}
		}
		if want := counts[d.Version.Name]; len(book) != want || want == known != (d.Version.Protocol < 777) {
			t.Errorf("%d recipes in the book, %d learned, want %d", len(book), known, want)
		}
		p.got = nil
		p.inv.Set(3, s.item("birch_planks", 7))
		at := slices.IndexFunc(book, func(r out.BookRecipe) bool { return r.Recipe.Name == "minecraft:crafting_table" })
		s.Place(p.Player, in.Recipe{Display: book[at].ID, All: true})
		if got := inGrid(p); got != [4]int32{1, 1, 1, 1} || p.inv.Get(3).Count != 3 {
			t.Errorf("grid %v, %d left", got, p.inv.Get(3).Count)
		}
		p.screen.Click(in.Click{Slot: 0})
		if x := p.screen.Window().Carried; !item.Equal(x, s.item("crafting_table", 1)) {
			t.Errorf("made %v", x)
		}
		s.Place(p.Player, in.Recipe{Display: book[at].ID})
		s.turns(1, p)
		ghosts := taken[*out.GhostRecipe](p)
		if len(ghosts) != 1 {
			t.Fatalf("%d ghosts", len(ghosts))
		}
		inspect(ghosts[0])
		if s.Forget(p.Entity, all) != known {
			t.Error("cannot forget everything")
		}
		s.turns(1, p)
		if lost := taken[*out.RecipesLost](p); len(lost) != 1 || len(lost[0].IDs) != len(book) {
			t.Errorf("lost %v", lost)
		}
	})
}
