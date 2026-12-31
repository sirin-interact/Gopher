package cmds

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Every case starts with an empty world, Alice, Bob and a cow, and looks at the storage test:s after its lines.
func TestTogether(t *testing.T) {
	const stone = `loot {pools:[{rolls:1,entries:[{type:"item",name:"stone",modifier:[{type:"set_count",count:5}]}]}]}`
	pack := map[string]string{
		"five": "return 5", "zero": "return 0", "fail": "return fail", "void": "", "#later": "void five", "#sum": "five void six", "six": "return 6",
		"alice":   "execute if entity @s[name=Alice] run return 1",
		"reverse": "data modify storage test:s out prepend from storage test:s in[0]\ndata remove storage test:s in[0]\nexecute if data storage test:s in[0] run function test:reverse",
		"reset":   "data modify storage test:s l set value [1]\ndata modify storage test:s l append value 2\ndata modify storage test:s l[0] set value 9",
		"note":    "$data modify storage test:s l append value $(n)", "size": "return run data get storage test:s l",
		"first": "execute as @a run return run data get storage test:s n\ndata merge storage test:s {late:1b}",
		"build": "execute align xyz run setblock ~ ~ ~ chest\nexecute store result storage test:s n int 1 run loot insert ~ ~ ~ " + stone,
		"wrong": "data remove storage test:s n\nloot spawn ~ ~ ~ mine 2 2 2\nexecute if score @s nothing matches 1 run return 7\ndata merge storage test:s {end:1b}",
	}
	for _, x := range []struct {
		lines  string
		result int
		want   string // the storage
	}{
		{"execute store result storage test:s n int 2 run function test:five", 5, "{n:10}"},
		{"execute store result storage test:s n int 1 run function #test:sum", 11, "{n:11}"},
		{"data merge storage test:s {n:3}; execute store result storage test:s n int 1 run function test:void", 0, "{n:3}"},
		{"execute store result storage test:s n int 1 run function test:fail", 0, "{n:0}"},
		{"execute store success storage test:s n byte 1 run function test:zero", 0, "{n:1b}"},
		{"execute store success storage test:s n byte 1 if entity @e[type=pig]", 0, "{n:0b}"},
		{"execute store result storage test:s n int 1 if entity @e", 3, "{n:3}"},
		{"execute if function test:five run data merge storage test:s {n:1}", 1, "{n:1}"},
		{"execute if function #test:later run data merge storage test:s {n:1}", 1, "{n:1}"},
		{"execute unless function test:five run data merge storage test:s {n:1}", 0, "{}"},
		{"execute if function test:zero run data merge storage test:s {n:1}", 0, "{}"},
		{"execute unless function test:void run data merge storage test:s {n:1}", 1, "{n:1}"},
		{`data merge storage test:s {l:[]}; execute as @a if function test:alice run function test:note {n:'"A"'}`, 0, `{l:["A"]}`},
		{`data merge storage test:s {l:[]}; execute as @a unless function test:alice run function test:note {n:'"B"'}`, 0, `{l:["B"]}`},
		{"data merge storage test:s {in:[1,2,3,4]}; function test:reverse", 0, "{in:[],out:[4,3,2,1]}"},
		{"function test:reset; function test:reset; function test:reset", 0, "{l:[9,2]}"},
		{"data merge storage test:s {l:[]}; execute as @e[type=cow] run function test:note with entity @s", 0, "{l:[7]}"},
		{"data merge storage test:s {l:[],n:4}; function test:note with storage test:s; data modify storage test:s n set value 5; function test:note with storage test:s; function test:size", 2, "{l:[4,5],n:5}"},
		{"data merge storage test:s {n:6}; execute store result storage test:s m int 1 run function test:first", 6, "{n:6,m:6}"},
		{"execute positioned 1.5 2.5 3.5 run function test:build; execute store result storage test:s count int 1 if items block 1 2 3 container.* stone", 5, "{n:1,count:5}"},
		{"function test:wrong", 0, "{end:1b}"},
		{"execute as @e[type=cow] store result entity @s Age int 1 run function test:five; data modify storage test:s age set from entity @e[type=cow,limit=1] Age", 1, "{age:5}"},
		{"execute summon pig store result entity @s Age int 1 run function test:five; execute store result storage test:s n int 1 run data get entity @e[type=pig,limit=1] Age", 5, "{n:5}"},
		{"execute store result score Alice kills run function test:five; execute if score Alice kills matches 5 run data merge storage test:s {n:1}", 1, "{n:1}"},
		{"return run execute as @a run function test:five", 5, "{}"},
		{"execute as @a run return run function test:five", 5, "{}"},
	} {
		s, _ := withFunctions(pack)
		s.spawn(0, 0, 9, 9, 9).Extra = compound("{n:7}")
		result := 0
		for _, line := range strings.Split(x.lines, "; ") {
			result, _ = s.run(line)
		}
		equal(t, x.lines, result, x.result)
		if got, _ := s.c.storageHolder("test:s").read(); !nbt.Equal(got, compound(x.want)) {
			t.Errorf("%s\n got %s\nwant %s", x.lines, nbt.Format(got), x.want)
		}
	}
}

