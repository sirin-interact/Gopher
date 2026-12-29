package cmds

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

var tableFiles = map[string]string{
	"data/test/loot_table/stones.json":      `{"pools":[{"rolls":2,"entries":[{"type":"item","name":"stone"}]}]}`,
	"data/test/loot_table/deep/dirt.json":   `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"dirt"}]}]}`,
	"data/minecraft/loot_table/broken.json": `{"pools":[{"rolls":1,"entries":[{"type":"nonsense"}]}]}`,
	"data/test/predicate/grounded.json":     `{"condition":"entity_properties","entity":"this","predicate":{"flags":{"is_on_ground":true}}}`,
	"data/test/loot_table_not/x.json":       `{}`,
}

func TestDocuments(t *testing.T) {
	g := gameWith(tableFiles)
	c := New(g.env())
	x := builtin("x", command.Gamemaster)
	table := command.Arg("table", c.document("loot_table", "chest", "loot_table", "{", func(v any) (any, error) { return c.env.Loot.Read(v) }))
	predicate := command.Arg("predicate", c.document("loot_predicate", "command_predicate", "predicate", "{[", func(v any) (any, error) { return c.env.Loot.Predicate(v) }))
	c.add(x.Then(
		command.Word("roll").Then(table.Do(c.do(func(src *Source, line *command.Context) (int, error) {
			stacks, err := c.env.Loot.RollTable(nil, command.Value[*loot.Table](line, "table"), c.occasion(src, src.Pos))
			return len(stacks), err
		}))),
		command.Word("test").Then(predicate.Do(c.do(func(src *Source, line *command.Context) (int, error) {
			if command.Value[func(*loot.Context) bool](line, "predicate")(c.occasion(src, src.Pos)) {
				return 1, nil
			}
			return 0, nil
		})))))
	cow := g.spawn(0, 0, 1, 2, 3)
	cow.Body.OnGround = true
	for line, want := range map[string]int{
		"x roll test:stones": 2, "x roll test:deep/dirt": 1, `x roll {pools:[{rolls:3,entries:[{type:"item",name:"dirt"}]}]}`: 3,
		`x roll {pools:[{rolls:1,entries:[{type:"loot_table",value:"test:stones"}]}]}`: 2, "x test test:grounded": 1,
		`x test {condition:"entity_properties",entity:"this",predicate:{type:"cow"}}`: 1, `x test {condition:"entity_properties",entity:"this",predicate:{type:"pig"}}`: 0,
	} {
		src := c.ConsoleSource(false)
		c.become(src, cow)
		g.console = nil
		if n, ok := c.Run(src, line); n != want || !ok {
			t.Errorf("%s gives %d %v, want %d; %q", line, n, ok, want, g.console)
		}
	}
	for line, want := range map[string]string{
		"x roll test:nothing": "argument.resource_or_id.no_such_element(test:nothing, minecraft:loot_table)", "x test test:stones": "argument.resource_or_id.no_such_element(test:stones, minecraft:predicate)",
		"x roll broken": "argument.resource_or_id.failed_to_parse", "x roll {pools:1}": "argument.resource_or_id.failed_to_parse",
	} {
		g.console = nil
		c.Run(c.ConsoleSource(false), line)
		if len(g.console) == 0 || !strings.HasPrefix(g.console[0], want) {
			t.Errorf("%s says %q, want %s", line, g.console, want)
		}
	}
	same(t, "completion", c.Complete("x roll "), "x roll minecraft:broken", "x roll test:deep/dirt", "x roll test:stones")
	same(t, "completion", c.Complete("x test test:"), "x test test:grounded")
}

func TestOccasion(t *testing.T) {
	g := newGame()
	c := New(g.env())
	src := c.ConsoleSource(false)
	c.Run(src, "setblock 1 2 3 dirt")
	g.levels[0].Blocks.Column(geom.ChunkPos{}).SetBiome(1, 2, 3, 1)
	x := c.occasion(src, geom.Vec3{X: 1.5, Y: 2, Z: 3.9})
	equal(t, "place", x.At, geom.BlockPos{X: 1, Y: 2, Z: 3})
	if x.This != nil || x.Rand == nil {
		t.Error("the console is somebody, or there is no chance")
	}
	state, ok := x.World.Block(x.At)
	equal(t, "block", state, 2)
	equal(t, "loaded", ok, true)
	for at, want := range map[geom.BlockPos]registry.ID{x.At: 1, {X: 20, Y: 2, Z: 3}: 0, {X: 100}: registry.None, {Y: -1}: registry.None, {Y: 256}: registry.None} {
		equal(t, "biome", x.World.Biome(at), want)
	}
	alice := g.join("Alice", 0, 0, 0, 0)
	alice.bag.Set(0, item.Stack{Item: 4, Count: 1})
	x = c.occasion(PlayerSource(alice, g.levels[0]), geom.Vec3{})
	equal(t, "this", x.This.Type(), 3)
	equal(t, "what it holds", x.This.Equipment("mainhand").Item, 4)
	src.Level = nil
	if c.occasion(src, geom.Vec3{}).World != nil {
		t.Error("a world out of nothing")
	}
}

func TestFileNames(t *testing.T) {
	c := New(gameWith(tableFiles).env())
	if got := c.fileNames("loot_table", ".json"); !slices.Equal(got, []key.Key{"minecraft:broken", "test:deep/dirt", "test:stones"}) {
		t.Errorf("got %v", got)
	}
	equal(t, "no such folder", len(c.fileNames("nothing", ".json")), 0)
	env := newGame().env()
	env.Data.Dir = nil
	equal(t, "without a list of files", len(New(env).fileNames("loot_table", ".json")), 0)
	equal(t, "path", filePath("a:b/c", "function", ".mcfunction"), "data/a/function/b/c.mcfunction")
}
