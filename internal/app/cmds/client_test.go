package cmds

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestSuggestToClient(t *testing.T) {
	g := newGame()
	g.plugins = []Plugin{{Name: "LuckPerms"}, {Name: "Vault"}}
	c := New(g.env())
	alice := g.join("Alice", 0, 0, 0, 4)
	bob := g.join("Bob", 0, 0, 0, 0)
	src := PlayerSource(alice, g.levels[0])
	for _, q := range []struct {
		src   *Source
		line  string
		start int
		want  string
	}{
		{src, "/gamemode cr", 10, "creative"}, {src, "gamemode cr", 9, "creative"}, {src, "/say 한글 😀 ", 11, ""}, {src, "/tell Bob 😀", 12, ""},
		{src, `/kill @e[name="😀",ta`, 19, "tag="}, {src, "/op ", 4, "Alice Bob"}, {src, "/version ", 9, "LuckPerms Vault"},
		{src, "/minecraft:gamem", 1, "minecraft:gamemode"}, {src, "/gopher:p", 1, "gopher:pl gopher:plugins"},
		{PlayerSource(bob, g.levels[0]), "/gamem", 6, ""}, {PlayerSource(bob, g.levels[0]), "/m", 1, "me msg"},
	} {
		start, list := c.Suggest(q.src, q.line)
		var got []string
		for _, s := range list {
			got = append(got, s.Text)
		}
		if strings.Join(got, " ") != q.want || start != q.start && q.want != "" {
			t.Errorf("%s: %d %q, want %d %q", q.line, start, got, q.start, q.want)
		}
	}
	_, list := c.Suggest(src, "/kill @")
	if len(list) != 6 || list[0].Tip == nil || lang.Plain(*list[0].Tip) != "argument.entity.selector.allPlayers" {
		t.Errorf("selectors: %v", list)
	}
}

func TestSuggestionLimit(t *testing.T) {
	g := newGame()
	r := g.data.Reg["minecraft:item"]
	for i := range 2 * mostSuggestions {
		k := key.MC(fmt.Sprintf("item_%d", i))
		r.ByKey[k] = registry.ID(len(r.Keys))
		r.Keys = append(r.Keys, k)
	}
	c := New(g.env())
	_, list := c.Suggest(c.ConsoleSource(false), "give @a ")
	equal(t, "suggestions", len(list), mostSuggestions)
}

func TestTree(t *testing.T) {
	g := newGame()
	c := New(g.env())
	before := len(c.Whole().Nodes)
	if err := c.AddAliases(Aliases{"msg": {"say $1-"}, "hello": {"say hello"}}); err != nil {
		t.Fatal(err)
	}
	owner, everyone := c.Tree(anyone(command.Owner), false), c.Tree(anyone(command.Everyone), false)
	for name, tree := range map[string]*out.Commands{"owner": owner, "everyone": everyone} {
		parents := make([]int, len(tree.Nodes))
		for i, n := range tree.Nodes {
			for _, next := range n.Children {
				parents[next]++
				if int(next) <= i {
					t.Errorf("%s: node %d comes before its parent", name, next)
				}
			}
			if n.Redirect >= int32(len(tree.Nodes)) || n.Kind == 0 && i > 0 {
				t.Errorf("%s: broken node %d: %+v", name, i, n)
			}
		}
		if parents[0] != 0 || slices.ContainsFunc(parents[1:], func(n int) bool { return n != 1 }) {
			t.Errorf("%s: every node but the root needs one parent: %v", name, parents)
		}
	}
	names := func(tree *out.Commands, node int32) []string {
		var list []string
		for _, i := range tree.Nodes[node].Children {
			list = append(list, tree.Nodes[i].Name)
		}
		slices.Sort(list)
		return list
	}
	same(t, "everyone", names(everyone, 0), "about", "hello", "help", "list", "me", "msg", "pl", "plugins", "random", "tell", "trigger", "ver", "version", "w")
	same(t, "alias", names(owner, child(owner, "msg")), "args")
	same(t, "word that led to the replaced command", names(owner, child(owner, "tell")), "targets")
	equal(t, "tp leads to teleport", owner.Nodes[child(owner, "tp")].Redirect, child(owner, "teleport"))
	equal(t, "gamemode is restricted", owner.Nodes[child(owner, "gamemode")].Restricted, true)

	spaced := c.Tree(anyone(command.Everyone), true)
	if child(spaced, "minecraft:msg") < 0 || child(spaced, "gopher:version") < 0 || child(spaced, "minecraft:stop") >= 0 {
		t.Error(names(spaced, 0))
	}
	spaced = c.Tree(anyone(command.Owner), true)
	if whole := c.Whole(); len(whole.Nodes) <= before || !reflect.DeepEqual(whole, spaced) {
		t.Errorf("the whole tree has %d nodes, %d without aliases, and that of an owner has %d", len(whole.Nodes), before, len(spaced.Nodes))
	}
	same(t, "a command with its namespace", names(spaced, child(spaced, "minecraft:give")), "targets")
	if long, short := spaced.Nodes[child(spaced, "minecraft:give")], spaced.Nodes[child(spaced, "give")]; !slices.Equal(long.Children, short.Children) {
		t.Errorf("has children of its own: %v and %v", long.Children, short.Children)
	}
}

// Whatever a player types gets an answer, never a crash.
func FuzzRun(f *testing.F) {
	for _, l := range lines("testdata/parse.txt") {
		line, _, _ := strings.Cut(l, "\t")
		f.Add(line)
	}
	for _, l := range lines("testdata/suggest.txt") {
		line, _, _ := strings.Cut(l, "\t")
		f.Add(line)
	}
	for _, line := range everyLines() {
		f.Add(line)
	}
	f.Add("a b c")
	f.Fuzz(func(t *testing.T, line string) {
		if len(line) > 1<<15 {
			return
		}
		g, alice := zoo()
		g.install(functionFiles)
		c := New(g.env())
		if err := c.AddAliases(Aliases{"a": {"tell $sender $1-", "b $$2 $1"}, "b": {"a $1-", "kill $2"}}); err != nil {
			t.Fatal(err)
		}
		src := PlayerSource(alice, g.levels[0])
		_, ok := c.Run(src, line)
		if !ok && len(alice.heard) == 0 {
			t.Error("a failure without a message")
		}
		for _, l := range alice.heard {
			if utf8.ValidString(line) && !utf8.ValidString(l) {
				t.Errorf("broken characters in %q", l)
			}
		}
		start, list := c.Suggest(src, line)
		if len(list) > 0 && (start < 0 || start > units(line)) {
			t.Errorf("suggestions start at %d", start)
		}
		c.Complete(line)
	})
}
