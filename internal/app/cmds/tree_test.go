package cmds

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

type treeRights map[string]bool

func (r treeRights) May(level int, permission string) bool {
	return level == command.Everyone || r[permission]
}

func TestTreeByPermission(t *testing.T) {
	c := New(newGame().env())
	c.add(command.Word("shop").Need(1, "enter").Then(command.Word("sell").Need(2, "sell")))
	rights := treeRights{"enter": true}
	limited := c.Tree(rights, false)
	shop := child(limited, "shop")
	if shop < 0 || len(limited.Nodes[shop].Children) != 0 {
		t.Fatal("a restricted child was visible")
	}
	if c.Tree(treeRights{"enter": true}, false) != limited {
		t.Error("two players with the same rights rebuilt the tree")
	}
	rights["sell"] = true
	full := c.Tree(rights, false)
	if full == limited || len(full.Nodes[child(full, "shop")].Children) != 1 {
		t.Fatal("a grant below the root did not change the tree")
	}
	if spaced := c.Tree(rights, true); spaced == full || child(spaced, "minecraft:shop") < 0 || child(full, "minecraft:shop") >= 0 {
		t.Error("the namespace option was ignored")
	}
	delete(rights, "enter")
	if child(c.Tree(rights, false), "shop") >= 0 || len(limited.Nodes[shop].Children) != 0 {
		t.Fatal("a revoked permission leaked, or an earlier tree changed")
	}
}

func TestTreeWithManyPermissions(t *testing.T) {
	c := New(newGame().env())
	names := []string{"one", "two", "three", "four", "five"}
	for _, name := range names {
		c.add(command.Word(name).Need(1, name))
	}
	rights := treeRights{}
	for i := range 1000 {
		mask := (i * 13) % (1 << len(names))
		for j, name := range names {
			rights[name] = mask&(1<<j) != 0
		}
		spaced := i%3 == 0
		tree := c.Tree(rights, spaced)
		for _, name := range names {
			if (child(tree, name) >= 0) != rights[name] || (child(tree, "minecraft:"+name) >= 0) != (spaced && rights[name]) {
				t.Fatalf("wrong view of %s for permissions %05b, namespaces %t", name, mask, spaced)
			}
		}
	}
}

func TestRepeatedTreeDoesNotAllocate(t *testing.T) {
	c := New(newGame().env())
	player, op := anyone(command.Everyone), anyone(command.Owner)
	if n := testing.AllocsPerRun(100, func() {
		c.Tree(player, true)
		c.Tree(op, true)
	}); n != 0 {
		t.Errorf("%v allocations for two cached views", n)
	}
}

func TestTreeAfterReload(t *testing.T) {
	c := New(newGame().env())
	src := anyone(command.Owner)
	first := c.Tree(src, true)
	c.add(command.Word("fresh"))
	if next := c.Tree(src, true); next == first || child(next, "fresh") < 0 {
		t.Fatal("new command missing")
	}
	if err := c.AddAliases(Aliases{"greeting": {"say hi"}}); err != nil {
		t.Fatal(err)
	}
	alias := c.Tree(src, true)
	if child(alias, "greeting") < 0 {
		t.Fatal("alias missing")
	}
	c.Reconfigure(false, nil, Ways{AskDimensions: true})
	changed := c.Tree(src, true)
	for _, n := range changed.Nodes {
		if n.Parser.Type == "minecraft:dimension" && !n.AskServer {
			t.Fatal("the old dimension setting survived")
		}
	}
	c.Renew()
	if after := c.Tree(src, true); after == changed || after != c.Tree(src, true) {
		t.Fatal("renewal did not replace the cached tree")
	}
}

func BenchmarkPlayerTree(b *testing.B) {
	for name, rank := range map[string]int{"player": command.Everyone, "operator": command.Owner} {
		b.Run(name, func(b *testing.B) {
			c := New(newGame().env())
			src := anyone(rank)
			c.Tree(src, true)
			b.ReportAllocs()
			for b.Loop() {
				c.Tree(src, true)
			}
		})
	}
}

// Every version can send the whole tree, which fails for an argument whose type it does not know.
func TestTreeEncodes(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		e, err := codec.New(codec.Config{Table: codec.NewTable(), Data: g.data, Packets: g.data.Packets})
		if err != nil {
			t.Fatal(err)
		}
		check := func(what string, c *Commands) {
			for _, spaced := range []bool{false, true} {
				tree := c.Tree(anyone(command.Owner), spaced)
				b, err := e.Append(nil, tree)
				if err != nil || len(tree.Nodes) > 2200 || len(b) > 1<<15 {
					t.Errorf("%s, with namespaces %v: %d nodes, %d bytes, %v", what, spaced, len(tree.Nodes), len(b), err)
				}
			}
		}
		check("the commands", c)
		if err := c.AddAliases(Aliases{"execute": {"list"}, "return": {"list"}}); err != nil {
			t.Fatal(err)
		}
		check("with aliases in the place of commands", c)
	})
}

func TestClientsAskForDimensions(t *testing.T) {
	c := New(newGame().env())
	asks := func() (n int) {
		for _, node := range c.Whole().Nodes {
			if node.Parser.Type == "minecraft:dimension" && node.AskServer {
				n++
			}
		}
		return n
	}
	before := asks()
	c.Reconfigure(false, nil, Ways{AskDimensions: true})
	if before != 0 || asks() == 0 {
		t.Errorf("asks %d times before and %d times now", before, asks())
	}
}

