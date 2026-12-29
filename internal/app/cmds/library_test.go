package cmds

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

func TestReadFunction(t *testing.T) {
	long := "echo " + strings.Repeat("x", longestFuncLine-5)
	for doc, want := range map[string]string{
		"": "", "\n\n \t\n": "", "echo a": "a", "echo a\r\necho b\r\n": "a|b", " \t echo a \t ": "a", "# echo a\n #echo b\necho c # d": "c # d",
		"echo a \\\n   b\\  \n\t c": "a bc", "# a \\\necho b\necho c": "c", "\\\necho a": "a", "echo a\\\n\necho b": "a|b", "echo a\\b": "a\\b", "minecraft:echo a": "a", long: long[5:],
		"echo \xff": "\uFFFD", "$echo $(n)\necho $(n)": "7|$(n)",
	} {
		s, said := withFunctions(map[string]string{"f": doc})
		if _, ok := s.run("function test:f {n:7}"); !ok || strings.Join(*said, "|") != want {
			t.Errorf("%.50q: %v said %.50q, want %.50q", doc, ok, *said, want)
		}
	}
	for doc, want := range map[string]string{
		"echo a\n\n/echo b": "line 3: commands in functions have no / in front, and comments start with #", "// a": "line 1: commands in functions have no / in front, and comments start with #",
		"echo a\necho \\\nb \\": `line 2: nothing comes after the \ at its end`, "echo a\n\nnonsense here": "line 3: command.unknown.command: nonsense herecommand.context.here", "echo": "line 1: command.unknown.command: echocommand.context.here",
		"\n$echo a": "line 2: a line that starts with $ needs an argument such as $(name)", "$echo $(a b)": "line 1: a $( needs a name of letters, digits and _ behind it, and a )", long + "x": "line 1: it is too long",
		"return 1.5": "line 1: parsing.int.invalid: return 1.5command.context.here", "op Alice": "line 1: command.unknown.command: op Alicecommand.context.here",
	} {
		s, _ := withFunctions(map[string]string{"f": doc, "ok": "echo a"})
		same(t, "console", s.console, "Function test:f is left out: "+want)
		equal(t, "others are there", s.c.library.functions["test:ok"] != nil && s.c.library.functions["test:f"] == nil, true)
	}
}

// Functions may do what their level says, whoever calls them.
func TestFunctionLevel(t *testing.T) {
	files := map[string]string{"op": "op Bob", "all": "msg @a hi", "macro": "$$(what) Bob"}
	for _, x := range []struct {
		level *int
		want  string
	}{{nil, "test:all test:macro"}, {new(int), "test:macro"}, {ptr(2), "test:all test:macro"}, {ptr(3), "test:all test:macro test:op"}} {
		g := gameWith(functionPack(files))
		g.join("Alice", 0, 0, 0, 4)
		g.join("Bob", 0, 0, 0, 0)
		env := g.env()
		env.FunctionLevel = x.level
		c := New(env)
		var names []string
		for _, name := range c.library.names {
			names = append(names, string(name))
		}
		equal(t, "functions", strings.Join(names, " "), x.want)
		_, ok := c.Run(c.ConsoleSource(false), `function test:macro {what:"op"}`)
		equal(t, "a macro makes an operator", ok && len(env.Access.Ops.All()) > 0, x.level != nil && *x.level > 2)
	}
	// The rights of a function are lent to everybody who may call it.
	g := gameWith(functionPack(map[string]string{"stone": "give @s stone"}))
	carl := g.join("Carl", 0, 0, 0, 0)
	perms, err := ParsePermissions(map[string]any{"x": map[string]any{"default": true, "children": map[string]any{"minecraft.command.function": true}}})
	if err != nil {
		t.Fatal(err)
	}
	carl.perms = perms
	c, src := New(g.env()), PlayerSource(carl, g.levels[0])
	if _, ok := c.Run(src, "give @s stone"); ok {
		t.Error("Carl may give")
	}
	if _, ok := c.Run(src, "function test:stone"); !ok || carl.bag.Get(0).Count != 1 {
		t.Error("the function gives nothing")
	}
}

// Functions do not know aliases, not even those that hide a command.
func TestAliasInFunction(t *testing.T) {
	s, said := withFunctions(map[string]string{"plain": "echo plain", "macro": "$echo $(n)\nx run minecraft:echo behind run", "alias": "$hello $(n)", "behind": "$x run hello $(n)"})
	if err := s.c.AddAliases(Aliases{"echo": {"spy fail"}, "hello": {"spy 1"}}); err != nil {
		t.Fatal(err)
	}
	s.run("function test:plain")
	s.run("function test:macro {n:1}")
	same(t, "said", *said, "plain", "1", "behind run")
	for _, name := range []string{"alias", "behind"} {
		if _, ok := s.run("function test:" + name + " {n:1}"); ok || len(s.ran) > 0 {
			t.Errorf("%s runs an alias", name)
		}
	}
	if s.run("hello"); len(s.ran) != 1 {
		t.Error("the alias is gone")
	}
}

