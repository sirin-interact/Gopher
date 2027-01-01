package cmds

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// said is a line of the console with what the official servers answer and return.
type said struct {
	line, says  string
	result      int
	fails       bool
	from, until int32 // protocols, 0 for all
}

func (x said) fits(protocol int32) bool {
	return x.from <= protocol && (x.until == 0 || protocol < x.until)
}

func answers(t *testing.T, g *game, c *Commands, list []said) {
	t.Helper()
	src := c.ConsoleSource(true)
	for _, x := range list {
		if !x.fits(g.data.Version.Protocol) {
			continue
		}
		g.console = nil
		n, ok := c.Run(src, x.line)
		if got := strings.Join(g.console, " / "); got != x.says || n != x.result || ok == x.fails {
			t.Errorf("%s\n got %q %d %v\nwant %q %d %v", x.line, got, n, ok, x.says, x.result, !x.fails)
		}
	}
}

// staged is g with screens for boss bars.
func (g *game) staged(c *Commands) *Commands {
	env := c.env
	env.Bars, env.Display, env.Repaint = nil, screen{g}, func(_ *tick.Level, at geom.ChunkPos) { g.note("repaint %v", at) }
	return New(env)
}

func TestResultsOfBossBars(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		c = g.staged(c)
		g.join("Probe", 0, 0, 0, 0)
		answers(t, g, c, []said{
			{line: `bossbar add a:x "Q"`, says: "Created custom bossbar [Q]", result: 1},
			{line: `bossbar add a:y "R"`, says: "Created custom bossbar [R]", result: 2},
			{line: "bossbar remove a:y", says: "Removed custom bossbar [R]", result: 1},
			{line: "bossbar get a:x value", says: "Custom bossbar [Q] has a value of 0"},
			{line: "bossbar get a:x max", says: "Custom bossbar [Q] has a maximum of 100", result: 100},
			{line: "bossbar get a:x visible", says: "Custom bossbar [Q] is currently shown", result: 1, until: changedRecipes},
			{line: "bossbar get a:x visible", says: "Custom bossbar [Q] is currently visible", result: 1, from: changedRecipes},
			{line: "bossbar get a:x players", says: "Custom bossbar [Q] has no players currently online"},
			{line: "bossbar set a:x value 7", says: "Custom bossbar [Q] has changed value to 7", result: 7},
			{line: "bossbar set a:x max 9", says: "Custom bossbar [Q] has changed maximum to 9", result: 9},
			{line: "bossbar set a:x players @a", says: "Custom bossbar [Q] now has 1 player(s): Probe", result: 1},
			{line: "bossbar get a:x players", says: "Custom bossbar [Q] has 1 player(s) currently online: Probe", result: 1},
			{line: "bossbar set a:x color red", says: "Custom bossbar [Q] has changed color"},
			{line: "bossbar set a:x style notched_6", says: "Custom bossbar [Q] has changed style"},
			{line: "bossbar set a:x visible false", says: "Custom bossbar [Q] is now hidden"},
			{line: "bossbar get a:x visible", says: "Custom bossbar [Q] is currently hidden"},
			{line: `bossbar set a:x name {"text":"Q"}`, says: "Nothing changed. That's already the name of this bossbar", fails: true},
			{line: `bossbar set a:x name "S"`, says: "Custom bossbar [S] has been renamed"},
		})
	})
}

// Results that are stored in a bar are kept as they are, whatever clients see then.
func TestBarsKeepAnyNumber(t *testing.T) {
	g, c := stageGame()
	g.data.Version.Protocol = protocol26_4
	g.join("Alice", 0, 0, 0, 4)
	g.setScore("n", "kills", 0)
	c.Run(c.ConsoleSource(true), `bossbar add a:b "Q"`)
	c.Run(c.ConsoleSource(true), "bossbar set a:b players @a")
	g.done = nil
	for _, x := range []struct {
		field  string
		number int32
		shown  string
	}{
		{"value", -5, ""}, {"max", -5, "1"}, {"max", -10, "0.5"}, {"max", 100, "0"}, {"max", 0, ""}, {"value", 3, "1"}, {"value", 4, ""}, {"max", 4, ""}, {"value", 0, "0"}, {"max", 0, ""},
	} {
		g.setScore("n", "kills", x.number)
		c.Run(c.ConsoleSource(true), "execute store result bossbar a:b "+x.field+" run scoreboard players get n kills")
		var want []string
		if x.shown != "" {
			want = []string{"Alice: boss 2 Q " + x.shown + " 6 0"}
		}
		if !slices.Equal(g.done, want) {
			t.Errorf("%s %d shows %q, want %q", x.field, x.number, g.done, want)
		}
		g.done = nil
		equal(t, x.field, g.result(c, "bossbar get a:b "+x.field), int(x.number))
	}
	c.Run(c.ConsoleSource(true), "execute store result bossbar a:b max run scoreboard players remove n kills 7")
	again := newBossBar("a:b")
	again.read(c.barNamed("a:b").save())
	equal(t, "maximum after a restart", again.max, -7)
}

