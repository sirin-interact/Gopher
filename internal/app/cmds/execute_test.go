package cmds

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// executeLines are part of everyLine, which is cut at every ; and line break. They end with a line break.
const executeLines = `execute; execute run; execute run seed; execute nonsense; execute as Alice; execute as @a run seed; execute as Alice at @s run seed; execute as Bob run tp Alice ~ ~ ~; execute as @a run kill Nobody x
execute align xz run seed; execute align xx run seed; execute anchored eyes run seed; execute anchored nose run seed; execute facing 1 2 3 run seed; execute facing 1 2 run seed; execute facing entity Alice eyes run seed
execute in the_nether run seed; execute in nowhere run seed; execute on nonsense run seed; execute positioned 1 2 3 run seed; execute positioned as Alice run seed; execute positioned over world_surface run seed
execute positioned over nonsense run seed; execute positioned 999 0 0 positioned over ocean_floor run seed; execute rotated 1 2 run seed; execute rotated 1 run seed; execute rotated as Alice run seed
execute summon pig run seed; execute summon player run seed; execute positioned 30000001 0 0 summon pig run seed; execute store result score Alice kills run seed; execute store result score Alice nonsense run seed
execute store success score Alice health run seed; execute store result score @e[type=ghast] kills run seed; execute store result bossbar test:bar max run seed; execute store result bossbar test:none value run seed
execute store result block 5 5 5 a int 1 run seed; execute store result block 999 5 5 a int 1 run seed; execute store result entity Alice a int 1 run seed; execute store result entity Nobody a int 1 run seed
execute store result storage test:x a byte 0.5 run seed; execute store success storage test:x a[ int 1 run seed; execute store result storage test:x a int run seed
`

// everywhere runs f in the small world and in every version there is a pack of.
func everywhere(t *testing.T, f func(*testing.T, *game, *Commands)) {
	t.Run("small", func(t *testing.T) {
		g := newGame()
		f(t, g, New(g.env()))
	})
	t.Run("versions", func(t *testing.T) { eachVersion(t, f) })
}

func (g *game) kind(name string) registry.ID {
	return g.data.Reg["minecraft:entity_type"].ByKey[key.MC(name)]
}

// stand is who runs a line and where.
type stand struct {
	who   entity.ID // 0 for the console
	level int
	pos   geom.Vec3
	rot   geom.Rot
}

func (s *spy) stands() []stand {
	var list []stand
	for i := range s.ran {
		at := stand{level: int(s.ran[i].Level.Index), pos: s.ran[i].Pos, rot: s.ran[i].Rot}
		if s.ran[i].Body != nil {
			at.who = s.ran[i].Body.ID
		}
		list = append(list, at)
	}
	s.ran = nil
	return list
}

