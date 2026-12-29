package progress

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// mirror is a client that remembers what it was told and takes nothing for granted.
type mirror struct {
	viewer
	recipes map[int32]key.Key
}

func (c *mirror) hear(list []out.Message) {
	for _, m := range list {
		switch m := m.(type) {
		case *out.Advancements:
			c.viewer.Send(m)
		case *out.RecipeBook:
			if m.Reset {
				c.recipes = map[int32]key.Key{}
			}
			for _, r := range m.Added {
				if _, twice := c.recipes[r.ID]; twice {
					c.t.Errorf("recipe %d came twice", r.ID)
				}
				c.recipes[r.ID] = r.Recipe.Name
			}
		case *out.RecipesLost:
			for _, id := range m.IDs {
				if _, known := c.recipes[id]; !known {
					c.t.Errorf("recipe %d was not known", id)
				}
				delete(c.recipes, id)
			}
		}
	}
}

// meddler is a listener that does something else in the middle, and refuses at times.
type meddler struct {
	rnd *rand.Rand
	do  func()
}

func (x *meddler) answer() bool {
	if x.rnd.IntN(6) == 0 {
		x.do()
	}
	return x.rnd.IntN(8) > 0
}

func (x *meddler) Granting(*entities.Player, key.Key, string) bool   { return x.answer() }
func (x *meddler) Done(*entities.Player, key.Key, **text.Text)       { x.answer() }
func (x *meddler) Revoking(*entities.Player, key.Key, string) bool   { return x.answer() }
func (x *meddler) Undone(*entities.Player, key.Key)                  { x.answer() }
func (x *meddler) Discovering(*entities.Player, key.Key, *bool) bool { return x.answer() }
func (x *meddler) Configured(*entities.Player, uint8, bool, bool)    { x.answer() }
func (x *meddler) Carrying(*entities.Player, int, item.Stack, item.Stack) bool {
	return x.answer()
}
func (x *meddler) Choosing(_ *entities.Player, _ *key.Key, all *bool) bool {
	*all = !*all
	return x.answer()
}

// randomFiles are advancements that lead to recipes, and recipes that lead to advancements.
func randomFiles(rnd *rand.Rand) map[string]string {
	recipes := []string{"stick", "torch", "coal", "plank", "fix"}
	files := maps.Clone(bookFiles)
	for i := range 14 {
		var list []string
		for c := range 1 + rnd.IntN(3) {
			r := recipes[rnd.IntN(len(recipes))]
			list = append(list, fmt.Sprintf(`"c%d":{"trigger":%s}`, c, []string{
				`"tick"`, `"impossible"`, `"inventory_changed","conditions":{"items":[{"items":"stick"}]}`, `"recipe_crafted","conditions":{"recipe_id":"` + r + `"}`,
				`"recipe_unlocked","conditions":{"recipe":"` + r + `"}`, `"recipe_unlocked","conditions":{"recipe":"` + r + `"}`,
			}[rnd.IntN(6)]))
		}
		doc := `{"criteria":{` + strings.Join(list, ",") + `}`
		if i > 2 {
			doc += fmt.Sprintf(`,"parent":"a:a%02d"`, rnd.IntN(i))
		}
		if rnd.IntN(4) > 0 {
			doc += fmt.Sprintf(`,"display":{"title":"t","description":"d","icon":"stone","hidden":%t}`, rnd.IntN(4) == 0)
		}
		files[fmt.Sprintf("data/a/advancement/a%02d.json", i)] = doc + fmt.Sprintf(`,"rewards":{"experience":1,"recipes":[%q]}}`, recipes[rnd.IntN(len(recipes))])
	}
	return files
}

