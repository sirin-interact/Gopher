package progress

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

// inspector returns a function that encodes messages for a version and has them read by the layouts of the bots.
func inspector(t testing.TB, d *registry.Data) func(out.Message) {
	t.Helper()
	c, err := codec.New(codec.Config{Table: codec.NewTable(), Data: d, Packets: d.Packets})
	if err != nil {
		t.Fatal(err)
	}
	v, err := layout.Bind(d)
	if err != nil {
		t.Fatal(err)
	}
	r := v.NewReader()
	for name, reg := range d.Reg {
		if reg.Synced {
			r.Learn(name, len(reg.Keys))
		}
	}
	return func(m out.Message) {
		t.Helper()
		b, err := c.Append(nil, m)
		if err != nil {
			t.Errorf("%T: %v", m, err)
		}
		for p := range wire.Packets(b) {
			if _, err := r.Check(layout.Play, p); err != nil {
				t.Errorf("%T: %v", m, err)
			}
		}
	}
}

// told writes down what the client of a player heard of this package since the last call.
func told(p *person) (lines []string) {
	for _, m := range p.got {
		switch m := m.(type) {
		case *out.Advancements:
			lines = append(lines, short(m))
		case *out.AdvancementTab:
			lines = append(lines, fmt.Sprint("tab ", m.Tab))
		case *out.RecipeBook:
			what := "learns "
			if m.Reset {
				what = "knows "
			}
			lines = append(lines, strings.ReplaceAll(what+strings.Join(pages(m), ", "), "minecraft:", ""))
		case *out.RecipesLost:
			lines = append(lines, fmt.Sprintf("forgets %d", len(m.IDs)))
		case *out.RecipeSettings:
			lines = append(lines, "settings")
		case *out.GhostRecipe:
			lines = append(lines, fmt.Sprint("ghost of ", m.Recipe.Name))
		}
	}
	p.got = nil
	return lines
}

// leave saves a player like the game does, and takes it out of the world.
func (s *scene) leave(p *person) *nbt.Compound {
	c := s.beings.SavePlayer(p.Player)
	s.Write(p.Player, c)
	s.Service.Leave(p.Player)
	s.beings.Leave(p.Player)
	return c
}

// Everything that this package does, seen by one player from its first tick on.
func TestStory(t *testing.T) {
	step := func(trigger, conditions, frame, more string) string {
		return `{"criteria":{"x":{"trigger":"` + trigger + `","conditions":` + conditions + `}},
			"display":{"title":"Step","description":"d","icon":"stone","frame":"` + frame + `"}` + more + `}`
	}
	files := map[string]string{
		"data/a/advancement/root.json":  step("tick", `{}`, "task", `,"rewards":{"experience":5,"recipes":["stick"]}`),
		"data/a/advancement/wood.json":  step("inventory_changed", `{"items":[{"items":"oak_planks"}]}`, "task", `,"parent":"a:root","rewards":{"loot":["a:egg"]}`),
		"data/a/advancement/hunt.json":  step("player_killed_entity", `{"entity":[{"type":"entity_properties","entity":"this","predicate":{"type":"cow"}}]}`, "challenge", `,"parent":"a:root","rewards":{"experience":50}`),
		"data/a/advancement/carve.json": step("recipe_crafted", `{"recipe_id":"stick"}`, "goal", `,"parent":"a:wood"`),
		"data/a/advancement/light.json": `{"criteria":{"x":{"trigger":"recipe_unlocked","conditions":{"recipe":"stick"}}},"rewards":{"recipes":["torch"]}}`,
		"data/a/loot_table/egg.json":    `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"egg"}]}]}`,
	}
	for path, doc := range bookFiles {
		files[path] = doc
	}
	s := newScene(t, files, nil)
	s.rules["minecraft:limited_crafting"] = 1
	p := s.join("Alice", nil)
	reads := func(frame string) []string {
		return []string{"chat.type.advancement." + frame + "(Alice, chat.square_brackets(Step))"}
	}
	check := func(when string, points int32, said []string, heard ...string) {
		t.Helper()
		var lines []string
		for _, x := range s.said {
			lines = append(lines, readable(x.Value))
		}
		if s.said = nil; !slices.Equal(lines, said) {
			t.Errorf("%s: everybody reads %q, want %q", when, lines, said)
		}
		if got := told(p); !slices.Equal(got, heard) {
			t.Errorf("%s: the client hears %q, want %q", when, got, heard)
		}
		if p.XP.Total != points {
			t.Errorf("%s: %d points, want %d", when, p.XP.Total, points)
		}
	}
	check("joining", 0, nil, "settings", "knows ")
	s.turns(1, p)
	check("the first tick", 5, reads("task"), "learns stick t n", "learns torch t n",
		"reset toasts +light +root +hunt +wood +carve light(x) root(x) hunt(x?) wood(x?) carve(x?)")

	p.inv.Set(3, s.stack("oak_planks", 5))
	s.turns(1, p)
	check("planks", 5, reads("task"), "toasts wood(x)")
	if len(s.given) != 1 || s.given[0] != s.stack("egg", 1) {
		t.Errorf("given %+v", s.given)
	}

	cow := s.spawn("cow", 1, 64, 1)
	s.Beings(nil).Dying(cow, &entities.Death{Source: s.source("player_attack", p.Entity)})
	check("nothing is granted in the middle of a hit", 5, nil)
	s.turns(1, p)
	check("a cow", 55, reads("challenge"), "toasts hunt(x)")

	s.Place(p.Player, in.Recipe{Display: s.entry("stick").id})
	p.screen.Click(in.Click{Slot: 0, Mode: in.QuickMove})
	check("nor in the middle of a click", 55, nil)
	s.turns(1, p)
	check("sticks", 55, reads("goal"), "toasts carve(x)")
	if p.inv.Get(3) != s.stack("oak_planks", 3) {
		t.Errorf("%+v are left", p.inv.Get(3))
	}
	s.Place(p.Player, in.Recipe{Display: s.entry("torch").id})
	s.Seen(p.Player, in.RecipeSeen{Display: s.entry("stick").id})
	s.Tab(p.Player, in.AdvancementTab{Tab: "a:root"})
	s.turns(3, p)
	check("there is no coal", 55, nil, "tab a:root", "ghost of minecraft:torch")

	saved := s.leave(p)
	p = s.join("Alice", saved)
	check("back again", 55, nil, "settings", "knows stick, torch n")
	s.turns(2, p)
	check("nothing twice", 55, nil, "reset toasts +light +root +hunt +wood +carve light(x) root(x) hunt(x) wood(x) carve(x)")
	if len(s.given) != 1 || len(s.warned) != 0 {
		t.Error(s.given, s.warned)
	}
	s.sound(p)
}