func TestExecute(t *testing.T) {
	everywhere(t, func(t *testing.T, g *game, c *Commands) {
		seen := spyOn(c)
		alice, bob := g.join("Alice", 1.5, 2.5, -3.5, 4), g.join("Bob", 10, 60, 10, 0)
		cow := g.spawn(g.kind("cow"), 1, 3, 4, 5)
		alice.body.Body.Rot, bob.body.Body.Rot, cow.Body.Rot = geom.Rot{Yaw: 10, Pitch: 20}, geom.Rot{Yaw: 90}, geom.Rot{Yaw: -30, Pitch: 5}
		g.levels[0].Blocks.Set(geom.BlockPos{X: 4, Y: 70, Z: 6}, 1)
		eye := float64(g.data.Entities[alice.body.Type].Eye)
		vec := func(x, y, z float64) geom.Vec3 { return geom.Vec3{X: x, Y: y, Z: z} }
		start := stand{alice.body.ID, 0, vec(1.5, 2.5, -3.5), geom.Rot{Yaw: 10, Pitch: 20}}
		at := func(change func(*stand)) []stand { s := start; change(&s); return []stand{s} }
		cowID, bobID := cow.ID, bob.body.ID

		for line, want := range map[string][]stand{
			"run spy 1": {start}, "run execute run spy 1": {start}, "run minecraft:execute run spy 1": {start},
			"as Bob run spy 1":                                         at(func(s *stand) { s.who = bobID }),
			"as @a run spy 1":                                          {start, at(func(s *stand) { s.who = bobID })[0]},
			"as Nobody run spy 1":                                      nil,
			"as @e[type=cow] run spy 1":                                at(func(s *stand) { s.who = cowID }),
			"at Bob run spy 1":                                         {{start.who, 0, vec(10, 60, 10), geom.Rot{Yaw: 90}}},
			"at @e[type=cow] run spy 1":                                {{start.who, 1, vec(3, 4, 5), geom.Rot{Yaw: -30, Pitch: 5}}},
			"as @e[type=cow] at @s run spy 1":                          {{cowID, 1, vec(3, 4, 5), geom.Rot{Yaw: -30, Pitch: 5}}},
			"as Bob at @s as Alice run spy 1":                          {{start.who, 0, vec(10, 60, 10), geom.Rot{Yaw: 90}}},
			"align xyz run spy 1":                                      at(func(s *stand) { s.pos = vec(1, 2, -4) }),
			"align y run spy 1":                                        at(func(s *stand) { s.pos.Y = 2 }),
			"align zx run spy 1":                                       at(func(s *stand) { s.pos = vec(1, 2.5, -4) }),
			"positioned 7 8 9.25 run spy 1":                            at(func(s *stand) { s.pos = vec(7.5, 8, 9.25) }),
			"positioned ~1 ~ ~-1 run spy 1":                            at(func(s *stand) { s.pos = vec(2.5, 2.5, -4.5) }),
			"positioned as Bob run spy 1":                              at(func(s *stand) { s.pos = vec(10, 60, 10) }),
			"positioned as @a run spy 1":                               {start, at(func(s *stand) { s.pos = vec(10, 60, 10) })[0]},
			"rotated 50 ~-5 run spy 1":                                 at(func(s *stand) { s.rot = geom.Rot{Yaw: 50, Pitch: 15} }),
			"rotated as Bob run spy 1":                                 at(func(s *stand) { s.rot = geom.Rot{Yaw: 90} }),
			"facing ~ ~5 ~ run spy 1":                                  at(func(s *stand) { s.rot = geom.Rot{Yaw: -90, Pitch: -90} }),
			"facing ~5 ~ ~ run spy 1":                                  at(func(s *stand) { s.rot = geom.Rot{Yaw: -90} }),
			"facing ~ ~ ~5 run spy 1":                                  at(func(s *stand) { s.rot = geom.Rot{} }),
			"facing entity Nobody feet run spy 1":                      nil,
			"positioned 10.0 55 10.0 facing entity Bob feet run spy 1": at(func(s *stand) { s.pos, s.rot = vec(10, 55, 10), geom.Rot{Yaw: -90, Pitch: -90} }),
			"positioned 5.0 60 10.0 facing entity Bob eyes run spy 1":  at(func(s *stand) { s.pos, s.rot = vec(5, 60, 10), lookAt(vec(0, 0, 0), vec(5, eye, 0)) }),
			"positioned 5.0 60 10.0 anchored eyes facing entity Bob eyes run spy 1":            at(func(s *stand) { s.pos, s.rot = vec(5, 60, 10), geom.Rot{Yaw: -90} }),
			"positioned 5.0 60 10.0 anchored eyes facing entity Bob feet run spy 1":            at(func(s *stand) { s.pos, s.rot = vec(5, 60, 10), lookAt(vec(0, eye, 0), vec(5, 0, 0)) }),
			"positioned 5.0 60 10.0 anchored eyes anchored feet facing 10.0 60 10.0 run spy 1": at(func(s *stand) { s.pos, s.rot = vec(5, 60, 10), geom.Rot{Yaw: -90} }),
			"in the_nether run spy 1":                                          at(func(s *stand) { s.level, s.pos = 1, vec(1.5/8, 2.5, -3.5/8) }),
			"in the_nether in the_nether run spy 1":                            at(func(s *stand) { s.level, s.pos = 1, vec(1.5/8, 2.5, -3.5/8) }),
			"in the_nether in minecraft:overworld run spy 1":                   {start},
			"in overworld run spy 1":                                           {start},
			"at @e[type=cow] in overworld run spy 1":                           {{start.who, 0, vec(24, 4, 40), geom.Rot{Yaw: -30, Pitch: 5}}},
			"positioned 4.25 0 6.75 positioned over motion_blocking run spy 1": at(func(s *stand) { s.pos = vec(4.25, 71, 6.75) }),
			"positioned 5.25 9 6.75 positioned over ocean_floor run spy 1":     at(func(s *stand) { s.pos = vec(5.25, 0, 6.75) }),
			"rotated 0 0 positioned ^ ^ ^2 run spy 1":                          at(func(s *stand) { s.pos, s.rot = vec(1.5, 2.5, -1.5), geom.Rot{} }),
		} {
			if _, ok := c.Run(PlayerSource(alice, g.levels[0]), "execute "+line); !ok {
				t.Errorf("%s fails: %q", line, alice.said())
			}
			if got := seen.stands(); !slices.Equal(got, want) {
				t.Errorf("%s\n got %v\nwant %v", line, got, want)
			}
		}
	})
}