func TestResultsOfTeams(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		g.join("Bob", 0, 0, 0, 0)
		answers(t, g, c, []said{
			{line: "team add red", says: "Created team [red]", result: 1},
			{line: "team modify red prefix P", says: "Team prefix set to P", result: 1},
			{line: "team modify red prefix P", says: "Team prefix set to P", result: 1},
			{line: "team modify red suffix S", says: "Team suffix set to S", result: 1},
			{line: `team modify red displayName {"text":"red"}`, says: "Nothing changed. That team already has that name", fails: true},
			{line: "team join red x", says: "Added x to team [red]", result: 1},
			{line: "team join red x", says: "Added x to team [red]", result: 1},
			{line: "team leave x", says: "Removed x from any team", result: 1},
			{line: "team leave x", says: "Removed x from any team", result: 1, until: changedRecipes},
			{line: "team leave x", says: "Removed 0 members from any team", from: changedRecipes},
			{line: "team join red Bob", says: "Added Bob to team [red]", result: 1},
			{line: "scoreboard players set y kills 1", says: "Set [kills] for y to 1", result: 1},
			{line: "scoreboard players set z kills 1", says: "Set [kills] for z to 1", result: 1},
			{line: "scoreboard players set Bob kills 1", says: "Set [kills] for Bob to 1", result: 1},
			{line: "team leave *", says: "Removed 3 members from any team", result: 3, until: changedRecipes},
			{line: "team leave *", says: "Removed Bob from any team", result: 1, from: changedRecipes},
			{line: "team leave *", says: "Removed 3 members from any team", result: 3, until: changedRecipes},
			{line: "team leave *", says: "Removed 0 members from any team", from: changedRecipes},
		})
	})
}

func TestResultsOfScoresAndTags(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		cow := g.data.ID("minecraft:entity_type", "minecraft:cow")
		g.spawn(cow, 0, 5, 0, 5)
		only := "@e[type=cow,limit=1,sort=nearest,x=5,y=0,z=5]"
		answers(t, g, c, []said{
			{line: "scoreboard players set a kills 7", says: "Set [kills] for a to 7", result: 7},
			{line: "scoreboard players set a kills 7", says: "Set [kills] for a to 7", result: 7},
			{line: "scoreboard players set a kills 0", says: "Set [kills] for a to 0", until: changedRecipes},
			{line: "scoreboard players set a kills 0", says: "Set [kills] for 0 entities to 0", from: changedRecipes},
			{line: "scoreboard players add a kills 0", says: "Added 0 to [kills] for a (now 0)"},
			{line: "tag @e[type=cow] list", says: "Cow has no tags", until: changedRecipes},
			{line: "tag @e[type=cow] list", says: "There are no tags on the 0 entities", from: changedRecipes},
		})
		g.spawn(cow, 0, 9, 0, 9)
		answers(t, g, c, []said{
			{line: "tag @e[type=cow] list", says: "There are no tags on the 2 entities", until: changedRecipes},
			{line: "tag @e[type=cow] list", says: "There are no tags on the 0 entities", from: changedRecipes},
			{line: "tag " + only + " add t", says: "Added tag 't' to Cow", result: 1},
			{line: "tag @e[type=cow] add t", says: "Added tag 't' to 2 entities", result: 1, until: changedRecipes},
			{line: "tag @e[type=cow] add t", says: "Added tag 't' to Cow", result: 1, from: changedRecipes},
			{line: "tag @e[type=cow] add t", says: "Target either already has the tag or has too many tags", fails: true},
			{line: "tag " + only + " remove t", says: "Removed tag 't' from Cow", result: 1},
			{line: "tag @e[type=cow] remove t", says: "Removed tag 't' from 2 entities", result: 1, until: changedRecipes},
			{line: "tag @e[type=cow] remove t", says: "Removed tag 't' from Cow", result: 1, from: changedRecipes},
			{line: "tag " + only + " add t", says: "Added tag 't' to Cow", result: 1},
			{line: "tag @e[type=cow] list", says: "The 2 entities have 1 total tags: t", result: 1, until: changedRecipes},
			{line: "tag @e[type=cow] list", says: "Cow has 1 tag(s): t", result: 1, from: changedRecipes},
		})
		g.spawn(g.data.ID("minecraft:entity_type", "minecraft:pig"), 0, 9, 0, 5).Tags = []string{"d", "t"}
		answers(t, g, c, []said{
			{line: "tag @e list", says: "The 3 entities have 2 total tags: d, t", result: 2, until: changedRecipes},
			{line: "tag @e list", says: "The 2 entities have 2 total tag(s): d, t", result: 2, from: changedRecipes},
		})
	})
}

