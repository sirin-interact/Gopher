package cmds

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	disk "github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Every limit holds for real commands, exactly at its border, and the next line runs as if nothing had happened.
func TestLimits(t *testing.T) {
	const cut = "A command" + cutShort
	over := func(n int) string {
		return fmt.Sprintf("Command execution stopped due to limit (executed %d commands)", n)
	}
	double := func(times int) string { return "execute " + strings.Repeat("as @a ", times) + "run count" }
	rolls := usualEffort / (rollEffort + 1) // each with the work of one function
	for _, x := range []struct {
		what         string
		length, fork int32
		line         string
		counted      int
		says         string // the first message
	}{
		{"commands", 3, usualLimit, "execute as @a run count", 2, ""},
		{"one command too many", 2, usualLimit, "execute as @a run count", 1, over(2)},
		{"commands of a function", 5, usualLimit, "function test:three", 3, "commands.function.scheduled.single(test:three)"},
		{"commands of a condition", 5, usualLimit, "execute if function test:three run count", 3, ""},
		{"one too many for a condition", 3, usualLimit, "execute if function test:three run count", 2, over(3)},
		{"commands behind a condition", 6, usualLimit, "execute unless function test:three run count", 4, ""},
		{"one function too deep", 1 << 30, usualLimit, "function test:endless", deepest, "commands.function.scheduled.single(test:endless)"},
		{"functions that go on in themselves", 1_000_000, usualLimit, "function test:goes", 500_000, "commands.function.scheduled.single(test:goes)"},
		{"commands of aliases", 5, usualLimit, "again", 2, over(5)},
		{"aliases", usualLimit, usualLimit, "again", mostAliasRuns, "Command /again failed: alias again runs too many other aliases"},
		{"sources", usualLimit, 5, double(2), 4, ""},
		{"one source too many", usualLimit, 4, double(2), 0, ""},
		{"many sources", 1 << 30, 1 << 30, double(18), mostSources, ""},
		{"more sources because of the rule", 1 << 30, 1 << 30, double(19), 2 * mostSources, ""},
		{"words", usualLimit, usualLimit, strings.Repeat("execute run ", 8189) + "execute if entity @a run count", 1, ""},
		{"one word too many", usualLimit, usualLimit, strings.Repeat("execute run ", 8190) + "execute align x run count", 0, "command.unknown.argument"},
		{"work", usualLimit, usualLimit, "execute if function test:roll run count", rolls, cut},
		{"chunks that entities load", usualLimit, usualLimit, "execute if function test:far run count", usualEffort/loadEffort - 1, cut},
		{"blocks", usualLimit, usualLimit, "execute if blocks 0 0 0 31 31 31 0 0 0 all run count", 1, ""},
		{"too many blocks", usualLimit, usualLimit, "execute if blocks 0 0 0 31 32 31 0 0 0 all", 0, "commands.execute.blocks.toobig(32768, 33792)"},
	} {
		s, _ := withFunctions(map[string]string{"three": "count\ncount\ncount", "roll": "loot spawn ~ ~ ~ loot {}\ncount\nfunction test:roll", "far": "summon pig 1000 0 0\ncount\nfunction test:far", "endless": "count\nfunction test:endless\nspy 1", "goes": "count\nfunction test:goes"})
		counted := 0
		s.c.add(builtin("count", command.Gamemaster).Do(s.c.do(func(*Source, *command.Context) (int, error) { counted++; return 1, nil })))
		s.c.readFunctions()
		if err := s.c.AddAliases(Aliases{"again": {"count", "again"}}); err != nil {
			t.Fatal(err)
		}
		s.rules[sequenceRule], s.rules[forkRule] = x.length, x.fork
		s.run(x.line)
		equal(t, x.what, counted, x.counted)
		says := ""
		if len(s.console) > 0 {
			says = s.console[0]
		}
		equal(t, x.what+" says", says, x.says)
		if _, ok := s.run("count"); !ok || counted != x.counted+1 || s.c.running {
			t.Errorf("%s: the next line does not run", x.what)
		}
	}
}