func TestHeightmapNames(t *testing.T) {
	want := map[string]uint8{"world_surface": world.WorldSurface, "ocean_floor": world.OceanFloor, "motion_blocking": world.MotionBlocking, "motion_blocking_no_leaves": world.MotionBlockingNoLeaves}
	for i, name := range command.HeightmapNames {
		equal(t, name, heightmaps[i], want[name])
	}
}

// Every height map counts other blocks.
func TestPositionedOver(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		seen := spyOn(c)
		for x, name := range []key.Key{"minecraft:short_grass", "minecraft:water", "minecraft:oak_leaves"} {
			for y, block := range []key.Key{"minecraft:stone", name} {
				i := slices.IndexFunc(g.data.Blocks, func(b registry.Block) bool { return b.Key == block })
				g.levels[0].Blocks.Set(geom.BlockPos{X: int32(x), Y: int32(y)}, g.data.Blocks[i].Default)
			}
		}
		for name, want := range map[string][3]float64{"world_surface": {2, 2, 2}, "ocean_floor": {1, 1, 2}, "motion_blocking": {1, 2, 2}, "motion_blocking_no_leaves": {1, 2, 1}} {
			for x := range 3 {
				c.Run(c.ConsoleSource(true), fmt.Sprintf("execute positioned %d.5 9 0.5 positioned over %s run spy 1", x, name))
				equal(t, fmt.Sprint(name, " at ", x), seen.stands()[0].pos, geom.Vec3{X: float64(x) + 0.5, Y: want[x], Z: 0.5})
			}
		}
	})
}

// Directions start at the eyes only until something else sets the place.
func TestAnchor(t *testing.T) {
	everywhere(t, func(t *testing.T, g *game, c *Commands) {
		seen := spyOn(c)
		alice := g.join("Alice", 0, 10, 0, 4)
		cow := g.spawn(g.kind("cow"), 0, 0, 20, 0)
		eyes := func(e *entity.Entity) float64 { return float64(g.data.Entities[e.Type].Eye) }
		for line, want := range map[string]float64{
			"positioned ^ ^ ^": 10, "anchored feet positioned ^ ^ ^": 10, "anchored eyes positioned ~ ~ ~": 10,
			"anchored eyes positioned ^ ^ ^": 10 + eyes(alice.body), "anchored eyes positioned ^ ^ ^ positioned ^ ^ ^": 10 + eyes(alice.body),
			"anchored eyes as @e[type=cow] positioned ^ ^ ^": 10 + eyes(cow), "as @e[type=cow] at @s anchored eyes positioned ^ ^ ^": 20 + eyes(cow),
			"anchored eyes positioned as @e[type=cow] positioned ^ ^ ^": 20 + eyes(alice.body),
			"anchored eyes align y positioned ^ ^ ^":                    10 + eyes(alice.body),
			"anchored eyes in the_nether positioned ^ ^ ^":              10 + eyes(alice.body),
		} {
			c.Run(PlayerSource(alice, g.levels[0]), "execute "+line+" run spy 1")
			if s := seen.stands(); len(s) != 1 || s[0].pos.Y != want {
				t.Errorf("%s leads to %v, want %v", line, s, want)
			}
		}
		c.Run(c.ConsoleSource(true), "execute positioned 1 2 3 anchored eyes positioned ^ ^ ^ run spy 1")
		equal(t, "the console has no eyes", seen.stands()[0].pos.Y, 2)
	})
}

