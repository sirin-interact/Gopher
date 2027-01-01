package cmds

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// zoo is a game with two players and a few animals.
//
//	1 Alice, creative, level 5     2 Bob, survival, looking west
//	3 cow at 10 0 0, "Bessie"      4 cow at 20 0 0
//	5 zombie at 0 5 0              6 pig in the nether
func zoo() (*game, *player) {
	g := newGame()
	alice, bob := g.join("Alice", 0, 0, 0, 4), g.join("Bob", 5, 0, 0, 0)
	alice.mode, alice.xp[0] = 1, 5
	bob.body.Body.Rot = geom.Rot{Yaw: 90, Pitch: 45}
	bob.body.Tags = []string{"red", "fast"}
	bob.body.Extra = compound(`{Team:"blue",kills:7,"minecraft:story/root":1b,"minecraft:story/ironiron":1b}`)
	bessie := g.spawn(0, 0, 10, 0, 0)
	bessie.Extra = compound(`{CustomName:"Bessie",Age:3,Items:[{id:"stone"},{id:"dirt"}]}`)
	bessie.Body.OnGround = true
	g.spawn(0, 0, 20, 0, 0)
	g.spawn(2, 0, 0, 5, 0)
	g.spawn(1, 1, 1, 0, 0)
	return g, alice
}

func find(t *testing.T, c *Commands, src *Source, selector string) []*entity.Entity {
	t.Helper()
	line, err := command.Parse(c.root, "kill "+selector, src)
	if err != nil {
		t.Fatalf("%s: %v", selector, err)
	}
	defer c.begin(src)()
	return c.search(src, command.Value[*command.Selector](line, "targets")).run(src)
}

// TestVolumesOfSelectors has a cow that is larger than others.
func TestVolumesOfSelectors(t *testing.T) {
	g, alice := zoo()
	c := New(g.env())
	cow := g.spawn(0, 0, 40, 0, 0)
	src := PlayerSource(alice, g.levels[0])
	for _, size := range []struct {
		width, height float32
		want          [2]int
	}{{1, 1, [2]int{0, 0}}, {4, 1, [2]int{1, 0}}, {1, 4, [2]int{0, 1}}, {0, 0, [2]int{0, 0}}} {
		cow.Body.Size = entity.Size{Width: size.width, Height: size.height}
		g.levels[0].Ents.Moved(cow)
		if got := [2]int{len(find(t, c, src, "@e[x=37.5,y=0,z=0,dx=0]")), len(find(t, c, src, "@e[x=39.5,y=3,z=0,dx=0]"))}; got != size.want {
			t.Errorf("a cow of %v by %v is found %v times, want %v", size.width, size.height, got, size.want)
		}
	}
}

func TestSelectors(t *testing.T) {
	g, alice := zoo()
	c := New(g.env())
	src := PlayerSource(alice, g.levels[0])
	for selector, want := range map[string]string{
		"@a": "1 2", "@e": "1 2 3 4 5 6", "@s": "1", "@p": "1", "@n[type=cow]": "3", "@n": "1",
		"Bob": "2", "bob": "2", "Nobody": "", "00000000-0000-0000-0000-000000000006": "6", "0-0-0-0-99": "",

		"@e[distance=..5]": "1 2 5", "@e[distance=5]": "2 5", "@e[distance=6..]": "3 4", "@e[distance=1..10]": "2 3 5",
		"@e[x=20,distance=..1]": "4", "@e[x=0,y=0,z=0,dx=10,dy=2,dz=0]": "1 2 3", "@e[dx=-3]": "1", "@e[x=9,dx=0]": "3", "@e[y=5]": "1 2 3 4 5",
		"@a[distance=1..]": "2",

		"@e[type=cow]": "3 4", "@e[type=!cow]": "1 2 5 6", "@e[type=#undead]": "5", "@e[type=!#undead,type=!cow]": "1 2 6", "@e[type=player]": "1 2",
		"@e[type=#nothing]": "",

		"@e[sort=nearest,type=!player,limit=2]": "6 5", "@e[sort=furthest,distance=0..,limit=2]": "4 3", "@e[limit=2]": "1 2", "@e[sort=furthest,limit=1,distance=0..]": "4",

		"@a[gamemode=creative]": "1", "@a[gamemode=!creative]": "2", "@e[gamemode=survival]": "2", "@a[level=5]": "1", "@a[level=..4]": "2",
		"@e[tag=red]": "2", "@e[tag=red,tag=fast]": "2", "@e[tag=red,tag=slow]": "", "@a[tag=!red]": "1", "@a[tag=]": "1", "@a[tag=!]": "2",
		"@e[team=blue]": "2", "@a[team=!blue]": "1", "@a[team=]": "1", "@a[team=!]": "2",
		"@e[scores={kills=5..9}]": "2", "@e[scores={kills=8..}]": "", "@e[scores={deaths=0}]": "",
		"@e[name=Bessie]": "3", "@e[type=cow,name=!Bessie]": "4", "@e[name=entity.minecraft.zombie]": "5", "@a[name=Alice]": "1", "@a[name=alice]": "",

		"@a[y_rotation=80..100]": "2", "@a[y_rotation=-10..10]": "1", "@a[y_rotation=170..-170]": "", "@a[y_rotation=45..-45]": "2", "@a[x_rotation=..0]": "1",
		"@a[x_rotation=30..]": "2",

		"@e[nbt={Age:3}]": "3", "@e[type=cow,nbt=!{Age:3}]": "4", `@e[nbt={id:"minecraft:cow"}]`: "", `@e[nbt={Items:[{id:"dirt"}]}]`: "3", `@e[nbt={Items:[{id:"gold"}]}]`: "",
		"@e[predicate=test:grounded]": "3", "@e[type=cow,predicate=!test:grounded]": "4", "@e[predicate=test:missing]": "", "@e[predicate=!test:missing]": "",
		"@a[advancements={story/root=true}]": "2", "@a[advancements={story/root=false}]": "1", "@e[advancements={story/root=false}]": "1",
		"@a[advancements={story/iron={iron=true}}]": "2", "@a[advancements={story/iron={iron=false}}]": "1",
	} {
		var ids []string
		for _, e := range find(t, c, src, selector) {
			ids = append(ids, strconv.Itoa(int(e.ID)))
		}
		if got := strings.Join(ids, " "); got != want {
			t.Errorf("%s found %q, want %q", selector, got, want)
		}
	}

	seen := map[entity.ID]bool{}
	for range 200 {
		for _, e := range find(t, c, src, "@r") {
			seen[e.ID] = true
		}
	}
	equal(t, "@r reaches everybody", len(seen), 2)
	equal(t, "@s of the console", len(find(t, c, c.ConsoleSource(false), "@s")), 0)
}