// Everybody waits for a chunk that a summoned or moved entity needs, but not for that of a player.
func TestWorkOfChunks(t *testing.T) {
	for line, chunks := range map[string]int{
		"summon pig 1 0 1": 0, "summon pig 100 0 1": 1, "execute positioned 100 0 1 summon pig run seed": 1, "execute in the_nether run summon pig 100 0 1": 1,
		"tp @e[type=cow] 5 0 5": 0, "tp @e[type=cow] 100 0 1": 2, "tp @e[type=cow] 40000000 0 0": 0, "tp @a 100 0 1": 0,
		"data merge entity @n[type=cow] {Pos:[5d,0d,5d]}": 0, "data merge entity @n[type=cow] {Pos:[100d,0d,1d],Fire:7}": 1, "data merge entity @n[type=cow] {Rotation:[5f,0f],Fire:7}": 0,
	} {
		g := newGame()
		c := New(g.env())
		g.join("Alice", 0, 0, 0, 4)
		cow := g.spawn(0, 0, 1, 0, 1)
		g.spawn(0, 0, 9, 0, 9)
		src := c.ConsoleSource(true)
		if chunks > 0 { // without the work for one nothing happens
			end := c.begin(src)
			c.effort = loadEffort - 1
			_, ok := c.Run(src, line)
			end()
			equal(t, line+" without work is no failure", ok, true)
			equal(t, line+" without work", fmt.Sprint(g.last, cow.Body.Pos.X, g.Save(cow).Has("Fire")), "3 1 false")
			g.did(t)
		}
		c.Run(src, line)
		equal(t, line, (usualEffort-c.effort)/loadEffort, chunks)
	}
}

// The deepest function that may run does, with everything behind its call. One more is the end of all.
func TestDepth(t *testing.T) {
	for levels, want := range map[int]int{deepest: deepest, deepest + 1: 0} {
		s, _ := withFunctions(map[string]string{"deep": "data remove storage test:s l[0]\nexecute if data storage test:s l[0] run function test:deep\nspy 1"})
		s.rules[sequenceRule] = 1 << 30
		if err := s.c.storageHolder("test:s").edit(put("l", make([]int32, levels))); err != nil {
			t.Fatal(err)
		}
		s.run("function test:deep")
		equal(t, "ended functions", len(s.ran), want)
	}
}

// Data has the largest size that is allowed, and no byte more.
func TestDataLimits(t *testing.T) {
	g := newGame()
	c := New(g.env())
	text := strings.Repeat("x", 60_000)
	if err := c.storageHolder("test:s").edit(put("text", text)); err != nil {
		t.Fatal(err)
	}
	n, err := repeated(t, c, usualLimit, "data modify storage test:s l append from storage test:s text")
	fails(t, "data of one line", err, tooLarge)
	equal(t, "texts in one line", n, mostCopied/command.Size(text))

	cow, at := g.spawn(0, 0, 9, 9, 9), geom.BlockPos{X: 1, Y: 2, Z: 3}
	c.Run(c.ConsoleSource(true), "setblock 1 2 3 chest")
	block, err := c.blockHolder(c.ConsoleSource(true), at)
	if err != nil {
		t.Fatal(err)
	}
	for name, h := range map[string]*holder{"block 1 2 3": block, "entity @n[type=cow]": c.entityHolder(c.ConsoleSource(false), cow)} {
		data, err := h.read()
		if err != nil {
			t.Fatal(err)
		}
		room := nbt.MaxSize - command.Size(data) - command.Size([]byte{}) - len("full")
		for more, says := range []string{"commands.data." + h.kind + ".modified", tooLarge} {
			if err := c.storageHolder("test:s").edit(put("full", make([]byte, room+more))); err != nil {
				t.Fatal(err)
			}
			g.result(c, "data modify "+name+" full set from storage test:s full")
			if len(g.console) != 1 || !strings.HasPrefix(g.console[0], says) {
				t.Errorf("%s with %d more bytes says %q, want %s", name, more, g.console, says)
			}
		}
	}
}

