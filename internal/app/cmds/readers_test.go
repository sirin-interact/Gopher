package cmds

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// aboutSomebody has lines whose answers name beings, objectives, teams or items. There are a cow, two pigs, Alice and Bob.
var aboutSomebody = []string{
	"scoreboard players set @e[type=cow] n 5", "scoreboard players set @e n 5", "scoreboard players set Fake n 0", "scoreboard players add @e[type=cow] n 1", "scoreboard players reset @e[type=cow]",
	"scoreboard players reset @e[type=cow] n", "scoreboard players enable @e t", "scoreboard players enable @e[type=cow] t", "scoreboard players enable Fake n", "scoreboard players get @e[type=cow,limit=1] n",
	"scoreboard players get Alice n", "scoreboard players get Fake n", "scoreboard players list Alice", "scoreboard players list @e[type=cow,limit=1]", "scoreboard players operation @e[type=cow] n += Alice n",
	"scoreboard players display name Alice n x", "scoreboard players display numberformat Alice n blank", "team join red Alice", "team join red @e", "team leave Alice", "team leave Fake",
	"tag @e[type=cow] add a", "tag @e[type=cow] remove a", "tag @e[type=cow] list", "tag @e add b", "tp @e[type=cow] 1 2 3", "tp @e[type=cow] Alice", "tp @e Alice", "rotate Alice 1 2", "damage Alice 1 magic by Bob",
	"ride Alice dismount", "ride Alice mount @e[type=cow,limit=1]", "attribute Alice max_health get", "attribute Alice max_health modifier remove a:b", "data get entity Alice", "data get entity Alice Nothing",
	"data merge entity @e[type=cow,limit=1] {CustomName:\"Eve\"}", "data merge entity Alice {a:1}", "effect give Alice speed", "effect clear @e[type=cow]", "effect clear Alice speed", "give Alice stone 2", "give Alice stone 9999",
	"clear Alice stone 0", "clear Alice stone", "enchant Alice sharpness", "item replace entity Alice hotbar.0 with stone 2", "item replace entity @a hotbar.0 with stone", "xp add Alice 3", "xp query Alice levels",
	"gamemode creative Alice", "spawnpoint Alice", "kill @e[type=cow]", "kill @e[type=pig]", "summon cow", "bossbar set a:b value 5",
}

// amongBeings is a game for these lines, where each is a function, alone and as what another function traces.
func amongBeings() (*game, *Commands, *archive) {
	g, c := stageGame()
	g.join("Alice", 0, 0, 0, 4)
	g.join("Bob", 5, 0, 0, 0)
	g.spawn(0, 0, 1, 2, 3)
	g.spawn(1, 0, 1, 2, 3)
	g.spawn(1, 0, 1, 2, 3)
	files := map[string]string{}
	for i, line := range aboutSomebody {
		files[fmt.Sprint("line", i)], files[fmt.Sprint("trace", i)] = "return run "+line, fmt.Sprint("debug function test:line", i)
	}
	level, a := command.Admin, &archive{}
	c.env.FunctionLevel, c.env.Profiler = &level, a
	c.addDebug()
	g.install(functionPack(files))
	clear(c.files)
	c.readFunctions()
	for _, line := range []string{
		"scoreboard objectives add n dummy", "scoreboard objectives add t trigger", "scoreboard players set Alice n 3", "team add red", `team modify red prefix "R "`, `bossbar add a:b "bar"`,
	} {
		c.Run(c.ConsoleSource(false), line)
	}
	g.console, g.done = nil, nil
	return g, c, a
}

// state is what the lines can change.
func (g *game) state(c *Commands) string {
	list := slices.Clone(g.done)
	for _, l := range g.levels {
		for _, e := range l.Ents.(*store).all {
			list = append(list, nbt.Format(c.savedEntity(e)))
		}
	}
	for _, o := range c.board().Objectives() {
		for _, name := range c.board().Owners() {
			if x := o.Score(name); x != nil {
				list = append(list, fmt.Sprint(o.Name, name, x.Value, x.Open, x.Shown != nil, x.Format != nil))
			}
		}
	}
	slices.Sort(list)
	return strings.Join(list, "\n")
}

// Texts are only made for readers. Whoever does read them finds the same, in the console, in a trace and in a trace that a
// function makes, and nothing else depends on it.
func TestReaders(t *testing.T) {
	for i, line := range aboutSomebody {
		run := func(line string) (g *game, result int, trace, state string) {
			g, c, a := amongBeings()
			result, _ = c.Run(c.ConsoleSource(false), line)
			return g, result, a.content, g.state(c)
		}
		typed, result, _, state := run(line)
		answer := strings.Join(typed.console, "|")
		if answer == "" || strings.Contains(answer, "unknown.command") || strings.Contains(answer, "(,") || strings.Contains(answer, ", ,") || strings.Contains(answer, ", )") {
			t.Fatalf("%s says %q", line, answer)
		}

		_, _, trace, _ := run(fmt.Sprint("debug function test:line", i))
		for _, said := range typed.console {
			if !strings.Contains(trace, "[M] "+said+"\n") {
				t.Errorf("the trace of %s is\n%s without %q", line, trace, said)
			}
		}

		_, _, inside, _ := run(fmt.Sprint("function test:trace", i))
		if failed := strings.Contains(trace, "[E] "); inside == "" || strings.Contains(inside, "[E] "+answer) != failed || strings.Contains(inside, "[M] ") {
			t.Errorf("the trace of %s in a function is\n%s and not about the failure %q", line, inside, answer)
		}

		mute, silent, _, changed := run(fmt.Sprint("function test:line", i))
		if len(mute.console) > 2 { // that the function runs, and what it returns
			t.Errorf("%s in a function says %q", line, mute.console)
		}
		equal(t, line+" results in", silent, result)
		equal(t, line+" changes", changed, state)
	}
}

// A function that is about many beings makes no text for each of them.
func TestFunctionsMakeNoTexts(t *testing.T) {
	for _, line := range []string{"scoreboard players add @e n 1", "scoreboard players operation @e n += @s n", "tag @e add a"} {
		cost := func(beings int) float64 {
			s, _ := withFunctions(map[string]string{"line": "execute as Alice run " + line})
			for range beings {
				s.spawn(0, 0, 1, 2, 3)
			}
			s.run("scoreboard objectives add n dummy")
			src := s.c.ConsoleSource(true)
			return testing.AllocsPerRun(20, func() { s.c.RunFunction(src, "test:line") })
		}
		if few, many := cost(100), cost(200); (many-few)/100 > 5 {
			t.Errorf("%s: %v allocations for 100 beings, %v for 200", line, few, many)
		}
	}
}
