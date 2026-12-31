package cmds

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestStoreNumbers(t *testing.T) {
	g := newGame()
	c := New(g.env())
	spyOn(c)
	huge := strings.Repeat("9", 400)
	for _, x := range []struct{ kind, scale, result, want string }{
		{"byte", "1", "127", "127b"}, {"byte", "1", "128", "-128b"}, {"byte", "1", "-129", "127b"}, {"byte", "0.5", "-3", "-1b"}, {"byte", huge, "1", "-1b"}, {"byte", huge, "0", "0b"}, {"byte", "2", "1073741824", "-1b"},
		{"short", "1", "32767", "32767s"}, {"short", "1", "32768", "-32768s"}, {"short", "0.1", "19", "1s"}, {"short", "-" + huge, "1", "0s"}, {"short", "2", "1073741824", "-1s"},
		{"int", "1", "2147483647", "2147483647"}, {"int", "2", "2147483647", "2147483647"}, {"int", "-2", "2147483647", "-2147483648"}, {"int", "0.99", "-1", "0"}, {"int", huge, "0", "0"},
		{"long", "2", "2147483647", "4294967294L"}, {"long", "10000000000", "2147483647", "9223372036854775807L"}, {"long", "-" + huge, "1", "-9223372036854775808L"}, {"long", "-1.5", "3", "-4L"},
		{"float", "0.1", "1", "0.1f"}, {"float", "1", "16777217", "1.6777216E7f"}, {"float", huge, "1", "Infinityf"}, {"float", huge, "0", "NaNf"},
		{"double", "0.1", "3", "0.30000000000000004d"}, {"double", "0", "3", "0.0d"}, {"double", "-0.5", "0", "0.0d"}, {"float", "0", "-1", "0.0f"}, {"double", "-" + huge, "1", "-Infinityd"}, {"double", huge, "0", "NaNd"},
	} {
		line := fmt.Sprintf("%s %s run spy %s", x.kind, x.scale, x.result)
		c.Run(c.ConsoleSource(true), "execute store result storage a:b v "+line)
		equal(t, fmt.Sprintf("%.40s", line), stored(t, c, "a:b"), "{v:"+x.want+"}")
	}
	g = newGame()
	env := g.env()
	env.Seed = func(*tick.Level) int64 { return 1<<40 | 7 }
	c = New(env)
	c.Run(c.ConsoleSource(true), "execute store result storage a:b v long 1 store result score x kills run seed")
	equal(t, "the lower half of a seed", stored(t, c, "a:b"), "{v:7L}")
	equal(t, "the lower half of a seed as a score", g.kills("x"), 7)
}

