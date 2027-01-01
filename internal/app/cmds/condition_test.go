package cmds

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// conditionLines are part of everyLine, which is cut at every ; and line break. They end with a line break.
const conditionLines = `execute if entity @a; execute if entity Nobody; execute unless entity @a; execute unless entity Nobody; execute if entity; execute if nonsense; execute if entity @a run seed; execute unless entity @a[x
execute if biome 1 2 3 plains; execute unless biome 1 2 3 nonsense; execute if biome 100 2 3 plains; execute if biome 1 999 3 plains; execute if block 1 2 3 #logs; execute unless block 1 2 3 nonsense; execute if block 100 2 3 air
execute if blocks 0 40 0 3 43 3 4 40 4 all; execute if blocks 0 40 0 3 43 3 4 40 4 masked; execute unless blocks 0 40 0 3 43 3 4 40 4 all; execute if blocks 0 0 0 31 31 32 0 0 0 all; execute if blocks 0 0 0 31 32 31 0 0 0 all
execute if data block 1 40 3 x; execute if data entity Alice Pos[]; execute if data entity Nobody Pos; execute if data storage test:none x; execute unless data storage test:none x; execute if data storage test:none x[
execute if dimension overworld; execute if dimension the_nether; execute if dimension nonsense; execute if function test:none; function test:none; execute if loaded 1 2 3; execute if loaded 100 2 3
execute if items block 1 40 3 container.* *; execute if items entity Alice weapon.mainhand *; execute if items entity Nobody weapon *; execute if items entity Alice nonsense *; execute if items entity Alice weapon #nonsense
execute if predicate {condition:"random_chance",type:"random_chance",chance:1}; execute if predicate {condition:"nonsense",type:"nonsense"}; execute if predicate test:none; execute if slots entity Alice weapon.*; execute if slots block 1 40 3 container.*
execute if score Alice kills matches 1..; execute if score Alice kills = Bob kills; execute if score Alice nonsense matches 1; execute if score * kills matches 1; execute if score @a kills matches 1; execute if score Alice kills matches 2..1
execute if stopwatch test:watch 1..; execute if stopwatch test:none 1..; execute if stopwatch test:watch x
`

// holding is a condition and how much it finds, 0 when it does not hold. Those that do not count find 1.
type holding struct {
	line   string // behind if and unless
	found  int
	counts bool
}

// failing is a condition that cannot be answered.
type failing struct{ line, message string }