func TestExecuteFails(t *testing.T) {
	g := newGame()
	c := New(g.env())
	seen := spyOn(c)
	g.join("Alice", 1, 2, 3, 4)
	for line, want := range map[string]string{
		"in nowhere run spy 1": "argument.dimension.invalid(minecraft:nowhere)",
		"positioned 32 0 0 positioned over world_surface run spy 1":                               "argument.pos.unloaded",
		"positioned " + strings.Repeat("9", 400) + " 0 0 positioned over world_surface run spy 1": "argument.pos.unloaded",
		"summon player run spy 1":                                      "entity.not_summonable(minecraft:player)",
		"positioned 30000000 0 0 summon cow run spy 1":                 "commands.summon.invalidPosition",
		"positioned -1 0 0 store result block ~ ~ ~ a int 1 run spy 1": "argument.pos.unloaded",
		"store result block 1 2 3 a int 1 run spy 1":                   "commands.data.block.invalid",
		"store result entity Bob a int 1 run spy 1":                    "argument.entity.notfound.entity",
		"store result bossbar test:none max run spy 1":                 "commands.bossbar.unknown(test:none)",
		"store result score Alice none run spy 1":                      "arguments.objective.notFound(none)",
		"store result score * kills run spy 1":                         "argument.scoreHolder.empty",
		"store result score @e[type=cow] kills run spy 1":              "argument.entity.notfound.entity",
	} {
		g.says(t, c, "execute "+line, want)
		// Of many sources nobody hears about it.
		g.says(t, c, "execute as @a "+line)
	}
	equal(t, "commands that ran", len(seen.ran), 0)
	// The game finds out about a score of its own only after the command, which ends the line.
	g.join("Bob", 1, 2, 3, 4)
	g.says(t, c, "execute as @a store result score @s health run spy 1", "command.failed")
	g.says(t, c, "execute store result storage a:b v int 1 store result score Alice health run spy 7", "command.failed")
	equal(t, "commands that ran", len(seen.ran), 2)
	equal(t, "what an earlier store has", stored(t, c, "a:b"), "{v:7}")
}

// Whoever runs a line, what it may do and who hears about it depend on who typed it.
func TestExecuteRights(t *testing.T) {
	g := newGame()
	c := New(g.env())
	alice, bob := g.join("Alice", 0, 0, 0, 0), g.join("Bob", 0, 0, 0, 4)
	run := func(line string) bool {
		_, ok := c.Run(PlayerSource(alice, g.levels[0]), line)
		return ok
	}
	if run("execute run list") {
		t.Error("a player without rights used execute")
	}
	perms, err := ParsePermissions(map[string]any{"x": map[string]any{"default": true, "children": map[string]any{"minecraft.command.execute": true, "minecraft.command.list": true}}})
	if err != nil {
		t.Fatal(err)
	}
	alice.perms = perms
	alice.said()
	for _, line := range []string{"execute run stop", "execute as Bob run stop", "execute as Bob at @s run minecraft:stop", "execute as Bob run execute run stop"} {
		if run(line) {
			t.Errorf("%s ran", line)
		}
	}
	g.did(t)
	alice.said()
	if !run("execute as Bob run list") {
		t.Error("list does not run")
	}
	same(t, "the answer", alice.said(), "commands.list.players(2, 20, Alice, Bob)")
	same(t, "what Bob hears", bob.said())
}

func TestRelations(t *testing.T) {
	g := newGame()
	c := New(g.env())
	seen := spyOn(c)
	var ring []*entity.Entity
	for i := range 3 {
		ring = append(ring, g.spawn(0, 0, float64(i), 0, 0))
	}
	for i, e := range ring { // each rides the next one
		e.Vehicle, e.Riders = ring[(i+1)%3].ID, []entity.ID{ring[(i+2)%3].ID}
	}
	pig, dead := g.spawn(1, 1, 0, 0, 0), g.spawn(1, 0, 0, 0, 0)
	dead.Removed = entity.Killed
	pig.Riders = []entity.ID{ring[0].ID, 99}
	for _, name := range []string{"attacker", "controller", "leasher", "origin", "owner", "target"} {
		g.related[relation{ring[0].ID, name}] = []*entity.Entity{dead, pig}
	}
	runner := func(line string) string {
		c.Run(c.ConsoleSource(true), "execute "+line+" run spy 1")
		var ids []string
		for _, s := range seen.stands() {
			ids = append(ids, fmt.Sprint(s.who))
			equal(t, line+" keeps the place", s.pos, geom.Vec3{X: 8, Y: 64, Z: 8})
		}
		return strings.Join(ids, " ")
	}
	first := "as @e[type=cow,limit=1] "
	equal(t, "vehicle", runner(first+"on vehicle"), "2")
	equal(t, "three vehicles in a ring", runner(first+strings.Repeat("on vehicle ", 299)+"on vehicle"), "1")
	equal(t, "passengers", runner("as @e[type=cow] on passengers"), "3 1 2")
	equal(t, "vehicle seen from another world", runner("as @e[type=cow] in the_nether on vehicle in overworld positioned 8.0 64 8.0"), "2 3 1")
	equal(t, "somebody who rides in another world", runner("as @e[type=pig] on passengers"), "")
	equal(t, "nobody rides", runner("as @e[type=pig] on vehicle"), "")
	equal(t, "the console", runner("on vehicle")+runner("on owner"), "")
	for _, name := range []string{"attacker", "controller", "leasher", "origin", "owner", "target"} {
		equal(t, name, runner(first+"on "+name), "4")
		equal(t, name+" in the list of the server", g.related[relation{ring[0].ID, name}][0], dead)
		equal(t, name+" of nobody", runner("as @e[type=pig] on "+name), "")
	}
	g.says(t, c, "execute on owner run spy fail")
}

