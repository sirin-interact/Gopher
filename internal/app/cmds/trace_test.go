package cmds

import (
	"errors"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// archive keeps the last file and may be full.
type archive struct {
	Profiler
	files   int
	content string
	full    error
}

func (a *archive) Keep(dir, name string, content []byte) (string, error) {
	a.files++
	a.content = string(content)
	return dir + "/" + strings.ReplaceAll(name, "%s", "now"), a.full
}

// withTraces is withFunctions with a folder for traces.
func withTraces(files map[string]string) (*stepped, *archive) {
	s, _ := withFunctions(files)
	a := &archive{}
	s.c.env.Profiler = a
	s.c.addDebug()
	return s, a
}

var tracedFunctions = functionPack(map[string]string{
	"get": "scoreboard players get x a\nsay got", "seven": "say before\nreturn 7\nsay after", "fail": "return fail", "empty": "# nothing\n",
	"macro": "$say $(a)\n$say $(b) $(a)", "nobody": "return run execute as @e[type=pig] run say no",
	"wrong": "return run scoreboard players get nobody a", "right": "return run scoreboard players get x a\nsay after", "fork": "return run execute as @e[type=cow] run function test:seven",
	"#two": "get seven", "#mixed": "get macro seven",
	"main": `# comment
  say   hello
scoreboard players set x a 5
kill @e[type=pig]
execute if entity @e[type=pig] run say no
execute as @e[type=cow] run scoreboard players get x a
execute as @e[type=cow] run scoreboard players get nobody a
execute positioned 1 2 3 run scoreboard players get x a
execute positioned 1 2 3 run scoreboard players get nobody a
execute if block 100000 0 0 stone run say no
execute if block 100000 0 0 stone
execute in test:none run say no
function test:get
function test:seven
function test:fail
function test:empty
function test:macro {a:1,b:"two"}
function test:macro
function test:nobody
function test:wrong
function test:right
function test:fork
function #test:two
function #test:mixed
execute as @e[type=cow] run function test:seven
execute as @e[type=cow] run function test:macro
execute if function test:seven run say yes
execute if function test:seven run scoreboard players get x a
execute if function #test:mixed run say no
debug function test:get
return run debug function test:get
`,
})

// Functions like these ran on the official 1.21.11 and 26.4.1, whose traces have these gaps and line breaks.
const recordedTrace = `test:main
    [F] test:main size=30
        [C] say   hello -> 1
        [C] scoreboard players set x a 5
            [M] Set [a] for x to 5
        [R = 5] scoreboard players set x a 5
        [C] kill @e[type=pig]
            [E] No entity was found                [M] No entity was found
        [C] execute if entity @e[type=pig] run say no
        [C] execute as @e[type=cow] run scoreboard players get x a
            [M] x has 5 [a]
        [R = 1] execute as @e[type=cow] run scoreboard players get x a
            [M] x has 5 [a]
        [R = 1] execute as @e[type=cow] run scoreboard players get x a
        [C] execute as @e[type=cow] run scoreboard players get nobody a -> 0
        [R = 0] execute as @e[type=cow] run scoreboard players get nobody a
        [C] execute positioned 1 2 3 run scoreboard players get x a
            [M] x has 5 [a]
        [R = 5] execute positioned 1 2 3 run scoreboard players get x a
        [C] execute positioned 1 2 3 run scoreboard players get nobody a
            [E] Can't get value of a for nobody; none is set                [M] Can't get value of a for nobody; none is set
        [C] execute if block 100000 0 0 stone run say no
        [C] execute if block 100000 0 0 stone
            [E] That position is not loaded                [M] That position is not loaded
        [C] execute in test:none run say no
            [E] Unknown dimension 'test:none'                [M] Unknown dimension 'test:none'
        [C] function test:get
            [M] Running function test:get
        [F] test:get size=2
            [C] scoreboard players get x a
                [M] x has 5 [a]
            [R = 5] scoreboard players get x a
            [C] say got -> 1
        [C] function test:seven
            [M] Running function test:seven
        [F] test:seven size=3
            [C] say before -> 1
            [C] return 7
                [M] Function test:seven returned 7
        [C] function test:fail
            [M] Running function test:fail
        [F] test:fail size=1
            [C] return fail
                [M] Function test:fail returned 0
        [C] function test:empty
            [M] Running function test:empty
        [F] test:empty size=0
        [C] function test:macro {a:1,b:"two"}
            [M] Running function test:macro
        [F] test:macro/4066 size=2
            [C] say 1 -> 1
            [C] say two 1 -> 1
        [C] function test:macro
            [M] Running function test:macro
            [E] Failed to instantiate function test:macro: Missing arguments to function test:macro                [M] Failed to instantiate function test:macro: Missing arguments to function test:macro
        [C] function test:nobody
            [M] Running function test:nobody
        [F] test:nobody size=1
            [C] return run execute as @e[type=pig] run say no
                [M] Function test:nobody returned 0
        [C] function test:wrong
            [M] Running function test:wrong
        [F] test:wrong size=1
            [C] return run scoreboard players get nobody a
                [M] Function test:wrong returned 0
                [E] Can't get value of a for nobody; none is set                    [M] Can't get value of a for nobody; none is set
        [C] function test:right
            [M] Running function test:right
        [F] test:right size=2
            [C] return run scoreboard players get x a
                [M] x has 5 [a]
                [M] Function test:right returned 5
            [R = 5] return run scoreboard players get x a
        [C] function test:fork
            [M] Running function test:fork
        [F] test:fork size=1
            [C] return run execute as @e[type=cow] run function test:seven
                [M] Running function test:seven
                [M] Running function test:seven
            [F] test:seven size=3
                [C] say before -> 1
                [C] return 7
                    [M] Function test:seven returned 7
                    [M] Function test:fork returned 7
        [C] function #test:two
            [M] Running functions test:get, test:seven
        [F] test:get size=2
            [C] scoreboard players get x a
                [M] x has 5 [a]
            [R = 5] scoreboard players get x a
            [C] say got -> 1
        [F] test:seven size=3
            [C] say before -> 1
            [C] return 7
                [M] Function test:seven returned 7
        [C] function #test:mixed
            [M] Running functions test:get, test:macro, test:seven
            [E] Failed to instantiate function test:macro: Missing arguments to function test:macro                [M] Failed to instantiate function test:macro: Missing arguments to function test:macro
        [F] test:get size=2
            [C] scoreboard players get x a
                [M] x has 5 [a]
            [R = 5] scoreboard players get x a
            [C] say got -> 1
        [C] execute as @e[type=cow] run function test:seven
            [M] Running function test:seven
            [M] Running function test:seven
        [F] test:seven size=3
            [C] say before -> 1
            [C] return 7
                [M] Function test:seven returned 7
        [F] test:seven size=3
            [C] say before -> 1
            [C] return 7
                [M] Function test:seven returned 7
        [C] execute as @e[type=cow] run function test:macro
            [M] Running function test:macro
            [E] Failed to instantiate function test:macro: Missing arguments to function test:macro                [M] Running function test:macro
                [E] Failed to instantiate function test:macro: Missing arguments to function test:macro        [C] execute if function test:seven run say yes
            [F] test:seven size=3
                [C] say before -> 1
                [C] return 7 -> 1
        [C] execute if function test:seven run scoreboard players get x a
            [F] test:seven size=3
                [C] say before -> 1
                [C] return 7
                    [M] x has 5 [a]
        [R = 1] execute if function test:seven run scoreboard players get x a
        [C] execute if function #test:mixed run say no
            [E] Failed to instantiate function test:macro: Missing arguments to function test:macro            [F] test:get size=2
                [C] scoreboard players get x a
                    [M] x has 5 [a]
                [R = 5] scoreboard players get x a
                [C] say got -> 1
        [C] debug function test:get
            [E] Can't trace from inside of function                [M] Can't trace from inside of function
        [C] return run debug function test:get
            [E] Tracing can't be used with return run                [M] Tracing can't be used with return run
`

func TestTraceAsRecorded(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		level, a := command.Owner, &archive{}
		c.env.FunctionLevel, c.env.Profiler = &level, a
		c.addDebug()
		g.install(tracedFunctions)
		clear(c.files)
		c.readFunctions()
		cow := registry.ID(g.data.ID("minecraft:entity_type", "minecraft:cow"))
		g.spawn(cow, 0, 0, 0, 0)
		g.spawn(cow, 0, 1, 0, 0)
		c.Run(c.ConsoleSource(false), "scoreboard objectives add a dummy")
		g.console = nil
		c.Run(c.ConsoleSource(false), "debug function test:main")
		got, want := strings.Split(a.content, "\n"), strings.Split(recordedTrace, "\n")
		for i := range min(len(got), len(want)) {
			if got[i] != want[i] {
				t.Fatalf("line %d\n got %q\nwant %q", i+1, got[i], want[i])
			}
		}
		equal(t, "lines", len(got), len(want))
		last := g.console[len(g.console)-1]
		equal(t, "the end", last, "Traced 30 command(s) from function 'test:main' to output file debug-trace-now.txt")
	})
}