// Nothing happens to somebody who is gone already or has not joined yet.
func TestTurnWithoutJoin(t *testing.T) {
	s := newScene(t, criteria(map[string][2]string{"tick": {"tick", ""}}), nil)
	p := s.join("Alice", nil)
	s.Service.Leave(p.Player)
	p.got = nil
	s.Join(p.Player, p.screen)
	s.Load(p.Player, nil)
	if s.turns(1, p); len(p.got) > 0 || s.Has(p.Entity, "a:tick", "") {
		t.Errorf("%d messages", len(p.got))
	}
}

// Without a clock of its own the service uses the real one.
func TestPresentTime(t *testing.T) {
	s := newScene(t, map[string]string{"data/a/advancement/a.json": goal("", "x")}, func(e *Env) { e.Now = nil })
	p := s.join("Alice", nil)
	s.Grant(p.Entity, "a:a", "", true)
	if at := time.UnixMilli(s.players[p.ID].met[0]); time.Since(at).Abs() > time.Hour {
		t.Error("granted at", at)
	}
}

// operator lets the commands act on the players of a scene. What they do not need is missing.
type operator struct {
	cmds.Players
	cmds.Entities
	s     *scene
	lines []string
}

type account struct {
	cmds.Player
	p *entities.Player
}

func (a account) Name() text.Text      { return text.Plain(a.p.Name) }
func (a account) Login() string        { return a.p.Name }
func (a account) Body() *entity.Entity { return a.p.Entity }

func (o *operator) Online() (list []cmds.Player) {
	for _, p := range o.s.beings.Players() {
		list = append(list, account{p: p})
	}
	return list
}

func (o *operator) Of(e *entity.Entity) (cmds.Player, bool) {
	p, ok := e.Logic.(*entities.Player)
	return account{p: p}, ok
}

func (*operator) CustomName(*entity.Entity) (t text.Text, named bool) { return t, false }

func (*operator) TypeName(*entity.Entity) (t text.Text) { return t }

func (*operator) Team(*entity.Entity) string { return "" }

// run returns the result of a line and what the console answers.
func (o *operator) run(c *cmds.Commands, line string) string {
	o.lines = nil
	n, _ := c.Run(c.ConsoleSource(true), line)
	return fmt.Sprint(n, " ", strings.Join(o.lines, "\n"))
}

