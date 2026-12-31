package progress

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// guard is a gate that lets a number of functions through in every tick.
type guard struct {
	tick       uint64
	most, done int
}

func (g *guard) pass(tick uint64, _ key.Key, first bool, run func()) (ran, over bool) {
	if g.tick != tick {
		g.tick, g.done = tick, 0
	}
	if first && g.done >= g.most {
		return false, false
	}
	g.done++
	run()
	return true, false
}

// What waits runs once and in order, when its player is still there, and everything else is paid at once.
func TestLateRewards(t *testing.T) {
	files := map[string]string{}
	for _, name := range []string{"a", "b", "c"} {
		files["data/a/advancement/"+name+".json"] = goal(`,"rewards":{"experience":1,"function":"a:`+name+`"}`, "x")
	}
	for _, unsaved := range []bool{false, true} {
		var ran []string
		s := newScene(t, files, func(e *Env) {
			e.Unsaved = unsaved
			e.Run = func(p *entities.Player, f key.Key) { ran = append(ran, p.Name+string(f)[1:]) }
		})
		g := &guard{most: 1}
		s.Through(g.pass)
		alice, bob, carl := s.join("Alice", nil), s.join("Bob", nil), s.join("Carl", nil)
		s.turns(1, alice, bob)
		for _, name := range []key.Key{"a:a", "a:b", "a:c"} {
			for _, p := range []*person{alice, bob, carl} {
				s.Grant(p.Entity, name, "", true)
			}
		}
		s.Revoke(bob.Entity, "a:a", "")
		s.Grant(bob.Entity, "a:a", "", true)
		if alice.XP.Total != 3 || bob.XP.Total != 4 {
			t.Errorf("Alice has %d points and Bob %d", alice.XP.Total, bob.XP.Total)
		}
		saved := s.kick(carl)
		s.turns(3, alice, bob)
		if got := strings.Join(ran, " "); got != "Alice:a Bob:a Alice:b Bob:b" {
			t.Errorf("ran %s", got)
		}
		g.most, ran = 10, nil
		s.turns(1, alice, bob)
		s.Load(carl.Player, saved)
		s.turns(1, alice, bob)
		if got := strings.Join(ran, " "); got != "Alice:c Bob:c" {
			t.Errorf("before Carl joins: %s", got)
		}
		ran = nil
		s.Join(carl.Player, carl.screen)
		want := "Carl:a Carl:b Carl:c"
		if unsaved {
			want = ""
		}
		if s.turns(2, alice, carl); strings.Join(ran, " ") != want {
			t.Errorf("Carl comes back: %q, want %q", ran, want)
		}
		if c := s.kick(carl); len(s.late.list) > 0 || len(s.late.has) > 0 || c.Has(savedLate) || saved.Has(savedLate) {
			t.Errorf("something is left: %+v, %s", s.late, nbt.Format(c))
		}
	}
}

// A function that had to wait and makes its player leave has run then.
func TestLateRewardKicks(t *testing.T) {
	var (
		s     *scene
		alice *person
		saved *nbt.Compound
		runs  int
	)
	s = newScene(t, map[string]string{"data/a/advancement/out.json": goal(`,"rewards":{"function":"a:out"}`, "x")}, func(e *Env) {
		e.Run = func(*entities.Player, key.Key) { runs++; saved = s.kick(alice) }
	})
	g := &guard{}
	s.Through(g.pass)
	alice = s.join("Alice", nil)
	bob := s.join("Bob", nil)
	s.turns(1, alice, bob)
	s.Grant(alice.Entity, "a:out", "", true)
	g.most = 1
	s.turns(1, alice, bob)
	alice = s.join("Alice", saved)
	if s.turns(3, alice, bob); runs != 1 || !s.here(s.players[alice.ID]) || !s.Has(alice.Entity, "a:out", "") {
		t.Errorf("it ran %d times", runs)
	}
}

// A function whose advancement is gone for a visit waits for the next one.
func TestLateRewardWithoutData(t *testing.T) {
	files := map[string]string{"data/a/advancement/x.json": goal(`,"rewards":{"function":"a:x"}`, "x")}
	runs := 0
	visit := func(files map[string]string, saved *nbt.Compound, most int) *nbt.Compound {
		s := newScene(t, files, func(e *Env) { e.Run = func(*entities.Player, key.Key) { runs++ } })
		s.Through((&guard{most: most}).pass)
		p := s.join("Alice", saved)
		s.Grant(p.Entity, "a:x", "", true)
		s.turns(3, p)
		return s.kick(p)
	}
	saved := visit(files, nil, 0)
	if saved = visit(nil, saved, 1); runs != 0 {
		t.Errorf("it ran %d times without the advancement", runs)
	}
	if saved = visit(files, saved, 1); runs != 1 || saved.Has(savedLate) {
		t.Errorf("it ran %d times and left %s", runs, nbt.Format(saved))
	}
}

