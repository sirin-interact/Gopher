package main

import (
	"fmt"
	"math"
	"strings"
)

// tidy hides that some servers send one message for each line, or say twice what a click does.
var tidy = strings.NewReplacer("<red> 0 | system_chat ", "\n", "<suggest_command><suggest_command>", "<suggest_command>", "0.0", "0", "<white>", "")

// says runs commands and notes the answers.
func says(name string, lines ...string) scene {
	return scene{"command " + name, func(s *stage) {
		for _, line := range lines {
			s.mark()
			s.do(line)
			var answers []string
			for _, e := range s.seen("system_chat", "disguised_chat", "set_title_text", "set_subtitle_text", "set_action_bar_text", "set_titles_animation", "boss_event") {
				if text := e.String(); !strings.Contains(text, "commands.list.players") || line == "list uuids" {
					answers = append(answers, text)
				}
			}
			s.text(line, tidy.Replace(strings.Join(answers, " | ")))
		}
	}}
}

var talking = []scene{
	says("answers", "gamemode creative", "gamemode creative", "gamemode survival", "time set day", "time query daytime", "time add 100", "time set midnight", "weather rain", "weather clear", "difficulty",
		"difficulty normal", "seed", "give @s stone 5", "give @s stone 7000", "clear @s stone 2", "clear @s", "clear @s", "xp add @s 5 levels", "xp query @s levels", "xp set @s 0 levels",
		"effect give @s speed 10 1", "effect give @s speed 10 0", "effect clear @s speed", "effect clear @s", "kill @e[type=pig,distance=..9]", "summon pig $8.5,0,12.5", "kill @e[type=pig,distance=..9]",
		"setblock $8,0,10 stone", "setblock $8,0,10 stone", "fill $8,0,10 $9,0,11 dirt", "fill $8,0,10 $9,0,11 dirt", "enchant @s sharpness 1", "tp @s @s", "tp @s $8.5,0,8.5", "tp @s ~ ~ ~ 0 0",
		"gamerule keep_inventory", "gamerule keep_inventory false", "defaultgamemode survival", "spawnpoint @s $8,0,8", "worldborder get", "me waves", "say hello", "msg @s hi", "tell Nobody hi",
		"whitelist list", "banlist", "op Actor0", "publish", "help me"),
	says("mistakes", "nonsense", "give", "give @s", "give @s nothing_like_this", "give @s stone x", "tp @s 1 2", "gamemode", "gamemode hardcore", "effect give @s nothing", "kill @e[type=nothing]", "kill @e[bad=1]",
		"summon nothing", "setblock 1 2 3 nothing", "time set x", "gamerule nothing true", "difficulty impossible", "xp add @s many", "give Nobody stone", "tp Nobody", "tp Nobody 1 2 3", "tp @p[name=Nobody]", "kill Nobody", "kill @a[name=Nobody]", "time add x", "tag Nobody add x", "effect give Nobody speed", "data get entity Nobody", "xp query Nobody levels", "gamemode survival Nobody", "setblock 90000000 0 0 stone", "say"),
	says("texts", `tellraw @s {"text":"hi","color":"red"}`, `tellraw @s ["a",{"text":"b","bold":true}]`, "title @s times 5 10 5", `title @s title {"text":"big"}`, `title @s subtitle "small"`, `title @s actionbar "bar"`,
		"title @s clear", "title @s reset", "playsound minecraft:entity.pig.ambient master @s", "stopsound @s", "particle flame ~ ~ ~", "tag @s add x", "tag @s list", "tag @s remove x", "bossbar add x:y \"Boss\"", "bossbar list",
		"bossbar set x:y players @s", "bossbar set x:y value 5", "bossbar get x:y value", "bossbar remove x:y", "damage @s 1", "attribute @s max_health get", "attribute @s max_health base set 20", "clone $8,-1,8 $9,-1,9 $12,3,12",
		"item replace entity @s hotbar.0 with stone 3", "rotate @s 0 0", "random value 1..1", "spreadplayers 8 8 1 5 false @e[type=cow]", "ride @s dismount", "tick query", "forceload query", "recipe give @s *",
		"advancement grant @s only minecraft:story/root", "advancement revoke @s everything", "locate biome plains", "schedule clear x:y", "datapack list", "list uuids", "transfer", "version", "plugins", "tps", "reload confirm"),
	says("boards", "scoreboard objectives add tests dummy", "scoreboard objectives add tests dummy", "scoreboard players set @s tests 5", "scoreboard players add @s tests 3", "scoreboard players get @s tests",
		"scoreboard players list @s", "scoreboard objectives list", "scoreboard objectives setdisplay sidebar tests", "scoreboard objectives setdisplay sidebar", "scoreboard players reset @s tests", "scoreboard objectives remove tests",
		"team add red", "team join red @s", "team modify red color red", "team list red", "team leave @s", "team remove red"),
	{"chat", func(s *stage) {
		s.mark()
		s.must(s.Chat("hello there"))
		s.wait(6)
		for _, e := range s.seen("player_chat", "disguised_chat", "system_chat") {
			if e.packet == "player_chat" {
				s.text("said", e.word(4)+" "+e.word(9))
			}
		}
	}},
	{"tab list", func(s *stage) {
		var list []string
		s.mark()
		s.do("gamemode creative")
		s.wait(3)
		for _, e := range s.seen("player_info_update") {
			list = append(list, strings.Join(append(e.words[:1:1], e.words[2:]...), " "))
		}
		s.text("game mode", strings.Join(list, "; "))
	}},
}