// Somebody begins to play with the files of a version, is helped by commands, and comes back from the files of the world.
func TestPackStory(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, nil)
		s.level.Blocks = land{s.blocks, s.level.Dim.NewColumn(geom.ChunkPos{})}
		messages, _ := d.Files("assets/minecraft/lang/en_us.json")
		renames, _ := d.Files("assets/minecraft/lang/deprecated.json")
		lang, err := command.ParseLang(messages, renames)
		if err != nil {
			t.Fatal(err)
		}
		o := &operator{s: s}
		c := cmds.New(cmds.Env{
			Data: d, Lang: lang, Print: func(line string) { o.lines = append(o.lines, line) }, Players: o, Entities: o,
			Levels: func() []*tick.Level { return []*tick.Level{s.level} }, Advancements: s.Service, Recipes: s.Service,
		})
		world := store.NewLevel(store.Options{Dir: filepath.Join(t.TempDir(), "world"), Data: d, New: &store.NewWorld{}})
		if _, err := world.Open(context.Background()); err != nil {
			t.Fatal(err)
		}
		defer world.Close()
		players := world.Players(nil).WithAdvancements(true)

		const table, root, stone key.Key = "minecraft:crafting_table", "minecraft:story/root", "minecraft:story/mine_stone"
		s.rules["minecraft:limited_crafting"] = 1
		p := s.join("Alice", nil)
		inspect, kinds := inspector(t, d), map[reflect.Type]bool{}
		turn := func() (heard string) {
			t.Helper()
			s.turns(1, p)
			for _, m := range p.got {
				inspect(m)
				kinds[reflect.TypeOf(m)] = true
			}
			return "; " + strings.Join(told(p), "; ") + ";"
		}
		reads := func(want string) {
			t.Helper()
			if len(s.said) != 1 || lang.Plain(s.said[0]) != want {
				t.Errorf("everybody reads %d messages, want %q", len(s.said), want)
			}
			s.said = nil
		}
		hears := func(heard string, want ...string) {
			t.Helper()
			for _, w := range want {
				if !strings.Contains(heard, w) {
					t.Errorf("the client hears %q, want %q", heard, w)
				}
			}
		}

		if hears(turn(), "; settings; knows ;", "crafting_table n", "; reset toasts +minecraft:recipes/root "); !s.Knows(p.Entity, table) {
			t.Error("nobody knows how to make a crafting table")
		}
		p.inv.Set(0, s.stack("oak_planks", 5))
		turn()
		s.Place(p.Player, in.Recipe{Display: s.entry("crafting_table").id})
		p.screen.Click(in.Click{Slot: 0, Mode: in.QuickMove})
		hears(turn(), "+minecraft:story/root ", "; toasts ", " minecraft:story/root(crafting_table)")
		if len(s.said) > 0 {
			t.Error("everybody reads of the root")
		}
		p.inv.Set(1, s.stack("cobblestone", 1))
		hears(turn(), "; toasts +", " +minecraft:story/smelt_iron ", " minecraft:story/mine_stone(get_stone)")
		reads("Alice has made the advancement [Stone Age]")
		s.Place(p.Player, in.Recipe{Display: s.entry("crafting_table").id})
		s.Tab(p.Player, in.AdvancementTab{Tab: root})
		hears(turn(), "tab minecraft:story/root;", "ghost of minecraft:crafting_table;")

		for _, x := range []struct{ line, answer, heard string }{
			{"advancement revoke Alice from story/mine_stone", "1 Revoked", "-minecraft:story/smelt_iron "},
			{"advancement grant Alice until story/mine_stone", "1 Granted", " minecraft:story/mine_stone(get_stone)"},
			{"advancement grant Alice only story/mine_stone get_stone", "0 ", "; ;"},
			{"advancement grant Alice only story/mine_diamond", "1 Granted", "+minecraft:story/mine_diamond "},
			{"advancement revoke Alice only story/mine_diamond diamond", "1 Revoked", "-minecraft:story/mine_diamond "},
			{"recipe take Alice crafting_table", "1 ", "forgets 1;"},
			{"recipe take Alice crafting_table", "0 ", "; ;"},
			{"recipe give Alice crafting_table", "1 ", "learns crafting_table n;"},
		} {
			if got := o.run(c, x.line); !strings.HasPrefix(got, x.answer) || got[1:] == " " {
				t.Errorf("%s: %q", x.line, got)
			}
			hears(turn(), x.heard)
		}
		s.said = nil
		unknown := 0
		for _, name := range s.Recipes() {
			if e := s.recipes.byName[name]; e != nil && !s.Knows(p.Entity, name) {
				unknown += len(e.all())
			}
		}
		if got := o.run(c, "recipe give Alice *"); !strings.HasPrefix(got, fmt.Sprint(unknown, " ")) {
			t.Errorf("%q for %d recipes", got, unknown)
		}
		turn()
		for range 20 { // there is a budget for what follows from it
			turn()
		}

		before, points := s.leave(p), p.XP.Total
		if err := players.Save(context.Background(), p.UUID, before); err != nil {
			t.Fatal(err)
		}
		saved, err := players.Load(context.Background(), p.UUID)
		if err != nil {
			t.Fatal(err)
		}
		p = s.join("Alice", saved)
		hears(turn(), "; knows ", "reset ", "minecraft:story/mine_stone(get_stone)")
		s.turns(20, p)
		after := s.leave(p)
		for _, part := range []string{"advancements", "recipeBook"} {
			a, _ := before.Compound(part)
			if b, _ := after.Compound(part); a.Len() == 0 || !nbt.Equal(a, b) {
				t.Errorf("%s changed from %s to %s", part, nbt.Format(a), nbt.Format(b))
			}
		}
		if p.XP.Total != points || len(s.said)+len(s.given)+len(s.warned) != 0 {
			t.Error("something came twice:", p.XP.Total-points, len(s.said), s.given, s.warned)
		}
		for _, m := range []out.Message{&out.Advancements{}, &out.AdvancementTab{}, &out.RecipeBook{}, &out.RecipesLost{}, &out.RecipeSettings{}, &out.GhostRecipe{}} {
			if !kinds[reflect.TypeOf(m)] {
				t.Errorf("%T was never sent", m)
			}
		}
	})
}

