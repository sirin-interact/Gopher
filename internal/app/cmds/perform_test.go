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

// stepped is a game with Alice, Bob, the command spy and a command x, whose words are steps that go on in every way there is.
type stepped struct {
	*game
	*spy
	c    *Commands
	log  []string // who went through the step log
	told []string // what the step ask got
}

func newStepped() *stepped {
	g := newGame()
	g.join("Alice", 0, 0, 0, 4)
	g.join("Bob", 5, 0, 0, 0)
	c := New(g.env())
	s := &stepped{game: g, spy: spyOn(c), c: c}
	x := builtin("x", command.Gamemaster)
	for name, step := range map[string]command.Step{
		"all": c.fork(func(src *Source, _ *command.Context, next func(Source)) error {
			for _, p := range g.online {
				to := *src
				c.become(&to, p.Body())
				next(to)
			}
			return nil
		}),
		"nobody": c.fork(func(*Source, *command.Context, func(Source)) error { return nil }),
		"refuse": c.turn(func(*Source, *command.Context) error { return command.Fail("commands.help.failed") }),
		"break":  c.turn(func(*Source, *command.Context) error { return errBroken }),
		"log": c.turn(func(src *Source, _ *command.Context) error {
			s.log = append(s.log, lang.Plain(src.Name()))
			return nil
		}),
		"ask": c.turn(func(src *Source, _ *command.Context) error {
			who := lang.Plain(src.Name())
			src.want(func(ok bool, n int) { s.told = append(s.told, fmt.Sprintf("%s %v %d", who, ok, n)) })
			return nil
		}),
		"return": c.turn(func(src *Source, _ *command.Context) error {
			src.frame.end(false, 0)
			src.gives = true
			src.want(src.frame.end)
			return nil
		}),
	} {
		x.Then(command.Word(name).Via(x, step))
	}
	c.add(x.Then(command.Word("run").To(c.root)))
	return s
}

func (s *stepped) run(line string) (int, bool) {
	s.console, s.log, s.told = nil, nil, nil
	return s.c.Run(s.c.ConsoleSource(false), line)
}

func TestEnds(t *testing.T) {
	s := newStepped()
	if err := s.c.AddAliases(Aliases{"twice": {"spy 5", "spy 6"}}); err != nil {
		t.Fatal(err)
	}
	broken := []string{"command.failed"}
	for _, x := range []struct {
		line    string
		result  int
		ok      bool
		console []string // the last one, because the first tells the line
		told    string
		ran     string
	}{
		{"x ask run spy 5", 5, true, nil, "Server true 5", "Server"},
		{"x ask all run spy 5", 10, true, nil, "Server true 5, Server true 5", "Alice Bob"},
		{"x ask run twice", 2, true, nil, "Server true 2", "Server Server"},
		{"x all ask ask run spy -5", -10, true, nil, "Alice true -5, Alice true -5, Bob true -5, Bob true -5", "Alice Bob"},
		{"x ask run spy fail", 0, false, broken, "Server false 0", "Server"},
		{"x all ask run spy fail", 0, true, nil, "Alice false 0, Bob false 0", "Alice Bob"},
		{"x ask run spy quiet", 0, true, nil, "Server false 0", "Server"},
		{"x all ask run spy quiet", 0, true, nil, "Alice false 0, Bob false 0", "Alice Bob"},
		{"x ask run spy void", 0, true, nil, "", "Server"},
		{"x all ask run spy void", 0, true, nil, "", "Alice Bob"},
		{"x ask run spy broken", 0, false, broken, "", "Server"},
		{"x all ask run spy broken", 0, false, broken, "", "Alice"},
		{"x ask nobody run spy 5", 0, true, nil, "", ""},
		{"x ask refuse run spy 5", 0, false, []string{"commands.help.failed"}, "", ""},
		{"x all ask refuse run spy 5", 0, true, nil, "", ""},
		{"x ask break run spy 5", 0, false, broken, "", ""},
		{"x all ask break run spy 5", 0, false, broken, "", ""},
		{"x all return run spy 5", 5, true, nil, "", "Alice"},
		{"x return all run spy 5", 5, true, nil, "", "Alice"},
		{"x return all ask run spy fail", 0, true, nil, "Alice false 0", "Alice"},
		{"x return all ask run spy void", 0, true, nil, "", "Alice"},
	} {
		result, ok := s.run(x.line)
		if result != x.result || ok != x.ok {
			t.Errorf("%s: %d %v, want %d %v", x.line, result, ok, x.result, x.ok)
		}
		same(t, x.line, s.console[max(len(s.console)-1, 0):], x.console...)
		equal(t, x.line+" told", strings.Join(s.told, ", "), x.told)
		equal(t, x.line+" ran for", strings.Join(s.names(), " "), x.ran)
	}
	s.run("x all run spy broken")
	same(t, "a fault of the server", s.console, "Command /x all run spy broken failed: broken", "command.failed")
}