// some gives and clears effects of beings with one name only.
type some struct {
	*game
	tag string
}

func (v some) AddEffect(e *entity.Entity, _ Effect) bool { return slices.Contains(e.Tags, v.tag) }
func (v some) RemoveEffect(e *entity.Entity, _ registry.ID) bool {
	return slices.Contains(e.Tags, v.tag)
}
func (v some) ClearEffects(e *entity.Entity) bool { return slices.Contains(e.Tags, v.tag) }

func TestAnswersAboutEffects(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		env := c.env
		env.Vitals = some{g, "t"}
		c = New(env)
		cow := g.data.ID("minecraft:entity_type", "minecraft:cow")
		g.spawn(cow, 0, 5, 0, 5).Tags = []string{"t"}
		g.spawn(cow, 0, 9, 0, 9)
		answers(t, g, c, []said{
			{line: "effect give @e[type=cow] slowness", says: "Applied effect Slowness to 2 targets", result: 1, until: changedRecipes},
			{line: "effect give @e[type=cow] slowness", says: "Applied effect Slowness to Cow", result: 1, from: changedRecipes, until: protocol26_4},
			{line: "effect give @e[type=cow] slowness", says: "Applied 1 effect(s) to Cow", result: 1, from: protocol26_4},
			{line: "effect clear @e[type=cow] slowness", says: "Removed effect Slowness from 2 targets", result: 1, until: changedRecipes},
			{line: "effect clear @e[type=cow] slowness", says: "Removed effect Slowness from Cow", result: 1, from: changedRecipes, until: protocol26_4},
			{line: "effect clear @e[type=cow] slowness", says: "Removed 1 effect(s) from Cow", result: 1, from: protocol26_4},
			{line: "effect clear @e[type=cow]", says: "Removed every effect from 2 targets", result: 1, until: changedRecipes},
			{line: "effect clear @e[type=cow]", says: "Removed every effect from Cow", result: 1, from: changedRecipes},
		})
	})
}

// Before 26.3 some lines were done although they did nothing but complain.
func TestComplaints(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		g.join("Probe", 0, 0, 0, 0)
		const step, stopped, sprint = "Unable to step the game - the game must be frozen first", "No tick step in progress", "No tick sprint in progress"
		const many = "Can't give more than 6400 of [Stick]"
		answers(t, g, c, []said{
			{line: "tick step stop", says: stopped, until: changedRecipes}, {line: "tick step stop", says: stopped, fails: true, from: changedRecipes},
			{line: "tick step 3", says: step, result: 1, until: changedRecipes}, {line: "tick step 3", says: step, fails: true, from: changedRecipes},
			{line: "tick sprint stop", says: sprint, until: changedRecipes}, {line: "tick sprint stop", says: sprint, fails: true, from: changedRecipes},
			{line: "give Probe stick 6401", says: many, until: changedRecipes}, {line: "give Probe stick 6401", says: many, fails: true, from: changedRecipes},
			{line: "difficulty hard", says: "The difficulty has been set to Hard"},
			{line: "difficulty hard", says: "The difficulty did not change; it is already set to hard", fails: true, until: changedAdvancements},
			{line: "difficulty hard", says: "The difficulty did not change; it is already set to Hard", fails: true, from: changedAdvancements},
		})
	})
}

