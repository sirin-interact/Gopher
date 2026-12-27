package cmds

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func TestAliases(t *testing.T) {
	aliases, err := ParseAliases(map[string]any{"aliases": map[string]any{
		"icanhasbukkit": []any{"version $1-"}, "Hi": "say $sender says hi to $$1", "both": []any{"say $1", "say \\$1 of $2-"}, "gopher:x": "list", "none": []any{}, "nothing": 5,
		"list": "minecraft:list $1", "gone": []any{"list", "nonsense a", "/other"}, "bad": "say $x", "zero": "say $0",
	}})
	problems(t, err, `alias "gopher:x" contains illegal characters`, `alias "none" has no commands`, `alias "nothing" has no commands`)
	if len(aliases) != 7 {
		t.Errorf("%d aliases: %v", len(aliases), aliases)
	}

	const broken = "This alias is broken: a $ in commands.yml needs the number of an argument behind it."
	g := newGame()
	c := New(g.env())
	problems(t, c.AddAliases(aliases), `alias "gone" uses commands that do not exist: nonsense, other`)
	alice := g.join("Alice", 0, 0, 0, 4)
	g.says(t, c, "icanhasbukkit", "This server is running Gopher version 1.2.3 (Implementing API version 26.4.1)")
	g.says(t, c, "icanhasbukkit Missing", "There is no plugin with this name.", "All plugins are listed by /plugins.")
	g.says(t, c, "hi Bob and Carl", "minecraft:say_command Server: CONSOLE says hi to Bob")
	g.says(t, c, "hi", "This command needs at least 1 arguments.")
	g.says(t, c, "both a b c", "minecraft:say_command Server: a", "minecraft:say_command Server: $1 of b c")
	g.says(t, c, "list uuids", "commands.list.players(1, 20, commands.list.nameAndId(Alice, 00000000-0000-0000-0000-000000000001))")
	g.says(t, c, "bad", broken)
	g.says(t, c, "zero", broken)
	c.Run(PlayerSource(alice, g.levels[0]), "hi you")
	same(t, "player", g.console, broken, "minecraft:say_command Alice: Alice says hi to you")

	// Players may choose the name others see, but not what a line runs with.
	g.console = nil
	c.Run(PlayerSource(renamed{alice}, g.levels[0]), "hi you")
	same(t, "renamed player", g.console, "minecraft:say_command @a: Alice says hi to you")

	if aliases, err := ParseAliases(map[string]any{}); aliases != nil || err != nil {
		t.Error(aliases, err)
	}
	_, err = ParseAliases(map[string]any{"aliases": []any{"x"}})
	problems(t, err, "aliases has to be a map")
}

type renamed struct{ *player }

func (renamed) Name() text.Text { return text.Plain("@a") }

func TestAliasesThatNeverEnd(t *testing.T) {
	g := newGame()
	c := New(g.env())
	if err := c.AddAliases(Aliases{"loop": {"loop", "loop"}, "ping": {"pong"}, "pong": {"ping"}}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"loop", "ping"} {
		g.console = nil
		c.Run(c.ConsoleSource(false), name)
		if n := len(g.console); n < 2 || n > 2*2*mostAliasRuns {
			t.Errorf("%s printed %d lines", name, n)
		}
	}
	g.says(t, c, "list", "commands.list.players(0, 20, )")
}

func TestAliasesThatGrow(t *testing.T) {
	g := newGame()
	c := New(g.env())
	if err := c.AddAliases(Aliases{"grow": {"wuchs $1- $1-"}, "wuchs": {"grow $1- $1-"}}); err != nil {
		t.Fatal(err)
	}
	g.says(t, c, "grow 1234567890", "This alias makes too long a command.")
}

func problems(t *testing.T, err error, want ...string) {
	t.Helper()
	if err == nil {
		t.Errorf("no error, want %q", want)
		return
	}
	lines := strings.Split(err.Error(), "\n")
	if len(lines) != len(want) {
		t.Errorf("got %q, want %q", lines, want)
		return
	}
	for _, w := range want {
		if !slices.ContainsFunc(lines, func(l string) bool { return strings.HasSuffix(l, w) }) {
			t.Errorf("got %q, want %q", lines, w)
		}
	}
}

func TestPermissionFile(t *testing.T) {
	p, err := ParsePermissions(map[string]any{
		"everybody": map[string]any{"default": true}, "Nobody": map[string]any{"default": "false"}, "plain": nil, "simple": map[string]any{"default": "not op"},
		"staff":  map[string]any{"description": "x", "default": "op", "children": []any{"kick.weak", "fly"}},
		"member": map[string]any{"default": "TRUE", "children": map[string]any{"chat": true, "fly": false, "nested": map[string]any{"default": true, "children": map[string]any{"deep": true}}}},
		"loop":   map[string]any{"children": map[string]any{"pool": true}}, "pool": map[string]any{"children": map[string]any{"loop": true}},
		"wrong": "text", "strange": map[string]any{"default": "maybe"}, "odd": map[string]any{"children": 3}, "deepwrong": map[string]any{"children": map[string]any{"a": "b"}},
	})
	problems(t, err, "wrong: has to be a map", `strange: unknown default "maybe"`, "odd: children has to be a map or a list", "deepwrong: child a: has to be a map")
	for _, c := range []struct {
		name               string
		player, operator   bool
		playerSet, operSet bool
	}{
		{"everybody", true, true, true, true}, {"nobody", false, false, true, true}, {"plain", false, true, true, true}, {"simple", true, false, true, true},
		{"kick.weak", false, true, false, true}, {"chat", true, true, true, true}, {"deep", true, true, true, true}, {"fly", false, true, true, true},
		{"loop", false, true, true, true}, {"unknown", false, false, false, false},
	} {
		value, set := p.Lookup(false, c.name)
		equal(t, c.name+" for players", [2]bool{value, set}, [2]bool{c.player, c.playerSet})
		value, set = p.Lookup(true, strings.ToUpper(c.name))
		equal(t, c.name+" for operators", [2]bool{value, set}, [2]bool{c.operator, c.operSet})
	}
	equal(t, "given", p.May(0, 2, "everybody"), true)
	equal(t, "taken", p.May(4, 2, "nobody"), false)
	equal(t, "by level", p.May(2, 2, "unknown"), true)
	equal(t, "level too low", p.May(1, 2, "unknown"), false)
	var none *Permissions
	equal(t, "no file", none.May(2, 2, "everybody"), true)
}

func TestFailedAccessList(t *testing.T) {
	g := newGame()
	env := g.env()
	env.Access.Ops, env.Access.Bans = broken{&list{}}, broken{&list{}}
	c := New(env)
	g.join("Alice", 0, 0, 0, 0)
	g.says(t, c, "op Alice", "Command /op Alice failed: disk full", "command.failed")
	g.says(t, c, "ban Alice", "Command /ban Alice failed: disk full", "command.failed")
	g.did(t)
}

type broken struct{ *list }

func (broken) Put(port.Access) error { return errors.New("disk full") }