// What a function returned is in its frame.
func TestFrame(t *testing.T) {
	s := newStepped()
	for line, want := range map[string]string{
		"spy 5": "false false 0", "x return run spy 5": "true true 5", "x return run spy fail": "true false 0", "x return run spy void": "true false 0",
		"x return nobody run spy 5": "true false 0", "x return all run spy 5": "true true 5", "x all return run spy 5": "true true 5",
	} {
		src := s.c.ConsoleSource(true)
		src.frame = &frame{}
		parsed, err := command.Parse(s.c.root, line, src)
		if err != nil {
			t.Fatal(err)
		}
		end := s.c.begin(src)
		_, _ = s.c.perform(parsed.Stages(), src, alone)
		end()
		equal(t, line, fmt.Sprint(src.frame.ended, src.frame.ok, src.frame.result), want)
	}
}

// Every step runs for all sources before the next one does.
func TestOrder(t *testing.T) {
	s := newStepped()
	s.run("x all log all log run spy 1")
	same(t, "steps", s.log, "Alice", "Bob", "Alice", "Bob", "Alice", "Bob")
	same(t, "commands", s.names(), "Alice", "Bob", "Alice", "Bob")
}

// Some of the sources may fail before their function begins.
func TestResultsOfFunctions(t *testing.T) {
	s, _ := withFunctions(map[string]string{"macro": "$return $(n)"})
	s.online[1].(*player).Body().Extra = nbt.NewCompound().Put("args", nbt.NewCompound().Put("n", int32(7)))
	if n, ok := s.run("x all ask run function test:macro with entity @s args"); n != 7 || !ok {
		t.Errorf("the line gives %d %v", n, ok)
	}
	same(t, "told", s.told, "Alice false 0", "Bob true 7")
}

func TestForkLimit(t *testing.T) {
	s := newStepped()
	s.rules[forkRule] = 5
	if n, ok := s.run("x all all run spy 1"); n != 4 || !ok {
		t.Errorf("one less than the limit gives %d %v", n, ok)
	}
	s.names()
	for rule, lines := range map[int32]map[string]string{ // as the official server does it
		4: {"x ask all all run spy 1": "", "x ask log all run spy 1": "ran"},
		1: {"x ask run spy 1": "command.forkLimit(1)", "x all run spy 1": "", "x nobody run spy 1": "", "spy 1": "ran"},
		0: {"x ask run spy 1": "command.forkLimit(0)", "x all run spy 1": "", "x nobody run spy 1": ""},
	} {
		s.rules[forkRule] = rule
		for line, says := range lines {
			_, ok := s.run(line)
			if says == "ran" {
				says = ""
				equal(t, line+" ran", len(s.ran) > 0, true)
			} else {
				equal(t, line+" ran", len(s.ran)+len(s.told), 0)
			}
			equal(t, line, ok, says == "")
			equal(t, line+" says", strings.Join(s.console, " "), says)
			s.names()
		}
	}
}

func TestSequenceLimit(t *testing.T) {
	const cut = "Command execution stopped due to limit (executed %d commands)"
	for _, x := range []struct {
		rule int32
		line string
		ran  int
		cut  bool
	}{
		{0, "spy 1", 1, false}, {1, "spy 1", 1, false}, {-5, "spy 1", 1, false}, {1, "x ask run spy 1", 0, true}, {2, "x ask run spy 1", 1, false},
		{3, "x all run spy 1", 2, false}, {2, "x all run spy 1", 1, true}, {1, "x all run spy 1", 0, true},
	} {
		s := newStepped()
		s.rules[sequenceRule] = x.rule
		if _, ok := s.run(x.line); !ok {
			t.Errorf("%s fails with %d commands", x.line, x.rule)
		}
		equal(t, fmt.Sprintf("%s with %d commands", x.line, x.rule), len(s.ran), x.ran)
		equal(t, "cut", slices.Equal(s.console, []string{fmt.Sprintf(cut, x.rule)}), x.cut)
		s.rules[sequenceRule] = 1
		if n, ok := s.run("spy 7"); n != 7 || !ok {
			t.Error("the next line does not run")
		}
	}
}