var dying = []scene{
	{"death and respawn", func(s *stage) {
		s.do("give @s stone 5", "xp set @s 10 levels", "spawnpoint @s $8,0,6")
		s.wait(3)
		s.mark()
		s.do("kill @s")
		s.wait(5)
		var order []string
		for _, e := range s.seen() {
			if e.packet != "system_chat" && e.packet != "sound" && !strings.HasPrefix(e.packet, "move_") && (len(order) == 0 || order[len(order)-1] != e.packet) {
				order = append(order, e.packet)
			}
		}
		s.text("message", s.last("player_combat_kill").word(1))
		s.text("items", s.items())
		s.mark()
		s.revive()
		s.wait(10)
		s.number("x", s.x(s.Position().X), 0)
		s.number("z", s.Position().Z, 0)
		s.text("respawn", strings.Join(s.last("respawn").words, " "))
		s.text("experience", strings.Join(s.last("set_experience").words, " "))
		s.text("health", strings.Join(s.last("set_health").words, " "))
		s.text("slots", s.slots())
		s.do("spawnpoint @s 0 -60 0")
	}},
	{"to the nether", func(s *stage) {
		s.do("fill $7,0,12 $10,4,12 obsidian", "fill $8,1,12 $9,3,12 nether_portal[axis=x]")
		s.wait(5)
		s.mark()
		s.do("tp @s $8.9,1,12.5")
		e, ok := s.until(1200, "respawn", nil) // the land on the other side may have to be made first
		if ok {
			s.text("world", e.words[1])
			s.revive()
			s.wait(10)
			s.number("x", s.Position().X, 130)
			s.do("kill @s")
			s.wait(5)
			s.revive()
		}
	}},
	{"bed at night", func(s *stage) {
		s.do("setblock $8,0,10 red_bed[facing=south,part=foot]", "setblock $8,0,11 red_bed[facing=south,part=head]")
		s.wait(3)
		s.mark()
		s.press(8, 0, 10, 1)
		s.wait(10)
		for _, e := range s.seen("system_chat") {
			s.text("told", strings.Join(e.words, " "))
		}
		s.text("block", s.block(s.at(8, 0, 11)))
		s.must(s.WakeUp())
		s.wait(5)
		s.text("after", s.block(s.at(8, 0, 11)))
		s.do("spawnpoint @s 0 -60 0")
	}},
}

func death(kind string) scene {
	return scene{"death of a " + kind, func(s *stage) {
		s.hold("diamond_sword[enchantments={sharpness:255}]")
		s.do("summon " + kind + " $8.5,0,10.5 " + still)
		s.wait(30)
		e := s.near(kind)
		s.mark()
		s.must(s.Attack(e.ID))
		s.wait(30)
		s.text("told", s.told(e.ID))
	}}
}

var breeding = []scene{
	{"breed cows", func(s *stage) {
		s.do("fill $6,0,9 $10,1,13 glass hollow", "fill $7,0,10 $9,1,12 air", "summon cow $7.6,0,10.6", "summon cow $9.4,0,11.4")
		s.hold("wheat 5")
		s.do("tp @s $8.5,0,7.8")
		s.wait(10)
		s.mark()
		n := 0
		for _, e := range s.Entities() {
			if e.Type == "minecraft:cow" && math.Abs(s.x(e.Pos.X)-8.5) < 4 && n < 2 {
				if s.Meet(e.ID) == nil {
					n++
				}
				s.wait(3)
			}
		}
		s.number("fed", float64(n), 0)
		s.number("wheat", float64(s.Held().Count), 0)
		calf, ok := s.until(200, "add_entity", func(e event) bool { return e.words[2] == "cow" })
		s.number("calf", when(calf, ok), 90)
		_, ok = s.until(20, "add_entity", func(e event) bool { return e.words[2] == "experience_orb" })
		s.text("experience", fmt.Sprint(ok))
	}},
	{"shear, milk and dye", func(s *stage) {
		for _, u := range [][2]string{{"shears", "sheep"}, {"bucket", "cow"}, {"red_dye", "sheep"}, {"bowl", "mooshroom"}, {"saddle", "pig"}, {"name_tag[custom_name=\"Bob\"]", "pig"}, {"flint_and_steel", "creeper"}} {
			s.do("kill @e[type=!player,distance=..50]", "gamemode survival")
			s.wait(22) // until the dead are gone
			s.do("kill @e[type=item,distance=..50]")
			s.hold(u[0])
			s.do("summon " + u[1] + " $8.5,0,10.5 " + still)
			s.wait(8)
			e := s.near(u[1])
			s.mark()
			s.must(s.Meet(e.ID))
			s.wait(6)
			items := s.items()
			if u[0] == "shears" {
				items = items[strings.Index(items, " ")+1:]
			}
			s.text(u[0]+" on "+u[1], fmt.Sprint(items, " | ", s.slots(), " | ", s.told(e.ID)))
		}
	}},
	death("cow"), death("skeleton"), death("creeper"), death("slime"), death("villager"),
}