func TestNoForcedChunks(t *testing.T) {
	g := newGame()
	c := New(g.env())
	if n, ok := c.Run(c.ConsoleSource(true), "forceload query"); n != 0 || !ok || !slices.Equal(g.console, []string{"commands.forceload.added.none(minecraft:overworld)"}) {
		t.Errorf("%d %v %q", n, ok, g.console)
	}
}

// Every one of many sources may be told such a complaint, so it has to count.
func TestComplaintsAreWork(t *testing.T) {
	g := newGame()
	g.data.Version.Protocol = changedRecipes - 1
	c := New(g.env())
	for _, line := range []string{"forceload query", "tick step stop"} {
		src := c.ConsoleSource(true)
		end := c.begin(src)
		if _, ok := c.Run(src, line); !ok || c.effort >= usualEffort {
			t.Errorf("%s takes %d effort, %v, says %q", line, usualEffort-c.effort, ok, g.console)
		}
		end()
	}
}

func TestResultsOfClones(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		c.Run(c.ConsoleSource(true), "setblock 8 1 8 stone")
		const none = "No blocks were cloned"
		answers(t, g, c, []said{
			{line: "clone 8 1 8 9 1 8 8 9 8", says: "Successfully cloned 2 block(s)", result: 2}, {line: "clone 8 1 8 9 1 8 8 9 8", says: "Successfully cloned 2 block(s)", result: 2},
			{line: "clone 8 1 8 9 1 8 8 9 8 masked", says: "Successfully cloned 1 block(s)", result: 1}, {line: "clone 8 1 8 9 1 8 8 9 8 filtered stone", says: "Successfully cloned 1 block(s)", result: 1},
			{line: "clone 8 1 8 9 1 8 8 9 8 filtered dirt", says: none, fails: true}, {line: "clone 8 5 8 9 5 8 8 6 8", says: "Successfully cloned 2 block(s)", result: 2},
			{line: "clone 8 5 8 9 5 8 8 6 8 masked", says: none, fails: true}, {line: "clone 8 1 8 8 1 8 8 1 8 replace force", says: "Successfully cloned 1 block(s)", result: 1},
		})
		c.Run(c.ConsoleSource(true), "setblock 3 1 3 barrier")
		c.Run(c.ConsoleSource(true), "setblock 4 1 3 stone")
		is := func(at, block string) said {
			return said{line: "execute if block " + at + " " + block, says: "Test passed", result: 1}
		}
		answers(t, g, c, []said{
			{line: "clone 3 1 3 3 1 3 3 5 3", says: none, fails: true}, is("3 5 3", "barrier"), {line: "clone 3 1 3 3 1 3 3 5 3", says: none, fails: true},
			{line: "clone 3 1 3 4 1 3 3 7 3", says: "Successfully cloned 1 block(s)", result: 1}, is("3 7 3", "barrier"), is("4 7 3", "stone"),
			{line: "clone 3 1 3 4 1 3 3 9 3 filtered barrier", says: none, fails: true}, is("3 9 3", "barrier"), is("4 9 3", "air"),
			{line: "clone 3 1 3 3 1 3 3 11 3 masked", says: none, fails: true}, is("3 11 3", "barrier"),
			{line: "clone 3 1 3 3 1 3 3 13 3 strict", says: none, fails: true}, is("3 13 3", "barrier"),
			{line: "clone 3 1 3 3 1 3 3 15 3 replace move", says: none, fails: true}, is("3 15 3", "barrier"), is("3 1 3", "air"),
		})
		top := strconv.Itoa(int(g.levels[0].Dim.MinY + 16*g.levels[0].Dim.Sections - 1))
		c.Run(c.ConsoleSource(true), "setblock 4 2 3 stone")
		answers(t, g, c, []said{ // what would lie above the world is not placed and does not count
			{line: "clone 4 1 3 4 2 3 6 " + top + " 3", says: "Successfully cloned 1 block(s)", result: 1}, is("6 "+top+" 3", "stone"),
			{line: "clone 4 0 3 4 2 3 7 " + top + " 3 filtered stone move", says: none, fails: true}, is("4 1 3", "air"), is("4 2 3", "air"),
		})
	})
}