func TestStoreTargets(t *testing.T) {
	everywhere(t, func(t *testing.T, g *game, c *Commands) {
		spyOn(c)
		alice, cow := g.join("Alice", 0, 0, 0, 4), g.spawn(g.kind("cow"), 0, 1, 2, 3)
		cow.Extra = compound(`{Age:3}`)
		src := c.ConsoleSource(true)
		c.Run(src, "setblock 1 2 3 chest")
		run := func(line string) {
			t.Helper()
			g.console = nil
			if _, ok := c.Run(src, "execute store "+line); !ok || len(g.console) > 0 {
				t.Errorf("%s: %v %q", line, ok, g.console)
			}
		}

		run("result score Alice kills run spy 5")
		run("result score #fake kills run spy -6")
		run("success score @e[type=cow] kills run spy 7")
		equal(t, "score of Alice", g.kills("Alice"), 5)
		equal(t, "score of nobody", g.kills("#fake"), -6)
		equal(t, "score of a cow", g.kills(entity.UUID(cow.UUID).String()), 1)
		run("result score * kills run spy 8")
		equal(t, "all scores", [3]int32{g.kills("Alice"), g.kills("#fake"), g.kills(entity.UUID(cow.UUID).String())}, [3]int32{8, 8, 8})

		run("result bossbar test:bar max run spy 50")
		run("result bossbar test:bar value run spy 20")
		equal(t, "bar", *g.bars["test:bar"], bar{20, 50})
		run("success bossbar test:bar value run spy 20")
		equal(t, "bar after success", *g.bars["test:bar"], bar{1, 50})

		run("result block 1 2 3 a.b int 2 run spy 4")
		run("success block 1 2 3 a.c byte 1 run spy 4")
		equal(t, "block", nbt.Format(blockEntity(g.levels[0], geom.BlockPos{X: 1, Y: 2, Z: 3}).Extra), "{Items:[],a:{b:8,c:1b}}")

		run("result entity @e[type=cow,limit=1] Age int 1 run spy 9")
		run("result entity @e[type=cow,limit=1] Pos[1] double 0.5 run spy 21")
		equal(t, "age", nbt.Format(func() any { v, _ := cow.Extra.Get("Age"); return v }()), "9")
		equal(t, "place", cow.Body.Pos, geom.Vec3{X: 1, Y: 10.5, Z: 3})
		run("result entity Alice Pos[1] double 1 run spy 100")
		equal(t, "place of a player", alice.body.Body.Pos, geom.Vec3{})
		equal(t, "data of a player", alice.body.Extra == nil, true)

		run("result storage a:b l[].x int 1 run spy 1")
		run("result storage a:b l[].x int 1 run spy 2")
		run("result storage a:b m{k:1}.x int 1 run spy 3")
		equal(t, "storage", stored(t, c, "a:b"), `{l:[{x:2}],m:{k:1,x:3}}`)
		run("result storage a:c x int 1 store success storage a:c y int 1 store result score #fake kills run spy 11")
		equal(t, "two of them", stored(t, c, "a:c"), `{x:11,y:1}`)
		equal(t, "three of them", g.kills("#fake"), 11)
		run("result storage a:c {} int 1 run spy 4")
		run("result storage a:c x.y int 1 run spy 4")
		equal(t, "paths that lead nowhere", stored(t, c, "a:c"), `{x:11,y:1}`)
	})
}

// A command that fails stores 0. One without a result, or a line that ends before its command, stores nothing.
func TestStoreEnds(t *testing.T) {
	for line, want := range map[string]string{
		"run spy 7": "{r:7,s:1}", "run spy 0": "{r:0,s:1}", "run spy fail": "{r:0,s:0}", "run spy quiet": "{r:0,s:0}", "run spy void": "{r:5,s:5}", "run spy broken": "{r:5,s:5}",
		"run return fail": "{r:0,s:0}", "as @a run spy 7": "{r:7,s:1}", "as @a run spy fail": "{r:0,s:0}", "as Nobody run spy 7": "{r:5,s:5}", "in nowhere run spy 7": "{r:5,s:5}", "on vehicle run spy 7": "{r:5,s:5}",
		"run execute as @a run spy 7": "{r:7,s:1}", "run execute as @a run spy fail": "{r:0,s:0}",
	} {
		g := newGame()
		g.disk["a:command_storage"] = compound(`{contents:{b:{r:5,s:5}}}`)
		c := New(g.env())
		spyOn(c)
		g.join("Alice", 0, 0, 0, 0)
		g.join("Bob", 0, 0, 0, 0)
		c.Run(c.ConsoleSource(true), "execute store result storage a:b r int 1 store success storage a:b s int 1 "+line)
		equal(t, line, stored(t, c, "a:b"), want)
	}
}

// Every source of a line has a place of its own to store into.
func TestStorePerSource(t *testing.T) {
	g := newGame()
	c := New(g.env())
	spyOn(c)
	g.join("Alice", 1, 2, 3, 0)
	g.join("Bob", 4, 5, 6, 0)
	src := c.ConsoleSource(true)
	c.Run(src, "execute as @a at @s run setblock ~ ~ ~ chest")
	c.Run(src, "execute as @a at @s store result block ~ ~ ~ n int 1 store result score @s kills run spy 3")
	for _, at := range []geom.BlockPos{{X: 1, Y: 2, Z: 3}, {X: 4, Y: 5, Z: 6}} {
		if n, _ := blockEntity(g.levels[0], at).Extra.Int32("n"); n != 3 {
			t.Errorf("%v has %s", at, nbt.Format(blockEntity(g.levels[0], at).Extra))
		}
	}
	for _, name := range []string{"Alice", "Bob"} {
		equal(t, name, g.kills(name), 3)
	}
	c.Run(src, "execute store result score a kills store result score b kills store result score c kills as @a store result score @s kills run spy 4")
	for _, name := range []string{"Alice", "Bob", "a", "b", "c"} {
		equal(t, name+" behind three others", g.kills(name), 4)
	}
}