// question builds a world and asks everything about it that conditions can ask.
func question(t *testing.T, g *game, c *Commands) ([]holding, []failing) {
	t.Helper()
	alice := g.join("Alice", 1.5, 2, 3.5, 4)
	alice.body.Body.OnGround = true
	g.join("Bob", 20, 0, 0, 0)
	src := PlayerSource(alice, g.levels[0])
	for _, line := range []string{
		"setblock 1 2 3 oak_log[axis=x]", `setblock 4 2 3 chest{Lock:"x",Items:[{Slot:0b,id:"stone",count:5},{Slot:3b,id:"stone",count:7},{Slot:26b,id:"dirt",count:2}]}`,
		`summon cow 5 2 5 {Age:3}`, "summon cow 6 2 5", "give Alice diamond_sword", "give Alice stone 70", "give Bob stone 3",
	} {
		if _, ok := c.Run(src, line); !ok {
			t.Fatalf("%s: %q", line, alice.said())
		}
	}
	biomes := g.data.Reg["minecraft:worldgen/biome"]
	column := g.levels[0].Blocks.Column(geom.ChunkPos{})
	for x := range int32(16) {
		column.SetBiome(x, 2, 0, biomes.ByKey["minecraft:plains"])
		column.SetBiome(x, 2, 3, biomes.ByKey["minecraft:desert"])
	}
	g.disk["test:command_storage"] = compound(`{contents:{a:{list:[{x:1},{x:2},{x:1}]}}}`)
	g.asleep[geom.ChunkPos{X: 1}] = true
	for who, n := range map[string]int32{"Alice": 5, "Bob": 7, "#seven": 7} {
		g.setScore(who, "kills", n)
	}
	g.setScore("Alice", "health", 20)

	yes := func(line string) holding { return holding{line, 1, false} }
	no := func(line string) holding { return holding{line, 0, false} }
	count := func(line string, n int) holding { return holding{line, n, true} }
	list := []holding{
		yes("biome 1 2 3 desert"), no("biome 1 2 3 plains"),
		yes("block 1 2 3 oak_log"), yes("block ~ ~ ~ #logs[axis=x]"), no("block 1 2 3 oak_log[axis=z]"), no("block 1 2 3 stone"), yes("block 4 2 3 chest{Lock:\"x\"}"), no("block 4 2 3 chest{Lock:\"y\"}"),
		count("blocks 1 2 3 1 2 3 1 2 3 all", 1), count("blocks 0 2 3 1 2 3 8 2 3 all", 0), count("blocks 0 0 0 1 1 1 8 0 0 all", 8),
		count("blocks 1 2 3 4 2 3 1 2 3 masked", 2), count("blocks 1 2 3 4 2 3 1 2 3 all", 4),
		count("data block 4 2 3 Items", 1), count("data block 4 2 3 Items[]", 3), count(`data block 4 2 3 Items[{id:"minecraft:stone"}]`, 2), count("data block 4 2 3 Nothing", 0), count(`data block 4 2 3 {Lock:"x"}`, 1),
		count("data entity @n[type=cow] Age", 1), count("data entity @s Pos[]", 3), count("data entity @s Pos[3]", 0),
		count("data storage test:a list[{x:1}]", 2), count("data storage test:a list[{x:1}].y", 0), count("data storage test:b x", 0),
		yes("dimension overworld"), no("dimension the_nether"),
		count("entity @a", 2), count("entity @e[type=cow]", 2), count("entity @s", 1), count("entity Nobody", 0), count("entity @e[type=pig]", 0),
		count("items block 4 2 3 container.* *", 14), count("items block 4 2 3 container.* stone", 12), count("items block 4 2 3 container.3 stone", 7), count("items block 4 2 3 container.4 *", 0), count("items block 4 2 3 container.50 *", 0), count("items block 4 2 3 weapon *", 0),
		count("items entity @a container.* stone", 73), count("items entity @s hotbar.* *", 71), count("items entity @s weapon.* diamond_sword", 1), count("items entity @e[type=cow] weapon *", 0), count("items entity @e[type=cow] container.0 *", 0),
		yes("loaded 1 2 3"), yes("loaded ~ ~ ~"), no("loaded 16 2 3"), no("loaded 100 2 3"), yes("loaded 1 -999 3"), yes("loaded 1 999 3"),
		yes(`predicate {condition:"entity_properties",type:"entity_properties",entity:"this",predicate:{type:"player"}}`), no(`predicate {condition:"entity_properties",type:"entity_properties",entity:"this",predicate:{type:"cow"}}`),
		yes(`predicate {condition:"random_chance",type:"random_chance",chance:1f}`), yes("predicate test:here"),
		yes("score Alice kills matches 5"), yes("score @s kills matches ..5"), no("score Alice kills matches 6.."), no("score Nobody kills matches ..5"), no("score #seven health matches 0.."),
		yes("score Alice kills < Bob kills"), yes("score Alice kills <= Bob kills"), no("score Alice kills = Bob kills"), no("score Alice kills >= Bob kills"), no("score Alice kills > Bob kills"),
		no("score #seven kills < Bob kills"), yes("score #seven kills <= Bob kills"), yes("score #seven kills = Bob kills"), yes("score #seven kills >= Bob kills"), no("score #seven kills > Bob kills"),
		no("score Bob kills < Alice kills"), no("score Bob kills <= Alice kills"), no("score Bob kills = Alice kills"), yes("score Bob kills >= Alice kills"), yes("score Bob kills > @s kills"), yes("score @s health > @s kills"),
		no("score Nobody kills = Nobody kills"), no("score Alice kills > Nobody kills"), no("score Nobody kills < Alice kills"),
		yes("stopwatch test:watch 1.5"), yes("stopwatch test:watch 1.."), no("stopwatch test:watch ..1.49"),
	}
	const air = "commands.data.block.invalid"
	fails := []failing{
		{"biome 100 2 3 desert", "argument.pos.unloaded"}, {"biome 1 999 3 desert", "argument.pos.outofworld"}, {"block 100 2 3 stone", "argument.pos.unloaded"}, {"block 1 999 3 air", "argument.pos.outofworld"},
		{"blocks 100 0 0 1 1 1 1 1 1 all", "argument.pos.unloaded"}, {"blocks 0 0 0 1 1 100 1 1 1 all", "argument.pos.unloaded"}, {"blocks 0 0 0 1 1 1 1 1 100 all", "argument.pos.unloaded"},
		{"blocks 0 0 0 1 999 1 1 1 1 all", "argument.pos.outofworld"}, {"blocks 0 0 0 1 1 1 31 0 0 all", "argument.pos.unloaded"}, {"blocks 0 0 0 31 32 31 0 0 0 masked", "commands.execute.blocks.toobig(32768, 33792)"},
		{"data block 1 2 3 x", air}, {"data block 100 2 3 x", "argument.pos.unloaded"}, {"data entity Nobody x", "argument.entity.notfound.entity"}, {"data entity @n[type=pig] x", "argument.entity.notfound.entity"},
		{"dimension nowhere", "argument.dimension.invalid(minecraft:nowhere)"},
		{"items block 1 2 3 container.* *", "commands.item.source.not_a_container(1, 2, 3)"}, {"items block 100 2 3 container.* *", "argument.pos.unloaded"}, {"items entity @e[type=pig] weapon *", "argument.entity.notfound.entity"},
		{"score * kills matches 1", "argument.scoreHolder.empty"}, {"score Alice kills = * kills", "argument.scoreHolder.empty"}, {"score @e[type=pig,limit=1] kills matches 1", "argument.entity.notfound.entity"},
		{"score Alice nothing matches 1", "arguments.objective.notFound(nothing)"}, {"score Nobody kills = Nobody nothing", "arguments.objective.notFound(nothing)"},
		{"stopwatch test:none 1..", "commands.stopwatch.does_not_exist(test:none)"},
	}
	if _, tagged := g.data.Tags["minecraft:worldgen/biome"]; tagged {
		list = append(list, yes("biome 1 2 3 #is_overworld"), no("biome 1 2 3 #is_nether"))
	}
	if command.HasType(g.data, "slot_source") {
		list = append(list, count("slots block 4 2 3 container.*", chestSize), count("slots block 4 2 3 container.26", 1), count("slots block 4 2 3 container.27", 0),
			count("slots entity @a weapon.*", 4), count("slots entity @e weapon.offhand", 4), count("slots entity @e[type=cow] container.*", 0))
		fails = append(fails, failing{"slots block 1 2 3 container.*", "commands.item.source.not_a_container(1, 2, 3)"}, failing{"slots entity Nobody weapon", "argument.entity.notfound.entity"})
	}
	return list, fails
}