const usual = 1 << 16 // commands that a line may lead to

// boss is somebody whose functions may do everything.
type boss struct{ account }

func (boss) May(int, string) bool { return true }

// court is a scene where the functions of rewards really run.
type court struct {
	*scene
	o     *operator
	c     *cmds.Commands
	ran   map[string]int // by player and function
	seeds int            // how often the command seed asked for it, which is twice each time
}

func newCourt(t testing.TB, d *registry.Data) *court {
	t.Helper()
	x := &court{ran: map[string]int{}}
	x.scene = sceneOf(t, d, func(e *Env) {
		e.Run = func(p *entities.Player, f key.Key) {
			x.ran[p.Name+" "+string(f)]++
			x.c.RunFunction(cmds.PlayerSource(boss{account{p: p}}, x.level), f)
		}
	})
	x.o = &operator{s: x.scene}
	x.c = cmds.New(cmds.Env{
		Data: d, Lang: &command.Lang{}, Print: func(line string) { x.o.lines = append(x.o.lines, line) }, Players: x.o, Entities: x.o,
		Levels: func() []*tick.Level { return []*tick.Level{x.level} }, Advancements: x.Service, Recipes: x.Service,
		Seed: func(*tick.Level) int64 { x.seeds++; return 0 },
	})
	if len(x.o.lines) > 0 {
		t.Fatal(x.o.lines)
	}
	return x
}

// loops are functions that earn their own advancement again, with how often they run the command seed before they are stopped.
var loops = map[string]struct {
	lines string
	seeds int
}{
	"short": {"advancement revoke @s only a:short\nadvancement grant @s only a:short\nseed", 8065},
	"front": {"advancement revoke @s only a:front\nadvancement grant @s only a:front\n" + strings.Repeat("seed\n", 1997), 65_437},
	"back":  {"advancement revoke @s only a:back\n" + strings.Repeat("seed\n", 1997) + "advancement grant @s only a:back", 65_438},
	"pair":  {"advancement revoke @s only a:pair\nadvancement revoke @s only a:other\nadvancement grant @s only a:other\nadvancement grant @s only a:pair\nseed", 4033},
	"all":   {"advancement revoke @a only a:all\nadvancement grant @a only a:all\n" + strings.Repeat("seed\n", 1997), 65_434},
}

func loopFiles() map[string]string {
	files := map[string]string{
		"data/a/function/each.mcfunction": "advancement revoke @s only a:each\nseed",
		"data/a/advancement/each.json":    `{"criteria":{"x":{"trigger":"tick"}},"rewards":{"function":"a:each"}}`,
		"data/a/advancement/other.json":   goal("", "x"),
	}
	for name, x := range loops {
		files["data/a/function/"+name+".mcfunction"] = x.lines
		files["data/a/advancement/"+name+".json"] = goal(`,"rewards":{"experience":1,"function":"a:`+name+`"}`, "x")
	}
	return files
}

// A function that earns its own advancement again is stopped like a line, and named once. Others go on, and nobody loses points.
func (x *court) stopsLoops() {
	x.t.Helper()
	alice, bob := x.join("Alice", nil), x.join("Bob", nil)
	x.turns(1, alice, bob)
	for name, loop := range loops {
		x.o.lines = nil
		for round := range 3 {
			clear(x.ran)
			points, seeds := alice.XP.Total, x.seeds
			x.Grant(alice.Entity, key.Key("a:"+name), "", true)
			if n := x.seeds - seeds; n != 2*loop.seeds || int(alice.XP.Total-points) < x.ran["Alice a:"+name] {
				x.t.Errorf("%s, round %d: %d seeds, and %d points for %d runs", name, round, n, alice.XP.Total-points, x.ran["Alice a:"+name])
			}
			clear(x.ran)
			if x.turns(4, alice, bob); len(x.ran) != 2 || x.ran["Alice a:each"] != 4 || x.ran["Bob a:each"] != 4 {
				x.t.Errorf("%s, round %d: then ran %v", name, round, x.ran)
			}
			x.Revoke(alice.Entity, key.Key("a:"+name), "")
			x.Revoke(bob.Entity, key.Key("a:"+name), "")
		}
		if len(x.o.lines) != 1 || !strings.HasPrefix(x.o.lines[0], "Function a:"+name+" was stopped") {
			x.t.Errorf("%s: the console reads %q", name, x.o.lines)
		}
	}
}