// Whatever players and plugins do, also in the middle of something, the client knows what the server knows.
func TestRandomPlay(t *testing.T) {
	for seed := range uint64(60) {
		rnd := rand.New(rand.NewPCG(seed, 1))
		x := &meddler{rnd: rnd}
		s := newScene(t, randomFiles(rnd), func(e *Env) { e.Listener = x })
		if len(s.warned) > 0 {
			t.Fatal(s.warned)
		}
		s.keeps = 4
		some := func(list []key.Key) key.Key { return list[rnd.IntN(len(list))] }
		rest := func(list []key.Key) []key.Key { return list[min(rnd.IntN(3), len(list)):] }
		p, client, depth := s.join("Alice", nil), &mirror{viewer: viewer{t: t}}, 0
		var saved *nbt.Compound // of somebody who has left
		x.do = func() {
			if depth > 3 || saved != nil {
				return
			}
			depth++
			defer func() { depth-- }()
			switch rnd.IntN(17) {
			case 0, 1:
				p.inv.Set(rnd.IntN(9), s.stack([]string{"oak_planks", "stick", "coal"}[rnd.IntN(3)], 1+rnd.Int32N(5)))
			case 2, 3:
				s.Place(p.Player, in.Recipe{Container: p.screen.Window().ID(), Display: rnd.Int32N(s.recipes.next + 1), All: rnd.IntN(2) == 0})
			case 4, 5:
				p.screen.Click(in.Click{Container: p.screen.Window().ID(), Mode: in.QuickMove})
			case 6:
				s.Grant(p.Entity, some(s.Advancements()), "", rnd.IntN(2) == 0)
			case 7:
				s.Revoke(p.Entity, some(s.Advancements()), "")
			case 8:
				s.Learn(p.Entity, rest(s.Recipes()))
			case 9:
				s.Forget(p.Entity, rest(s.Recipes()))
			case 10:
				name := some([]key.Key{coal, plank, stick, torch})
				s.env.Recipes.Remove(name)
				switch s.RecipesChanged(); rnd.IntN(4) {
				case 0, 1:
					s.addRecipe(name, "coal", []key.Key{"stick", "torch"}[rnd.IntN(2)])
				case 2:
					s.env.Recipes.Restore()
				}
			case 11:
				s.rules["minecraft:limited_crafting"] = rnd.Int32N(2)
			case 12:
				if rnd.IntN(2) == 0 {
					p.screen.Close(container.ByPlayer)
				} else {
					p.screen.Open(p.screen.CraftingTable(container.Station{}), text.Text{})
				}
			case 13:
				p.screen.Close(container.Disconnected)
				saved = s.leave(p)
			case 14, 15:
				more := []string{"", drawn, `,"parent":"` + string(some(s.Advancements())) + `"` + drawn}[rnd.IntN(3)]
				name := key.Key(fmt.Sprintf("p:%d", rnd.IntN(9)))
				if err := s.Add(map[key.Key][]byte{name: []byte(goal(more, "x", "y z"[:1+rnd.IntN(3)]))}); err == nil {
					s.Grant(p.Entity, name, "x", true)
				}
			case 16:
				s.Remove(key.Key(fmt.Sprintf("p:%d", rnd.IntN(9))))
			}
		}
		for range 150 {
			for range rnd.IntN(4) {
				x.do()
			}
			s.turns(1, p)
			if saved != nil {
				client.hear(p.got)
				p, saved = s.join("Alice", saved), nil
				s.turns(1, p)
			}
			if client.hear(p.got); saved != nil {
				continue
			}
			p.got = nil
			s.sound(p)
			s.agrees(p, client)
			if t.Failed() {
				t.Fatalf("seed %d", seed)
			}
		}
	}
}

// agrees compares what the client knows with the state of a player.
func (s *scene) agrees(p *person, c *mirror) {
	s.t.Helper()
	st, want := s.players[p.ID], map[int32]key.Key{}
	for _, e := range s.current().all {
		if _, known := st.learned.known[e.view.Name]; known && e.shown {
			want[e.id] = e.view.Name
		}
	}
	if !maps.Equal(c.recipes, want) {
		s.t.Errorf("the client knows the recipes %v, want %v", c.recipes, want)
	}
	seen := st.visible(s.tree.all[:0])
	for i := 0; i < len(s.tree.all); i = s.tree.all[i].end {
		seen = append(seen, st.visible(s.tree.all[i:s.tree.all[i].end])...)
	}
	for _, a := range s.tree.all {
		if known := c.known[a.Name] != nil; known != seen[a.index] {
			s.t.Errorf("%s: the client knows it: %v", a.Name, known)
		}
		for i, x := range c.progress[a.Name] {
			if x.At != st.met[a.first+i] {
				s.t.Errorf("%s: the client knows %+v", a.Name, x)
			}
		}
	}
	if slices.ContainsFunc(p.inv.All(), func(x item.Stack) bool { return x.Count < 0 }) {
		s.t.Error("an impossible stack")
	}
}