// conditionFiles has the predicate test:here, which asks for the block where question lets Alice stand.
var conditionFiles = map[string]string{"data/test/predicate/here.json": `{"condition":"location_check","predicate":{"block":{"blocks":"minecraft:oak_log"}}}`}

// askEverything runs every condition as Alice, with if and unless, at the end and in the middle of a line.
func askEverything(t *testing.T, g *game, c *Commands) {
	t.Helper()
	seen := spyOn(c)
	list, fails := question(t, g, c)
	alice := g.online[0].(*player)
	src := PlayerSource(alice, g.levels[0])
	alice.said()
	g.online[1].(*player).said()
	g.console = nil
	for _, h := range list {
		for _, unless := range []bool{false, true} {
			line, holds := "execute if "+h.line, h.found > 0
			if unless {
				line, holds = "execute unless "+h.line, !holds
			}
			want, result := "commands.execute.conditional.fail", 0
			switch {
			case holds && h.counts && !unless:
				want, result = fmt.Sprintf("commands.execute.conditional.pass_count(%d)", h.found), h.found
			case holds:
				want, result = "commands.execute.conditional.pass", 1
			case h.counts && unless:
				want = fmt.Sprintf("commands.execute.conditional.fail_count(%d)", h.found)
			}
			if n, ok := c.Run(src, line); n != result || ok != holds {
				t.Errorf("%s: %d %v, want %d %v", line, n, ok, result, holds)
			}
			same(t, line, alice.said(), want)
			_, ok := c.Run(src, line+" run spy 1")
			equal(t, line+" run", ok, true)
			equal(t, line+" lets the source through", len(seen.names()) == 1, holds)
			same(t, line+" run", alice.said())
		}
	}
	for _, f := range fails {
		for _, line := range []string{"execute if " + f.line, "execute unless " + f.line} {
			_, ok := c.Run(src, line)
			equal(t, line, ok, false)
			same(t, line, alice.said(), f.message)
			_, ok = c.Run(src, line+" run spy 1") // which ends without a word, as on the official server
			equal(t, line+" run", ok, true)
			same(t, line+" run", alice.said())
			equal(t, line+" lets the source through", len(seen.names()), 0)
		}
	}
	same(t, "others heard", append(g.online[1].(*player).said(), g.console...))
}

func TestConditions(t *testing.T) {
	g := gameWith(conditionFiles)
	askEverything(t, g, New(g.env()))
}

