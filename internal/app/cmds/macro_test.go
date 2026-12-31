package cmds

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestMacroText(t *testing.T) {
	for snbt, want := range map[string]string{
		`"a 'b' \"c\""`: `a 'b' "c"`, `""`: "", `true`: "1", `-5b`: "-5", `300s`: "300", `7`: "7", `-9223372036854775808L`: "-9223372036854775808",
		`1.0`: "1", `10.0d`: "10", `-2.5`: "-2.5", `0.5f`: ".5", `-0.5f`: "-.5", `0.1f`: ".100000001490116", `0.0005f`: ".000500000023749", `5.0E-4`: ".0005", `0.0`: "0", `-0.0`: "0", `1.0E20`: "100000000000000000000", `1.0E23`: "100000000000000000000000",
		`0.1234567890123456789`: ".123456789012346", `1.0E-15`: ".000000000000001", `1.0E-20`: "0", `-1.0E-20`: "0", `0.99999999999999999`: "1",
		`[1,2]`: "[1,2]", `[1,"a",{b:[1b,"c"]}]`: `[1,"a",{b:[1b,"c"]}]`, `[]`: "[]", `{a:1,"b c":"d"}`: `{a:1,"b c":"d"}`, `[I;1,2]`: "[I;1,2]", `[L;1L]`: "[L;1L]", `[B;1b]`: "[B;1B]",
	} {
		v, err := nbt.Parse(snbt)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, snbt, macroText(v), want)
	}
	for _, v := range []float64{math.Inf(1), math.Inf(-1), math.NaN(), math.MaxFloat64, math.SmallestNonzeroFloat64, math.Copysign(0, -1)} {
		macroText(v)
		macroText(float32(v))
	}
}

func TestReadMacro(t *testing.T) {
	for line, want := range map[string]string{
		"say $(a)": "say <0>", "$(a)": "<0>", "$(a)$(b)$(a)": "<0><1><0>", "say $ $$(a_B9) $) (": "say $ $<0> $) (", "$(a)()": "<0>()", "say $(_)한": "say <0>한",
	} {
		names := map[string]int{}
		m, err := readMacro(line, func(name string) int {
			if _, ok := names[name]; !ok {
				names[name] = len(names)
			}
			return names[name]
		})
		if err != nil {
			t.Errorf("%s: %v", line, err)
			continue
		}
		values := []string{"<0>", "<1>"}
		equal(t, line, m.fill(values), want)
		equal(t, "size of "+line, m.size(values), len(want))
	}
	for _, line := range []string{"", "say", "say $", "say $a", "say $()", "say $(a", "say $(a b)", "say $(a-b)", "say $(한)", "say $(a) $(b", "say $(a.b)"} {
		if _, err := readMacro(line, func(string) int { return 0 }); err == nil {
			t.Errorf("%q is a macro", line)
		}
	}
}

// All lines have to be right before the first one runs.
func TestMacroFailures(t *testing.T) {
	s, said := withFunctions(map[string]string{"two": "echo one\n$echo $(a) $(b)\n$$(c) 5\nreturn 3"})
	const failed = "commands.function.instantiationFailure(test:two, "
	for args, want := range map[string]string{
		`{a:1,c:"spy"}`:          failed + "commands.function.error.missing_argument(test:two, b))",
		`{a:1,b:2,c:"no"}`:       failed + "commands.function.error.parse(test:two, no 5, command.unknown.command at position 0: <--[HERE]))",
		`{a:1,b:2,c:"stop now"}`: failed + "commands.function.error.parse(test:two, stop now 5, command.unknown.command at position 0: <--[HERE]))",
		`{a:1,b:2,c:""}`:         failed + "commands.function.error.parse(test:two,  5, command.unknown.command at position 0: <--[HERE]))",
	} {
		s.says(t, s.c, "function test:two "+args, "commands.function.scheduled.single(test:two)", want)
		equal(t, args+" ran", len(*said), 0)
	}
	if n, ok := s.run(`function test:two {a:"x y",b:{q:1},c:"spy"}`); n != 3 || !ok {
		t.Error(n, ok, s.console)
	}
	same(t, "said", *said, "one", "x y {q:1}")
}

// A function gives the same with arguments that it had before.
func TestMacroInstances(t *testing.T) {
	s, said := withFunctions(map[string]string{"echo": "echo start\n$echo $(a)-$(b)-$(a)"})
	f, r := s.c.library.functions["test:echo"], rand.New(rand.NewPCG(1, 2))
	for range 2000 {
		a, b := r.IntN(4), r.IntN(4)
		*said = nil
		s.run(fmt.Sprintf(`function test:echo {a:%d,b:"%d"}`, a, b))
		same(t, "said", *said, "start", fmt.Sprintf("%d-%d-%d", a, b, a))
		if len(f.made) > mostInstances {
			t.Fatal("keeps", len(f.made))
		}
		last := f.made[len(f.made)-1]
		same(t, "the last one", last.values, fmt.Sprint(a), fmt.Sprint(b))
	}
	equal(t, "keeps", len(f.made), mostInstances)
	args := nbt.NewCompound().Put("a", int32(1)).Put("b", int32(1))
	defer s.c.begin(s.c.ConsoleSource(true))()
	first, _ := s.c.prepare(f, args)
	again, _ := s.c.prepare(f, args.Clone())
	if &first[0] != &again[0] {
		t.Error("read the same lines twice")
	}
	if _, err := s.c.prepare(f, args.Put("a", strings.Repeat("x", largestInstance/2))); err != nil {
		t.Error(err)
	}
	equal(t, "keeps nothing large", len(f.made[len(f.made)-1].values[0]), 1)
}