func TestDeadEntities(t *testing.T) {
	g, alice := zoo()
	c := New(g.env())
	src := PlayerSource(alice, g.levels[0])
	alice.body.Removed = entity.Killed
	g.levels[0].Ents.(*store).all[2].Removed = entity.Killed
	equal(t, "dead players count as players", len(find(t, c, src, "@a")), 2)
	equal(t, "dead entities are gone", len(find(t, c, src, "@e")), 4)
}

// reaper kills a second entity whenever it kills one, as a plugin could.
type reaper struct {
	*game
	also []*entity.Entity
}

func (r *reaper) Kill(e *entity.Entity) {
	r.note("kill %d", e.ID)
	e.Removed = entity.Killed
	for _, other := range r.also {
		other.Removed = entity.Quit
	}
}

func TestTargetsVanish(t *testing.T) {
	g, _ := zoo()
	env := g.env()
	all := g.levels[0].Ents.(*store).all
	env.Vitals = &reaper{g, []*entity.Entity{all[1], all[4]}}
	New(env).Run(New(env).ConsoleSource(false), "kill @e")
	g.did(t, "kill 1", "kill 3", "kill 4", "kill 6")

	g, alice := zoo()
	bob := g.online[1].(*player)
	bob.body.Removed = entity.Quit
	New(g.env()).Run(New(g.env()).ConsoleSource(false), "xp add @a 3")
	equal(t, "Alice", alice.xp[1], 3)
	equal(t, "Bob", bob.xp[1], 0)
}

func TestPlayersChangeTheWorld(t *testing.T) {
	g, alice := zoo()
	c := New(g.env())
	old, body := alice.body, g.spawn(3, 1, 0, 0, 0)
	old.Removed, body.Logic, alice.body = entity.ChangedWorld, alice, body
	for e := range c.present([]*entity.Entity{old}) {
		equal(t, "body", e, body)
	}
}

// A box with more chunks than there are entities is not worth looking through.
func TestHugeSearches(t *testing.T) {
	g, alice := zoo()
	for _, l := range g.levels {
		l.Ents.(*store).searched = func(b geom.AABB) {
			for _, side := range [][2]float64{{b.Min.X, b.Max.X}, {b.Min.Y, b.Max.Y}, {b.Min.Z, b.Max.Z}} {
				if !(side[0] > -1e8 && side[1] < 1e8 && side[1]-side[0] < 1000) {
					t.Errorf("searches %v", b)
				}
			}
		}
	}
	c := New(g.env())
	huge := strings.Repeat("9", 400)
	for options, want := range map[string]int{
		"distance=..30000000": 5, "distance=.." + huge: 5, "dx=30000000": 4, "x=-30000000,dx=60000000,dy=1,dz=1": 4, "dx=-" + huge: 1, "x=" + huge + ",dx=-" + huge: 0,
		"x=" + huge + ",distance=..5": 0, "x=2147483647,dx=1": 0, "x=-" + huge + ",dx=" + huge: 0, "distance=..5": 3,
	} {
		equal(t, options[:min(len(options), 40)], len(find(t, c, PlayerSource(alice, g.levels[0]), "@e["+options+"]")), want)
	}
}

func crowd(n int) (*Commands, *Source, []*entity.Entity) {
	g := newGame()
	alice := g.join("Alice", 0, 0, 0, 4)
	for i := range n {
		e := g.spawn(registry.ID(i%3), 0, float64(i%100), 0, float64(i/100))
		e.Tags = []string{"wild"}
	}
	return New(g.env()), PlayerSource(alice, g.levels[0]), g.levels[0].Ents.(*store).all
}

