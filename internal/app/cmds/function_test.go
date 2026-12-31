package cmds

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// functionLines are part of everyLine, which is cut at every ; and line break. They end with a line break.
const functionLines = `function test:five; function test:fail; function test:void; function test:chat; function test:nothing; function #test:nothing; function #test:none; function #test:all
function test:greet; function test:greet {name:"you"}; function test:greet {word:"say",name:[1,"a",{b:2d}]}; function test:greet {word:"nonsense",name:1}; function test:greet {word
function test:greet with storage test:none; function test:greet with storage test:none a.b; function test:greet with entity Alice; function test:greet with entity Alice Pos
function test:greet with entity Alice Pos[]; function test:greet with entity Nobody; function test:greet with block 1 2 3; function test:greet with block 99 2 3; function test:greet with
return run seed; return run function test:five; return run nonsense; return; return 1.5; return run
`

// functionFiles are the files of a datapack that every version has while everyLine runs.
var functionFiles = functionPack(map[string]string{
	"five": "say hi\nreturn 5", "fail": "return fail", "void": "kill @e[type=pig]\nseed", "chat": "say @a", "greet": "$$(word) hello $(name)",
	"#all": "five fail void", "#none": "",
})

// functionPack makes the files of functions, and of tags, which start with # and have a list of names. All are in the namespace test.
func functionPack(files map[string]string) map[string]string {
	pack := map[string]string{}
	for name, doc := range files {
		tag, ok := strings.CutPrefix(name, "#")
		if !ok {
			pack["data/test/function/"+name+".mcfunction"] = doc
			continue
		}
		var values []string
		for _, v := range strings.Fields(doc) {
			prefix := ""
			if rest, ok := strings.CutPrefix(v, "#"); ok {
				prefix, v = "#", rest
			}
			values = append(values, fmt.Sprintf(`"%stest:%s"`, prefix, v))
		}
		pack["data/test/tags/function/"+tag+".json"] = `{"values":[` + strings.Join(values, ",") + `]}`
	}
	return pack
}

// withFunctions adds functions, the command echo, which remembers its text, and change, which sets n in the storage test:s.
func withFunctions(files map[string]string) (s *stepped, said *[]string) {
	s, said = newStepped(), new([]string)
	s.c.add(
		builtin("echo", command.Gamemaster).Then(command.Arg("text", command.Rest()).Do(s.c.do(func(_ *Source, line *command.Context) (int, error) {
			*said = append(*said, command.Value[string](line, "text"))
			return 1, nil
		}))),
		builtin("change", command.Gamemaster).Then(command.Arg("n", command.Int()).Do(s.c.do(func(_ *Source, line *command.Context) (int, error) {
			return 1, s.c.storageHolder("test:s").edit(put("n", command.Value[int32](line, "n")))
		}))))
	s.install(functionPack(files))
	clear(s.c.files)
	s.console = nil
	s.c.readFunctions()
	return s, said
}