func TestExecuteSummon(t *testing.T) {
	everywhere(t, func(t *testing.T, g *game, c *Commands) {
		seen := spyOn(c)
		g.join("Alice", 0, 0, 0, 0)
		g.join("Bob", 0, 0, 0, 0)
		c.Run(c.ConsoleSource(true), "execute as @a in the_nether positioned 1.0 2 3.0 rotated 40 50 summon pig run spy 1")
		equal(t, "runners", len(seen.ran), 2)
		pigs := g.levels[1].Ents.(*store).all
		equal(t, "pigs", len(pigs), 2)
		for i, s := range seen.stands() {
			equal(t, "runner", s, stand{pigs[i].ID, 1, geom.Vec3{X: 1, Y: 2, Z: 3}, geom.Rot{Yaw: 40, Pitch: 50}})
			equal(t, "place", pigs[i].Body.Pos, s.pos)
			equal(t, "rotation", pigs[i].Body.Rot, geom.Rot{}) // like in the game it does not look where the command does
		}
	})
	g := newGame()
	c := New(g.env())
	g.join("Alice", 0, 0, 0, 0)
	g.join("Bob", 0, 0, 0, 0)
	for _, x := range []struct{ rule, pigs int }{{8, 2}, {4, 2}, {2, 2}, {1, 0}} {
		g.rules[sequenceRule] = int32(x.rule)
		before := len(g.levels[0].Ents.(*store).all)
		c.Run(c.ConsoleSource(true), "execute as @a summon pig run seed")
		equal(t, fmt.Sprintf("pigs of %d commands", x.rule), len(g.levels[0].Ents.(*store).all)-before, x.pigs)
	}
	g.rules[sequenceRule], g.failure = usualLimit, ErrPeaceful
	g.says(t, c, "execute summon zombie run seed", "commands.summon.failed.peaceful")
}

// Words that need a part are missing without it, the rest is there.
func TestExecuteParts(t *testing.T) {
	words := func(change func(*Env), path ...string) string {
		env := newGame().env()
		change(&env)
		n := New(env).root.Child("execute")
		for _, word := range path {
			n = n.Child(word)
		}
		var names []string
		for _, child := range n.Children {
			if child.Name != "if" && child.Name != "unless" {
				names = append(names, child.Name)
			}
		}
		slices.Sort(names)
		return strings.Join(names, " ")
	}
	all := func(*Env) {}
	none := func(e *Env) { e.Parts, e.Spawner, e.Scoreboard = Parts{}, nil, nil }
	equal(t, "words", words(all), "align anchored as at facing in on positioned rotated run store summon")
	equal(t, "words without parts", words(none), "align anchored as at facing in on positioned rotated run store")
	equal(t, "relations", words(all, "on"), "attacker controller leasher origin owner passengers target vehicle")
	equal(t, "relations without parts", words(none, "on"), "passengers vehicle")
	for _, what := range []string{"result", "success"} {
		equal(t, what, words(all, "store", what), "block bossbar entity score storage")
		equal(t, what+" without parts", words(none, "store", what), "")
		equal(t, what+" without scores and bars", words(func(e *Env) { e.Scoreboard, e.Bars = nil, nil }, "store", what), "block entity storage")
	}
}