// Whatever a condition or a store reads counts as work, so that a loop over long data ends.
func TestWorkTogether(t *testing.T) {
	big := compound("{l:[]}")
	list, _ := big.List("l")
	for range 1 << 16 {
		list.Append(nbt.NewCompound())
	}
	numbers := "[" + strings.Repeat("1,", 100) + "]"
	many := func(times int, what string) string { return strings.TrimSuffix(strings.Repeat(what+",", times), ",") }
	for _, line := range []string{
		"data modify storage test:s l[0] set value 1\ndata modify storage test:s l[0] set value {}", "data modify storage test:s i append value \"x\"\ndata remove storage test:s i[-1]",
		"execute store result storage test:s i[0] int 1 run data modify storage test:s i[0] set value \"x\"", "data modify storage test:s i insert -1 value {}\ndata remove storage test:s i[-1]",
		"execute if data storage test:s l[{x:1}] run seed", "execute if data block 1 2 3 x", "execute if data block 7 8 9 x run seed", "execute if block 1 2 3 chest{x:1} run seed", "execute if data entity @e[type=cow,limit=1] x",
		"execute store result storage test:s l[{x:1}].n int 1 run seed", "execute store result entity @e[type=cow,limit=1] x int 1 run seed", "function test:none with storage test:s l[{x:1}]",
		"execute if block 1 2 3 chest{l:[]} run seed", "execute if block 4 5 6 chest{l:[" + many(40, "{x:2}") + "]} run seed", "execute if data storage test:s n[{x:" + numbers + "}] run seed", "data get storage test:s l[].x", "data modify storage test:s l prepend value {}",
		"execute if items block 4 5 6 container.* *[custom_data~{l:[" + many(40, "1") + "]}] run seed", "execute if items block 4 5 6 container.* *[" + strings.Repeat("damage=1|", 3000) + "damage=2] run seed",
		`execute if predicate {condition:"any_of",type:"any_of",terms:[` + many(400, `{condition:"random_chance",type:"random_chance",chance:{type:"binomial",n:4096,p:0}}`) + "]} run seed",
		`loot spawn ~ ~ ~ loot {pools:[{rolls:1,entries:[{type:"item",name:"stone",modifier:[` + many(300, `{type:"set_count",count:{type:"binomial",n:4096,p:0}}`) + "]}]}]}",
		`data modify storage test:s c set compute default integer {type:"sum",summands:[` + many(400, `{type:"binomial",n:4096,p:0}`) + "]}",
		"execute if predicate test:long run seed", "loot spawn ~ ~ ~ loot test:long", "data modify storage test:s c set compute default integer test:long",
		`execute if predicate {condition:"any_of",type:"any_of",terms:[` + many(1500, `{condition:"random_chance",type:"random_chance",chance:0}`) + "]} run seed",
		`loot spawn ~ ~ ~ loot {pools:[{rolls:300,entries:[` + many(300, `{type:"item",name:"stone",condition:{type:"random_chance",chance:0}}`) + "]}]}",
		"data modify storage test:s c set from storage test:s l", "data modify storage test:s l insert 2147483647 value 1", "data modify storage test:s l insert -2147483648 value 1", `data modify storage test:s a append value "x"`,
		"execute if data storage test:s w[{a:[L;" + many(1<<12, "0") + "]}] run seed", "execute if entity @e[type=cow,nbt={x:1}] run seed", "kill @e[type=cow,nbt={l:[1]}]", "fill 1 2 3 1 2 3 stone replace chest{l:[1]}",
		"clear Alice *[custom_data~{l:[" + many(100, "2") + "]}] 0", "clear Alice *[" + strings.Repeat("damage=1|", 10_000) + "damage=2] 0", "fill 0 0 0 3 3 3 stone destroy",
	} {
		s, _ := withFunctions(map[string]string{"loop": "spy 1\n" + line + "\nfunction test:loop", "none": ""})
		s.install(map[string]string{
			"data/test/predicate/long.json":            `{"condition":"any_of","terms":[` + many(400, `{"condition":"random_chance","chance":{"type":"binomial","n":4096,"p":0}}`) + "]}",
			"data/test/loot_table/long.json":           `{"pools":[{"rolls":1000,"entries":[` + many(1000, `{"type":"empty"}`) + "]}]}",
			"data/test/context_int_provider/long.json": `{"type":"sum","summands":[` + many(400, `{"type":"binomial","n":4096,"p":0}`) + "]}",
		})
		clear(s.c.files)
		s.c.readFunctions()
		s.spawn(0, 0, 9, 9, 9).Extra = big.Clone()
		at := geom.BlockPos{X: 1, Y: 2, Z: 3}
		editor{s.game}.Place(s.levels[0], at, command.Block{State: 6}, false)
		blockEntity(s.levels[0], at).Extra = big.Clone()
		s.run("give Alice stone[custom_data={l:" + numbers + "}]")
		s.run("setblock 4 5 6 chest{l:[" + many(100, "{x:1}") + "]}")
		s.run("setblock 7 8 9 chest")
		blockEntity(s.levels[0], geom.BlockPos{X: 7, Y: 8, Z: 9}).Extra.Put("x", list.Clone()) // where the place is shown
		for i := range chestSize {
			s.chest(0, geom.BlockPos{X: 4, Y: 5, Z: 6}).Set(i, s.online[0].(*player).bag.Get(0))
		}
		if err := s.c.storageHolder("test:s").edit(func(d *nbt.Compound) error {
			command.Merge(d, compound("{n:["+many(10, "{x:"+numbers+"}")+"]}"))
			d.Put("l", list.Clone()).Put("i", &nbt.List{Kind: nbt.Byte, Items: slices.Repeat([]any{int8(1)}, 1<<16)}).Put("a", make([]int64, 1<<16))
			d.Put("w", nbt.NewList(nbt.CompoundKind, slices.Repeat([]any{nbt.NewCompound().Put("a", make([]int64, 1<<12))}, 20)...))
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		src := s.c.ConsoleSource(false)
		end := s.c.begin(src)
		s.c.effort = 1 << 16
		s.c.Run(src, "function test:loop")
		end()
		if n := len(s.ran); n < 2 || n > 40 {
			t.Errorf("%.80s ran %d times", line, n)
		}
		if n, ok := s.run("spy 7"); n != 7 || !ok {
			t.Errorf("%.80s: the next line does not run", line)
		}
	}
}

// A line that is cut while it compares does not claim to know what is there.
func TestCutLines(t *testing.T) {
	const cut = "A command was stopped because it led to too much, see the game rules max_command_sequence_length and max_command_forks"
	numbers := func(n string) string { return "{b:[" + strings.Repeat(n+",", 100) + "]}" }
	was, asked := numbers("0"), numbers("1")
	for _, line := range []string{
		"if entity @e[nbt=#]", "unless entity @e[nbt=#]", "run kill @e[type=cow,nbt=#]", "run kill @n[type=cow,nbt=!#]", "run gamemode creative @a[nbt=!#]", "facing entity @e[nbt=#] eyes run seed",
		"store result score @e[nbt=#] kills run seed", "if score @n[type=cow,nbt=#] kills matches 1 run seed", "run fill 1 2 3 1 2 3 stone replace chest#", "if block 1 2 3 chest#", "unless block 1 2 3 chest#",
		"unless data storage test:s l[#]", "unless items entity Alice container.* *[custom_data~#]", "run clear Alice *[custom_data~#]", "run clear Alice *[!custom_data~#] 0",
	} {
		s := newStepped()
		alice, cow := s.online[0].(*player), s.spawn(0, 0, 9, 9, 9)
		alice.body.Extra, cow.Extra = compound(was), compound(was)
		for _, line := range []string{"give Alice stone 5", "give Alice stone[custom_data=" + was + "]", "setblock 1 2 3 chest" + was, "data merge storage test:s {n:5b,l:[" + was + "]}"} {
			s.run(line)
		}
		kept := stored(t, s.c, "test:s")
		s.console = nil
		src := s.c.ConsoleSource(false)
		end := s.c.begin(src)
		s.c.effort = 1000 // enough to begin
		_, ok := s.c.Run(src, "execute store success storage test:s n byte 1 "+strings.ReplaceAll(line, "#", asked))
		end()
		equal(t, line+" is no failure", ok, true)
		same(t, line, s.console, cut)
		equal(t, line+" stores nothing", stored(t, s.c, "test:s"), kept)
		if alice.mode != 0 || alice.bag.Get(1).Empty() || cow.Removed != 0 {
			t.Error(line, "went on")
		}
	}
}

// A search that is cut finds nobody, also when it had found somebody before.
func TestCutSearch(t *testing.T) {
	s := newStepped()
	first, second := s.spawn(0, 0, 9, 9, 9), s.spawn(0, 0, 9, 9, 9)
	first.Extra, second.Extra = compound("{x:1}"), nbt.NewCompound().Put("x", int32(1)).Put("long", make([]byte, 1<<20))
	src := s.c.ConsoleSource(false)
	for i, effort := range []int{1000, usualEffort} {
		end := s.c.begin(src)
		s.c.effort = effort
		s.c.Run(src, "kill @e[type=cow,nbt={x:1}]")
		end()
		equal(t, "killed the first", first.Removed != 0, i == 1)
		equal(t, "killed the second", second.Removed != 0, i == 1)
	}
}

// Every line works, or says why not, wherever it is written, whoever runs it and whatever the server lacks.
func TestEverywhere(t *testing.T) {
	for what, change := range map[string]func(*Env){
		"everything": func(*Env) {}, "no parts": func(e *Env) { e.Parts = Parts{} }, "no levels": func(e *Env) { e.Levels = func() []*tick.Level { return nil } }, "no rules": func(e *Env) { e.Rules = nil },
		"no blocks": func(e *Env) { e.Blocks, e.BlockData = nil, nil }, "no scores": func(e *Env) { e.Scoreboard, e.Bars = nil, nil },
	} {
		for _, around := range []string{"#", "return run #", "execute as @e at @s run #", "execute as @e[type=cow] at @s anchored eyes positioned ^ ^ ^1 run #", "execute store result storage w:w n int 1 run #"} {
			g, alice := zoo()
			g.install(functionFiles)
			bob, env := g.online[1].(*player), g.env()
			change(&env)
			c := New(env)
			for _, line := range everyLines() {
				line = strings.Replace(around, "#", line, 1)
				for _, src := range []*Source{c.ConsoleSource(false), PlayerSource(alice, g.levels[0]), PlayerSource(bob, g.levels[0])} {
					g.console, alice.heard, bob.heard = nil, nil, nil
					_, ok := c.Run(src, line)
					heard := g.console
					if src.typist != nil {
						heard = src.typist.(*player).heard
					}
					if !ok && len(heard) == 0 || c.running || c.depth != 0 {
						t.Errorf("%s, %s: %v, says %q, running %v, depth %d", what, line, ok, heard, c.running, c.depth)
					}
				}
			}
		}
	}
}

// Others run functions for a player, who hears nothing about it.
func TestRunFunction(t *testing.T) {
	s, _ := withFunctions(map[string]string{"loop": "spy 1\nsay hi\nfunction test:loop"})
	s.rules[sequenceRule] = 10
	alice := s.online[0].(*player)
	src := PlayerSource(alice, s.levels[1])
	equal(t, "there", s.c.RunFunction(src, "test:loop"), true)
	equal(t, "not there", s.c.RunFunction(src, "test:none"), false)
	if len(s.ran) != 3 || s.ran[0].Player != alice || s.ran[0].Level != s.levels[1] || s.c.running {
		t.Errorf("ran %d times: %+v", len(s.ran), s.ran)
	}
	same(t, "Alice hears", alice.said())
}