// Files that a line names are read again with the line, which is work, also when the line is wrong.
func TestMacroFiles(t *testing.T) {
	const parts, calls = 500, 20
	files := map[string]string{
		"data/test/predicate/short.json": `{"condition":"random_chance","chance":0.5}`,
		"data/test/predicate/long.json":  `{"condition":"any_of","terms":[` + strings.TrimSuffix(strings.Repeat(`"test:short",`, parts), ",") + "]}",
	}
	size := len(files["data/test/predicate/long.json"]) + parts*len(files["data/test/predicate/short.json"])
	for _, end := range []string{"if entity $(n) run seed", "if nonsense $(n) run seed"} {
		var loop strings.Builder
		for i := range mostInstances + 1 { // so many that none is kept
			fmt.Fprintf(&loop, "echo again\nfunction test:ask {n:%d}\n", i)
		}
		s, said := withFunctions(map[string]string{"loop": loop.String() + "function test:loop", "ask": "$execute if predicate test:long " + end})
		s.install(files)
		src := s.c.ConsoleSource(true)
		done := s.c.begin(src)
		s.c.effort = calls * size / readPerWork
		s.c.Run(src, "function test:loop")
		done()
		if n := len(*said); n < calls/2 || n > calls {
			t.Errorf("%s: read %d times", end, n)
		}
	}
}

// Lines that name long files are not kept, because what was read takes memory.
func TestKeptMacros(t *testing.T) {
	for name, kept := range map[string]bool{"short": true, "long": false} {
		s, _ := withFunctions(map[string]string{"ask": "$execute if predicate test:" + name + " if entity $(n) run seed"})
		s.install(map[string]string{
			"data/test/predicate/short.json": `{"condition":"random_chance","chance":0.5}`,
			"data/test/predicate/long.json":  `{"condition":"random_chance","chance":0.5,"comment":"` + strings.Repeat("x", largestInstance) + `"}`,
		})
		if _, ok := s.run("function test:ask {n:1}"); !ok {
			t.Fatal(s.console)
		}
		equal(t, name+" is kept", len(s.c.library.functions["test:ask"].made) == 1, kept)
	}
}

func TestLongMacros(t *testing.T) {
	const word = "echo "
	text := strings.Repeat("x", 50_000)
	s, said := withFunctions(map[string]string{
		"long": "$" + word + strings.Repeat("$(x)", longestFuncLine/len(text)-1) + "$(y)",
		"many": strings.Repeat("function test:long with storage test:s\n", 1000) + "return 1", "same": "$" + strings.Repeat(" ", 10) + "$(x)",
	})
	if err := s.c.storageHolder("test:s").edit(func(d *nbt.Compound) error { d.Put("x", text).Put("y", text[:len(text)-len(word)]); return nil }); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.run("function test:long with storage test:s"); !ok || len(*said) != 1 || len((*said)[0]) != longestFuncLine-len(word) {
		t.Errorf("a line of the greatest length does not run: %.200q", s.console)
	}
	*said = nil
	if s.run("function test:many"); len(*said) != usualEffort/(longestFuncLine/readPerWork) {
		t.Errorf("%d long lines ran", len(*said))
	}
	if err := s.c.storageHolder("test:s").edit(put("y", text)); err != nil {
		t.Fatal(err)
	}
	s.says(t, s.c, "function test:long with storage test:s", "commands.function.scheduled.single(test:long)", "commands.function.instantiationFailure(test:long, its lines are too long with these arguments)")
}

// Lines that have to be read again count as work, and so do long arguments, many places for them, also when nothing goes in there, and many other lines.
func TestMacroWork(t *testing.T) {
	const places, others = 1 << 14, 1 << 15
	text := strings.Repeat("x", 60_000)
	s, said := withFunctions(map[string]string{
		"echo": "$echo $(n)", "same": "function test:echo with storage test:s\nfunction test:same",
		"thousand": "return 1" + strings.Repeat("\n$echo $(n)", 1000), "loop": "$function test:thousand {n:'$(n)'}\necho again\n$function test:loop {n:'$(n)1'}",
		"wide": "$echo " + strings.Repeat("$(a)", places) + "$(b)", "places": "$function test:wide {a:'',b:'$(n)'}\n$function test:places {n:'$(n)1'}",
		"tall": "return 1\n$echo $(n)" + strings.Repeat("\nseed", others), "short": "$function test:tall {n:'$(n)'}\necho again\n$function test:short {n:'$(n)1'}",
	})
	if err := s.c.storageHolder("test:s").edit(put("n", text)); err != nil {
		t.Fatal(err)
	}
	for line, most := range map[string]int{
		"function test:loop {n:1}": usualEffort / 1000 / macroCost, "function test:same": usualEffort / (len(text) / bytesPerWork), "function test:places {n:1}": usualEffort / (places / argsPerWork),
		"function test:short {n:1}": usualEffort / (others / linesPerWork),
	} {
		*said = nil
		if _, ok := s.run(line); !ok || len(*said) < most/2 || len(*said) > most {
			t.Errorf("%s: %v, ran %d times, at most %d", line, ok, len(*said), most)
		}
		if n, ok := s.run("spy 7"); n != 7 || !ok {
			t.Error("the next line does not run")
		}
	}
}