// Clients know every argument type that is used, also those behind words that not everybody sees.
func TestTypesExist(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		known, used := map[string]bool{}, map[string]bool{}
		for _, k := range g.data.Reg["minecraft:command_argument_type"].Keys {
			_, name, _ := strings.Cut(string(k), ":") // some have another namespace in older versions
			known[name] = true
		}
		known["word"], known["greedy_string"], known["quoted_string"] = true, true, true // kinds of string
		known["team_color"] = known["team_color"] || known["color"]                      // its name before 26.2
		everyNode(c.root, func(n *command.Node) {
			if n.Arg != nil {
				_, name, _ := strings.Cut(string(n.Arg.Spec().Type), ":")
				if used[name] = true; !known[name] {
					t.Errorf("no client knows the type %s of %s", name, n.Name)
				}
			}
		})
		if len(used) < 30 {
			t.Errorf("only %d types", len(used))
		}
	})
}

// Before 26.4 a client looks up the registry of an argument that is an entry of one, and loses the connection when it was not told of it.
func TestClientsHaveTheRegistriesOfArguments(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		if !command.HasType(g.data, "resource_key") {
			t.Skip("clients look nothing up")
		}
		looked := 0
		everyNode(c.root, func(n *command.Node) {
			if n.Arg == nil {
				return
			}
			switch s := n.Arg.Spec(); s.Type {
			case "minecraft:resource", "minecraft:resource_or_tag", "minecraft:resource_selector":
				looked++
				if r := g.data.Reg[s.Registry]; r == nil || !r.Synced && r.Values != nil {
					t.Errorf("no client has the registry %s of %s", s.Registry, n.Name)
				}
			}
		})
		if looked < 5 {
			t.Errorf("only %d of them", looked)
		}
	})
}

// One wrong name leaves clients without any commands. TestTypesExist needs the data of a version to notice it, this does not.
func TestTypeNames(t *testing.T) {
	used := map[string]bool{}
	now, older := newGame(), newGame()
	delete(older.data.Reg, "minecraft:command_argument_type")
	for _, g := range []*game{now, older} {
		everyNode(New(g.env()).root, func(n *command.Node) {
			if n.Arg != nil {
				used[short(n.Arg.Spec().Type)] = true
			}
		})
	}
	same(t, "types", slices.Sorted(maps.Keys(used)), strings.Fields(`block_pos block_predicate block_state bool column_pos component context_float_provider context_int_provider
		dimension double entity entity_anchor float float_range function game_profile gamemode greedy_string heightmap int_range integer item_predicate
		item_slot item_slots item_stack loot_modifier loot_predicate loot_table message nbt_compound_tag nbt_path nbt_tag objective objective_criteria operation resource
		resource_location resource_or_tag rotation score_holder scoreboard_slot slot_source style swizzle team team_color time vec2 vec3 word`)...)
}

// everyNode visits all nodes below n once.
func everyNode(n *command.Node, visit func(*command.Node)) {
	seen := map[*command.Node]bool{}
	var walk func(*command.Node)
	walk = func(n *command.Node) {
		if seen[n] {
			return
		}
		seen[n] = true
		visit(n)
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(n)
}

// A client shows names that only the server knows when the tree tells it to ask. Here these names have the word secret in them.
func TestAsks(t *testing.T) {
	const doc = `{"type":"constant","value":1}`
	g := gameWith(map[string]string{
		"data/test/function/secret_function.mcfunction": "", "data/test/tags/function/secret_tag.json": "{}", "data/test/loot_table/secret_table.json": "{}",
		"data/test/predicate/secret_predicate.json": "{}", "data/test/context_int_provider/secret_whole.json": doc, "data/test/context_float_provider/secret_real.json": doc,
	})
	g.bars["test:secret_bar"], g.watches["test:secret_watch"] = &bar{}, 1
	c := New(g.env())
	if err := c.storageHolder("test:secret_storage").edit(put("n", nbt.NewCompound())); err != nil {
		t.Fatal(err)
	}
	shown := map[string]bool{}
	everyNode(c.root, func(n *command.Node) {
		if n.Arg == nil {
			return
		}
		_, list := command.Suggest(command.Root().Then(command.Word("x").Then(n)), "x ", c.ConsoleSource(true), nil)
		for _, s := range list {
			if _, name, secret := strings.Cut(s.Text, "secret_"); secret {
				if shown[name] = true; !n.Hinted() {
					t.Errorf("clients do not ask for %s behind %s", s.Text, n.Name)
				}
			}
		}
	})
	same(t, "names", slices.Sorted(maps.Keys(shown)), "bar", "function", "predicate", "real", "storage", "table", "tag", "watch", "whole")
}

// Completion works at every blank, and a line that takes a suggestion is right as far as it goes.
func TestCompletion(t *testing.T) {
	check := func(t *testing.T, c *Commands, tried int) {
		src, checked := c.ConsoleSource(true), 0
		for _, line := range everyLines() {
			for i := range len(line) + 1 {
				if i < len(line) && line[i] != ' ' {
					continue
				}
				c.Complete(line[:i])
				start := line[:i] + " "
				at, list := command.Suggest(c.root, start, src, []string{"Alice"})
				list = slices.DeleteFunc(list, func(s command.Suggestion) bool { return strings.HasPrefix(s.Text, "@") }) // may be too many
				for _, s := range list[:min(len(list), tried)] {
					taken := start[:at] + s.Text
					_, err := command.Parse(c.root, taken, src)
					var failure *command.Error
					if checked++; errors.As(err, &failure) && failure.At >= 0 && failure.At < at {
						t.Errorf("%q: %v at %d, suggested at %d", taken, err, failure.At, at)
					}
				}
			}
		}
		if checked < 1000 {
			t.Errorf("only %d suggestions", checked)
		}
	}
	g := gameWith(functionFiles)
	g.join("Alice", 0, 0, 0, 4)
	check(t, New(g.env()), 100)
	eachVersion(t, func(t *testing.T, g *game, c *Commands) { check(t, c, 3) })
}