// What a function returns is the result of the line that calls it.
func TestFunctionResults(t *testing.T) {
	s, _ := withFunctions(map[string]string{
		"five": "spy 1\nreturn 5\nspy 2", "seven": "return 7", "zero": "return 0", "fail": "return fail\nspy 1", "void": "spy 1\nspy fail\nspy void",
		"#both": "five seven", "#same": "five #both five", "#some": "void five void", "#bad": "fail seven", "#worse": "fail fail2", "fail2": "return fail", "#voids": "void void2", "void2": "", "#one": "fail", "#empty": "",
		"first": "x all run return run spy 3", "nobody": "return run x nobody run spy 1", "of-void": "return run function test:void", "of-five": "return run function test:five",
		"of-both": "return run function #test:some\nspy 1", "of-bad": "return run function #test:bad", "of-return": "return run return run return -3", "of-fail": "return run return fail",
		"after": "x refuse run spy 1\nspy fail\nnonsense:\nreturn 1", "wrong": "x refuse run spy 1\nspy fail\nreturn run spy fail", "deep": "function test:of-five\nreturn run function test:first",
	})
	for _, x := range []struct {
		line   string
		result int
		ok     bool
		told   string
		ran    int
	}{
		{"five", 5, true, "Server true 5", 1},
		{"zero", 0, true, "Server true 0", 0},
		{"fail", 0, true, "Server false 0", 0},
		{"void", 0, true, "", 3},
		{"void2", 0, true, "", 0},
		{"nothing", 0, false, "Server false 0", 0},
		{"after", 0, false, "Server false 0", 0}, // one line is no command
		{"wrong", 0, true, "Server false 0", 2},
		{"#both", 12, true, "Server true 12", 1},
		{"#same", 12, true, "Server true 12", 1},
		{"#some", 5, true, "Server true 5", 4},
		{"#bad", 7, true, "Server true 7", 0},
		{"#worse", 0, true, "Server true 0", 0},
		{"#one", 0, true, "Server false 0", 0},
		{"#voids", 0, true, "", 3},
		{"#empty", 0, false, "Server false 0", 0},
		{"#nothing", 0, false, "Server false 0", 0},
		{"first", 3, true, "Server true 3", 1},
		{"nobody", 0, true, "Server false 0", 0},
		{"of-void", 0, true, "Server false 0", 3},
		{"of-five", 5, true, "Server true 5", 1},
		{"of-both", 5, true, "Server true 5", 4},
		{"of-bad", 0, true, "Server false 0", 0},
		{"of-return", -3, true, "Server true -3", 0},
		{"of-fail", 0, true, "Server false 0", 0},
		{"deep", 3, true, "Server true 3", 2},
	} {
		name := "test:" + x.line
		if tag, ok := strings.CutPrefix(x.line, "#"); ok {
			name = "#test:" + tag
		}
		s.names()
		result, ok := s.run("x ask run function " + name)
		if result != x.result || ok != x.ok || strings.Join(s.told, ", ") != x.told || len(s.ran) != x.ran {
			t.Errorf("%s: %d %v, told %q, ran %d; want %+v", name, result, ok, s.told, len(s.ran), x)
		}
	}
}

func TestFunctionAnswers(t *testing.T) {
	s, _ := withFunctions(map[string]string{
		"five": "seed\nspy fail\nsay hi\nlist\nmsg @s psst\nfunction test:fail\nreturn 5", "fail": "return fail", "void": "", "#all": "five fail void", "#empty": "", "broken": "spy broken\nspy broken\nsay on",
	})
	alice := s.online[0].(*player)
	s.says(t, s.c, "function test:five", "commands.function.scheduled.single(test:five)", "minecraft:say_command Server: hi", "commands.function.result(test:five, 5)")
	s.says(t, s.c, "function test:fail", "commands.function.scheduled.single(test:fail)", "commands.function.result(test:fail, 0)")
	s.says(t, s.c, "function test:void", "commands.function.scheduled.single(test:void)")
	s.says(t, s.c, "function #test:all", "commands.function.scheduled.multiple(test:five, test:fail, test:void)", "minecraft:say_command Server: hi",
		"commands.function.result(test:five, 5)", "commands.function.result(test:fail, 0)")
	s.says(t, s.c, "function test:no", "arguments.function.unknown(test:no)")
	s.says(t, s.c, "function #test:no", "arguments.function.tag.unknown(test:no)")
	s.says(t, s.c, "function #test:empty", "commands.function.scheduled.no_functions(test:empty)")
	s.says(t, s.c, "function test:broken", "commands.function.scheduled.single(test:broken)", "Line 1 of function test:broken failed: broken", "minecraft:say_command Server: on")
	s.says(t, s.c, "function test:broken", "commands.function.scheduled.single(test:broken)", "minecraft:say_command Server: on")
	alice.said()
	s.console = nil
	s.c.Run(PlayerSource(alice, s.levels[0]), "function test:five")
	same(t, "a player hears", alice.said(), "commands.function.scheduled.single(test:five)", "msg_command_incoming Alice: psst", "commands.function.result(test:five, 5)")
	same(t, "others hear", s.console, "chat.type.admin(Alice, commands.function.scheduled.single(test:five))", "minecraft:say_command Alice: hi", "chat.type.admin(Alice, commands.function.result(test:five, 5))")
}