// What a path makes on its way counts as stored, too, before any of it is there.
func TestPathLimits(t *testing.T) {
	g := newGame()
	c := New(g.env())
	spyOn(c)
	list := &nbt.List{}
	for range 3000 {
		list.Append(nbt.NewCompound())
	}
	if err := c.storageHolder("a:b").edit(put("l", list)); err != nil {
		t.Fatal(err)
	}
	was, long := stored(t, c, "a:b"), strings.Repeat("x", 60_000)
	for what, part := range map[string]string{"a pattern": `p{x:"` + long + `"}.c`, "a key": long, "a compound with a key": long + ".c"} {
		path := "storage a:b l[]." + part
		for line, says := range map[string][]string{
			"execute store result " + path + " int 1 run spy 1": nil, "data modify " + path + " set value 1": {tooLarge},
			"data modify " + path + " merge value {a:1}": {tooLarge}, "data modify " + path + " append value 1": {tooLarge},
		} {
			what := what + ": " + line[:20] + line[len(line)-20:]
			g.console = nil
			c.Run(c.ConsoleSource(false), line)
			same(t, what, g.console, says...)
			equal(t, what+" leaves the storage", stored(t, c, "a:b") == was, true)
		}
	}
}

func TestLootLimits(t *testing.T) {
	g := newGame()
	c := New(g.env())
	for table, want := range map[string]int{
		`{pools:[{rolls:4096,entries:[{type:"item",name:"stone"}]}]}`: 4096, `{pools:[{rolls:4097,entries:[{type:"item",name:"stone"}]}]}`: 4096,
		`{pools:[{rolls:16383,entries:[{type:"empty"}]},{rolls:1,entries:[{type:"item",name:"stone"}]}]}`: 1, `{pools:[{rolls:16384,entries:[{type:"empty"}]},{rolls:1,entries:[{type:"item",name:"stone"}]}]}`: 0,
	} {
		equal(t, table, g.result(c, "loot spawn ~ ~ ~ loot "+table), want)
	}
}

// What commands store is in the files of the world after a real restart.
func TestStorageOnDisk(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, _ *Commands) {
		dir, says := filepath.Join(t.TempDir(), "world"), map[string]string{}
		for start := range 3 {
			level := disk.NewLevel(disk.Options{Dir: dir, Data: g.data, New: &disk.NewWorld{}})
			if _, err := level.Open(t.Context()); err != nil {
				t.Fatal(err)
			}
			env := g.env()
			env.Saved = func(name key.Key) (*nbt.Compound, error) { return level.Saved(nil, name) }
			c := New(env)
			for _, name := range []string{"a:b", "a:c/d", "e.f:g"} {
				if start == 0 {
					c.Run(c.ConsoleSource(true), "data merge storage "+name+` {n:0,l:[1,"two",{x:3}],i:[I;1,2],"a key":1.5f}`)
				}
				g.console = nil
				if n, ok := c.Run(c.ConsoleSource(true), "data get storage "+name+" n"); n != start || !ok {
					t.Errorf("start %d: %s has %d %v", start, name, n, ok)
				}
				g.result(c, "data get storage "+name+" l")
				if start > 0 && says[name] != g.console[0] {
					t.Errorf("start %d: %q was %q", start, g.console[0], says[name])
				}
				says[name] = g.console[0]
				g.result(c, "data modify storage "+name+" n set value "+string(rune('1'+start)))
			}
			for name, data := range c.Storages() {
				if err := level.PutSaved(nil, name, data); err != nil {
					t.Fatal(err)
				}
			}
			if err := level.Close(); err != nil {
				t.Fatal(err)
			}
		}
	})
}