// Functions are read on many goroutines, and all that name recipes ask the same book, which a reload makes anew.
func TestFunctionsWithRecipes(t *testing.T) {
	files := maps.Clone(bookFiles)
	for i := range 200 {
		files[fmt.Sprintf("data/a/function/f%d.mcfunction", i)] = strings.Repeat("recipe give @s stick\nrecipe take @s fix\n", 3)
	}
	d := testData(files)
	d.Version.Protocol = 779
	x := newCourt(t, d)
	alice := x.join("Alice", nil)
	x.Learn(alice.Entity, []key.Key{"minecraft:stick", "minecraft:torch"})
	for i := range 5 {
		x.env.Recipes.Remove("minecraft:stick")
		x.addRecipe("minecraft:stick", []key.Key{"coal", "stick"}[i%2], "stick")
		if x.c.Renew(); len(x.o.lines) > 0 {
			t.Fatalf("the console reads %d lines, the first is %q", len(x.o.lines), x.o.lines[0])
		}
	}
	x.Forget(alice.Entity, []key.Key{"minecraft:stick"})
	if x.o.run(x.c, "execute as @a run function a:f199"); !x.Knows(alice.Entity, "minecraft:stick") {
		t.Errorf("the function did nothing: %q", x.o.lines)
	}
	x.env.Recipes.Remove("minecraft:fix")
	x.RecipesChanged()
	x.o.lines = nil
	if x.c.Renew(); len(x.o.lines) != 200 {
		t.Errorf("%d functions are left out", len(x.o.lines))
	}
}

func TestLoops(t *testing.T) { newCourt(t, testData(loopFiles())).stopsLoops() }

func TestPackLoops(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		files, list, more := d.Files, d.Dir, loopFiles()
		d.Files = func(path string) ([]byte, bool) {
			if doc, ok := more[path]; ok {
				return []byte(doc), true
			}
			return files(path)
		}
		d.Dir = func(prefix string) []string {
			paths := slices.Clone(list(prefix))
			for path := range more {
				if strings.HasPrefix(path, prefix) {
					paths = append(paths, path)
				}
			}
			slices.Sort(paths)
			return paths
		}
		x := newCourt(t, d)
		x.level.Blocks = land{x.blocks, x.level.Dim.NewColumn(geom.ChunkPos{})}
		x.stopsLoops()
	})
}

// Loops that begin anew in every tick take turns with everybody else. Here there are two of them, and both are named once.
func TestLoopInEveryTick(t *testing.T) {
	const ticks = 12
	files := loopFiles()
	files["data/a/advancement/back.json"] = `{"criteria":{"x":{"trigger":"tick"}},"rewards":{"function":"a:back"}}`
	s := newCourt(t, testData(files))
	alice, bob := s.join("Alice", nil), s.join("Bob", nil)
	s.turns(ticks, alice, bob)
	for _, name := range []string{"Alice", "Bob"} {
		if n := s.ran[name+" a:each"]; n < ticks/3 {
			t.Errorf("the function of %s ran %d times", name, n)
		}
	}
	if s.seeds > ticks*2*2*usual {
		t.Errorf("%d seeds in a tick", s.seeds/2/ticks)
	}
	if len(s.o.lines) != 2 || !strings.HasPrefix(s.o.lines[0], "Function a:back was stopped") || !strings.HasPrefix(s.o.lines[1], "Some functions") {
		t.Errorf("the console reads %q", s.o.lines)
	}
}