// Predicates know the weather of the level they are asked in, which is clear where nobody can tell.
func TestWeatherCondition(t *testing.T) {
	g := newGame()
	env := g.env()
	c := New(env)
	env.Raining, env.Thundering = nil, nil
	blind := New(env)
	holds := func(c *Commands, in, word string) bool {
		n, _ := c.Run(c.ConsoleSource(true), "execute in "+in+` if predicate {condition:"weather_check",type:"weather_check",`+word+`:true}`)
		return n == 1
	}
	for sky, name := range skies {
		g.sky = Sky(sky)
		equal(t, name+" is rain", holds(c, "overworld", "raining"), g.sky != Clear)
		equal(t, name+" is thunder", holds(c, "overworld", "thundering"), g.sky == Thunder)
		equal(t, name+" elsewhere", holds(c, "the_nether", "raining"), false)
		equal(t, name+" without the part", holds(blind, "overworld", "raining"), false)
	}
}

// A predicate is asked about the very place where the command runs, and distances are measured from there.
func TestPlaceConditions(t *testing.T) {
	g := newGame()
	c := New(g.env())
	pig := g.spawn(1, 0, 1.2, 2, 3)
	for _, e := range []*entity.Entity{g.spawn(0, 0, 1.2, 2, 3), g.spawn(2, 0, 1.2, 2, 3)} {
		pig.Riders, e.Vehicle = append(pig.Riders, e.ID), pig.ID
	}
	place := func(what string) string {
		return `{condition:"location_check",type:"location_check",predicate:{` + what + `}}`
	}
	being := func(what string) string {
		return `{condition:"entity_properties",type:"entity_properties",entity:"this",predicate:{` + what + `}}`
	}
	near, far := "distance:{absolute:{min:2.4,max:2.6}}", "distance:{absolute:{max:2.4}}"
	for _, x := range []struct {
		where, predicate string
		want             int
	}{
		{"in overworld", place(`dimension:"overworld"`), 1},
		{"in overworld", place(`dimension:"the_nether"`), 0},
		{"in the_nether", place(`dimension:"the_nether"`), 1},
		{"in the_nether", `{condition:"inverted",type:"inverted",term:` + place(`dimension:"the_nether"`) + `}`, 0},
		{"in overworld", place("smokey:false"), 1},
		{"in overworld", place("smokey:true"), 0},
		{"positioned 1.2 2 3", place("position:{x:{max:1.3}}"), 1},
		{"positioned 1.4 2 3", place("position:{x:{max:1.3}}"), 0},
		{"as @e[type=cow] positioned 3.7 2 3", being(near), 1},
		{"as @e[type=cow] positioned 3.7 2 3", being(far), 0},
		{"as @e[type=cow] positioned 1.2 2 6.0", being("distance:{z:3}"), 1},
		{"as @e[type=cow] positioned 1.2 2 6.0", being("vehicle:{distance:{z:3}}"), 1},
		{"as @e[type=pig] positioned 1.2 2 6.0", being(`passenger:{type:"zombie",distance:{z:3}}`), 1},
		{"as @e[type=pig] positioned 1.2 2 6.0", being(`passenger:{type:"zombie",distance:{z:0}}`), 0},
		{"as @e[type=pig] positioned 9 2 6", being("location:{position:{x:{max:1.3}}}"), 1},
		{"as @e[type=pig] in overworld", being(`location:{dimension:"overworld"}`), 1},
		{"as @e[type=pig] in the_nether", being(`location:{dimension:"the_nether"}`), 1},
		{"as @e[type=pig] in the_nether", being(`location:{dimension:"overworld"}`), 0},
		{"as @e[type=pig] in the_nether", being(`passenger:{location:{dimension:"the_nether"}}`), 1},
		{"as @e[type=cow] in the_nether", being(`vehicle:{location:{dimension:"the_nether"}}`), 1},
	} {
		line := "execute " + x.where + " if predicate " + x.predicate
		if n, _ := c.Run(c.ConsoleSource(true), line); n != x.want {
			t.Errorf("%s: %d, want %d, %q", line, n, x.want, g.console)
		}
	}
}

func TestConditionsOfEveryVersion(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, _ *Commands) {
		g.install(conditionFiles)
		c := New(g.env())
		askEverything(t, g, c)
		equal(t, "slots", c.root.Child("execute").Child("if").Child("slots") != nil, slices.Contains([]string{"26.3", "26.4.1"}, g.data.Version.Name))
		for _, name := range c.fileNames("predicate", ".json") {
			line := "execute if predicate " + string(name) + " run spy 1"
			if _, err := command.Parse(c.root, line, anyone(command.Owner)); err != nil {
				t.Errorf("%s: %v", line, err)
			}
		}
	})
}