func TestExecuteCompletion(t *testing.T) {
	g := newGame()
	c := New(g.env())
	g.join("Alice", 0, 0, 0, 0)
	for line, want := range map[string]string{
		"execute as @a at ":                             "@a @e @n @p @r @s Alice",
		"execute as @a at @s po":                        "positioned",
		"execute on ":                                   "attacker controller leasher origin owner passengers target vehicle",
		"execute in ":                                   "minecraft:overworld minecraft:the_nether",
		"execute positioned over ":                      "motion_blocking motion_blocking_no_leaves ocean_floor world_surface",
		"execute anchored ":                             "eyes feet",
		"execute summon z":                              "minecraft:zombie",
		"execute as @a run minecraft:exec":              "minecraft:execute",
		"execute as @a run gamemode cr":                 "creative",
		"execute store ":                                "result success",
		"execute store result score ":                   "@a @e @n @p @r @s Alice",
		"execute store result score @s ":                "health kills",
		"execute store result bossbar ":                 "test:bar",
		"execute store result bossbar test:bar ":        "max value",
		"execute store result storage a:b c ":           "byte double float int long short",
		"execute store result score @s kills store su":  "success",
		"execute store result storage a:b c int 1 as @": "@a @e @n @p @r @s",
	} {
		start, list := c.Suggest(c.ConsoleSource(true), line)
		var got []string
		for _, s := range list {
			got = append(got, s.Text)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %q, want %q", line, got, want)
		}
		equal(t, line, start, strings.LastIndex(line, " ")+1)
	}
}

// Clients ask for names only where the tree tells them to.
func TestExecuteTree(t *testing.T) {
	everywhere(t, func(t *testing.T, g *game, c *Commands) {
		tree := c.Tree(anyone(command.Owner), true)
		execute := child(tree, "execute")
		var asked []string
		var visit func(i int32, path string)
		visit = func(i int32, path string) {
			n := &tree.Nodes[i]
			if len(n.Children) == 0 && n.Name != "run" && n.Redirect != execute {
				t.Errorf("%s does not go on", path)
			}
			if n.AskServer {
				asked = append(asked, path)
			}
			for _, next := range n.Children {
				if name := tree.Nodes[next].Name; name != "if" && name != "unless" {
					visit(next, path+" "+name)
				}
			}
		}
		visit(execute, "")
		slices.Sort(asked)
		same(t, "asks", asked, " store result bossbar id", " store result score targets", " store result storage target",
			" store success bossbar id", " store success score targets", " store success storage target", " summon entity")
	})
}

// A dimension without a scale is as large as the overworld.
func TestScale(t *testing.T) {
	g := newGame()
	c := New(g.env())
	seen := spyOn(c)
	g.levels[0].Dim.Coord = 0
	c.Run(c.ConsoleSource(true), "execute in the_nether run spy 1")
	c.Run(c.ConsoleSource(true), "execute in the_nether in overworld run spy 1")
	stands := seen.stands()
	equal(t, "in the nether", stands[0].pos, geom.Vec3{X: 1, Y: 64, Z: 1})
	equal(t, "back", stands[1].pos, geom.Vec3{X: 8, Y: 64, Z: 8})
}

// Places that no world has lead nowhere, and never to a crash.
func TestExecuteFarAway(t *testing.T) {
	g := newGame()
	c := New(g.env())
	seen := spyOn(c)
	huge := strings.Repeat("9", 400)
	for _, line := range []string{"positioned " + huge + " ~ -" + huge, "positioned 1 2 3 positioned ^" + huge + " ^ ^" + huge, "rotated " + huge + " " + huge + " positioned ^1 ^1 ^1"} {
		c.Run(c.ConsoleSource(true), "execute "+line+" align xyz facing 1 2 3 in the_nether run spy 1")
		equal(t, line[:20], len(seen.ran), 1)
		s := seen.stands()[0]
		if p := s.rot.Pitch; p != p || math.Abs(float64(s.rot.Yaw)) > 180 {
			t.Errorf("%.20s: turned to %v", line, s.rot)
		}
		c.Run(c.ConsoleSource(true), "execute "+line+" run setblock ~ ~ ~ stone")
		c.Run(c.ConsoleSource(true), "execute "+line+" store result block ~ ~ ~ a int 1 run seed")
		c.Run(c.ConsoleSource(true), "execute "+line+" positioned over world_surface run seed")
	}
}