type places struct {
	editor
	list *[]registry.State
}

func (p places) Clone(l *tick.Level, at geom.BlockPos, s registry.State) bool {
	return p.Place(l, at, command.Block{State: s}, false)
}

func (p places) Place(l *tick.Level, at geom.BlockPos, b command.Block, strict bool) bool {
	*p.list = append(*p.list, b.State)
	return p.editor.Place(l, at, b, strict)
}

// The copy of a block entity takes the place of the same block, it does not only change what that knows.
func TestClonesAreNew(t *testing.T) {
	g := newGame()
	env, list := g.env(), []registry.State(nil)
	env.Blocks = places{editor{g}, &list}
	c := New(env)
	for _, line := range []string{"setblock 1 1 1 chest", "setblock 2 1 1 stone"} {
		c.Run(c.ConsoleSource(true), line)
	}
	chest, stone := list[0], list[1]
	list = nil
	if c.Run(c.ConsoleSource(true), "clone 1 1 1 2 1 1 1 5 1"); len(list) != 5 || list[0] != c.air() || list[1] != c.air() || !slices.Contains(list[2:4], chest) || !slices.Contains(list[2:4], stone) || list[4] != chest {
		t.Errorf("clone places %v, not %v and %v on empty places", list, chest, stone)
	}
	list = nil
	if c.Run(c.ConsoleSource(true), "clone 1 1 1 2 1 1 1 7 1 strict"); !slices.Equal(list, []registry.State{c.air(), chest, stone}) {
		t.Errorf("clone strict places %v, not air, %v and %v", list, chest, stone)
	}
}

// Measured: a copy begins with full blocks, and rails find a hold before the block that holds them is there. Blocks with data come twice.
func TestCopiesBeginWithFullBlocks(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, _ *Commands) {
		env, list := g.env(), []registry.State(nil)
		env.Blocks = places{editor{g}, &list}
		c := New(env)
		for _, line := range []string{"1 1 1 powered_rail", "2 1 1 oak_slab[type=top]", "1 1 2 barrel", "2 1 2 stone", "1 1 3 honey_block", "2 1 3 soul_sand", "2 1 4 glass", "1 1 4 barrier"} {
			c.Run(c.ConsoleSource(true), "setblock "+line)
		}
		rail, slab, barrel, stone, honey, sand, glass, solid := list[0], list[1], list[2], list[3], list[4], list[5], list[6], list[7]
		list = nil
		c.Run(c.ConsoleSource(true), "clone 1 1 1 2 1 4 1 5 1")
		if want := []registry.State{solid, solid, solid, solid, solid, solid, solid, solid, solid, stone, sand, glass, barrel, rail, honey, slab, barrel}; !slices.Equal(list, want) {
			t.Errorf("clone places %v, want %v", list, want)
		}
	})
}

// loose is a world in which what /clone puts down falls at once.
type loose struct {
	editor
	last *command.Block
}

func (w loose) Clone(l *tick.Level, at geom.BlockPos, s registry.State) bool {
	w.editor.Clone(l, at, s)
	l.Blocks.Set(at, 0)
	return true
}

func (w loose) Place(l *tick.Level, at geom.BlockPos, b command.Block, strict bool) bool {
	*w.last = b
	return w.editor.Place(l, at, b, strict)
}

// Measured: a sign or banner that falls from its copy stands there again, but blank.
func TestFallenCopiesAreBlank(t *testing.T) {
	g := newGame()
	env, last := g.env(), command.Block{}
	env.Blocks = loose{editor{g}, &last}
	c := New(env)
	c.Run(c.ConsoleSource(true), "setblock 1 1 1 chest")
	chest := last.State
	for line, blank := range map[string]bool{"clone 1 1 1 1 1 1 1 5 1": true, "clone 1 1 1 1 1 1 1 7 1 strict": false} {
		if c.Run(c.ConsoleSource(true), line); last.State != chest || (last.Data == nil) != blank {
			t.Errorf("%s ends with %v", line, last)
		}
	}
}

func TestOnlyStrictClonesAreStrict(t *testing.T) {
	g := newGame()
	c := New(g.env())
	c.Run(c.ConsoleSource(true), "setblock 1 1 1 stone")
	for line, want := range map[string]bool{"clone 1 1 1 1 1 1 1 5 1": false, "clone 1 1 1 1 1 1 1 7 1 strict": true} {
		g.done = nil
		if c.Run(c.ConsoleSource(true), line); slices.Contains(g.done, "clone") == want || slices.Contains(g.done, "notify 1 5 1") == want {
			t.Errorf("%s: %v", line, g.done)
		}
	}
}