// Conditions filter sources one by one. The words all, nobody, ask and return are those of newStepped.
func TestConditionsInLines(t *testing.T) {
	s := newStepped()
	s.c.addConditions(s.c.root.Child("x"))
	for _, x := range []struct {
		line    string
		result  int
		ok      bool
		console string
		told    string
		ran     string
	}{
		{"x if entity @a unless entity Nobody if dimension overworld run spy 5", 5, true, "", "", "Server"},
		{"x if entity @a if entity Nobody run spy 5", 0, true, "", "", ""},
		{"x if entity @a if entity Nobody", 0, true, "", "", ""},
		{"x if entity Nobody if entity @a", 0, true, "", "", ""},
		{"x all if entity @s[name=Bob] run spy 5", 5, true, "", "", "Bob"},
		{"x all unless entity @s[name=Bob] run spy 5", 5, true, "", "", "Alice"},
		{"x all if entity @s all if entity @s[name=Alice] run spy 5", 10, true, "", "", "Alice Alice"},
		{"x ask if entity @a", 2, true, "commands.execute.conditional.pass_count(2)", "Server true 2", ""},
		{"x ask unless entity @a", 0, false, "commands.execute.conditional.fail_count(2)", "Server false 0", ""},
		{"x ask if entity Nobody run spy 5", 0, true, "", "", ""},
		{"x ask nobody if entity @a", 0, true, "", "", ""},
		{"x all ask if entity @s[name=Bob]", 1, true, "commands.execute.conditional.pass_count(1)", "Alice false 0, Bob true 1", ""},
		{"x all ask if entity @a", 4, true, "commands.execute.conditional.pass_count(2) commands.execute.conditional.pass_count(2)", "Alice true 2, Bob true 2", ""},
		{"x if block 100 0 0 air run spy 5", 0, true, "", "", ""},
		{"x if block 100 0 0 air", 0, false, "argument.pos.unloaded", "", ""},
		{"x all ask unless block 100 0 0 air", 0, true, "", "Alice false 0, Bob false 0", ""},
		{"x all ask unless block 100 0 0 air run spy 5", 0, true, "", "", ""},
		{"x if entity @a ask run spy fail", 0, true, "", "Server false 0", "Server"},
		{"x return all if entity @s[name=Alice]", 1, true, "commands.execute.conditional.pass_count(1)", "", ""},
	} {
		result, ok := s.run(x.line)
		if result != x.result || ok != x.ok {
			t.Errorf("%s: %d %v, want %d %v", x.line, result, ok, x.result, x.ok)
		}
		equal(t, x.line, strings.Join(s.console, " "), x.console)
		equal(t, x.line+" told", strings.Join(s.told, ", "), x.told)
		equal(t, x.line+" ran for", strings.Join(s.names(), " "), x.ran)
	}
	s.disk["bad:command_storage"] = errBroken
	s.run("x all if data storage bad:a x run spy 5")
	same(t, "a file that cannot be read", s.console, "Command /x all if data storage bad:a x run spy 5 failed: broken", "command.failed")
}

// A function is only asked in the middle of a line.
func TestFunctionCondition(t *testing.T) {
	g := newGame()
	c := New(g.env())
	for _, word := range []string{"if", "unless"} {
		g.console = nil
		if _, ok := c.Run(c.ConsoleSource(false), "execute "+word+" function test:none"); ok || !strings.HasPrefix(g.console[0], "command.unknown.command") {
			t.Errorf("%s function at the end: %v %q", word, ok, g.console)
		}
		g.says(t, c, "execute "+word+" function test:none run seed")
	}
}

// plot is a world of blocks and their data in a map, to compare with.
type plot map[geom.BlockPos][2]string

// compare returns how many blocks of two boxes count, or false when they differ.
func (p plot) compare(low, high, to geom.BlockPos, masked bool) (int, bool) {
	n := 0
	for at, a := range p {
		if at.X < low.X || at.X > high.X || at.Y < low.Y || at.Y > high.Y || at.Z < low.Z || at.Z > high.Z || masked && a[0] == "air" {
			continue
		}
		if b, inside := p[geom.BlockPos{X: at.X - low.X + to.X, Y: at.Y - low.Y + to.Y, Z: at.Z - low.Z + to.Z}]; !inside || a != b {
			return 0, false
		}
		n++
	}
	return n, true
}