// A file of vanilla is read and written back with everything that this server does not know, and nothing is paid again.
func TestPackFiles(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		s, ctx, dir := sceneOf(t, d, nil), context.Background(), t.TempDir()
		world := store.NewLevel(store.Options{Dir: dir, Data: d, New: &store.NewWorld{}})
		if _, err := world.Open(ctx); err != nil {
			t.Fatal(err)
		}
		defer world.Close()
		players, id := world.Players(nil).WithAdvancements(true), s.join("Alice", nil).UUID
		comes := func() *person {
			t.Helper()
			saved, err := players.Load(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			return s.join("Alice", saved)
		}
		leaves := func(p *person) {
			t.Helper()
			if err := players.Save(ctx, id, s.leave(p)); err != nil {
				t.Fatal(err)
			}
		}
		for _, st := range s.players {
			leaves(&person{Player: st.p})
		}

		where := "players"
		if d.Version.Protocol < 775 {
			where = ""
		}
		file := filepath.Join(dir, where, "advancements", entity.UUID(id).String()+".json")
		day := func(n int) string {
			return time.Date(2024, 5, n, 15, 59, 41, 0, time.Local).Format("2006-01-02 15:04:05 -0700")
		}
		want := map[string]any{
			"minecraft:story/root":         map[string]any{"criteria": map[string]any{"crafting_table": day(1)}, "done": true},
			"minecraft:nether/all_potions": map[string]any{"criteria": map[string]any{"gone": day(2)}, "done": false},
			"my:pack/hidden":               map[string]any{"criteria": map[string]any{"a b": day(3), "c": day(4)}, "done": true},
			"DataVersion":                  float64(d.Version.Data),
		}
		doc, _ := json.MarshalIndent(want, "", "  ")
		if err := os.WriteFile(file, doc, 0o644); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			p := comes()
			if !s.Has(p.Entity, "minecraft:story/root", "") || s.Has(p.Entity, "minecraft:nether/all_potions", "") {
				t.Error("the file was not read")
			}
			s.turns(1, p)
			leaves(p)
			got := map[string]any{}
			doc, err := os.ReadFile(file)
			if err != nil || json.Unmarshal(doc, &got) != nil {
				t.Fatal(err, string(doc))
			}
			const everybody = "minecraft:recipes/decorations/crafting_table" // has it after the first tick
			if got[everybody] == nil {
				t.Error("nothing new was written")
			}
			if delete(got, everybody); !reflect.DeepEqual(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		}
		if p := comes(); p.XP.Total != 0 || len(s.said)+len(s.given)+len(s.warned) != 0 {
			t.Error("something was paid or told again", p.XP.Total, s.given, s.warned)
		}
	})
}