func TestClonesOverMissingLand(t *testing.T) {
	g := newGame()
	c := New(g.env())
	if err := g.levels[0].Blocks.(*world.World).Add(g.levels[0].Dim.NewColumn(geom.ChunkPos{X: 3})); err != nil { // {2, 0} is not there
		t.Fatal(err)
	}
	c.Run(c.ConsoleSource(true), "fill 0 1 0 17 1 0 stone")
	for _, line := range []string{"clone 0 1 0 17 1 0 31 1 0", "clone 0 1 0 17 1 0 31 1 0 replace move", "clone 31 1 0 48 1 0 0 1 0"} {
		g.says(t, c, line, "argument.pos.unloaded")
	}
	for _, still := range []string{"0 1 0 stone", "17 1 0 stone", "31 1 0 air", "48 1 0 air"} {
		g.says(t, c, "execute if block "+still, "commands.execute.conditional.pass")
	}
}

func TestMembersAreListedInOrder(t *testing.T) {
	g := newGame()
	c := New(g.env())
	c.Run(c.ConsoleSource(true), "team add red")
	for _, name := range strings.Fields("b é a z _x M 9 B 10") {
		c.Run(c.ConsoleSource(true), "team join red "+name)
	}
	g.says(t, c, "team list red", "commands.team.list.members.success(chat.square_brackets(red), 9, 10, 9, B, M, _x, a, b, z, é)")
}

func TestResultsOfWeather(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		answers(t, g, c, []said{
			{line: "weather clear", says: "Set the weather to clear", result: -1}, {line: "weather rain", says: "Set the weather to rain", result: -1},
			{line: "weather clear 5", says: "Set the weather to clear", result: 5}, {line: "weather rain 6s", says: "Set the weather to rain", result: 120},
		})
	})
}

func TestResultsOfStopwatches(t *testing.T) {
	g := newGame()
	c := New(g.env())
	for scale, want := range map[string]int{"": 2, " 0": 0, " 0.5": 1, " -0.3": 0, " -1": -2, " 1000000000000": 1<<31 - 1, " -1000000000000": -1 << 31} {
		c.watches().began["a:b"] = time.Now().Add(-2050 * time.Millisecond)
		equal(t, "stopwatch query a:b"+scale, g.result(c, "stopwatch query a:b"+scale), want)
	}
}

