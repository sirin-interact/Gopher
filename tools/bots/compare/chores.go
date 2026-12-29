package main

import (
	"fmt"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

var mining = []scene{
	digging("nothing", "dirt"), digging("nothing", "stone"), digging("nothing", "oak_log[axis=y]"), digging("nothing", "sand"), digging("nothing", "glass"),
	digging("nothing", "oak_leaves"), digging("nothing", "cobweb"), digging("nothing", "white_wool"), digging("nothing", "chest"),
	digging("wooden_pickaxe", "stone"), digging("stone_pickaxe", "stone"), digging("iron_pickaxe", "stone"), digging("golden_pickaxe", "stone"),
	digging("diamond_pickaxe", "stone"), digging("netherite_pickaxe", "obsidian"), digging("diamond_pickaxe", "ancient_debris"),
	digging("stone_pickaxe", "diamond_ore"), digging("iron_pickaxe", "deepslate"), digging("iron_pickaxe", "furnace"),
	digging("iron_axe", "oak_planks"), digging("iron_axe", "chest"), digging("iron_shovel", "grass_block"), digging("iron_shovel", "gravel"),
	digging("shears", "white_wool"), digging("shears", "oak_leaves"), digging("diamond_sword", "cobweb"), digging("diamond_sword", "bamboo"),
	digging("diamond_hoe", "hay_block"), digging("iron_pickaxe[enchantments={efficiency:3}]", "obsidian"),
	digging("iron_pickaxe[enchantments={efficiency:1}]", "iron_block"), digging("iron_pickaxe", "iron_ore", "effect give @s haste 30 1"),
	digging("iron_pickaxe", "iron_ore", "effect give @s mining_fatigue 30 0"),
	digging("iron_pickaxe", "iron_ore", "fill $5,0,5 $11,4,13 water"),

	drops("drops by hand", "", "grass_block", "stone", "oak_log", "oak_planks", "glass", "crafting_table", "ice", "snow_block", "clay", "bookshelf",
		"white_bed[part=foot]", "red_wool", "melon", "glowstone", "sugar_cane", "wheat[age=7]", "torch", "oak_door[half=lower]", "chest", "cobweb", "kelp",
		"iron_ore", "cactus", "pumpkin", "oak_slab[type=double]", "flower_pot", "potted_poppy", "candle[candles=3]", "nether_wart[age=3]", "sea_pickle[pickles=2]"),
	drops("drops by pickaxe", "iron_pickaxe", "stone", "cobblestone", "coal_ore", "iron_ore", "gold_ore", "diamond_ore", "obsidian", "nether_quartz_ore",
		"ender_chest", "furnace", "stone_slab[type=double]", "deepslate_iron_ore", "spawner", "amethyst_block", "gilded_blackstone", "infested_stone", "anvil",
		"iron_block", "rail", "hopper", "brewing_stand", "water_cauldron[level=3]", "end_stone", "basalt", "ice"),
	drops("drops by silk touch", "netherite_pickaxe[enchantments={silk_touch:1}]", "stone", "grass_block", "coal_ore", "glass", "ice", "ender_chest",
		"glowstone", "bookshelf", "oak_leaves", "spawner", "infested_stone", "mycelium", "sea_lantern", "melon", "campfire", "cobweb"),
	drops("drops by shears", "shears", "oak_leaves", "short_grass", "cobweb", "vine[north=true]", "white_wool", "dead_bush", "fern", "seagrass", "glow_lichen[north=true]"),
	{"dig in creative", func(s *stage) {
		s.do("gamemode creative", "setblock $8,0,10 obsidian")
		s.mark()
		s.must(s.Strike(s.at(8, 0, 10), geom.North))
		s.number("ticks", s.turns(s.at(8, 0, 10), 60, "air"), 1)
		s.wait(4)
		s.text("drops", s.items())
	}},
	{"wear of tools", func(s *stage) {
		s.do("effect give @s haste 1000 255")
		for _, tool := range []string{"iron_pickaxe", "iron_sword", "iron_hoe", "shears"} {
			for _, block := range []string{"stone", "short_grass", "white_wool"} {
				s.do("kill @e[type=item,distance=..50]")
				s.hold(tool)
				s.do("setblock $8,0,10 " + block)
				s.wait(2)
				s.mark()
				s.dig(8, 0, 10)
				s.turns(s.at(8, 0, 10), 60, "air")
				s.wait(3)
				s.text(tool+" on "+block, s.wearOf(""))
			}
		}
	}},
	{"tools on blocks", func(s *stage) {
		for _, u := range [][3]string{{"iron_axe", "oak_log", ""}, {"iron_shovel", "grass_block", ""}, {"iron_hoe", "dirt", ""}, {"iron_hoe", "coarse_dirt", ""},
			{"iron_axe", "copper_block", ""}, {"iron_axe", "oxidized_copper", ""}, {"honeycomb", "copper_block", ""}, {"shears", "pumpkin", ""},
			{"bone_meal", "wheat", ""}, {"flint_and_steel", "campfire[lit=false]", ""}, {"iron_shovel", "campfire", ""}, {"wheat_seeds", "farmland", ""},
			{"glass_bottle", "water_cauldron[level=3]", ""}, {"water_bucket", "cauldron", ""}, {"white_dye", "oak_sign", ""}, {"poppy", "flower_pot", ""},
			{"apple", "composter", ""}, {"ender_eye", "end_portal_frame", ""}, {"glowstone", "respawn_anchor", ""}, {"torch", "stone", ""},
			{"stick", "note_block", ""}, {"stick", "oak_trapdoor", ""}, {"stick", "repeater", ""}, {"stick", "comparator", ""}, {"stick", "daylight_detector", ""},
			{"stick", "cake", ""}, {"stick", "lever[face=floor]", ""}, {"candle", "cake", ""}, {"stick", "iron_trapdoor", ""}} {
			s.hold(u[0] + " 5")
			s.do("setblock $8,1,10 air", "setblock $8,0,10 "+u[1])
			s.wait(2)
			s.mark()
			s.press(8, 0, 10, geom.Up)
			s.wait(4)
			var sounds []string
			for _, e := range s.seen("sound") {
				sounds = append(sounds, e.words[0])
			}
			s.text(u[0]+" on "+u[1], s.block(s.at(8, 0, 10))+" below "+s.block(s.at(8, 1, 10))+" "+strings.Join(sounds, ","))
			s.text(u[0]+" after "+u[1], s.slots())
		}
	}},
}

var eating = []scene{
	eat("bread", true), eat("cooked_beef", true), eat("golden_apple", false), eat("enchanted_golden_apple", false), eat("dried_kelp", true), eat("honey_bottle", false),
	eat("cookie", true), eat("spider_eye", true), eat("chorus_fruit", true), eat("mushroom_stew", true),
	{"regeneration with a full stomach", func(s *stage) {
		s.do("tp @s $8.5,8,8.5")
		s.wait(30)
		s.do("effect give @s saturation 1 200")
		s.wait(4)
		s.mark()
		s.wait(60)
		s.text("health", s.health())
	}},
	{"hunger by sprinting and jumping", func(s *stage) {
		s.do("effect give @s hunger 20 80")
		s.wait(100)
		s.do("effect clear @s")
		s.wait(10)
		s.number("food", s.food(), 1)
	}},
	{"starving", func(s *stage) {
		s.do("effect give @s hunger 60 255")
		s.wait(260)
		s.number("food", s.food(), 0)
		s.do("effect clear @s")
		s.mark()
		s.number("first damage", s.firstDamage(100), 60)
		s.wait(90)
		s.text("health", s.health())
	}},
}

func potion(name string, level, wait int) scene {
	return scene{"effect " + name, func(s *stage) {
		s.mark()
		s.do(fmt.Sprintf("effect give @s %s 5 %d", name, level))
		s.wait(wait)
		s.text("effects", s.effects())
		s.text("health", s.health())
		var list []string
		for _, e := range s.seen("update_attributes") {
			if !strings.Contains(e.words[1], "max_health") {
				list = append(list, strings.Join(e.words[1:], " "))
			}
		}
		s.text("attributes", strings.Join(list, "; "))
		s.wait(max(0, 108-wait))
		s.number("removed", float64(len(s.seen("remove_mob_effect"))), 0)
	}}
}

var effects = []scene{
	potion("speed", 1, 5), potion("slowness", 0, 5), potion("strength", 0, 5), potion("weakness", 0, 5), potion("haste", 0, 5), potion("jump_boost", 0, 5),
	potion("poison", 1, 90), potion("wither", 1, 90), potion("regeneration", 1, 90), potion("absorption", 0, 5), potion("health_boost", 0, 5),
	potion("instant_damage", 0, 5), potion("invisibility", 0, 5), potion("glowing", 0, 5), potion("levitation", 0, 5), potion("darkness", 0, 5),
	{"drink a potion", func(s *stage) {
		s.hold(`potion[potion_contents={potion:"minecraft:swiftness"}]`)
		s.mark()
		s.must(s.Use())
		e, ok := s.until(60, "update_mob_effect", nil)
		s.number("ticks", when(e, ok), 3)
		s.wait(3)
		s.text("effects", s.effects())
		s.text("slots", s.slots())
	}},
	{"drink milk", func(s *stage) {
		s.hold("milk_bucket")
		s.do("effect give @s speed 100")
		s.mark()
		s.must(s.Use())
		e, ok := s.until(60, "remove_mob_effect", nil)
		s.number("ticks", when(e, ok), 3)
		s.wait(3)
		s.text("slots", s.slots())
	}},
	{"totem", func(s *stage) {
		s.hold("totem_of_undying")
		s.wait(3)
		s.mark()
		s.do("effect give @s instant_damage 1 5")
		s.wait(6)
		s.text("health", s.health())
		s.text("effects", s.effects())
		s.text("slots", s.slots())
	}},
}

const (
	left      = 0
	right     = 1
	pick      = int(client.Pickup)
	shift     = int(client.QuickMove)
	swap      = int(client.Swap)
	throw     = int(client.Throw)
	drag      = int(client.QuickCraft)
	gather    = int(client.PickupAll)
	firstMine = 27 // slot of the player's own items in a window with a chest of 27
)

var working = []scene{
	{"furnace", func(s *stage) {
		s.do("setblock $8,0,10 furnace")
		s.do("give @s coal 2", "give @s iron_ore 3")
		s.open(8, 0, 10)
		s.wait(3)
		clicks(s, [3]int{30, left, shift}, [3]int{31, left, shift})
		s.mark()
		s.text("slots", s.slots())
		e, ok := s.until(230, "container_set_slot", func(e event) bool { return e.words[2] == "2" })
		s.number("first after", when(e, ok), 4)
		var data []string
		for _, e := range s.seen("container_set_data") {
			if e.words[1] == "1" || e.words[1] == "3" {
				data = append(data, strings.Join(e.words[1:], "="))
			}
		}
		s.text("data", strings.Join(data[:min(len(data), 2)], " "))
		clicks(s, [3]int{2, left, shift})
		s.wait(4)
		s.text("after", s.slots())
		s.number("experience", s.experience(), 1)
		s.text("block", s.block(s.at(8, 0, 10)))
	}},
	{"blast furnace and smoker", func(s *stage) {
		s.do(`setblock $8,0,10 blast_furnace{Items:[{Slot:0b,id:"minecraft:iron_ore",count:2},{Slot:1b,id:"minecraft:coal",count:1}]}`,
			`setblock $6,0,10 smoker{Items:[{Slot:0b,id:"minecraft:beef",count:2},{Slot:1b,id:"minecraft:coal",count:1}]}`)
		s.open(8, 0, 10)
		s.mark()
		e, ok := s.until(130, "container_set_slot", func(e event) bool { return e.words[2] == "2" })
		s.number("blast furnace", when(e, ok), 5)
		s.must(s.CloseWindow())
		s.open(6, 0, 10)
		s.wait(3)
		s.text("smoker", s.slots())
	}},
	{"brewing", func(s *stage) {
		s.do(`setblock $8,0,10 brewing_stand{Items:[{Slot:0b,id:"minecraft:potion",count:1,components:{"minecraft:potion_contents":{potion:"minecraft:water"}}},{Slot:3b,id:"minecraft:nether_wart",count:1},{Slot:4b,id:"minecraft:blaze_powder",count:1}]}`)
		s.open(8, 0, 10)
		s.mark()
		s.wait(5)
		s.text("slots", s.slots())
		s.text("block", s.block(s.at(8, 0, 10)))
		e, ok := s.until(430, "container_set_slot", func(e event) bool { return e.words[2] == "0" })
		s.number("after", when(e, ok), 6)
		s.text("potion", strings.Join(e.words[min(len(e.words), 2):], " "))
	}},
	{"hopper", func(s *stage) {
		s.do("setblock $8,0,10 hopper", `setblock $8,1,10 chest{Items:[{Slot:0b,id:"minecraft:stone",count:20}]}`)
		s.open(8, 0, 10)
		s.mark()
		s.wait(60)
		n := 0
		var first, last float64
		for _, e := range s.seen("container_set_slot") {
			if e.words[2] == "0" {
				if n++; n == 1 {
					first = e.tick()
				}
				last = e.tick()
			}
		}
		s.number("items", float64(n), 1)
		s.number("rhythm", (last-first)/max(float64(n-1), 1), 0.4)
	}},
	{"hopper picks up", func(s *stage) {
		s.do("setblock $8,0,10 hopper")
		s.open(8, 0, 10)
		s.mark()
		s.do(`summon item $8.5,2,10.5 {Item:{id:"minecraft:dirt",count:5}}`)
		e, ok := s.until(60, "container_set_slot", func(e event) bool { return e.words[2] == "0" })
		s.number("after", when(e, ok), 5)
		s.wait(3)
		s.text("slots", s.slots())
	}},
	{"campfire cooks", func(s *stage) {
		s.do("setblock $8,0,10 campfire")
		s.hold("beef 2")
		s.press(8, 0, 10, geom.Up)
		s.mark()
		s.until(630, "add_entity", nil)
		s.wait(3)
		s.text("items", s.items())
	}},
	{"composter", func(s *stage) {
		s.do("setblock $8,0,10 composter[level=6]")
		s.hold("cake 3")
		s.mark()
		s.press(8, 0, 10, geom.Up)
		s.wait(3)
		s.text("full", s.block(s.at(8, 0, 10)))
		s.number("ready", s.turns(s.at(8, 0, 10), 60, "composter[level=8]"), 3)
		s.press(8, 0, 10, geom.Up)
		s.wait(4)
		s.text("items", s.items())
	}},
	{"dispenser", func(s *stage) {
		s.do(`setblock $8,0,10 dispenser[facing=up]{Items:[{Slot:0b,id:"minecraft:arrow",count:5}]}`, `setblock $10,0,10 dropper[facing=up]{Items:[{Slot:0b,id:"minecraft:stone",count:5}]}`)
		s.wait(3)
		s.mark()
		s.do("setblock $9,0,10 redstone_block")
		s.wait(12)
		var kinds []string
		for _, e := range s.seen("add_entity") {
			kinds = append(kinds, fmt.Sprintf("%s at %.0f", e.words[2], e.tick()))
			s.number("lift of "+e.words[2], e.number(7), 0.12)
		}
		s.number("things", float64(len(kinds)), 0)
	}},
}