// Boxes of a world that nearly repeats itself are the same when a map says so, also where they overlap or leave the world.
func TestSameBlocks(t *testing.T) {
	g := newGame()
	c := New(g.env())
	src := c.ConsoleSource(true)
	random := rand.New(rand.NewPCG(1, 2))
	p, blocks := plot{}, [][2]string{{"air", ""}, {"air", ""}, {"stone", ""}, {"oak_log", ""}, {"chest", `{Lock:"a"}`}, {"chest", `{Lock:"b"}`}}
	for x := range int32(24) {
		for y := int32(250); y < 256; y++ {
			for z := range int32(4) {
				at, b := geom.BlockPos{X: x, Y: y, Z: z}, blocks[random.IntN(len(blocks))]
				if x >= 3 && random.IntN(40) > 0 {
					b = p[geom.BlockPos{X: x - 3, Y: y, Z: z}]
				}
				if p[at] = b; b[0] != "air" {
					c.Run(src, fmt.Sprintf("setblock %d %d %d %s%s", x, y, z, b[0], b[1]))
				}
			}
		}
	}
	equalBoxes := 0
	for range 3000 {
		low := geom.BlockPos{X: random.Int32N(12), Y: 250 + random.Int32N(6), Z: random.Int32N(4)}
		high := geom.BlockPos{X: low.X + random.Int32N(6), Y: min(low.Y+random.Int32N(3), 255), Z: min(low.Z+random.Int32N(3), 3)}
		to := geom.BlockPos{X: (low.X + 3*random.Int32N(4)) % 15, Y: low.Y, Z: low.Z}
		if random.IntN(4) == 0 {
			to.Y = 250 + random.Int32N(6)
		}
		a, b := low, high
		if random.IntN(2) == 0 { // any two corners will do
			a.X, b.X, a.Z, b.Z = b.X, a.X, b.Z, a.Z
		}
		for _, how := range []string{"all", "masked"} {
			line := fmt.Sprintf("execute if blocks %d %d %d %d %d %d %d %d %d %s", a.X, a.Y, a.Z, b.X, b.Y, b.Z, to.X, to.Y, to.Z, how)
			n, ok := c.Run(src, line)
			want, same := p.compare(low, high, to, how == "masked")
			if n != want || ok != same {
				t.Fatalf("%s: %d %v, want %d %v", line, n, ok, want, same)
			}
			if same {
				equalBoxes++
			}
		}
	}
	if equalBoxes < 1000 || equalBoxes > 5000 {
		t.Errorf("%d of 6000 boxes are the same, which tests little", equalBoxes)
	}
	g.says(t, c, "execute if blocks 28 0 0 29 1 1 28 5 0 masked", "commands.execute.conditional.pass_count(0)")
	g.says(t, c, "execute unless blocks 28 0 0 29 1 1 28 5 0 masked", "commands.execute.conditional.fail_count(0)")
	g.says(t, c, "execute if blocks 0 0 0 31 31 31 0 100 0 all", "commands.execute.conditional.pass_count(32768)")
	for _, at := range []geom.ChunkPos{{X: 3}, {X: 2, Z: 1}, {X: 3, Z: 1}} { // {2, 0} is not there
		if err := g.levels[0].Blocks.(*world.World).Add(g.levels[0].Dim.NewColumn(at)); err != nil {
			t.Fatal(err)
		}
	}
	g.says(t, c, "execute if blocks 20 0 0 50 0 0 20 0 16 all", "argument.pos.unloaded")
	g.says(t, c, "execute if blocks 20 0 16 50 0 16 20 0 0 all", "argument.pos.unloaded")
	g.says(t, c, "execute if blocks 20 0 16 50 0 16 20 0 17 all", "commands.execute.conditional.pass_count(31)")
}