func TestResultsOfBiomes(t *testing.T) {
	const cells, blocks = protocol26_4, protocol26_4 // since 26.4 every block has its own
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		c = g.staged(c)
		plains := g.data.ID("minecraft:worldgen/biome", "minecraft:plains")
		for x := range int32(32) {
			for z := range int32(32) {
				for y := range int32(64) {
					g.levels[0].Blocks.Column(geom.ChunkPos{X: x >> 4, Z: z >> 4}).SetBiome(x, y, z, plains)
				}
			}
		}
		g.rules["minecraft:max_block_modifications"] = 32768
		set := func(n, from, to string) string {
			return n + " biome entry/entries set between " + from + " and " + to
		}
		const none = "No biome entries were changed"
		one := set("1", "8, 4, 8", "8, 4, 8")
		answers(t, g, c, []said{
			{line: "fillbiome 8 4 8 8 4 8 desert", says: one, result: 1},
			{line: "fillbiome 8 4 8 8 4 8 desert", says: one, result: 1, until: changedRecipes},
			{line: "fillbiome 8 4 8 8 4 8 desert", says: none, fails: true, from: changedRecipes},
			{line: "fillbiome 8 4 8 9 5 9 desert", says: one, result: 1, until: changedRecipes},
			{line: "fillbiome 8 4 8 9 5 9 desert", says: none, fails: true, from: changedRecipes, until: cells},
			{line: "fillbiome 8 4 8 9 5 9 desert", says: set("7", "8, 4, 8", "9, 5, 9"), result: 7, from: blocks},
			{line: "fillbiome 13 9 13 10 6 10 forest", says: set("8", "8, 4, 8", "12, 8, 12"), result: 8, until: cells},
			{line: "fillbiome 13 9 13 10 6 10 forest", says: set("64", "10, 6, 10", "13, 9, 13"), result: 64, from: blocks},
			{line: "fillbiome 13 9 13 10 6 10 desert replace plains", says: set("0", "8, 4, 8", "12, 8, 12"), until: changedRecipes},
			{line: "fillbiome 13 9 13 10 6 10 desert replace plains", says: none, fails: true, from: changedRecipes},
			{line: "fillbiome 13 9 13 10 6 10 desert replace #is_forest", says: set("8", "8, 4, 8", "12, 8, 12"), result: 8, until: cells},
			{line: "fillbiome 13 9 13 10 6 10 desert replace #is_forest", says: set("64", "10, 6, 10", "13, 9, 13"), result: 64, from: blocks},
			{line: "fillbiome 0 0 0 31 31 31 taiga", says: set("512", "0, 0, 0", "28, 28, 28"), result: 512, until: cells},
			{line: "fillbiome 0 0 0 31 31 31 taiga", says: set("32768", "0, 0, 0", "31, 31, 31"), result: 32768, from: blocks},
			{line: "fillbiome 0 256 0 0 256 0 taiga", says: "That position is out of this world!", fails: true},
			{line: "fillbiome 0 0 0 32 0 0 taiga", says: "That position is not loaded", fails: true},
		})
		g.rules["minecraft:max_block_modifications"] = 1
		tooMany := "Too many blocks in the specified volume (maximum 1, but specified "
		answers(t, g, c, []said{
			{line: "fillbiome 8 4 8 9 4 8 savanna", says: one, result: 1, until: cells},
			{line: "fillbiome 8 4 8 9 4 8 savanna", says: tooMany + "2)", fails: true, from: blocks},
			{line: "fillbiome 8 4 8 23 4 8 savanna", says: tooMany + "13)", fails: true, until: cells},
			{line: "fillbiome 8 4 8 23 4 8 savanna", says: tooMany + "16)", fails: true, from: blocks},
		})
		g.rules["minecraft:max_block_modifications"], g.done = 100, nil
		c.Run(c.ConsoleSource(true), "fillbiome 15 60 0 16 60 0 desert")
		g.did(t, "repaint {0 0}", "repaint {1 0}")
		beside := g.levels[0].Blocks.Column(geom.ChunkPos{}).Biome(14, 60, 0) == plains
		equal(t, "the block beside is as it was", beside, g.data.BiomeSize == 4096)
	})
}

func TestFlatPlacesInFrontOfTheSource(t *testing.T) {
	const flat = protocol26_4
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		mixed := func(line string) string {
			and := "and"
			if g.data.Version.Protocol < changedRecipes {
				and = "&"
			}
			return "Cannot mix world " + and + " local coordinates (everything must either use ^ or not) / " + line + "<--[HERE]"
		}
		answers(t, g, c, []said{
			{line: "execute positioned 0 0 0 rotated 30 60 run worldborder center ^ ^10", says: mixed("...er center ^ ^10"), fails: true, until: flat},
			{line: "execute positioned 0 0 0 rotated 30 60 run worldborder center ^ ^10", says: "Set the center of the world border to -4.50, 9.16", from: flat},
			{line: "execute positioned 0 0 0 rotated 30 40 run worldborder center ^1 ^2", says: "Set the center of the world border to 0.37, 2.73", from: flat},
			{line: "execute positioned 0 0 0 rotated 30 -90 run worldborder center ^1 ^2", says: "Nothing changed. The world border is already centered there", fails: true, from: flat},
			{line: "execute positioned 7 8 9 rotated -135 60 run worldborder center ^ ^10.5", says: "Set the center of the world border to 14.92, 2.08", from: flat},
			{line: "execute positioned 7 8 9 rotated -135 60 anchored eyes run worldborder center ^-3 ^", says: "Set the center of the world border to 9.62, 11.62", from: flat},
			{line: "worldborder center ^-3 0", says: mixed("...er center ^-3 0"), fails: true, until: flat},
			{line: "worldborder center 0 ^", says: mixed("... center 0 ^"), fails: true},
			{line: "worldborder center ^", says: "Incomplete (expected 2 coordinates) / ...er center ^<--[HERE]", fails: true, from: flat},
			{line: "execute positioned 0 0 0 rotated 30 60 run forceload add ^ ^40", says: mixed("...eload add ^ ^40"), fails: true, until: flat},
			{line: "execute positioned 0 0 0 rotated 30 60 run forceload add ^ ^40", says: "Marked chunk [-2, 2] in minecraft:overworld to be force loaded", result: 1, from: flat},
		})
	})
}