func ptr[T any](v T) *T { return &v }

func TestReadTags(t *testing.T) {
	tag := func(values string) string { return `{"values":[` + values + `]}` }
	files := functionPack(map[string]string{"a": "", "b": "", "c": "", "d": ""})
	for name, doc := range map[string]string{
		"list": tag(`"test:c","test:a","test:c","test:b"`), "nested": tag(`"test:b","#test:list","test:d"`), "twice": tag(`"#test:list","#test:nested","#test:list"`),
		"self": tag(`"test:a","#test:self","test:b"`), "x": tag(`"test:a","#test:y"`), "y": tag(`"test:b","#test:x"`), "none": tag(""), "empty": "{}", "folder/deep": tag(`"#test:none","test:a"`),
		"optional": tag(`{"id":"test:no","required":false},{"id":"#test:no","required":false},{"id":"#test:wrong","required":false},{"id":"test:a","required":true},{"id":"test:b"}`),
		"wrong":    tag(`"test:a","test:no"`), "needs": tag(`"test:b","#test:wrong"`), "needs2": tag(`"#test:needs"`), "circle": tag(`"#test:circle2"`), "circle2": tag(`"#test:circle","#test:no"`),
		"broken": "{", "number": tag("5"), "nothing": tag(`""`), "null": tag("null"), "hash": tag(`"#"`), "short": tag(`"foo"`),
	} {
		files["data/test/tags/function/"+name+".json"] = doc
	}
	g := gameWith(files)
	c := New(g.env())
	for name, want := range map[key.Key]string{
		"test:list": "cab", "test:nested": "bcad", "test:twice": "cabd", "test:self": "ab", "test:x": "ab", "test:y": "ba", "test:none": "", "test:empty": "", "test:folder/deep": "a", "test:optional": "ab",
	} {
		list, ok := c.library.tags[name]
		got := ""
		for _, f := range list {
			got += strings.TrimPrefix(string(f.name), "test:")
		}
		if got != want || !ok {
			t.Errorf("%s: %s %v, want %s", name, got, ok, want)
		}
	}
	reasons := map[string]string{}
	for _, l := range g.console {
		name, why, _ := strings.Cut(strings.TrimPrefix(l, "Function tag test:"), " is left out: ")
		reasons[name] = why
	}
	equal(t, "lines in the console", len(g.console), len(reasons))
	for name, want := range map[string]string{
		"wrong": "test:no is missing", "needs": "#test:wrong is missing", "needs2": "#test:needs is missing", "circle": "#test:circle2 is missing", "circle2": "#test:no is missing", "broken": "unexpected end of JSON input",
		"number": "json: ", "nothing": "an entry has no name", "null": "an entry has no name", "hash": "an entry has no name", "short": "minecraft:foo is missing",
	} {
		if why, ok := reasons[name]; !ok || !strings.HasPrefix(why, want) {
			t.Errorf("%s: %q, want %q", name, why, want)
		}
		delete(reasons, name)
		if _, err := c.lookup(command.FunctionName{Key: key.Key("test:" + name), Tag: true}); err == nil {
			t.Errorf("%s can be used", name)
		}
	}
	if len(reasons) > 0 {
		t.Error("also left out", reasons)
	}
}

// Whatever is in the file, every function is either there or left out with a reason, and ends.
func FuzzFunction(f *testing.F) {
	for _, doc := range []string{"return 5", "$return $(a)", "echo \\\n hi", "# x\n\n$$(a)\n", "/echo hi", "$echo $(", "return run function test:f", "\ufeffspy 1", "x all run return 1"} {
		f.Add(doc, `{a:1}`)
	}
	f.Fuzz(func(t *testing.T, doc, args string) {
		if len(doc)+len(args) > 1<<12 {
			return
		}
		s, _ := withFunctions(map[string]string{"f": doc, "#tag": "f"})
		if there := s.c.library.functions["test:f"] != nil; there != (len(s.console) == 0) {
			t.Errorf("there: %v, console %q", there, s.console)
		}
		s.rules[sequenceRule] = 1000
		s.run("function #test:tag " + args)
		if n, ok := s.run("spy 7"); n != 7 || !ok || s.c.running || s.c.depth != 0 {
			t.Error("the next line does not run")
		}
	})
}
