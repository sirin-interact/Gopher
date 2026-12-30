package command

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func equal[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func tag(t *testing.T, s string) any {
	t.Helper()
	v, err := nbt.Parse(s)
	if err != nil {
		t.Fatalf("%s: %v", s, err)
	}
	return v
}

// level is a source with an operator level.
type level int

func (l level) May(need int, _ string) bool { return int(l) >= need }

const furnace = registry.ID(1)

func testData() *registry.Data {
	reg := func(name key.Key, entries ...key.Key) *registry.Registry {
		r := &registry.Registry{Name: name, Keys: entries, ByKey: map[key.Key]registry.ID{}}
		for i, k := range entries {
			r.ByKey[k] = registry.ID(i)
		}
		return r
	}
	d := &registry.Data{Reg: map[key.Key]*registry.Registry{
		blockRegistry:  reg(blockRegistry, "minecraft:air", "minecraft:furnace", "mod:lamp"),
		entityRegistry: reg(entityRegistry, "minecraft:cow", "minecraft:player", "minecraft:marker"),
	}}
	d.Blocks = []registry.Block{
		{Key: "minecraft:air", Entity: registry.None},
		{Key: "minecraft:furnace", First: 1, Default: 2, Entity: 0, Props: []registry.Property{
			{Name: "facing", Values: []string{"north", "south", "west", "east"}, Stride: 2}, {Name: "lit", Values: []string{"true", "false"}, Stride: 1},
		}},
		{Key: "mod:lamp", First: 9, Default: 9, Entity: registry.None, Props: []registry.Property{{Name: "lit", Values: []string{"true", "false"}, Stride: 1}}},
	}
	for id, n := range []int{1, 8, 2} {
		for range n {
			d.States = append(d.States, registry.StateInfo{Block: registry.ID(id)})
		}
	}
	d.Entities = []registry.EntityType{{Key: "minecraft:cow", Summon: true}, {Key: "minecraft:player"}, {Key: "minecraft:marker", Summon: true}}
	d.Tags = map[key.Key]map[key.Key][]registry.ID{blockRegistry: {"mod:lights": {1, 2}}}
	return d
}

// testTree is a tree with a command for every way of going on.
func testTree() *Node {
	d := testData()
	run := func(c *Context) (int, error) {
		n, _ := Optional[int32](c, "amount")
		return int(n), nil
	}
	pay := Word("pay").Then(Arg("who", Name()).Then(Arg("amount", Int(1, 10)).Do(run)))
	return Root().Then(
		pay,
		Word("p").To(pay),
		Word("wait").Do(run).Then(Arg("time", Time(0)).Do(run), Word("now").Do(run)),
		Word("set").Need(Admin, "test.set").Then(Arg("block", BlockStates(d)).Do(run)),
		Word("test").Then(Arg("block", BlockTests(d)).Do(run)),
		Word("say").Then(Arg("text", Messages(d)).Do(run)),
		Word("flag").Then(Arg("on", Bool()).Do(run)),
		Word("go").Then(Arg("pos", Vec3()).Do(run)),
		Word("find").Then(Arg("who", Entities(d)).Do(run)),
		Word("name").Then(Arg("quoted", Entity(d)).Do(run)),
		Word("new").Then(Arg("kind", Entry(d, entityRegistry)).Hint(Summonable(d)).Do(run)),
	)
}

func TestParse(t *testing.T) {
	root := testTree()
	for _, c := range []struct {
		line string
		src  level
		key  string
		at   int
	}{
		{"pay bob 5", 0, "", 0}, {"p bob 5", 0, "", 0}, {"pay bob 0", 0, "argument.integer.low", 8}, {"pay bob 11", 0, "argument.integer.big", 8},
		{"pay bob 5x", 0, "command.expected.separator", 9}, {"pay bob", 0, "command.unknown.command", 7}, {"pay bob 5 6", 0, "command.unknown.argument", 10},
		{"", 0, "command.unknown.command", 0}, {"nothing", 0, "command.unknown.command", 0}, {"wait", 0, "", 0}, {"wait now", 0, "", 0}, {"wait 5x", 0, "argument.time.invalid_unit", 7},
		{"wait 99999999999", 0, "argument.time.tick_count_too_high", 16}, {"set mod:lamp", 0, "command.unknown.command", 0}, {"set mod:lamp", Admin, "", 0},
		{"set mod:lamp[lit=maybe]", Admin, "argument.block.property.invalid", 17}, {"set #mod:lights", Admin, "argument.block.tag.disallowed", 4}, {"set mod:candle", Admin, "argument.block.id.invalid", 4},
		{"test #mod:lights[lit=true]", 0, "", 0}, {"test #mod:darkness", 0, "arguments.block.tag.unknown", 5}, {"flag maybe", 0, "parsing.bool.invalid", 5}, {"go 1 2", 0, "argument.pos3d.incomplete", 3},
		{"go ~ ~1 ^", 0, "argument.pos.mixed", 8}, {"find @e", 0, "argument.entity.selector.not_allowed", 5}, {"find @e", Gamemaster, "", 0}, {"name @e", Gamemaster, "argument.entity.toomany", 0},
		{`name "bob"`, 0, "", 0}, {`name "bob`, 0, "parsing.quote.expected.end", 9}, {`name "b\ob"`, 0, "parsing.quote.escape", 8}, {"find 0-0-0-0-1", 0, "", 0},
		{"say " + strings.Repeat("a", 257), 0, "argument.message.too_long", -1}, {"say " + strings.Repeat("한", 256), 0, "", 0}, {"new minecraft:unicorn", 0, "argument.resource.not_found", 21},
	} {
		_, err := Parse(root, c.line, c.src)
		var failure *Error
		switch {
		case err == nil && c.key == "":
		case !errors.As(err, &failure):
			t.Errorf("%q: got %v, want %s", c.line, err, c.key)
		case failure.Key != c.key || failure.At != c.at:
			t.Errorf("%q: got %s at %d, want %s at %d", c.line, failure.Key, failure.At, c.key, c.at)
		}
	}
}

func TestContext(t *testing.T) {
	c, err := Parse(testTree(), "p bob 7", level(0))
	if err != nil {
		t.Fatal(err)
	}
	n, err := c.Execute()
	equal(t, "result", n, 7)
	if err != nil {
		t.Error(err)
	}
	equal(t, "argument", Value[string](c, "who"), "bob")
	equal(t, "word", c.Has("p"), true)
	equal(t, "argument is no word", c.Has("who"), false)
	_, ok := Optional[string](c, "amount")
	equal(t, "wrong type", ok, false)
}

func TestReplacedWord(t *testing.T) {
	root := testTree().Then(Word("pay").Do(func(*Context) (int, error) { return 42, nil }))
	c, err := Parse(root, "pay", level(0))
	if err != nil {
		t.Fatal(err)
	}
	n, _ := c.Execute()
	equal(t, "result", n, 42)
	equal(t, "children", len(root.Children), 11)
	if _, err := Parse(root, "p bob 5", level(0)); err != nil {
		t.Errorf("the word that led to the old command: %v", err)
	}
}

func TestErrorPlace(t *testing.T) {
	for line, want := range map[string]string{
		"pay bob 11":          "pay bob 11<",
		"pay bob_and_carl 11": "..._and_carl 11<",
		"pay x 5 한국어":         "pay x 5 한국어<",
		"nothing":             "nothing<",
		`name "한국어한국어한국어한\국어"`: `...국어한국어한국어한\국어"<`,
		"wait 5 extra words":   "wait 5 extra words<",
	} {
		_, err := Parse(testTree(), line, level(0))
		var failure *Error
		if !errors.As(err, &failure) {
			t.Errorf("%s: %v", line, err)
			continue
		}
		where, ok := failure.Context()
		l := &Lang{messages: map[string]string{hereKey: "<"}}
		if got := l.Plain(where); !ok || got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
	_, err := Parse(testTree(), "find @한", level(Gamemaster))
	equal(t, "unknown selector", err.Error(), "argument.entity.selector.unknown @한")
	if _, ok := Fail("x").Context(); ok {
		t.Error("a failure without a place has one")
	}
	equal(t, "as an error", Fail("key.of.message", 5, float32(0.5), key.MC("a"), text.Plain("b")).Error(), "key.of.message 5 0.5 minecraft:a b")
}

func TestSuggest(t *testing.T) {
	root := testTree()
	for _, c := range []struct {
		line  string
		src   level
		start int
		want  string
	}{
		{"", 0, 0, "find flag go name new p pay say test wait"}, {"S", Admin, 0, "say set"}, {"pa", 0, 0, "pay"}, {"pay", 0, 3, ""}, {"nothing ", 0, 8, ""},
		{"wait ", 0, 5, "now"}, {"wait 5", 0, 6, "d s t"}, {"wait 5s", 0, 7, ""}, {"flag ", 0, 5, "false true"}, {"flag T", 0, 5, "true"},
		{"go ", 0, 3, "~|~ ~|~ ~ ~"}, {"go 1", 0, 3, "1 ~|1 ~ ~"}, {"go ^", 0, 3, "^ ^|^ ^ ^"}, {"go x", 0, 4, ""},
		{"find ", 0, 5, "Ann Bob"}, {"find b", 0, 5, "Bob"}, {"find @e[type=!mar", Gamemaster, 13, "!minecraft:marker"}, {"find @e[sort=ne", Gamemaster, 13, "nearest"},
		{"test ", 0, 5, "#mod:lights minecraft:air minecraft:furnace mod:lamp"}, {"test furn", 0, 5, "minecraft:furnace"}, {"test furnace", 0, 12, "[ {"},
		{"test furnace[", 0, 13, "] facing= lit="}, {"test furnace[lit=true,", 0, 22, "facing="}, {"test furnace[facing=e", 0, 20, "east"}, {"test furnace[facing=east", 0, 24, ", ]"},
		{"test #mod:lights", 0, 16, "[ {"}, {"test #mod:lights[", 0, 17, "] facing= lit="}, {"test #mod:lights[lit=", 0, 21, "false true"}, {"test #mod:lights[lit=tr", 0, 21, "true"},
		{"test #mod:lights[lit=true", 0, 25, ", ]"}, {"test #mod:lights[lit=true,", 0, 26, "facing="}, {"test #mod:lights[lit=true]", 0, 26, "{"}, {"test #mod:lights[lit=x", 0, 22, ""},
		{"new ", 0, 4, "minecraft:cow minecraft:marker"},
	} {
		start, found := Suggest(root, c.line, c.src, []string{"Ann", "Bob"})
		var got []string
		for _, s := range found {
			got = append(got, s.Text)
		}
		want := strings.FieldsFunc(c.want, func(r rune) bool { return r == '|' || r == ' ' && !strings.Contains(c.want, "|") })
		if start != c.start || !slices.Equal(got, want) {
			t.Errorf("%q: got %d %q, want %d %q", c.line, start, got, c.start, want)
		}
	}
	_, found := Suggest(root, "new c", level(0), nil)
	if len(found) != 1 || found[0].Tip == nil || new(Lang).Plain(*found[0].Tip) != "entity.minecraft.cow" {
		t.Errorf("tips: %v", found)
	}
}

// What is only for completion takes no time while a line is read, however many blocks a tag has.
func TestLongBlockTag(t *testing.T) {
	d := testData()
	for i := range 1000 {
		n := strconv.Itoa(i)
		d.Blocks = append(d.Blocks, registry.Block{Entity: registry.None, Props: []registry.Property{{Name: "p" + n, Values: []string{"0"}}, {Name: "p", Values: []string{n}}}})
		d.Tags[blockRegistry]["mod:all"] = append(d.Tags[blockRegistry]["mod:all"], registry.ID(len(d.Blocks)-1))
	}
	d.Tags[blockRegistry]["mod:one"] = d.Tags[blockRegistry]["mod:all"][:1]
	for _, end := range []string{"", "[p=0]", "[p=0,p0=0]{a:1}"} {
		memory := func(name string) float64 {
			return testing.AllocsPerRun(10, func() {
				if _, failure := BlockTests(d).parse(&Reader{line: name + end}, level(0)); failure != nil {
					t.Fatal(failure)
				}
			})
		}
		equal(t, "memory to read a tag"+end, memory("#mod:all"), memory("#mod:one"))
	}
}

// Nobody checks the properties behind a tag, so a line of a function can have very many.
func TestManyProperties(t *testing.T) {
	const count = 100_000
	var line strings.Builder
	line.WriteString("#mod:lights[")
	for i := range count {
		fmt.Fprintf(&line, "p%d=0,", i)
	}
	start := time.Now()
	v, failure := BlockTests(testData()).parse(&Reader{line: line.String() + "p=0]"}, level(0))
	if took := time.Since(start); failure != nil || len(v.(*BlockTest).Props) != count+1 || took > 2*time.Second {
		t.Errorf("read in %v: %v", took, failure)
	}
	if _, failure = BlockTests(testData()).parse(&Reader{line: line.String() + "p7=0]"}, level(0)); failure == nil || failure.Key != "argument.block.property.duplicate" {
		t.Errorf("the same property again: %v", failure)
	}
}

// A list may name the same tag again and again.
func TestRepeatedEnchantments(t *testing.T) {
	d := testData()
	d.Reg[enchantmentRegistry] = &registry.Registry{Keys: []key.Key{"minecraft:a", "minecraft:b"}, ByKey: map[key.Key]registry.ID{"minecraft:a": 0, "minecraft:b": 1}}
	d.Tags[enchantmentRegistry] = map[key.Key][]registry.ID{"mod:all": {0, 1}}
	list := tag(t, `{enchantments:["b",`+strings.Repeat(`"#mod:all",`, 1000)+`"b"]}`).(*nbt.Compound)
	names, ok := (&testReader{stacks: stacks{data: d}}).enchantmentNames(list)
	if !ok || !slices.Equal(names, []key.Key{"minecraft:b", "minecraft:a", "minecraft:b"}) {
		t.Errorf("%d names, %v", len(names), ok)
	}
}

// A name that is no UUID is not taken apart, because every source of a line may do it again.
func TestParseUUID(t *testing.T) {
	for s, ok := range map[string]bool{
		"0-0-0-0-1": true, "00000000-0000-0000-0000-000000000001": true, "0-0-0-0": false, "0-0-0-0-1-1": false, "0-0-0-0-g": false, "": false, "00000000-0000-0000-0000-0000000000001": false,
	} {
		if id, got := ParseUUID(s); got != ok || ok && id != [16]byte{15: 1} {
			t.Errorf("%s: %v %v", s, id, got)
		}
	}
	dashes := strings.Repeat("-", 30_000)
	if n := testing.AllocsPerRun(10, func() { ParseUUID(dashes) }); n != 0 {
		t.Error("takes memory for", len(dashes), "dashes")
	}
}

func TestPosition(t *testing.T) {
	parse := func(s string) Position {
		v, failure := Vec3().parse(&Reader{line: s}, level(0))
		if failure != nil {
			t.Fatalf("%s: %v", s, failure)
		}
		return v.(Position)
	}
	south := Origin{Pos: geom.Vec3{X: 10, Y: 20, Z: 30}, Eye: 1}
	west, down := south, south
	west.Rot.Yaw, down.Rot.Pitch = 90, 90
	for _, c := range []struct {
		line string
		from Origin
		want geom.Vec3
	}{
		{"1 2 3", south, geom.Vec3{X: 1.5, Y: 2, Z: 3.5}}, {"1.0 2 -3", south, geom.Vec3{X: 1, Y: 2, Z: -2.5}}, {"~ ~1 ~-0.5", south, geom.Vec3{X: 10, Y: 21, Z: 29.5}},
		{"^ ^ ^2", south, geom.Vec3{X: 10, Y: 21, Z: 32}}, {"^2 ^ ^", south, geom.Vec3{X: 12, Y: 21, Z: 30}}, {"^ ^2 ^", south, geom.Vec3{X: 10, Y: 23, Z: 30}},
		{"^ ^ ^2", west, geom.Vec3{X: 8, Y: 21, Z: 30}}, {"^2 ^ ^", west, geom.Vec3{X: 10, Y: 21, Z: 32}},
		{"^ ^ ^2", down, geom.Vec3{X: 10, Y: 19, Z: 30}}, {"^ ^2 ^", down, geom.Vec3{X: 10, Y: 21, Z: 32}},
	} {
		got := parse(c.line).Resolve(c.from)
		if math.Abs(got.X-c.want.X)+math.Abs(got.Y-c.want.Y)+math.Abs(got.Z-c.want.Z) > 1e-9 {
			t.Errorf("%s: got %v, want %v", c.line, got, c.want)
		}
	}
	equal(t, "block", BlockAt(geom.Vec3{X: -0.5, Y: 1.9, Z: -1}), geom.BlockPos{X: -1, Y: 1, Z: -1})
	v, _ := Rotations().parse(&Reader{line: "~10 -5"}, level(0))
	equal(t, "rotation", v.(Rotation).Resolve(geom.Rot{Yaw: 20, Pitch: 30}), geom.Rot{Yaw: 30, Pitch: -5})
}

// Places with two coordinates go left and forward since 26.4, where only the direction on the ground counts.
func TestFlatPosition(t *testing.T) {
	d := testData()
	south := Origin{Pos: geom.Vec3{X: 10, Y: 20, Z: 30}, Eye: 1}
	west := south
	west.Rot = geom.Rot{Yaw: 90, Pitch: 80}
	for _, x := range []struct {
		line    string
		from    Origin
		want    geom.Vec3
		failure string // before 26.4
	}{
		{"1 2", south, geom.Vec3{X: 1.5, Z: 2.5}, ""}, {"~1 ~", west, geom.Vec3{X: 11, Z: 30}, ""},
		{"^1 ^2", south, geom.Vec3{X: 11, Z: 32}, "argument.pos.mixed"}, {"^1 ^2", west, geom.Vec3{X: 8, Z: 31}, "argument.pos.mixed"},
	} {
		for _, protocol := range []int32{turnedPlaces - 1, turnedPlaces} {
			d.Version.Protocol = protocol
			for _, kind := range []Type{Vec2(d), ColumnPos(d)} {
				v, failure := kind.parse(&Reader{line: x.line}, level(0))
				if protocol < turnedPlaces && x.failure != "" {
					equal(t, x.line, failure != nil && failure.Key == x.failure, true)
					continue
				}
				if failure != nil {
					t.Errorf("%s in %d: %v", x.line, protocol, failure)
					continue
				}
				got, want := v.(Position).Resolve(x.from), x.want
				if kind == ColumnPos(d) {
					got.X, got.Z, want.X, want.Z = math.Floor(got.X+1e-9), math.Floor(got.Z+1e-9), math.Floor(want.X), math.Floor(want.Z)
				}
				if math.Abs(got.X-want.X)+math.Abs(got.Z-want.Z) > 1e-9 {
					t.Errorf("%s in %d: got %v, want %v", x.line, protocol, got, want)
				}
			}
		}
	}
}

func TestBlocks(t *testing.T) {
	d := testData()
	read := func(line string) Block {
		v, failure := BlockStates(d).parse(&Reader{line: line}, level(0))
		if failure != nil {
			t.Fatalf("%s: %v", line, failure)
		}
		return v.(Block)
	}
	equal(t, "default", read("furnace").State, 2)
	equal(t, "first", read("furnace[facing=north,lit=true]").State, 1)
	equal(t, "last", read("furnace[lit=false, facing=east]").State, 8)
	b := read("furnace[facing=west]{Items:[]}")
	equal(t, "one property", b.State, 6)
	equal(t, "written properties", strings.Join(b.Fixed, ","), "facing")
	equal(t, "data", b.Data.Has("Items"), true)

	v, failure := BlockTests(d).parse(&Reader{line: "#mod:lights[lit=true]{Lock:\"x\"}"}, level(0))
	if failure != nil {
		t.Fatal(failure)
	}
	lights := v.(*BlockTest)
	locked, open := tag(t, `{Lock:"x",Items:[]}`).(*nbt.Compound), (*nbt.Compound)(nil)
	for _, c := range []struct {
		state registry.State
		data  *nbt.Compound
		want  bool
	}{{1, locked, true}, {2, locked, false}, {9, locked, true}, {10, locked, false}, {0, locked, false}, {1, open, false}} {
		equal(t, "match", lights.Matches(d, c.state, func() *nbt.Compound { return c.data }), c.want)
	}
	lights.Data = nil
	if n := testing.AllocsPerRun(100, func() {
		for s := range d.States {
			lights.Matches(d, registry.State(s), nil)
		}
	}); n > 0 {
		t.Errorf("matching a block allocates %v times", n)
	}
	equal(t, "furnace", lights.Blocks[0], furnace)
}

func TestMentions(t *testing.T) {
	d := testData()
	v, failure := Messages(d).parse(&Reader{line: "hi @a and a@b.c @e[type=cow]!"}, level(Gamemaster))
	if failure != nil {
		t.Fatal(failure)
	}
	m := v.(Message)
	var names []string
	for _, s := range m.Selectors {
		names = append(names, m.Text[s.Start:s.End])
	}
	equal(t, "selectors", strings.Join(names, "|"), "@a|@e[type=cow]")
	v, _ = Messages(d).parse(&Reader{line: "hi @a"}, level(Everyone))
	equal(t, "without the right to select", len(v.(Message).Selectors), 0)
}

func TestUUID(t *testing.T) {
	id, ok := ParseUUID("01020304-0506-0708-090a-0b0c0d0e0f10")
	equal(t, "valid", ok, true)
	equal(t, "bytes", id, [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16})
	id, ok = ParseUUID("1-2-3-4-5")
	equal(t, "short groups", ok, true)
	equal(t, "short bytes", id, [16]byte{3: 1, 5: 2, 7: 3, 9: 4, 15: 5})
	for _, s := range []string{"", "Alice", "1-2-3-4", "1-2-3-4-5-6", "x-2-3-4-5", "-2-3-4-5", "+1-2-3-4-5", "00000000001020304-0506-0708-090a-0b0c0d0e0f10"} {
		if _, ok := ParseUUID(s); ok {
			t.Errorf("%q is no UUID", s)
		}
	}
}

func TestCovers(t *testing.T) {
	for _, c := range []struct {
		value, pattern string
		want           bool
	}{
		{`{a:1,b:2}`, `{a:1}`, true}, {`{a:1}`, `{a:1,b:2}`, false}, {`{a:1}`, `{a:1b}`, false}, {`{a:1}`, `{}`, true}, {`{a:{b:{c:"x",d:1}}}`, `{a:{b:{c:"x"}}}`, true},
		{`[1,2,3]`, `[3,1]`, true}, {`[1,2,3]`, `[4]`, false}, {`[1,2]`, `[1,1]`, true}, {`[]`, `[]`, true}, {`[1]`, `[]`, false}, {`[]`, `[1]`, false},
		{`[{a:1,b:1},{a:2,b:2}]`, `[{a:2}]`, true}, {`[{a:1,b:1},{a:2,b:2}]`, `[{a:1,b:2}]`, false}, {`{a:1}`, `[1]`, false}, {`"x"`, `"x"`, true}, {`"x"`, `{}`, false},
		{`[1,"two"]`, `[1]`, true}, {`[1,"two"]`, `["two",1]`, true}, {`[1,"two"]`, `[2,"two"]`, false},
	} {
		equal(t, c.value+" covers "+c.pattern, Covers(tag(t, c.value), tag(t, c.pattern)), c.want)
	}
}