func TestVersionOfTheGame(t *testing.T) {
	g := newGame()
	c := New(g.env())
	old := []string{"commands.version.header", "commands.version.id(26.4.1)", "commands.version.name(26.4.1)", "commands.version.data(5141)", "commands.version.protocol(779, 0x30b)"}
	g.says(t, c, "minecraft:version", old...)
	at := time.Local
	defer func() { time.Local = at }()
	time.Local = time.FixedZone("KST", 9*60*60)
	files := g.data.Files
	g.data.Files = func(path string) ([]byte, bool) {
		if path == "version.json" {
			return []byte(`{"series_id":"main","build_time":"2026-12-07T14:34:37+00:00","pack_version":{"resource_major":104,"resource_minor":0,"data_major":129,"data_minor":3},"stable":true}`), true
		}
		return files(path)
	}
	g.says(t, c, "minecraft:version", append(slices.Insert(old, 4, "commands.version.series(main)"), "commands.version.build_time(Mon Dec 07 23:34:37 KST 2026)",
		"commands.version.pack.resource(104.0)", "commands.version.pack.data(129.3)", "commands.version.stable.yes")...)
}

func TestDatesOfTheVersion(t *testing.T) {
	at := time.Unix(1797518077, 0)
	for _, x := range []struct {
		zone    string
		seconds int
		want    string
	}{
		{"CET", 3600, "Thu Dec 17 15:34:37 CET 2026"}, {"-03", -3 * 3600, "Thu Dec 17 11:34:37 GMT-03:00 2026"}, {"+0545", 5*3600 + 45*60, "Thu Dec 17 20:19:37 GMT+05:45 2026"},
	} {
		equal(t, x.zone, dateOf(at.In(time.FixedZone(x.zone, x.seconds))), x.want)
	}
}

// single has the same modifiers on one attribute only.
type single struct {
	*fitness
	of registry.ID
}

func (h single) Attributes(e *entity.Entity) Attributes {
	if h.fitness.Attributes(e) == nil {
		return nil
	}
	return h
}

func (h single) Modifiers(id registry.ID) []out.Modifier {
	if id == h.of {
		return h.mods
	}
	return nil
}

func TestSuggestedModifiers(t *testing.T) {
	g, c := stageGame()
	env := c.env
	env.Beings = single{&fitness{game: g, mods: []out.Modifier{{Key: "lab:x"}, {Key: "other:lab"}, {Key: "minecraft:abc"}}}, 0}
	c = New(env)
	alice := g.join("Alice", 0, 0, 0, 4)
	src := PlayerSource(alice, g.levels[0])
	for line, want := range map[string]string{
		"attribute Alice max_health modifier remove ":                       "lab:x minecraft:abc other:lab",
		"attribute Alice max_health modifier value get ":                    "lab:x minecraft:abc other:lab",
		"minecraft:attribute @s max_health modifier remove l":               "lab:x other:lab",
		"attribute Alice max_health modifier remove a":                      "minecraft:abc",
		"attribute Alice max_health modifier remove lab:":                   "lab:x",
		"attribute Alice max_health modifier add ":                          "",
		"attribute Alice armor modifier remove ":                            "",
		"attribute @e[type=cow,limit=1] max_health modifier remove ":        "",
		"execute as Alice run attribute Alice max_health modifier remove o": "",
	} {
		_, found := c.Suggest(src, line)
		names := make([]string, len(found))
		for i, s := range found {
			names[i] = s.Text
		}
		slices.Sort(names)
		equal(t, line, strings.Join(names, " "), want)
	}
}

func TestLargeAttributes(t *testing.T) {
	g, c := stageGame()
	g.join("Alice", 0, 0, 0, 4)
	equal(t, "large", g.result(c, "attribute Alice max_health get 1000000000000"), 1<<31-1)
	equal(t, "far below zero", g.result(c, "attribute Alice max_health get -1000000000000"), -1<<31)
}