// Functions that lack arguments do not run. The answer of 1.21.11 counts them, that of 26.4.1 does not.
func TestTraceWithoutArguments(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		c.env.Profiler = &archive{}
		c.addDebug()
		g.install(functionPack(map[string]string{"macro": "$say $(a)", "void": "say 1\nsay 2", "#both": "macro void"}))
		clear(c.files)
		c.readFunctions()
		one, both := "0 command(s) from 0 functions", "2 command(s) from function 'test:void'"
		if g.data.Version.Name == "1.21.11" {
			one, both = "0 command(s) from function 'test:macro'", "2 command(s) from 2 functions"
		}
		for line, want := range map[string]string{"test:macro": one, "#test:both": both} {
			g.console = nil
			c.Run(c.ConsoleSource(false), "debug function "+line)
			equal(t, line+" says first", g.console[0], "Missing arguments to function test:macro")
			equal(t, line, g.console[len(g.console)-1], "Traced "+want+" to output file debug-trace-now.txt")
		}
	})
}

func TestDebugFunction(t *testing.T) {
	const single, multiple = "commands.debug.function.success.single(", "commands.debug.function.success.multiple("
	s, a := withTraces(map[string]string{
		"five": "seed\nspy 1\nreturn 5", "void": "spy 3\nspy 4", "empty": "", "macro": "$seed $(a)", "bad": "return fail",
		"#two": "five void", "#none": "", "#macros": "macro void", "#one": "void", "#open": "five bad",
	})
	for _, x := range []struct{ line, says, file, told string }{
		{"debug function test:void", single + "2, test:void, debug-trace-now.txt)", "test:void\n    [F] test:void size=2\n        [C] spy 3 -> 3\n        [C] spy 4 -> 4\n", ""},
		{"debug function test:empty", single + "0, test:empty, debug-trace-now.txt)", "test:empty\n    [F] test:empty size=0\n", ""},
		{"debug function #test:one", single + "2, test:void, debug-trace-now.txt)", "test:void\n    [F] test:void size=2\n        [C] spy 3 -> 3\n        [C] spy 4 -> 4\n", ""},
		{"debug function #test:none", multiple + "0, 0, debug-trace-now.txt)", "", ""},
		{"debug function #test:open", multiple + "4, 2, debug-trace-now.txt)", "test:five\n    [F] test:five size=3\n        [C] seed\n            [M] commands.seed.success(chat.square_brackets(-42))\n        [R = -42] seed\n" +
			"        [C] spy 1 -> 1\n        [C] return 5test:bad\n\n    [F] test:bad size=1\n        [C] return fail", ""},
		{"debug function test:macro", "commands.function.error.missing_arguments(test:macro) " + multiple + "0, 0, debug-trace-now.txt)", "", ""},
		{"debug function #test:macros", "commands.function.error.missing_arguments(test:macro) " + single + "2, test:void, debug-trace-now.txt)",
			"test:void\n    [F] test:void size=2\n        [C] spy 3 -> 3\n        [C] spy 4 -> 4\n", ""},
		// What waits for a result hears of every command.
		{"x ask run debug function test:void", single + "2, test:void, debug-trace-now.txt)", "test:void\n    [F] test:void size=2\n        [C] spy 3 -> 3\n        [C] spy 4 -> 4\n", "Server true 3, Server true 4"},
		{"x ask run debug function test:empty", single + "0, test:empty, debug-trace-now.txt)", "test:empty\n    [F] test:empty size=0\n", ""},
		{"x all run debug function test:empty", single + "0, test:empty, debug-trace-now.txt)", "        [E] commands.debug.function.noRecursiontest:empty\n    [F] test:empty size=0\n", ""},
	} {
		a.files = 0
		if _, ok := s.run(x.line); !ok {
			t.Errorf("%s fails", x.line)
		}
		equal(t, x.line, strings.Join(s.console, " "), x.says)
		equal(t, x.line+" writes", a.content, x.file)
		equal(t, x.line+" tells", strings.Join(s.told, ", "), x.told)
		equal(t, x.line+" makes files", a.files, 1)
	}
	a.files = 0
	for line, says := range map[string]string{
		"debug function test:no": "arguments.function.unknown(test:no)", "debug function #test:no": "arguments.function.tag.unknown(test:no)",
		"return run debug function test:void": "commands.debug.function.noReturnRun", "x nobody run debug function test:void": "", "x all return run debug function test:void": "",
	} {
		s.run(line)
		equal(t, line, strings.Join(s.console, " "), says)
	}
	equal(t, "files of lines that trace nothing", a.files, 0)
	a.full = errors.New("disk full")
	s.says(t, s.c, "debug function test:void", "The trace of a function could not be written: disk full", "commands.debug.function.traceFailed")
	s.c.addDebug()
	for level, want := range map[int]bool{command.Gamemaster: false, command.Admin: true} {
		_, err := command.Parse(s.c.root, "debug function test:void", anyone(level))
		equal(t, "whether it is there", err == nil, want)
	}
}

