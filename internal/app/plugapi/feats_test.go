package plugapi

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/progress"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// withProgress gives the rig advancements and recipe books, of which it has none of its own.
func (r *rig) withProgress() {
	r.api.game.Progress = progress.New(progress.Env{
		Items: r.items, Recipes: r.book, Loot: loot.New(r.book), Entities: func() *entities.Entities { return r.entities }, Listener: r.api.Feats(),
		Rule: func(*tick.Level, key.Key) int32 { return 1 }, Rand: rand.New(rand.NewPCG(1, 2)), Say: func(x text.Text) { r.stats = append(r.stats, "said") },
		Give: func(*entities.Player, item.Stack) {}, Warn: func(err error) { r.Error(err) },
	})
}

const quest = `{"criteria":{"a":{"trigger":"minecraft:impossible"},"b":{"trigger":"minecraft:impossible"}},"requirements":[["a"],["b"]],
	"display":{"icon":{"id":"minecraft:stone"},"title":"Quest","description":"Do it","frame":"goal"}}`

func TestAdvancementsOfPlugins(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	core := r.api.Core()
	_, err := core.AdvancementList()
	r.wantErr("without advancements", err, ErrUnsupported)
	r.withProgress()
	person := r.people[r.sessions.ByName("Steve").Body().ID]
	r.do(func() {
		s := r.api.game.Progress
		body := r.sessions.ByName("Steve").Body().Logic.(*entities.Player)
		s.Load(body, nil)
		s.Join(body, person.screen)
		if err := core.AdvancementAdd([]AdvancementFile{{Key: "p:quest", Json: quest}, {Key: "p:next", Json: `{"parent":"p:quest","criteria":{"x":{"trigger":"minecraft:impossible"}}}`}}); err != nil {
			t.Fatal(err)
		}
		r.wantErr("a broken file", core.AdvancementAdd([]AdvancementFile{{Key: "p:bad", Json: "{"}}), ErrArgument)
		info, err := core.AdvancementGet("p:quest")
		if err != nil || info == nil || !slices.Equal(info.Criteria, []string{"a", "b"}) || len(info.Needs) != 2 || !slices.Equal(info.Children, []string{"p:next"}) ||
			info.Look == nil || info.Look.Frame != 2 || !info.Look.Toast || !info.Look.Announced || info.Look.Title != text.Plain("Quest") {
			t.Fatalf("%+v, %v", info, err)
		}
		if none, err := core.AdvancementGet("p:none"); none != nil || err != nil {
			t.Errorf("%+v, %v", none, err)
		}
		var heard []string
		r.host.On(event.KindAdvancementGrant, func(e event.Event) {
			x := e.(*event.AdvancementGrant)
			heard, x.Cancelled = append(heard, x.Criterion), len(heard) == 0
		})
		r.host.On(event.KindAdvancementDone, func(e event.Event) {
			x := e.(*event.AdvancementDone)
			heard, x.Message = append(heard, x.Advancement), nil
		})
		award := func(criterion string, on, want bool) {
			t.Helper()
			if got, err := core.PlayerAward(c.id, "p:quest", criterion, on); got != want || err != nil {
				t.Errorf("%s %v: %v, %v", criterion, on, got, err)
			}
		}
		award("a", true, false)
		award("a", true, true)
		award("a", true, false)
		award("c", true, false)
		award("", true, false)
		if now, err := core.PlayerProgress(c.id, "p:quest"); err != nil || now.Done || now.At[0] == 0 || now.At[1] != 0 {
			t.Errorf("%+v, %v", now, err)
		}
		award("b", true, true)
		if want := []string{"a", "a", "b", "p:quest"}; !slices.Equal(heard, want) || len(r.stats) > 0 {
			t.Errorf("heard %v and said %v, want %v", heard, r.stats, want)
		}
		award("b", false, true)
		if now, _ := core.PlayerProgress(c.id, "p:quest"); now.Done {
			t.Error("still done")
		}
		_, err = core.PlayerProgress(c.id, "p:none")
		r.wantErr("no advancement", err, ErrArgument)
		_, err = core.PlayerAward(999, "p:quest", "a", true)
		r.wantErr("nobody", err, ErrGone)
		if gone, err := core.AdvancementRemove("p:next"); !gone || err != nil {
			t.Errorf("removed: %v, %v", gone, err)
		}
	})
}

func TestRecipeBooksOfPlugins(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.withProgress()
	core := r.api.Core()
	person := r.people[r.sessions.ByName("Steve").Body().ID]
	r.do(func() {
		s := r.api.game.Progress
		body := r.sessions.ByName("Steve").Body().Logic.(*entities.Player)
		s.Load(body, nil)
		s.Join(body, person.screen)
		for _, name := range []string{"p:a", "p:b"} {
			stone := nbt.NewList(nbt.String, "minecraft:stone")
			form := nbt.NewCompound().Put("type", "minecraft:crafting_shapeless").Put("group", "stones").Put("category", "building").
				Put("ingredients", nbt.NewList(nbt.ListKind, stone)).Put("result", r.items.Encode(r.stones(2)))
			if err := core.RecipeAdd(name, form); err != nil {
				t.Fatal(err)
			}
		}
		s.RecipesChanged()
		all := words(s.Recipes())
		refuse := true
		r.host.On(event.KindRecipeDiscover, func(e event.Event) { e.(*event.RecipeDiscover).Cancelled = refuse })
		if n, err := core.PlayerLearn(c.id, all, true); n != 0 || err != nil {
			t.Errorf("learned %d, %v", n, err)
		}
		refuse = false
		if n, _ := core.PlayerLearn(c.id, append(all, "p:none"), true); int(n) != len(all) {
			t.Errorf("learned %d of %d", n, len(all))
		}
		if known, _ := core.PlayerRecipes(c.id); !slices.Equal(known, all) {
			t.Errorf("knows %v, want %v", known, all)
		}
		c.forget()
		s.Turn(body, 1)
		if m := last[*out.RecipeBook](c); len(m.Added) != len(all) || m.Added[0].Group == 0 || m.Added[0].Recipe.Category != "crafting_building_blocks" {
			t.Errorf("the client learns %+v", m)
		}
		if n, _ := core.PlayerLearn(c.id, all[:1], false); n != 1 {
			t.Errorf("forgot %d", n)
		}
		if knows, _ := core.PlayerKnows(c.id, all[0]); knows {
			t.Error("still known")
		}
		var heard event.RecipeSettings
		r.host.On(event.KindRecipeSettings, func(e event.Event) { heard = *e.(*event.RecipeSettings) })
		s.Settings(body, in.RecipeBook{Book: 1, Open: true})
		if heard.P != c.id || heard.Book != 1 || !heard.Open || heard.Filtering {
			t.Errorf("heard %+v", heard)
		}
	})
}