// A line inside of another one shares its budget, and a command that panics leaves none behind.
func TestBudgetOfNestedLines(t *testing.T) {
	s := newStepped()
	runs := 0
	s.c.add(
		builtin("nest", command.Gamemaster).Do(s.c.do(func(src *Source, _ *command.Context) (int, error) {
			runs++
			s.c.Run(src, "nest")
			s.c.Run(src, "nest")
			return 1, nil
		})),
		builtin("panic", command.Gamemaster).Do(s.c.do(func(*Source, *command.Context) (int, error) { panic("oh no") })))
	s.rules[sequenceRule] = 50
	s.run("nest")
	equal(t, "runs", runs, 50)
	equal(t, "messages", len(s.console), 1)
	func() {
		defer func() { _ = recover() }()
		s.run("panic")
	}()
	if s.c.running {
		t.Error("the budget is still in use")
	}
	if n, ok := s.run("x all run spy 1"); n != 2 || !ok {
		t.Error("the next line does not run")
	}
}

// Players get another body when they respawn, also between two lines of a function.
func TestNewBody(t *testing.T) {
	s, _ := withFunctions(map[string]string{"again": "respawn\nspy 1"})
	alice := s.online[0].(*player)
	src := PlayerSource(alice, s.levels[0])
	respawn := func(*Source, *command.Context) (int, error) {
		alice.body = s.spawn(3, 0, 9, 9, 9)
		alice.body.Logic = alice
		return 1, nil
	}
	_, _ = respawn(nil, nil)
	x := s.c.root.Child("x")
	var at geom.Vec3
	x.Then(command.Word("at").Via(x, s.c.turn(func(src *Source, _ *command.Context) error { at = src.Body.Body.Pos; return nil })))
	s.c.Run(src, "x at run spy 1")
	equal(t, "the step", at, geom.Vec3{X: 9, Y: 9, Z: 9})
	equal(t, "the command", s.ran[0].Body, alice.body)
	s.c.add(builtin("respawn", command.Gamemaster).Do(s.c.do(respawn)))
	s.c.readFunctions()
	s.c.Run(src, "function test:again")
	equal(t, "the next line of a function", s.ran[1].Body, alice.body)
}

// A rule for more commands than usual allows more work, too.
func TestEffortOfRule(t *testing.T) {
	g := newGame()
	c := New(g.env())
	for rule, want := range map[int32]int{1: 1 << 22, 1 << 16: 1 << 22, 1 << 20: 1 << 26} {
		g.rules[sequenceRule] = rule
		c.begin(c.ConsoleSource(true))()
		equal(t, fmt.Sprintf("work with %d commands", rule), c.effort, want)
	}
}

// A line stops when its steps do too much work, even though few commands ran.
func TestEffort(t *testing.T) {
	g := newGame()
	c := New(g.env())
	turns := 0
	x := builtin("x", command.Gamemaster)
	x.Then(command.Word("run").To(c.root),
		command.Word("many").Via(x, c.fork(func(src *Source, _ *command.Context, next func(Source)) error {
			for range usualLimit - 1 {
				next(*src)
			}
			return nil
		})),
		command.Word("same").Via(x, c.turn(func(*Source, *command.Context) error { turns++; return nil })))
	c.add(x)
	_, ok := c.Run(c.ConsoleSource(false), "x many "+strings.Repeat("same ", 1000)+"run seed")
	if !ok || turns >= usualEffort || turns < usualEffort-usualLimit {
		t.Errorf("%v after %d turns", ok, turns)
	}
	equal(t, "messages", len(g.console), 1)
	if _, ok := c.Run(c.ConsoleSource(false), "seed"); !ok || len(g.console) != 2 {
		t.Error("the next line does not run", g.console)
	}
}

// Behind words that exist a command that nobody knows is a wrong argument, and nothing of the line runs.
func TestUnknownBehindOthers(t *testing.T) {
	s := newStepped()
	for line, shown := range map[string]string{
		"execute run nonsense":                  "...ecute run nonsense",
		"execute run nonsense 1 2":              "...ecute run nonsense 1 2",
		"execute run execute run test:nonsense": "...ecute run test:nonsense",
		"execute as @e[tag=none] run nonsense":  "...none] run nonsense",
		"return run nonsense 1":                 "...eturn run nonsense 1",
	} {
		if _, ok := s.run(line); ok {
			t.Errorf("%s works", line)
		}
		same(t, line, s.console, "command.unknown.argument", shown+"command.context.here")
	}
	s.run("nonsense 1")
	same(t, "nothing in front of it", s.console, "command.unknown.command", "nonsense 1command.context.here")
	s.run("x log run nonsense")
	same(t, "steps that ran", s.log)
	src, asked := s.c.ConsoleSource(false), 0
	src.Outside = func(line string) (bool, error) { asked++; return line == "greet you", nil }
	if _, ok := s.c.Run(src, "execute run greet you"); !ok || asked != 1 {
		t.Errorf("a command of a plugin was asked for %d times: %v", asked, ok)
	}
}