// The next line runs as if there had been no trace, and operators are told of the file but not of what the functions do.
func TestTraceEnds(t *testing.T) {
	s, a := withTraces(map[string]string{"five": "seed\nreturn 5", "loop": "spy 1\nfunction test:loop"})
	alice := s.online[0].(*player)
	alice.said()
	s.c.Run(PlayerSource(alice, s.levels[0]), "debug function test:five")
	const end = "commands.debug.function.success.single(2, test:five, debug-trace-now.txt)"
	same(t, "who typed it hears", alice.said(), end)
	same(t, "others hear", s.console, "chat.type.admin(Alice, "+end+")")
	s.says(t, s.c, "function test:five", "commands.function.scheduled.single(test:five)", "commands.function.result(test:five, 5)")
	equal(t, "files", a.files, 1)

	s.rules[sequenceRule] = 5
	s.says(t, s.c, "debug function test:loop", "Command execution stopped due to limit (executed 5 commands)")
	if !strings.HasPrefix(a.content, "test:loop\n    [F] test:loop size=2\n        [C] spy 1 -> 1\n        [C] function test:loop\n") || a.files != 2 {
		t.Errorf("%d files, the last one %q", a.files, a.content)
	}
	s.rules[sequenceRule] = usualLimit
	s.run("debug function test:loop") // whose gaps alone would be several gigabytes
	if n := len(a.content); n < mostTraced || n > mostTraced+1<<20 || !strings.HasSuffix(a.content, "too much for a file\n") {
		t.Errorf("a trace of %d bytes", n)
	}
	if s.c.trace != nil || s.c.running {
		t.Error("the trace goes on")
	}
}