// Comparing takes from what one line may do, and more so when the blocks have a lot of data.
func TestWorkOfBlocks(t *testing.T) {
	for _, x := range []struct {
		name, word, box string
		effort          int
		passed          int // of 10 conditions
		little          int // effort that is not enough for one
	}{
		{"a full box", "if", "0 0 0 31 31 31 0 0 0 all", 3*(mostCompared/16+1) + 100, 3, 2048},
		{"one block", "if", "0 50 0 0 50 0 0 50 0 all", 100, 10, 0},
		{"a block with much data", "if", "0 50 1 0 50 1 0 50 1 all", 6*(1<<16/128) + 100, 3, 1},
		{"much data and little", "unless", "0 50 1 0 50 1 0 50 2 all", 3*(1<<16/128) + 100, 3, 1},
		{"little data and much", "unless", "0 50 2 0 50 2 0 50 1 all", 3*(1<<16/128) + 100, 3, 1},
	} {
		g := newGame()
		c := New(g.env())
		src := c.ConsoleSource(true)
		c.Run(src, "setblock 0 50 1 chest")
		c.Run(src, "setblock 0 50 2 chest")
		blockEntity(g.levels[0], geom.BlockPos{Y: 50, Z: 1}).Extra.Put("x", make([]byte, 1<<16))
		execute, passed := c.root.Child("execute"), 0
		execute.Then(command.Word("passed").Via(execute, c.turn(func(*Source, *command.Context) error { passed++; return nil })))
		end := c.begin(src)
		c.effort = x.effort
		g.console = nil
		_, ok := c.Run(src, "execute "+strings.Repeat(x.word+" blocks "+x.box+" passed ", 10)+"run seed")
		c.left, c.effort = 10, x.little
		_, void := c.Run(src, "execute unless blocks "+x.box)
		end()
		equal(t, x.name+" without any work left is no failure", void, true)
		equal(t, x.name+" works", ok, true)
		equal(t, x.name, passed, x.passed)
		equal(t, x.name+" says", len(g.console), 2)
	}
}

// A long list in a block or an item and another one to look for are too much together, which is no answer.
func TestWorkOfLists(t *testing.T) {
	g := newGame()
	c := New(g.env())
	g.join("Alice", 0, 0, 0, 4)
	list := func(entry string) string { return "{l:[" + strings.Repeat(entry+",", 5000) + "]}" }
	c.Run(c.ConsoleSource(true), "setblock 1 2 3 chest"+list("{}"))
	c.Run(c.ConsoleSource(true), "give Alice stone[custom_data="+list("{}")+"]")
	for _, line := range []string{"if block 1 2 3 chest" + list("{x:1}"), "unless items entity Alice weapon *[custom_data~" + list("{x:1}") + "]"} {
		g.console = nil
		_, ok := c.Run(c.ConsoleSource(false), "execute "+line)
		if !ok || len(g.console) != 1 || !strings.HasPrefix(g.console[0], "A command was stopped") {
			t.Errorf("%.20s: %v %q", line, ok, g.console)
		}
	}
}

// Only the conditions that need a part are gone without it.
func TestConditionParts(t *testing.T) {
	words := func(env Env, below ...string) string {
		n := New(env).root.Child("execute").Child("unless")
		for _, word := range below {
			n = n.Child(word)
		}
		var names []string
		for _, child := range n.Children {
			names = append(names, child.Name)
		}
		slices.Sort(names)
		return strings.Join(names, " ")
	}
	all := strings.Fields("biome block blocks data dimension entity function items loaded predicate score slots stopwatch")
	for _, x := range []struct {
		name    string
		without func(*Env)
		gone    string
	}{
		{"nothing", func(*Env) {}, ""}, {"Blocks", func(e *Env) { e.Blocks = nil }, "block blocks"}, {"Loot", func(e *Env) { e.Loot = nil }, "predicate"},
		{"Scoreboard", func(e *Env) { e.Scoreboard = nil }, "score"},
		{"BlockData", func(e *Env) { e.BlockData = nil }, ""}, {"Slots", func(e *Env) { e.Slots = nil }, ""}, {"BlockData and Slots", func(e *Env) { e.BlockData, e.Slots = nil, nil }, "items slots"},
		{"all parts", func(e *Env) { e.Parts, e.Scoreboard = Parts{}, nil }, "items predicate score slots"},
	} {
		env := newGame().env()
		x.without(&env)
		want := slices.DeleteFunc(slices.Clone(all), func(s string) bool { return slices.Contains(strings.Fields(x.gone), s) })
		equal(t, "without "+x.name, words(env), strings.Join(want, " "))
	}
	for _, word := range []string{"items", "slots"} {
		env := newGame().env()
		equal(t, word, words(env, word), "block entity")
		env.BlockData = nil
		equal(t, word+" without BlockData", words(env, word), "entity")
		env = newGame().env()
		env.Slots = nil
		equal(t, word+" without Slots", words(env, word), "block")
	}
	env := newGame().env()
	env.Blocks, env.Saved = nil, nil
	equal(t, "data without Blocks and Saved", words(env, "data"), "entity")
	env = newGame().env()
	delete(env.Data.Reg, "minecraft:command_argument_type")
	equal(t, "an older version", words(env), strings.Replace(strings.Join(all, " "), "slots ", "", 1))
}