func TestMatchingDoesNotAllocate(t *testing.T) {
	c, src, all := crowd(30)
	for _, options := range []string{"type=cow", "type=!#undead", "distance=..5", "dx=5,dz=5", "tag=wild,tag=!tame", "x_rotation=-5..5", "team=!red,scores={kills=1}", "limit=1,sort=nearest", "name=!Bessie"} {
		line, err := command.Parse(c.root, "kill @e["+options+"]", src)
		if err != nil {
			t.Fatal(err)
		}
		q := c.search(src, command.Value[*command.Selector](line, "targets"))
		if n := testing.AllocsPerRun(100, func() {
			for _, e := range all {
				q.matches(e, nil)
			}
		}); n > 0 {
			t.Errorf("%s: %v allocations", options, n)
		}
	}
}

func BenchmarkSelector(b *testing.B) {
	c, src, _ := crowd(10_000)
	for _, selector := range []string{"@e[type=cow]", "@e[distance=..10]", "@n[type=pig]", "@e[name=Bessie]", "@a"} {
		b.Run(selector, func(b *testing.B) {
			line, err := command.Parse(c.root, "kill "+selector, src)
			if err != nil {
				b.Fatal(err)
			}
			s := command.Value[*command.Selector](line, "targets")
			b.ReportAllocs()
			for b.Loop() {
				c.search(src, s).run(src)
			}
		})
	}
}

func TestFillDoesNotAllocatePerBlock(t *testing.T) {
	g := newGame()
	g.rules["minecraft:max_block_modifications"] = 1 << 15
	c := New(g.env())
	src := c.ConsoleSource(true)
	src.Level.Blocks.Set(geom.BlockPos{X: 31, Y: 31, Z: 31}, 1)
	lines := make([]*command.Context, 2)
	for i, size := range []int{1, 16} {
		var err error
		lines[i], err = command.Parse(c.root, fmt.Sprintf("fill 0 0 0 %d 15 15 dirt replace #logs[axis=x]", size-1), src)
		if err != nil {
			t.Fatal(err)
		}
	}
	allocations := func(line *command.Context) float64 {
		return testing.AllocsPerRun(5, func() {
			if _, err := line.Execute(); err == nil {
				t.Error("there are no logs to replace")
			}
		})
	}
	if few, many := allocations(lines[0]), allocations(lines[1]); many > few+1 {
		t.Errorf("%v allocations for 256 blocks, %v for 4096", few, many)
	}
}

func TestSelectorsPassTheDeadOver(t *testing.T) {
	g, alice := zoo()
	c := New(g.env())
	for i, e := range find(t, c, PlayerSource(alice, g.levels[0]), "@e[limit=3]") {
		if i > 0 { // Bob and Bessie
			e.Extra.PutBool("Dead", true)
		}
	}
	for selector, want := range map[string]int{"@e": 4, "@e[distance=..5]": 2, "@n[type=cow]": 1, "@a": 2, "00000000-0000-0000-0000-000000000003": 1} {
		if got := find(t, c, PlayerSource(alice, g.levels[0]), selector); len(got) != want {
			t.Errorf("%s finds %d instead of %d", selector, len(got), want)
		}
	}
}

func TestVisitsOnlyTheLevelOfTheSource(t *testing.T) {
	g, alice := zoo()
	env := g.env()
	var visited []string
	env.Entities = watcher{g, func(l *tick.Level) { visited = append(visited, string(l.Dim.Key)) }}
	c := New(env)
	find(t, c, PlayerSource(alice, g.levels[0]), "@e")
	find(t, c, PlayerSource(alice, g.levels[1]), "@e[distance=1..]")
	if !slices.Equal(visited, []string{"minecraft:overworld", "minecraft:the_nether", "minecraft:the_nether"}) {
		t.Error(visited)
	}
}

type watcher struct {
	*game
	visit func(*tick.Level)
}

func (w watcher) Each(l *tick.Level, visit func(*entity.Entity) bool) {
	w.visit(l)
	w.game.Each(l, visit)
}

// quitter is a game that somebody leaves as soon as it gets the first thing.
type quitter struct {
	*game
	who  *player
	late int // things that it got after that
}

func (q *quitter) Give(p Player, s item.Stack) {
	if p.Body().Removed == entity.Quit {
		q.late++
	}
	q.game.Give(p, s)
	q.who.body.Removed = entity.Quit
}

// TestNobodyGetsTheRestAfterLeaving has plugins that throw a player out while a line is about it.
func TestNobodyGetsTheRestAfterLeaving(t *testing.T) {
	for _, line := range []string{"give Alice stone 640", "give @a stone 640", "loot give Alice loot test:pair"} {
		g, _ := looted()
		q, env := &quitter{game: g, who: g.online[0].(*player)}, g.env()
		env.Inventories = q
		if New(env).Run(New(env).ConsoleSource(true), line); q.late != 0 || q.who.body.Removed != entity.Quit {
			t.Errorf("%s: it gets %d stacks after it has left", line, q.late)
		}
	}
}