// The function of an advancement is no line, but what it traces ends with it, too.
func TestTraceOfReward(t *testing.T) {
	s, a := withTraces(nil)
	level := command.Admin
	s.c.env.FunctionLevel = &level
	s.install(functionPack(map[string]string{"five": "return 5", "paid": "debug function test:five\nspy 1"}))
	clear(s.c.files)
	s.c.readFunctions()
	s.c.reward(1, "test:paid", true, func() { s.c.RunFunction(s.c.ConsoleSource(true), "test:paid") })
	if s.c.trace != nil || a.files != 1 || !strings.HasPrefix(a.content, "test:five\n") {
		t.Errorf("%d files, the last one %q, the trace goes on: %t", a.files, a.content, s.c.trace != nil)
	}
	s.says(t, s.c, "debug function test:five", "commands.debug.function.success.single(1, test:five, debug-trace-now.txt)")
	s.run("function test:paid")
	equal(t, "files", a.files, 3)
}

// What is answered after the end of the line goes nowhere.
func TestLateTrace(t *testing.T) {
	s, a := withTraces(map[string]string{"late": "late"})
	var later func(ending)
	s.c.add(builtin("late", command.Gamemaster).Do(s.c.do(func(src *Source, line *command.Context) (int, error) {
		return s.c.awaits(src, line.Line, func(done func(ending)) { later = done })
	})))
	s.c.readFunctions()
	s.run("debug function test:late")
	s.console = nil
	later(func(src *Source) (int, error) {
		s.c.answer(src, "commands.help.failed")
		return 0, command.Fail("commands.help.failed")
	})
	same(t, "console", s.console)
	equal(t, "file", a.content, "test:late\n    [F] test:late size=1\n        [C] late -> 1\n")
}

// Guides for a slow server begin with these.
func TestProfilersOfMinecraftNameOurs(t *testing.T) {
	const hint = "Gopher does not have the profilers of Minecraft. Try /gopher report for what takes time in a tick, or /gopher profile for a file about the server itself."
	s, _ := withTraces(nil)
	admin, owner := s.join("Admin", 0, 0, 0, command.Admin), s.join("Owner", 0, 0, 0, command.Owner)
	for line, level := range map[string]int{"debug start": command.Admin, "debug stop": command.Admin, "perf start": command.Owner, "perf stop": command.Owner, "jfr start": command.Owner, "jfr stop": command.Owner} {
		s.c.Run(PlayerSource(owner, s.levels[0]), line)
		same(t, line, owner.said(), hint)
		s.c.Run(PlayerSource(admin, s.levels[0]), line)
		if got := admin.said(); (got[0] == hint) != (level == command.Admin) {
			t.Errorf("%s by an operator of level 3: %q", line, got)
		}
	}
}
