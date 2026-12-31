package cmds

import (
	"cmp"
	"maps"
	"math/rand/v2"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// dataLines are part of everyLine, which is cut at every ; and line break. They end with a line break.
const dataLines = `data; data get; data get entity Alice; data get entity Alice Pos[0]; data get entity Alice Pos[0] 10; data get entity Alice Pos; data get entity Alice nonsense; data get entity Alice Pos[]; data get entity Alice Pos 2
data get entity Alice Pos[; data get entity Nobody; data get entity @e; data merge entity Alice {a:1}; data remove entity Alice Pos; data modify entity Alice a set value 1; data get block 5 5 5; data get block 999 5 5
setblock 5 5 5 chest; data get block 5 5 5; data get block 5 5 5 y 2.5; data get block 5 5 5 Items; data merge block 5 5 5 {Lock:"x"}; data modify block 5 5 5 x set value 9; data remove block 5 5 5 nonsense; data merge block 5 5 5 {a:
data get storage a:b; data merge storage a:b {n:1,l:[1,2],s:"text",c:{d:1.5f},m:[1,"b"]}; data merge storage a:b {n:1}; data get storage a:b; data get storage a:b n; data get storage a:b n 2.5; data get storage a:b s 1; data get storage a:b l[]
data modify storage a:b l append value 3; data modify storage a:b l insert 9 value 3; data modify storage a:b n append value 3; data modify storage a:b l merge value {}; data modify storage a:b c merge value 1; data modify storage a:b n set value 1
data modify storage a:b t set string storage a:b s 1 2; data modify storage a:b t set string storage a:b s 3 2; data modify storage a:b t set string storage a:b s 9; data modify storage a:b t set string storage a:b c
data modify storage a:b t set from storage a:b nothing; data modify storage a:b t set from entity Alice Pos; data modify storage a:b {} set value {}; data modify storage a:b t set value {; data modify storage a:b t
data modify storage a:b f set compute default float {type:"constant",value:1.5}; data modify storage a:b f set compute default integer {type:"uniform",min:1,max:2}; data modify storage a:b f set compute block 1 2 3 integer nonsense; data modify storage a:b f set compute entity Alice float {}
data remove storage a:b s; data remove storage a:b s; data remove storage a:b {}
`

// repeated runs a line until it fails, with one budget and without answers, as functions do.
func repeated(t *testing.T, c *Commands, times int, line string) (worked int, err error) {
	t.Helper()
	src := c.ConsoleSource(true)
	src.mute, src.frame = true, &frame{}
	defer c.begin(src)()
	parsed, err := command.Parse(c.root, line, src)
	if err != nil {
		t.Fatal(err)
	}
	for stages := parsed.Stages(); worked < times; worked++ {
		if _, err = c.perform(stages, src, alone); err != nil {
			break
		}
	}
	return worked, err
}

func (g *game) result(c *Commands, line string) int {
	g.console = nil
	n, _ := c.Run(c.ConsoleSource(false), line)
	return n
}

func TestDataGet(t *testing.T) {
	g := newGame()
	c := New(g.env())
	c.Run(c.ConsoleSource(true), `data merge storage a:b {n:-7,d:2.5d,s:"a😀",l:[1,"b"],i:[I;1,2,3],c:{x:1,y:2},big:9000000000L,none:[]}`)
	for _, x := range []struct {
		line   string
		result int
		says   string
	}{
		{"data get storage a:c", 1, "commands.data.storage.query(a:c, {})"},
		{"data get storage a:b n", -7, "commands.data.storage.query(a:b, -7)"},
		{"data get storage a:b d", 2, "commands.data.storage.query(a:b, 2.5d)"},
		{"data get storage a:b s", 3, `commands.data.storage.query(a:b, "a😀")`},
		{"data get storage a:b l", 2, `commands.data.storage.query(a:b, [1, "b"])`},
		{"data get storage a:b l[1]", 1, `commands.data.storage.query(a:b, "b")`},
		{"data get storage a:b i", 3, "commands.data.storage.query(a:b, [I; 1, 2, 3])"},
		{"data get storage a:b c", 2, "commands.data.storage.query(a:b, {x: 1, y: 2})"},
		{"data get storage a:b none", 0, "commands.data.storage.query(a:b, [])"},
		{"data get storage a:b big", 1<<31 - 1, "commands.data.storage.query(a:b, 9000000000L)"},
		{"data get storage a:b n 0.5", -4, "commands.data.storage.get(n, a:b, 0.50, -4)"},
		{"data get storage a:b d 1000000000000", 1<<31 - 1, "commands.data.storage.get(d, a:b, 1000000000000.00, 2147483647)"},
		{"data get storage a:b big -1", -1 << 31, "commands.data.storage.get(big, a:b, -1.00, -2147483648)"},
		{"data get storage a:b c.x -3", -3, "commands.data.storage.get(c.x, a:b, -3.00, -3)"},
		{"data get storage a:b s 1", 0, "commands.data.get.invalid(s)"},
		{"data get storage a:b l 1", 0, "commands.data.get.invalid(l)"},
		{"data get storage a:b x.y", 0, "arguments.nbtpath.nothing_found(x)"},
		{"data get storage a:b l[]", 0, "commands.data.get.multiple"},
		{"data get storage a:b i[] 2", 0, "commands.data.get.multiple"},
	} {
		equal(t, x.line, g.result(c, x.line), x.result)
		same(t, x.line, g.console, x.says)
	}
	g.data.Version.Protocol = protocol26_1 - 1
	equal(t, "before 26.1", g.result(c, "data get storage a:b big -1"), 1<<31-1)
	equal(t, "before 26.1", g.result(c, "data get storage a:b n 306783379"), 1<<31-1)
	equal(t, "before 26.1", g.result(c, "data get storage a:b n 300000000"), -2100000000)
	c.Run(c.ConsoleSource(true), "data modify storage a:b low set value -9e9")
	equal(t, "before 26.1", g.result(c, "data get storage a:b low"), 1<<31-1)
	g.spawn(0, 0, 1, 2, 3).Extra = compound(`{CustomName:"Bessie"}`)
	c.Run(c.ConsoleSource(true), "setblock 1 2 3 chest")
	g.says(t, c, "data get entity @n[type=cow] Pos[1]", "commands.data.entity.query(Bessie, 2.0d)")
	g.says(t, c, "data get entity @n[type=cow] Pos[1] 10", "commands.data.entity.get(Pos[1], Bessie, 10.00, 20)")
	g.says(t, c, "data get block 1 2 3 y", "commands.data.block.query(1, 2, 3, 2)")
	g.says(t, c, "data get block 1 2 3 y 2", "commands.data.block.get(y, 1, 2, 3, 2.00, 4)")

	alice, bob := g.join("Alice", 0, 0, 0, 4), g.join("Bob", 0, 0, 0, 4)
	src := PlayerSource(alice, g.levels[0])
	src.Body.Extra = compound("{XpLevel:5}")
	if n, ok := c.Run(src, "data get entity @s XpLevel"); n != 5 || !ok {
		t.Errorf("got %d %v", n, ok)
	}
	c.Run(src, "data get entity @s XpLevel 2")
	c.Run(src, "data get entity Bob Pos[0]")
	same(t, "who asks", alice.said(), "commands.data.entity.query(Alice, 5)", "commands.data.entity.get(XpLevel, Alice, 2.00, 10)", "commands.data.entity.query(Bob, 0.0d)")
	same(t, "other operators", bob.said())
}

// Each kind of holder can be changed in every way, and says so.
func TestDataChanges(t *testing.T) {
	g := newGame()
	c := New(g.env())
	cow := g.spawn(0, 0, 1, 2, 3)
	cow.Extra = compound(`{CustomName:"Bessie"}`)
	c.Run(c.ConsoleSource(true), "setblock 1 2 3 chest")
	for _, x := range []struct{ line, says string }{
		{"block 1 2 3", "commands.data.block.modified(1, 2, 3)"}, {"entity @n[type=cow]", "commands.data.entity.modified(Bessie)"}, {"storage a:b", "commands.data.storage.modified(a:b)"},
	} {
		for _, step := range []struct {
			what, says, now string // an empty text stands for that of a change
		}{
			{"merge # {t:{l:[1],a:1}}", "", `{l:[1],a:1}`},
			{"merge # {t:{l:[1],a:1}}", "commands.data.merge.failed", `{l:[1],a:1}`},
			{"modify # t.l append value 2", "", `{l:[1,2],a:1}`},
			{"modify # t.l prepend value 0", "", `{l:[0,1,2],a:1}`},
			{"modify # t.l insert 1 from storage x:x n", "", `{l:[0,"n",1,2],a:1}`},
			{"modify # t merge value {a:2,b:{c:1}}", "", `{l:[0,"n",1,2],a:2,b:{c:1}}`},
			{"modify # t set from # t.b", "", `{c:1}`},
			{"modify # t.c set string storage x:x n", "", `{c:"n"}`},
			{`modify # t.c set compute default integer {type:"constant",value:5}`, "", `{c:5}`},
			{"modify # t.c append value 2", "commands.data.modify.expected_list(5)", `{c:5}`},
			{"modify # t.c merge value {}", "commands.data.modify.expected_object(5)", `{c:5}`},
			{"modify # t.d.e set value 1b", "", `{c:5,d:{e:1b}}`},
			{"remove # t.d", "", `{c:5}`},
			{"remove # t.d", "commands.data.merge.failed", `{c:5}`},
			{"remove # {}", "commands.data.merge.failed", `{c:5}`},
			{"modify # {} set value {}", "commands.data.merge.failed", `{c:5}`},
		} {
			c.Run(c.ConsoleSource(true), `data merge storage x:x {n:"n"}`)
			line := "data " + strings.ReplaceAll(step.what, "#", x.line)
			equal(t, "result of "+line, g.result(c, line) == 1, step.says == "")
			same(t, line, g.console, cmp.Or(step.says, x.says))
			delete(c.storages, "look")
			c.Run(c.ConsoleSource(true), "data modify storage look:at x set from "+x.line+" t")
			equal(t, "what is left by "+line, stored(t, c, "look:at"), nbt.Format(compound("{x:"+step.now+"}")))
		}
	}

	bob := g.join("Bob", 0, 0, 0, 4)
	c.Run(c.ConsoleSource(false), "data merge storage a:b {x:1}")
	same(t, "other operators", bob.said(), "chat.type.admin(Server, commands.data.storage.modified(a:b))")
}

// How many values differ counts only for modify.
func TestDataResults(t *testing.T) {
	g := newGame()
	c := New(g.env())
	for _, x := range []struct {
		line string
		want int
	}{{"merge storage a:b {l:[1,2,3],x:1,y:2}", 1}, {"modify storage a:b l[] set value 5", 3}, {"remove storage a:b l[]", 3}} {
		equal(t, x.line, g.result(c, "data "+x.line), x.want)
	}
}

func TestDataOfPlayers(t *testing.T) {
	g := newGame()
	c := New(g.env())
	alice := g.join("Alice", 1, 2, 3, 4)
	alice.body.Extra = compound(`{l:[1],c:{}}`)
	was := nbt.Format(g.Save(alice.body))
	for _, line := range []string{"merge entity Alice {a:1}", "remove entity Alice l", "modify entity Alice l append value 1", "modify entity Alice l insert 0 value 1",
		"modify entity Alice l prepend value 1", "modify entity Alice c merge value {a:1}", "modify entity Alice l set value 1"} {
		g.says(t, c, "data "+line, "commands.data.entity.invalid")
	}
	equal(t, "Alice", nbt.Format(g.Save(alice.body)), was)
	g.says(t, c, "data modify storage a:b x set from entity Alice l[0]", "commands.data.storage.modified(a:b)")
}

func TestDataMoves(t *testing.T) {
	g := newGame()
	c := New(g.env())
	cow := g.spawn(0, 0, 1, 2, 3)
	c.Run(c.ConsoleSource(true), "data modify entity @n[type=cow] Pos[1] set value 60d")
	equal(t, "place", cow.Body.Pos, geom.Vec3{X: 1, Y: 60, Z: 3})
	g.did(t, "teleport 1 relative 0")
	c.Run(c.ConsoleSource(true), `data merge entity @n[type=cow] {id:"pig",UUID:[I;1,2,3,4],Passengers:[{id:"pig"}],Motion:[0d,1d,0d]}`)
	equal(t, "speed", cow.Body.Vel, geom.Vec3{Y: 1})
	for path, says := range map[string]string{"id": "arguments.nbtpath.nothing_found(id)", "UUID": "commands.data.entity.query(entity.minecraft.cow, [I; 0, 0, 0, 1])", "Passengers": "arguments.nbtpath.nothing_found(Passengers)"} {
		g.says(t, c, "data get entity @n[type=cow] "+path, says)
	}
	c.Run(c.ConsoleSource(true), "setblock 1 2 3 chest")
	c.Run(c.ConsoleSource(true), "data merge block 1 2 3 {x:7,id:\"furnace\"}")
	g.says(t, c, "data get block 1 2 3 x", "commands.data.block.query(1, 2, 3, 1)")
	g.says(t, c, "data get block 1 2 3 id", `commands.data.block.query(1, 2, 3, "minecraft:chest")`)
}

// allocated returns how many bytes f takes from the heap.
func allocated(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

// What a function reads is not even made into a text.
func TestQuietData(t *testing.T) {
	g := newGame()
	c := New(g.env())
	c.Run(c.ConsoleSource(true), "data merge storage a:b {l:["+strings.Repeat("1,", 5000)+"]}")
	g.console = nil
	for _, line := range []string{"data get storage a:b", "data get storage a:b l", "data get storage a:b l[0] 5", "data modify storage a:b l append value 1"} {
		if size := allocated(func() {
			if n, err := repeated(t, c, 100, line); n != 100 {
				t.Error(line, err)
			}
		}); size > 1<<20 {
			t.Errorf("%s takes %d bytes", line, size)
		}
	}
	_, err := repeated(t, c, 1, "data modify storage a:b {} append value 1")
	fails(t, "no list", err, "commands.data.modify.expected_list")
	same(t, "a function", g.console)
}

// Long answers are work, so that a line for many cannot send too much.
func TestWorkOfAnswers(t *testing.T) {
	g := newGame()
	alice := g.join("Alice", 0, 0, 0, 4)
	g.join("Bob", 0, 0, 0, 0)
	c := New(g.env())
	c.Run(c.ConsoleSource(true), "data merge storage a:b {n:1,l:["+strings.Repeat("1b,", 5000)+`],s:"`+strings.Repeat("x", 60_000)+`"}`)
	const enough = 1 << 18
	many := "execute " + strings.Repeat("as @a ", 11) + "run data get storage a:b "
	for path, most := range map[string]int{"n": 1 << 11, "l": enough / shownParts, "s": enough * askedPerWork / shownBytes} {
		alice.heard = nil
		src := PlayerSource(alice, g.levels[0])
		end := c.begin(src)
		c.effort = enough
		c.Run(src, many+path)
		end()
		if n := len(alice.heard); n > most || n < most/8 || path == "n" && n < most {
			t.Errorf("%d answers about %s, at most %d", n, path, most)
		}
	}
}

// How long a text is counts as work, also where nobody hears the answer.
func TestWorkOfLongTexts(t *testing.T) {
	g := newGame()
	c := New(g.env())
	const size = 60_000
	c.Run(c.ConsoleSource(true), `data merge storage a:b {s:"`+strings.Repeat("x", size)+`"}`)
	if n, err := repeated(t, c, 1, "data get storage a:b s"); n != 1 || usualEffort-c.effort < size/copiedPerWork {
		t.Errorf("%d work, %v", usualEffort-c.effort, err)
	}
}

// Only what the server has parts for is there.
func TestDataWithoutParts(t *testing.T) {
	g := newGame()
	children := func(change func(*Env), path ...string) string {
		env := g.env()
		change(&env)
		n := New(env).root
		for _, word := range append([]string{"data"}, path...) {
			next := slices.IndexFunc(n.Children, func(c *command.Node) bool { return c.Name == word })
			if next < 0 {
				return "nothing"
			}
			n = n.Children[next]
		}
		var names []string
		for _, c := range n.Children {
			names = append(names, c.Name)
		}
		return strings.Join(names, " ")
	}
	source := []string{"modify", "storage", "target", "targetPath", "set"}
	for _, x := range []struct {
		change func(*Env)
		path   []string
		want   string
	}{
		{func(*Env) {}, nil, "get merge modify remove"},
		{func(*Env) {}, source, "from string value compute"},
		{func(e *Env) { e.Loot = nil }, source, "from string value"},
		{func(e *Env) { e.Blocks = nil }, append(slices.Clone(source), "from"), "entity storage"},
		{func(e *Env) { e.Rewriter, e.BlockData = nil, nil }, []string{"merge"}, "storage"},
		{func(e *Env) { e.Parts = Parts{} }, nil, "get"},
		{func(e *Env) { e.Parts = Parts{} }, []string{"get"}, "block entity"},
	} {
		equal(t, strings.Join(x.path, " "), children(x.change, x.path...), x.want)
	}
	delete(g.data.Reg, "minecraft:command_argument_type")
	equal(t, "an older version", children(func(*Env) {}, source...), "from string value")
}

func TestDataCompletion(t *testing.T) {
	g := gameWith(map[string]string{"data/a/context_int_provider/five.json": "5", "data/a/context_float_provider/half.json": "0.5"})
	c := New(g.env())
	c.Run(c.ConsoleSource(true), "data merge storage a:b {x:1}")
	g.join("Alice", 0, 0, 0, 4)
	for line, want := range map[string][]string{
		"data ": {"get", "merge", "modify", "remove"}, "data get ": {"block", "entity", "storage"}, "data get storage ": {"a:b"}, "data get entity A": {"Alice"}, "data merge storage b": {"a:b"},
		"data modify storage a:b x ": {"append", "insert", "merge", "prepend", "set"}, "data modify storage a:b x insert 1 ": {"compute", "from", "string", "value"},
		"data modify storage a:b x set from storage ": {"a:b"}, "data modify storage a:b x set string ": {"block", "entity", "storage"}, "data modify storage a:b x set string entity Al": {"Alice"},
		"data modify storage a:b x set compute ": {"block", "default", "entity"}, "data modify storage a:b x set compute entity Al": {"Alice"},
		"data modify storage a:b x set compute default ": {"float", "integer"}, "data modify storage a:b x set compute default float ": {"a:half"}, "data modify storage a:b x set compute block 1 2 3 integer ": {"a:five"},
	} {
		_, found := c.Suggest(c.ConsoleSource(true), line)
		var got []string
		for _, s := range found {
			got = append(got, s.Text)
		}
		same(t, line, got, want...)
	}
	asks := map[string]bool{}
	tree := c.Tree(anyone(command.Owner), false)
	for below := []int32{child(tree, "data")}; len(below) > 0; below = below[1:] {
		n := tree.Nodes[below[0]]
		below = append(below, n.Children...)
		if n.AskServer {
			asks[strings.TrimSpace(n.Name+" "+string(n.Parser.Registry))] = true
		}
	}
	same(t, "what clients ask for", slices.Sorted(maps.Keys(asks)), "provider minecraft:command_compute_default", "provider minecraft:command_compute_entity", "provider minecraft:command_compute_position",
		"source", "target")
}

// A line that fails leaves a block as it was. Storages keep what it has done, see TestModifyStopsHalfway.
func TestFailedDataLines(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	g := newGame()
	c := New(g.env())
	failed := 0
	pick := func(from ...string) string { return from[r.IntN(len(from))] }
	paths := []string{"l", "l[]", "l[0]", "l[-1]", "l[].x", "l[{x:1}]", "l[{x:1}].y", "c", "c.d", "c{d:1}.e", "c.l", "c.l[1]", "n", "{}", "{n:1}.c"}
	for range 4000 {
		c.storages = storages{}
		c.Run(c.ConsoleSource(true), `data merge storage a:b {l:[{x:1},{x:[1,2],y:2},[3],4],c:{d:1,l:["a","b"]},n:1}`)
		c.Run(c.ConsoleSource(true), "setblock 1 2 3 stone")
		c.Run(c.ConsoleSource(true), "setblock 1 2 3 chest")
		c.Run(c.ConsoleSource(true), "data modify block 1 2 3 {} merge from storage a:b")
		now := func() string { return nbt.Format(blockEntity(g.levels[0], geom.BlockPos{X: 1, Y: 2, Z: 3}).Extra) }
		was := now()
		how := pick("append", "prepend", "insert "+pick("0", "1", "2", "-2", "9"), "merge", "set")
		value := pick("value 1", "value {w:2}", "value {}", "value [1]", "value "+strings.Repeat("[", 249)+strings.Repeat("]", 249), "from storage a:b", "from storage a:b "+pick(paths...), "string storage a:b "+pick(paths...)+pick("", " 0 1", " 1", " 5"))
		line := "data modify block 1 2 3 " + pick(paths...) + " " + how + " " + value
		if _, ok := c.Run(c.ConsoleSource(true), line); ok {
			if now() == was {
				t.Fatalf("%s changes nothing", line)
			}
			continue
		}
		if failed++; now() != was {
			t.Fatalf("%s fails and leaves %s", line, now())
		}
	}
	if failed < 1000 || failed > 3500 {
		t.Errorf("%d failures say little", failed)
	}
}

// A list that has grown has memory for more. A line changes it only once, also when it fails at the next one.
func TestFailedInsert(t *testing.T) {
	g := newGame()
	c := New(g.env())
	c.Run(c.ConsoleSource(true), "data merge storage a:b {l:[[1],5]}")
	for range 4 {
		c.Run(c.ConsoleSource(true), "data modify storage a:b l[0] append value 2")
	}
	g.says(t, c, "data modify storage a:b l[] prepend value 0", "commands.data.modify.expected_list(5)")
	equal(t, "what is left", stored(t, c, "a:b"), nbt.Format(compound("{l:[[0,1,2,2,2,2],5]}")))
}

// Numbers are there from 26.3 on, also with the names that the version has.
func TestDataOfEveryVersion(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		computes := g.data.Version.Protocol >= 777
		c.Run(c.ConsoleSource(true), `data modify storage a:b x set compute default integer {type:"constant",value:5}`)
		equal(t, "compute", stored(t, c, "a:b") == "{x:5}", computes)
		for word, folder := range map[string]string{"integer": wholeNumber, "float": realNumber} {
			read, names := 0, c.fileNames(folder, ".json")
			for _, name := range names {
				g.console = nil
				if _, ok := c.Run(c.ConsoleSource(false), "data modify storage a:b l append compute default "+word+" "+string(name)); ok {
					read++
				} else if !strings.HasPrefix(g.console[0], "Failed to parse") {
					t.Errorf("%s: %q", name, g.console)
				}
			}
			equal(t, "names", len(names) > 0 && read > 0, computes)
		}
	})
}
