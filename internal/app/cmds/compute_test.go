package cmds

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/command"
)

var numberFiles = map[string]string{
	"data/test/context_int_provider/deep/seven.json": `7`,
	"data/test/context_int_provider/nothing.json":    `{"type":"div","left":1,"right":0}`,
	"data/test/context_float_provider/half.json":     `2.5`,
}

// computing is a game with the messages of /compute, that begin with command in 26.3 and with commands since.
func computing(t *testing.T, begin string) (*game, *Commands) {
	t.Helper()
	g := gameWith(numberFiles)
	env := g.env()
	messages := strings.ReplaceAll(`{"#.unnamed.exact":"it is %s","#.unnamed.rounded":"it is %s, so %s","#.unnamed.invalid":"it is not: %s",
		"#.named.exact":"%s is %s","#.named.rounded":"%s is %s, so %s","#.named.invalid":"%s is not: %s"}`, "#", begin+".compute.result")
	lang, err := command.ParseLang([]byte(messages), nil)
	if err != nil {
		t.Fatal(err)
	}
	env.Lang = lang
	return g, New(env)
}

func TestCompute(t *testing.T) {
	for _, begin := range []string{"command", "commands"} {
		g, c := computing(t, begin)
		for line, want := range map[string]struct {
			says   string
			result int
		}{
			`integer {type:"constant",value:7}`: {"it is 7", 7}, `integer test:deep/seven`: {"test:deep/seven is 7", 7}, `integer test:nothing`: {"test:nothing is not: / by zero", 0},
			`integer {type:"add",inputs:[2147483647,1]}`: {"it is not: Value 2147483648 can't be safely converted to int", 0},
			`float {type:"constant",value:2.6}`:          {"it is 2.6, so 2", 2}, `float {type:"constant",value:-0.1}`: {"it is -0.1, so -1", -1}, `float {type:"constant",value:3}`: {"it is 3", 3},
			`float {type:"constant",value:0.0001}`: {"it is 1.0E-4, so 0", 0}, `float {type:"constant",value:1e8}`: {"it is 100000000", 100_000_000}, `float {type:"constant",value:1e20}`: {"it is 1.0E20, so 2147483647", 2147483647},
			`float {type:"constant",value:-1e20}`: {"it is -1.0E20, so -2147483648", -2147483648}, `float test:half`: {"test:half is 2.5, so 2", 2}, `float test:half 1`: {"test:half is 2.5, so 2", 2},
			`float {type:"constant",value:0.7} 10`: {"it is 0.7, so 7", 7}, `float {type:"constant",value:0.7} 5`: {"it is 0.7, so 3", 3}, `float {type:"constant",value:3e38} 10`: {"it is 3.0E38, so 2147483647", 2147483647},
			`float {type:"div",left:0.0,right:0.0}`: {"it is not: NaN", 0}, `float {type:"div",left:-1,right:0} 2`: {"it is not: -Infinity", 0}, `float {type:"from_int",input:"test:nothing"}`: {"it is not: / by zero", 0},
			`float {type:"round",input:1e10}`: {"it is 2147483647", 2147483647}, `float {type:"ceil",input:{type:"div",left:0.0,right:0.0}}`: {"it is 0", 0},
		} {
			g.console = nil
			result, _ := c.Run(c.ConsoleSource(false), "compute default "+line)
			same(t, line, g.console, want.says)
			equal(t, "result of "+line, result, want.result)
		}
		g.console = nil
		c.Run(c.ConsoleSource(false), "compute default integer 5")
		if len(g.console) == 0 || !strings.HasPrefix(g.console[0], "argument.resource_or_id.no_such_element") {
			t.Errorf("a number is the name of a file and not a value, got %q", g.console)
		}
	}
}

// Only who asks hears the answer.
func TestComputeIsQuiet(t *testing.T) {
	g, c := computing(t, "commands")
	alice, bob := g.join("Alice", 1, 2, 3, 4), g.join("Bob", 1, 2, 3, 4)
	c.Run(PlayerSource(alice, g.levels[0]), "compute default integer test:deep/seven")
	same(t, "who asks", alice.said(), "commands.compute.result.named.exact")
	same(t, "another operator", bob.said())
	same(t, "the log", g.console)
}

// Whole numbers and others do not have the same kinds, and a command refuses what the version does not know.
func TestKindsOfNumbers(t *testing.T) {
	g, c := computing(t, "commands")
	kind := reg("context_int_provider_type", "constant", "floor_div")
	g.data.Reg[kind.Name] = kind
	for line, want := range map[string]string{
		`integer {type:"floor_div",left:5,right:2}`: "", `integer {type:"floor",input:2.5}`: "argument.resource_or_id.failed_to_parse", `float {type:"floor",input:2.5}`: "",
	} {
		g.console = nil
		c.Run(c.ConsoleSource(false), "compute default "+line)
		refused := strings.HasPrefix(g.console[0], "argument.")
		equal(t, line+" is refused", refused, want != "")
	}
}

func TestSwitchesAreNoNumbers(t *testing.T) {
	g, c := computing(t, "commands")
	for name, refused := range map[string]bool{"water_evaporates": true, "sky_light_level": false} {
		g.console = nil
		c.Run(c.ConsoleSource(false), `compute default float {type:"environment_attribute",attribute:"gameplay/`+name+`"}`)
		equal(t, name+" is refused", strings.HasPrefix(g.console[0], "argument."), refused)
	}
}