// Without Active a loaded chunk is enough, a stopwatch needs no list of names, and there may be no world at all.
func TestConditionsWithLess(t *testing.T) {
	g := newGame()
	env := g.env()
	env.Active, env.Stopwatches, env.Subject = nil, nil, nil
	g.asleep[geom.ChunkPos{}] = true
	c := New(env)
	g.says(t, c, "execute if loaded 1 2 3", "commands.execute.conditional.pass")
	g.says(t, c, "execute if stopwatch test:watch 1..", "commands.execute.conditional.pass")
	same(t, "stopwatches", c.Complete("execute if stopwatch "))
	env.Levels = func() []*tick.Level { return nil }
	c = New(env)
	for line, want := range map[string]string{
		"if loaded 1 2 3": "commands.execute.conditional.fail", "unless block 1 2 3 stone": "argument.pos.unloaded", "unless blocks 1 2 3 1 2 3 1 2 3 all": "argument.pos.unloaded", "if dimension overworld": "argument.dimension.invalid(minecraft:overworld)",
		"if biome 1 2 3 plains": "argument.pos.unloaded", "if entity @e": "commands.execute.conditional.fail", "if items block 1 2 3 container.* *": "argument.pos.unloaded",
		`if predicate {condition:"location_check",type:"location_check",predicate:{block:{blocks:"air"}}}`: "commands.execute.conditional.fail",
	} {
		g.says(t, c, "execute "+line, want)
	}
}

func TestConditionCompletion(t *testing.T) {
	g := gameWith(conditionFiles)
	c := New(g.env())
	g.join("Alice", 0, 0, 0, 4)
	g.disk["test:command_storage"] = compound(`{contents:{a:{x:1}}}`)
	c.Run(c.ConsoleSource(true), "execute if data storage test:a x")
	for line, want := range map[string]string{
		"unl": "unless", "if ": "biome block blocks data dimension entity function items loaded predicate score slots stopwatch", "if entity @a unl": "unless", "if entity @a if bl": "block blocks", "if entity @a ru": "run",
		"if biome ~ ~ ~ pl": "minecraft:plains", "unless block ~ ~ ~ oak": "minecraft:oak_log", "if block ~ ~ ~ #lo": "#minecraft:logs", "if blocks ~ ~ ~ ~ ~ ~ ~ ~ ~ ": "all masked",
		"if data ": "block entity storage", "if data storage ": "test:a", "if dimension ": "minecraft:overworld minecraft:the_nether", "if entity Al": "Alice",
		"if items entity Alice weapon.": "weapon.* weapon.mainhand weapon.offhand", "if items block ~ ~ ~ contents di": "minecraft:diamond_sword minecraft:dirt", "if slots entity Alice sad": "saddle",
		"if predicate ": "test:here", "if score Al": "Alice", "if score Alice ": "health kills", "if score Alice kills ": "< <= = > >= matches", "if score Alice kills >": ">=", "if score Alice kills = Alice h": "health",
		"unless stopwatch ": "test:watch",
	} {
		var got []string
		for _, s := range c.Complete("execute " + line) {
			got = append(got, s[strings.LastIndex(s, " ")+1:])
		}
		equal(t, line, strings.Join(got, " "), want)
	}

	tree := c.Tree(anyone(command.Owner), false)
	node := func(path string) *out.CommandNode {
		i := child(tree, "execute")
		for _, word := range strings.Fields(path) {
			below := tree.Nodes[i].Children
			i = below[slices.IndexFunc(below, func(n int32) bool { return tree.Nodes[n].Name == word })]
		}
		return &tree.Nodes[i]
	}
	for path, asks := range map[string]bool{
		"if biome pos biome": false, "if data storage source": true, "if dimension dimension": false, "if entity entities": false, "if function name": true, "if items entity source slots": true,
		"if predicate predicate": true, "if score target": true, "if score target targetObjective": false, "if score target targetObjective < source": true,
		"unless score target targetObjective >= source sourceObjective": false, "unless stopwatch id": true,
	} {
		equal(t, path+" asks the server", node(path).AskServer, asks)
	}
	for path, want := range map[string][2]bool{
		"if entity entities": {true, true}, "unless blocks start end destination masked": {true, true}, "if function name": {false, true}, "if score target targetObjective": {false, false},
	} {
		n := node(path)
		equal(t, path+" can end a line and goes on", [2]bool{n.Executable, n.Redirect == child(tree, "execute")}, want)
	}
}