// A function has the place and the runner of the line that calls it, but not what waits for its result.
func TestFunctionSource(t *testing.T) {
	s, _ := withFunctions(map[string]string{"spy": "x ask run spy 1"})
	alice := s.online[0].(*player)
	src := PlayerSource(alice, s.levels[1])
	src.Pos, src.eyes = geom.Vec3{X: 3}, true
	s.c.Run(src, "x ask run function test:spy")
	same(t, "told", s.told, "Alice true 1")
	got := s.ran[0]
	if got.Level != s.levels[1] || got.Pos != src.Pos || !got.eyes || got.Player != alice || !got.mute || !got.Quiet {
		t.Errorf("%+v", got)
	}
}

func TestAsk(t *testing.T) {
	s, _ := withFunctions(map[string]string{
		"five": "return 5", "minus": "return -1", "zero": "return 0", "fail": "return fail", "void": "spy 1", "macro": "$return $(n)",
		"#later": "void five", "#zero": "zero five", "#fail": "fail five", "#macro": "macro five", "#void": "void", "#empty": "",
	})
	line := func(name string) *command.Context {
		parsed, err := command.Parse(command.Root().Then(s.c.functionArg().Do(func(*command.Context) (int, error) { return 0, nil })), name, anyone(4))
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	for name, want := range map[string]bool{
		"test:five": true, "test:minus": true, "test:zero": false, "test:fail": false, "test:void": false, "test:macro": false,
		"#test:later": true, "#test:zero": false, "#test:fail": false, "#test:macro": false, "#test:void": false,
	} {
		src := s.c.ConsoleSource(false)
		end := s.c.begin(src)
		_, got, err := s.c.ask(src, line(name))
		end()
		if got != want || err != nil {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
	for _, name := range []string{"test:no", "#test:no", "#test:empty"} {
		if _, _, err := s.c.ask(s.c.ConsoleSource(false), line(name)); !isFailure(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestReturn(t *testing.T) {
	s, _ := withFunctions(nil)
	for line, want := range map[string]int{"return 5": 5, "return -2147483648": -1 << 31, "return fail": 0, "return run spy 3": 3, "return run minecraft:return run return 4": 4, "return run spy void": 0, "x all run return 2": 4} {
		if n, ok := s.run(line); n != want || !ok || len(s.console) > 0 {
			t.Errorf("%s: %d %v %q", line, n, ok, s.console)
		}
	}
	s.says(t, s.c, "return run spy fail", "command.failed")
	if _, ok := s.run("return run nonsense"); ok {
		t.Error("nonsense was run")
	}
}

// Functions that call themselves come to an end, and the next line runs as if nothing had happened.
func TestEndlessFunctions(t *testing.T) {
	many := map[string]string{"#many": "again", "again": "function #test:many"}
	for i := range 2000 {
		name := fmt.Sprintf("f%d", i)
		many[name] = ""
		many["#many"] += " " + name
	}
	for _, x := range []struct {
		what  string
		files map[string]string
		line  string
	}{
		{"once", map[string]string{"loop": "spy 1\nfunction test:loop"}, "function test:loop"},
		{"twice", map[string]string{"loop": "function test:loop\nspy 1\nfunction test:loop"}, "function test:loop"},
		{"returning", map[string]string{"loop": "return run function test:loop"}, "function test:loop"},
		{"for all", map[string]string{"loop": "x all run function test:loop"}, "function test:loop"},
		{"with arguments", map[string]string{"loop": `$function test:loop {n:"$(n)1"}`}, "function test:loop {n:1}"},
		{"growing", map[string]string{"loop": `$function test:loop {n:"$(n)$(n)"}`}, "function test:loop {n:1}"},
		{"twice in a tag", map[string]string{"loop": "function #test:two", "void": "", "#two": "loop void"}, "function #test:two"},
		{"long tag", many, "function #test:many"},
	} {
		for _, rule := range []int32{-1, 1, 2, usualLimit, 1 << 20} {
			s, _ := withFunctions(x.files)
			s.rules[sequenceRule] = rule
			if _, ok := s.run("x ask run " + x.line); !ok || len(s.told) > 0 {
				t.Errorf("%s with %d commands: %v, told %q", x.what, rule, ok, s.told)
			}
			if len(s.console) > 3 { // two answers and why it ended
				t.Errorf("%s with %d commands says %q", x.what, rule, s.console)
			}
			if rule > 0 && len(s.ran) > int(rule) || s.c.running || s.c.depth != 0 {
				t.Errorf("%s with %d commands: %d ran, running %v, depth %d", x.what, rule, len(s.ran), s.c.running, s.c.depth)
			}
			if n, ok := s.run("spy 7"); n != 7 || !ok {
				t.Errorf("%s with %d commands: the next line does not run", x.what, rule)
			}
		}
	}
}

// A function that forks into itself is cut before too many sources wait for its end.
func TestEndlessForks(t *testing.T) {
	const cows, forks = 1000, 300
	s, _ := withFunctions(map[string]string{"loop": "execute as @e run function test:loop", "ask": "execute as @e if function test:ask run seed", "many": strings.Repeat("execute as @e[type=cow] run spy 1\n", forks)})
	for range cows {
		s.spawn(0, 0, 9, 9, 9)
	}
	s.rules[sequenceRule] = 1 << 20
	s.run("function test:many")
	equal(t, "forks one after the other", len(s.ran), cows*forks) // those that are done wait no longer
	s.rules[sequenceRule] = usualLimit
	for _, line := range []string{"function test:loop", "function test:ask"} {
		if size := allocated(func() { s.run(line) }); size > 1<<28 {
			t.Errorf("%s takes %d bytes", line, size)
		}
		if n, ok := s.run("spy 7"); n != 7 || !ok {
			t.Errorf("%s: the next line does not run", line)
		}
	}
}

// How often a line adds before 1000 commands have run, as measured on the official server with a function of 1000 such lines.
func TestPrices(t *testing.T) {
	const add, two, three = "count", "function test:add", "execute as @e[type=cow] "
	for line, want := range map[string]int{
		add: 997, "execute run " + add: 997, "execute if entity @e[type=cow] run " + add: 498, "execute positioned ~ ~ ~ if entity @e[type=cow] run " + add: 332,
		three + "run " + add: 747, three + "at @s run " + add: 597, three + "at @s if entity @s run " + add: 498, three + three[len("execute "):] + "run " + add: 815,
		"execute as @e[type=pig] run seed\n" + add: 498, "spy fail\n" + add: 498, two: 498, "function test:empty\n" + add: 498, "function test:return": 498, "function test:run": 498,
		"function test:inner": 332, "function #test:adds": 598, "function test:macro {k:count}": 498, three + "run " + two: 427, "execute if function test:return run spy fail": 332,
		three + "if function test:return run spy fail": 300, "execute summon pig run " + add: 498, "function test:nowhere\n" + add: 997, "function test:fail\n" + add: 498, "function test:macro\n" + add: 997,
	} {
		s, _ := withFunctions(map[string]string{
			"cost": strings.Repeat(line+"\n", 1000), "add": add, "add2": add + "\n" + add, "empty": "", "return": add + "\nreturn 1", "run": "return run " + add, "fail": "return fail",
			"inner": "execute if entity @e[type=cow] run " + add, "macro": "$$(k)", "#adds": "add add2",
		})
		for range 3 {
			s.spawn(0, 0, 9, 9, 9)
		}
		counted := 0
		s.c.add(builtin("count", command.Gamemaster).Do(s.c.do(func(*Source, *command.Context) (int, error) { counted++; return 1, nil })))
		s.c.readFunctions()
		s.rules[sequenceRule] = 1000
		s.run("execute in overworld positioned 0 0 0 run function test:cost")
		line, _, _ = strings.Cut(line, "\n")
		equal(t, line, counted, want)
	}
}

// A function answers for each of the sources that return in one of its lines, as on the official server.
func TestReturnsOfManySources(t *testing.T) {
	s, _ := withFunctions(map[string]string{
		"four": "x all run return 4\nspy 9", "fail": "x all run return fail", "first": "x all run return run spy 3", "five": "return 5", "#both": "four five", "last": "seed\nfunction test:four", "back": "return run function test:four", "nested": "x all run return run return run return 3",
	})
	s.join("Carol", 9, 0, 0, 0)
	one := "commands.function.result(test:four, 4)"
	s.says(t, s.c, "function test:four", "commands.function.scheduled.single(test:four)", one, one, one)
	s.says(t, s.c, "function test:nested", "commands.function.scheduled.single(test:nested)", "commands.function.result(test:nested, 3)")
	s.says(t, s.c, "function test:first", "commands.function.scheduled.single(test:first)", "commands.function.result(test:first, 3)")
	for line, want := range map[string]struct {
		told string
		ran  int
	}{
		"x ask run function test:four": {"Server true 4", 0}, "x ask run function #test:both": {"Server true 17", 0}, "x ask run function test:last": {"", 0}, "x ask run function test:back": {"Server true 4", 0},
		"execute if function test:four run spy 1": {"", 3}, "execute if function test:fail run spy 1": {"", 0}, "execute unless function test:fail run spy 1": {"", 3},
		"execute if function test:first run spy 1": {"", 2}, "execute unless function test:last run spy 1": {"", 1}, "execute if function test:back run spy 1": {"", 1},
	} {
		s.names()
		if _, ok := s.run(line); !ok || strings.Join(s.told, ", ") != want.told || len(s.ran) != want.ran {
			t.Errorf("%s: %v, told %q, ran %d, want %+v", line, ok, s.told, len(s.ran), want)
		}
	}
}

func TestDeepestFunction(t *testing.T) {
	s, _ := withFunctions(map[string]string{"loop": "spy 1\nfunction test:loop\nseed"})
	s.rules[sequenceRule] = 1 << 30
	s.run("function test:loop")
	equal(t, "functions inside each other", len(s.ran), deepest)
}

// Going through a long tag is work, even when its functions are empty.
func TestTagWork(t *testing.T) {
	s, _ := withFunctions(map[string]string{"void": "", "#three": "void void2 void3", "void2": "", "void3": ""})
	left := func(line string) int {
		src := s.c.ConsoleSource(true)
		src.mute = true // answers are work, too
		s.c.Run(src, line)
		return s.c.effort
	}
	equal(t, "more work than for one", left("function test:void")-left("function #test:three"), 2)
}

func TestPanicInFunction(t *testing.T) {
	s, _ := withFunctions(nil)
	s.c.add(builtin("panic", command.Gamemaster).Do(s.c.do(func(*Source, *command.Context) (int, error) { panic("oh no") })))
	s.install(functionPack(map[string]string{"panic": "panic", "five": "return 5"}))
	clear(s.c.files)
	s.c.readFunctions()
	func() {
		defer func() { _ = recover() }()
		s.run("function test:panic")
	}()
	if n, ok := s.run("function test:five"); n != 5 || !ok || s.c.running || s.c.depth != 0 {
		t.Error("the next function does not run")
	}
}

func TestFunctionWith(t *testing.T) {
	s, said := withFunctions(map[string]string{"echo": "$echo $(n)", "plain": "echo plain", "change": "change 9", "#later": "change echo"})
	cow, chest := s.spawn(0, 0, 1, 2, 3), geom.BlockPos{X: 1, Y: 2, Z: 3}
	cow.Extra = compound(`{n:"cow",a:{n:"horn"},l:[{n:1},{n:2}],t:"text",b:[B;1b]}`)
	block := editor{s.game}
	block.Place(s.levels[0], chest, command.Block{State: 6}, false)
	block.SetSaved(s.levels[0], chest, compound(`{n:"chest"}`))
	if err := s.c.storageHolder("test:s").edit(put("n", int32(5))); err != nil {
		t.Fatal(err)
	}
	const (
		call   = "function test:echo with "
		who    = "entity @e[type=cow,limit=1]"
		failed = "commands.function.instantiationFailure(test:echo, commands.function.error."
	)
	for line, want := range map[string]string{
		`function test:echo {n:"a b",other:1}`: "a b", call + who: "cow", call + who + " a": "horn", call + who + " l[1]": "2", call + "block 1 2 3": "chest", call + "storage test:s": "5", call + who + " {}": "cow",
		"function test:plain {n:1}": "plain", "function test:plain with storage test:none": "plain",
	} {
		*said = nil
		s.run(line)
		same(t, line, *said, want)
	}
	for line, want := range map[string]string{ // the first ones say before that the function runs
		"function test:echo": failed + "missing_arguments(test:echo))", "function test:echo {m:1}": failed + "missing_argument(test:echo, n))", call + "storage test:none": failed + "missing_argument(test:echo, n))",
		call + who + " x.y": "arguments.nbtpath.nothing_found(x)", call + who + " l[]": "commands.data.get.multiple",
		call + who + " l": "commands.function.error.argument_not_compound(LIST)", call + who + " t": "commands.function.error.argument_not_compound(STRING)", call + who + " b": "commands.function.error.argument_not_compound(BYTE[])",
		call + "block 1 2 4": "commands.data.block.invalid", call + "block 99 2 4": "argument.pos.unloaded",
	} {
		*said = nil
		if strings.HasPrefix(want, failed) {
			s.says(t, s.c, line, "commands.function.scheduled.single(test:echo)", want)
		} else {
			s.says(t, s.c, line, want)
		}
		equal(t, line+" ran", len(*said), 0)
	}
	*said = nil
	s.run("function #test:later with storage test:s")
	same(t, "arguments from before the first function", *said, "5")
}

// The functions of a tag run until one of them cannot use the arguments.
func TestRefusedInTag(t *testing.T) {
	s, said := withFunctions(map[string]string{"a": "echo a\nreturn 1", "b": "$echo $(b)", "c": "echo c", "#tag": "a b c"})
	refused := "commands.function.instantiationFailure(test:b, commands.function.error.missing_arguments(test:b))"
	if _, ok := s.run("x ask run function #test:tag"); ok {
		t.Error("the tag did not fail")
	}
	same(t, "told", s.told, "Server false 0")
	same(t, "said", *said, "a")
	same(t, "console", s.console, "commands.function.scheduled.multiple(test:a, test:b, test:c)", refused, "commands.function.result(test:a, 1)")
}

// A tag that is cut has no result, whatever its functions returned before.
func TestCutTag(t *testing.T) {
	s, _ := withFunctions(map[string]string{
		"one": "return 1", "bad": "return fail", "loop": "function test:loop", "macro": "$echo $(n)",
		"#one-loop": "one loop", "#bad-loop": "bad loop", "#loop-one": "loop one", "#loop-macro": "loop macro", "#one-macro": "one macro",
	})
	for line, told := range map[string]string{
		"#test:one-loop": "", "#test:bad-loop": "", "#test:loop-one": "", "#test:loop-macro {a:1}": "", "#test:one-macro {a:1}": "Server false 0",
	} {
		if _, ok := s.run("x ask run function " + line); ok != (told == "") || strings.Join(s.told, ", ") != told {
			t.Errorf("%s: %v, told %q, want %q", line, ok, s.told, told)
		}
	}
}

func TestTick(t *testing.T) {
	s, said := withFunctions(map[string]string{"load": "echo load\nreturn 1", "tick": "echo tick\nseed\nspy 1", "macro": "$echo $(n)", "loop": "function test:loop"})
	s.install(map[string]string{
		"data/minecraft/tags/function/load.json": `{"values":["test:loop","test:load"]}`, "data/minecraft/tags/function/tick.json": `{"values":["test:macro","test:tick","test:loop"]}`,
	})
	clear(s.c.files)
	s.c.readFunctions()
	s.rules[sequenceRule] = 10
	s.console = nil
	for range 3 {
		s.c.Tick()
	}
	same(t, "said", *said, "tick", "tick", "tick") // the loop in front of load takes all of its commands
	equal(t, "times spied", len(s.ran), 3)
	equal(t, "place", s.ran[0].Pos, geom.Vec3{X: 8, Y: 64, Z: 8})
	same(t, "console", s.console, "Function test:loop"+cutShort, "commands.function.instantiationFailure(test:macro, commands.function.error.missing_arguments(test:macro))")
	s.c.add(builtin("reward", command.Gamemaster).Do(s.c.do(func(src *Source, _ *command.Context) (int, error) { s.c.RunFunction(src, "test:loop"); return 1, nil })))
	for range 2 {
		s.says(t, s.c, "reward", "Command execution stopped due to limit (executed 10 commands)") // whoever types something hears it each time
	}

	s, said = withFunctions(map[string]string{"load": "echo load", "tick": "echo tick"})
	s.install(map[string]string{"data/minecraft/tags/function/load.json": `{"values":["test:load"]}`, "data/minecraft/tags/function/tick.json": `{"values":["test:tick"]}`})
	clear(s.c.files)
	s.c.readFunctions()
	s.c.Tick()
	s.c.Tick()
	same(t, "load comes once, and first", *said, "load", "tick", "tick")
}

func TestTickWithoutFunctions(t *testing.T) {
	c := New(newGame().env())
	if n := testing.AllocsPerRun(100, c.Tick); n > 0 {
		t.Errorf("%v allocations", n)
	}
}

func TestSuggestFunctions(t *testing.T) {
	s, _ := withFunctions(map[string]string{"five": "return 5", "folder/six": "return 6", "bad": "nonsense", "#tag": "five"})
	if err := s.c.storageHolder("test:s").edit(put("n", nbt.NewCompound())); err != nil {
		t.Fatal(err)
	}
	for line, want := range map[string]string{
		"function ": "#test:tag test:five test:folder/six", "function si": "test:folder/six", "function #": "#test:tag", "function test:five ": "with", "function test:five with ": "block entity storage",
		"function test:five with storage ": "test:s", "function test:five with storage test:s ": "", "return ": "fail run", "return run retur": "return", "return run function f": "test:five test:folder/six",
	} {
		var got []string
		_, list := s.c.Suggest(s.c.ConsoleSource(false), line)
		for _, x := range list {
			got = append(got, x.Text)
		}
		equal(t, line, strings.Join(got, " "), want)
	}
	tree := s.c.Tree(anyone(command.Gamemaster), false)
	node := func(from int32, name string) int32 {
		for _, i := range tree.Nodes[from].Children {
			if tree.Nodes[i].Name == name {
				return i
			}
		}
		t.Fatalf("no node %s", name)
		return 0
	}
	function, back := node(0, "function"), node(0, "return")
	name := node(function, "name")
	equal(t, "clients ask for functions", tree.Nodes[name].AskServer, true)
	equal(t, "clients ask for storages", tree.Nodes[node(node(node(name, "with"), "storage"), "source")].AskServer, true)
	equal(t, "return run goes on at the root", tree.Nodes[node(back, "run")].Redirect, 0)
	for _, i := range []int32{name, node(name, "arguments"), node(back, "fail"), node(back, "value")} {
		equal(t, tree.Nodes[i].Name+" ends a line", tree.Nodes[i].Executable, true)
	}
}

// Every version reads the same functions.
func TestFunctionsOfEveryVersion(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		equal(t, "functions", len(c.library.functions), 5)
		equal(t, "tags", len(c.library.tags), 2)
		g.join("Alice", 0, 0, 0, 0)
		for line, want := range map[string]int{"function test:five": 5, "function #test:all": 5, `function test:greet {word:"return run say",name:1}`: 1, "return run function #test:all": 5} {
			g.console = nil
			if n, ok := c.Run(c.ConsoleSource(false), line); n != want || !ok {
				t.Errorf("%s: %d %v %q", line, n, ok, g.console)
			}
		}
		g.says(t, c, "function test:greet {word:'say',name:[1,'a']}", "Running function test:greet", `minecraft:say_command Server: hello [1,"a"]`)
		_, list := c.Suggest(c.ConsoleSource(false), "function gre")
		equal(t, "suggestions", len(list), 1)
		equal(t, "what follows a name", slices.Contains(c.Complete("function test:five "), "function test:five with"), true)
	})
}

// What the functions of datapacks do in every tick, to a hundred beings.
func BenchmarkFunction(b *testing.B) {
	for _, line := range []string{
		"scoreboard players add @e[type=cow] n 1", "execute as @e[type=cow] run scoreboard players operation @s n += @s n",
		"execute as @e[type=cow] at @s run tag @s add near", "execute as @e[type=cow] run data get entity @s OnGround",
	} {
		b.Run(line, func(b *testing.B) {
			s, _ := withFunctions(map[string]string{"line": line})
			for i := range 100 {
				s.spawn(0, 0, float64(i%30), 0, 0)
			}
			s.run("scoreboard objectives add n dummy")
			src := s.c.ConsoleSource(true)
			b.ReportAllocs()
			for b.Loop() {
				s.c.RunFunction(src, "test:line")
			}
		})
	}
}
