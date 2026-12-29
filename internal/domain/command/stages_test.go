package command

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// steppingTree has a command x that changes who runs a line, in front of any other command.
func steppingTree() *Node {
	root := testTree()
	x := Word("x").Need(Gamemaster, "test.x")
	as := func(line *Context, next func(Source)) error { next(level(Value[int32](line, "who"))); return nil }
	split := func(line *Context, next func(Source)) error {
		for range Value[int32](line, "who") {
			next(line.Source)
		}
		return nil
	}
	x.Then(Word("run").To(root),
		Word("as").Then(Arg("who", Int()).Via(x, as)),
		Word("if").Then(Word("some").Then(Arg("who", Int()).Hint(func(c *Completion) {
			if _, ok := Parsed[int32](c, "who"); !ok {
				c.Words("7")
			}
		}).Via(x, split).Do(func(c *Context) (int, error) { return int(Value[int32](c, "who")), nil }))))
	root.Then(x)
	root.Spaced = Root().Then(Word("test:x").Need(Gamemaster, "test.x").To(x))
	return root
}

func TestStages(t *testing.T) {
	root := steppingTree()
	for line, want := range map[string]string{
		"pay bob 5":                               "pay who amount",
		"x run pay bob 5":                         "x run pay who amount",
		"x as 1 run pay bob 5":                    "x as who | run pay who amount",
		"x as 1 as 2 if some 3 run wait":          "x as who | as who | if some who | run wait",
		"x if some 3":                             "x if some who",
		"x as 1 if some 3":                        "x as who | if some who",
		"x as 1 run x as 2 run x if some 3":       "x as who | run x as who | run x if some who",
		"test:x as 1 run test:x run x if some -1": "test:x as who | run test:x run x if some who",
	} {
		c, err := Parse(root, line, level(4))
		if err != nil {
			t.Errorf("%s: %v", line, err)
			continue
		}
		var parts []string
		stages := c.Stages()
		for i := range stages {
			var names []string
			args := 0
			for _, s := range stages[i].path {
				names = append(names, s.node.Name)
				if s.node.Arg != nil {
					equal(t, line+": argument", stages[i].args[args].name, s.node.Name)
					args++
				}
			}
			equal(t, line+": arguments", len(stages[i].args), args)
			equal(t, line, stages[i].Line, line)
			parts = append(parts, strings.Join(names, " "))
		}
		equal(t, line, strings.Join(parts, " | "), want)
	}
	for line, key := range map[string]string{
		"x": "command.unknown.command", "x as 1": "command.unknown.command", "x as 1 run": "command.unknown.command", "x as 1 run ": "command.unknown.command", "x run nothing": "command.unknown.argument",
		"x as 1 nothing": "command.unknown.argument", "x as 1x": "command.expected.separator", "other:x as 1": "command.unknown.command",
	} {
		_, err := Parse(root, line, level(4))
		failure, ok := err.(*Error)
		if !ok || failure.Key != key {
			t.Errorf("%q: got %v, want %s", line, err, key)
		}
	}
	if _, err := Parse(root, "x run wait", level(0)); err == nil {
		t.Error("everybody may use x")
	}
}

// Every part sees its own arguments, also when others have the same name.
func TestPartsAreSeparate(t *testing.T) {
	c, err := Parse(steppingTree(), "x as 1 if some 2 as 3 run pay bob 4", level(4))
	if err != nil {
		t.Fatal(err)
	}
	stages := c.Stages()
	for i, who := range []int32{1, 2, 3} {
		equal(t, "who", Value[int32](&stages[i], "who"), who)
		equal(t, "as", stages[i].Has("as"), i != 1)
	}
	last := &stages[3]
	equal(t, "who", Value[string](last, "who"), "bob")
	equal(t, "words before the last step", last.Has("x") || last.Has("as"), false)
	n, err := last.Execute()
	if n != 4 || err != nil {
		t.Error(n, err)
	}

	var got []Source
	for i := range stages[:3] {
		stages[i].Source = level(9)
		if err := stages[i].Step(func(s Source) { got = append(got, s) }); err != nil {
			t.Error(err)
		}
	}
	if !slices.Equal(got, []Source{level(1), level(9), level(9), level(3)}) {
		t.Error("the steps lead to", got)
	}
}

// Two ways to read a line may not write into the lists of each other.
func TestReadingsAreSeparate(t *testing.T) {
	root := steppingTree()
	run := func(*Context) (int, error) { return 0, nil }
	root.Then(Word("pick").Then(Arg("first", Int()).Do(run), Arg("second", Int()).Do(run)))
	for n := range 9 {
		c, err := Parse(root, "x "+strings.Repeat("as 1 ", n)+"run pick 5", level(4))
		if err != nil {
			t.Fatal(err)
		}
		_, ok := Optional[int32](c, "first")
		equal(t, fmt.Sprint("the first way behind ", n), ok && c.last().Name == "first", true)
	}
}

func TestMostSteps(t *testing.T) {
	root := steppingTree()
	if c, err := Parse(root, "x "+strings.Repeat("run x ", mostSteps/2-2)+"if some 1", level(4)); err != nil || len(c.path) != mostSteps {
		t.Errorf("the longest line fails: %v", err)
	}
	for _, runs := range []int{mostSteps/2 - 1, 100 * mostSteps} {
		line := "x " + strings.Repeat("run x ", runs) + "run wait"
		_, err := Parse(root, line, level(4))
		if failure, ok := err.(*Error); !ok || failure.Key != "command.unknown.argument" {
			t.Errorf("a line with %d words does not fail as too long", 2*runs+3)
		}
		Suggest(root, line, level(4), nil)
	}
}

func TestSuggestBehindSteps(t *testing.T) {
	root := steppingTree()
	for line, want := range map[string]string{
		"x ": "as if run", "x as 1 ": "as if run", "x as 1 r": "run", "x as 1 run x as 2 i": "if", "x as 1 run fl": "flag", "x as 1 run test:": "test:x", "test:x as 1 run flag ": "false true",
		"x as 1 if some ": "7", "x if some 3 run pay bob ": "",
	} {
		_, list := Suggest(root, line, level(4), nil)
		var words []string
		for _, s := range list {
			words = append(words, s.Text)
		}
		equal(t, line, strings.Join(words, " "), want)
	}
	_, list := Suggest(root, "x", level(0), nil)
	equal(t, "for everybody", len(list), 0)
	usage, err := UsageOf(root, "x", level(4))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "usage", strings.Join(usage, ", "), "x run ..., x as <who> -> x, x if some <who> -> x")
}