// Every player has functions that run in every tick. When that is too much for one, everybody gets as much of it as all others.
func TestCrowdOfRewards(t *testing.T) {
	const players, ticks = 200, 8
	for _, x := range []struct {
		lines, least, most int
		frozen             bool
	}{{10, ticks, ticks, false}, {320, ticks, ticks, true}, {1000, 2, 3, false}, {1000, 2, 3, true}} {
		s := newCourt(t, testData(map[string]string{
			"data/a/function/each.mcfunction": strings.Repeat("seed\n", x.lines-1) + "advancement revoke @s only a:each",
			"data/a/advancement/each.json":    `{"criteria":{"x":{"trigger":"tick"}},"rewards":{"experience":1,"function":"a:each"}}`,
		}))
		crowd := make([]*person, players)
		for i := range crowd {
			crowd[i] = s.join(fmt.Sprint("P", i), nil)
		}
		for range ticks {
			if s.turns(1, crowd...); x.frozen {
				s.now--
			}
		}
		for _, p := range crowd {
			if n := s.ran[p.Name+" a:each"]; n < x.least || n > x.most || int(p.XP.Total) < n || int(p.XP.Total) > n+1 {
				t.Fatalf("%d lines: the function of %s ran %d times, for %d points", x.lines, p.Name, n, p.XP.Total)
			}
		}
		if waits := x.most < ticks; len(s.o.lines) > 1 || waits != (len(s.o.lines) == 1) {
			t.Errorf("%d lines: the console reads %q", x.lines, s.o.lines)
		}
	}
}

// What a function has granted when it is stopped is paid without functions, however long that takes.
func TestLoopOfEverything(t *testing.T) {
	files := map[string]string{
		"data/a/function/x.mcfunction": "advancement revoke @s everything\nadvancement grant @s everything\nseed\nfunction a:x",
		"data/a/advancement/x.json":    goal(`,"rewards":{"function":"a:x"}`, "x"),
	}
	for i := range 200 {
		files[fmt.Sprintf("data/a/advancement/y%d.json", i)] = goal(`,"rewards":{"experience":1}`, "x")
	}
	s := newCourt(t, testData(files))
	p := s.join("Alice", nil)
	s.turns(1, p)
	s.Grant(p.Entity, "a:x", "", true)
	g := &s.players[p.ID].gains
	if most := 1 << 22 / (2 * 4 * 201); s.seeds/2 > most || len(g.unpaid) < 2*mostPaid {
		t.Fatalf("%d seeds, more than %d, and %d are not paid", s.seeds/2, most, len(g.unpaid))
	}
	points := s.seeds / 2 * 200 // at least
	if s.turns(60, p); s.ran["Alice a:x"] != 1 || len(g.unpaid) > 0 || g.cut != 0 || int(p.XP.Total) < points || len(s.o.lines) != 1 {
		t.Errorf("it ran %d times, %d are not paid, %d points of %d, the console reads %q", s.ran["Alice a:x"], len(g.unpaid), p.XP.Total, points, s.o.lines)
	}
}

// Players whose functions earn it for all of them share one budget.
func TestLoopOfMany(t *testing.T) {
	s := newCourt(t, testData(map[string]string{
		"data/a/function/x.mcfunction": "advancement revoke @a only a:x\nadvancement grant @a only a:x\nseed", "data/a/advancement/x.json": goal(`,"rewards":{"function":"a:x"}`, "x"),
	}))
	list := []*person{s.join("Alice", nil), s.join("Bob", nil), s.join("Carl", nil), s.join("Dora", nil)}
	s.turns(1, list...)
	s.Grant(list[0].Entity, "a:x", "", true)
	if s.turns(5, list...); s.seeds/2 > usual/4 || len(s.o.lines) != 1 {
		t.Errorf("%d seeds, the console reads %q", s.seeds/2, s.o.lines)
	}
}

const stopped = " was stopped because it led to too much, see the game rules max_command_sequence_length and max_command_forks"

// What a typed line leads to is dropped with the end of the line, and takes nothing from others.
func TestTypedLoop(t *testing.T) {
	for name, says := range map[string]string{"front": "Command execution stopped due to limit (executed 65536 commands)", "short": "Function a:short" + stopped} {
		s := newCourt(t, testData(loopFiles()))
		p := s.join("Alice", nil)
		s.turns(1, p)
		s.o.lines = nil
		s.c.Run(s.c.ConsoleSource(true), "advancement grant Alice only a:"+name)
		s.turns(1, p) // because no more than a number of rewards are paid at once
		runs := s.ran["Alice a:"+name]
		if s.turns(3, p); s.ran["Alice a:"+name] != runs || s.ran["Alice a:each"] != 5 || s.seeds > 2*2*usual {
			t.Errorf("%s ran %d times, then %v with %d seeds", name, runs, s.ran, s.seeds/2)
		}
		if got := strings.Join(s.o.lines, "\n"); strings.Count(got, says) != 1 || strings.Count(got, " stopped ") != 1 {
			t.Errorf("%s: the console reads %q", name, got)
		}
	}
}