// Nobody is told when a result cannot be written, except for the log when the server is at fault.
func TestStoreFails(t *testing.T) {
	g := newGame()
	g.disk["bad:command_storage"] = errors.New("no such disk")
	c := New(g.env())
	seen := spyOn(c)
	cow := g.spawn(0, 0, 1, 2, 3)
	deep := strings.TrimSuffix(strings.Repeat("a.", 250), ".")
	g.says(t, c, "execute store result storage a:b "+deep+" int 1 run spy 1")
	if d, _ := c.storageHolder("a:b").read(); d.Len() != 1 {
		t.Error("250 levels are too deep")
	}
	g.says(t, c, "execute store result storage a:c a[{b:"+strings.Repeat("[", 249)+strings.Repeat("]", 249)+"}].c int 1 run spy 1")
	equal(t, "deeper", stored(t, c, "a:c"), "{}")
	seen.ran = nil
	const line = "execute as @e as @e store result storage bad:x a int 1 run spy 1"
	g.says(t, c, line, "Command /"+line+" failed: no such disk", "command.failed")
	g.says(t, c, "execute store result storage .a:x a int 1 run spy 1", "argument.id.invalid")
	equal(t, "runs without a place for the result", len(seen.ran), 0)
	equal(t, "files", len(c.Storages()), 1)
	c.Run(c.ConsoleSource(true), "setblock 1 2 3 chest")
	g.says(t, c, "execute store result block 1 2 3 a int 1 run setblock 1 2 3 stone", "commands.setblock.success(1, 2, 3)")
	g.says(t, c, "execute store result entity @e[limit=1] Age int 1 run kill @e", "commands.kill.success.single(entity.minecraft.cow)")
	equal(t, "a cow that is gone has the result", cow.Extra.Has("Age"), true)
}

// What is no number leaves an entity as it is.
func TestStoreNoNumber(t *testing.T) {
	g := newGame()
	c := New(g.env())
	spyOn(c)
	cow, speed, look := g.spawn(0, 0, 1, 2, 3), geom.Vec3{X: 1, Z: -3}, geom.Rot{Yaw: 40, Pitch: 5}
	cow.Body.Vel, cow.Body.Rot = speed, look
	for _, where := range []string{"Motion[0] double", "Rotation[0] float"} {
		c.Run(c.ConsoleSource(true), "execute store result entity @n[type=cow] "+where+" "+strings.Repeat("9", 400)+" run spy 0")
		equal(t, "speed after "+where, cow.Body.Vel, speed)
		equal(t, "rotation after "+where, cow.Body.Rot, look)
	}
}

// Every source keeps what it has to store until the line ends, so that a lot of it for many sources is too much.
func TestStoreForMany(t *testing.T) {
	g := newGame()
	c := New(g.env())
	seen := spyOn(c)
	for i := range 3000 {
		g.setScore(fmt.Sprint(i), "kills", 0)
	}
	for range 2000 {
		g.spawn(0, 0, 0, 0, 0)
	}
	for _, stores := range []string{"store result score * kills ", strings.Repeat("store result score 0 kills ", usualEffort/storeCost/2000)} {
		g.console = nil
		if _, ok := c.Run(c.ConsoleSource(true), "execute as @e "+stores+"run spy 1"); !ok || len(seen.ran) > 0 {
			t.Errorf("%.40s ran %d times", stores, len(seen.ran))
		}
		if len(g.console) != 1 || !strings.HasPrefix(g.console[0], "A command was stopped") {
			t.Error(g.console)
		}
		equal(t, "score", g.kills("0"), 0)
		c.Run(c.ConsoleSource(true), "execute "+stores+"run spy 2")
		equal(t, "score of one source", g.kills("0"), 2)
		seen.ran = nil
		g.setScore("0", "kills", 0)
	}
}
