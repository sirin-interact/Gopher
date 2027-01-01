package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// machine builds something, sets it off and follows some of its blocks.
func machine(name string, ticks int, build []string, trigger string, places ...[3]int32) scene {
	return scene{name, func(s *stage) {
		s.do("gamemode creative", "tp @s $8.5,2,3.5")
		s.do(build...)
		s.wait(12)
		s.follow(trigger, ticks, places...)
		for _, p := range places {
			s.text(fmt.Sprintf("at last %d,%d,%d", p[0], p[1], p[2]), s.block(s.at(p[0], p[1], p[2])))
		}
	}}
}

var wiring = []scene{
	machine("repeater", 30, []string{"setblock $9,0,10 repeater[facing=west,delay=1]", "setblock $10,0,10 redstone_wire", "setblock $11,0,10 repeater[facing=west,delay=4]", "setblock $12,0,10 redstone_lamp"},
		"setblock $8,0,10 redstone_block", [3]int32{9, 0, 10}, [3]int32{11, 0, 10}, [3]int32{12, 0, 10}),
	machine("lamp goes out", 20, []string{"setblock $8,0,10 redstone_block", "setblock $9,0,10 redstone_lamp"}, "setblock $8,0,10 air", [3]int32{9, 0, 10}),
	machine("wire", 10, []string{"fill $8,0,10 $20,0,10 redstone_wire"}, "setblock $7,0,10 redstone_block", [3]int32{8, 0, 10}, [3]int32{14, 0, 10}, [3]int32{20, 0, 10}),
	machine("redstone torch", 20, []string{"setblock $8,0,10 stone", "setblock $8,1,10 redstone_torch", "setblock $9,0,10 redstone_wire"}, "setblock $10,0,10 redstone_block", [3]int32{8, 1, 10}),
	machine("piston", 20, []string{"setblock $8,0,10 piston[facing=up]", "setblock $8,1,10 stone"}, "setblock $9,0,10 redstone_block", [3]int32{8, 0, 10}, [3]int32{8, 1, 10}, [3]int32{8, 2, 10}),
	machine("sticky piston pulls", 20, []string{"setblock $9,0,10 redstone_block", "setblock $8,0,10 sticky_piston[facing=up]", "setblock $8,2,10 stone"}, "setblock $9,0,10 air", [3]int32{8, 0, 10}, [3]int32{8, 1, 10}, [3]int32{8, 2, 10}),
	machine("observer", 20, []string{"setblock $8,0,10 observer[facing=up]", "setblock $8,1,10 stone"}, "setblock $8,1,10 dirt", [3]int32{8, 0, 10}),
	machine("button", 50, []string{"setblock $8,0,10 stone_button[face=floor,powered=true]", "setblock $9,0,10 redstone_wire"}, "list", [3]int32{8, 0, 10}),
	machine("clock of comparators", 40, []string{"setblock $8,0,10 comparator[facing=north,mode=subtract]", "setblock $8,0,11 redstone_wire", "setblock $9,0,11 redstone_wire", "setblock $9,0,10 redstone_wire"}, "setblock $8,0,9 redstone_block", [3]int32{8, 0, 11}, [3]int32{8, 0, 10}),
	machine("falling sand", 40, []string{"setblock $8,6,10 stone", "setblock $8,7,10 sand"}, "setblock $8,6,10 air", [3]int32{8, 7, 10}, [3]int32{8, 0, 10}),
	machine("doors", 10, []string{"setblock $8,0,10 iron_door[half=lower]", "setblock $8,1,10 iron_door[half=upper]", "setblock $9,0,12 iron_trapdoor", "setblock $9,0,11 stone"}, "setblock $9,0,10 redstone_block", [3]int32{8, 0, 10}, [3]int32{8, 1, 10}),
	{"pressure plate", func(s *stage) {
		s.do("setblock $8,0,10 stone_pressure_plate", "setblock $9,0,10 redstone_lamp")
		s.wait(5)
		s.mark()
		s.do("tp @s $8.5,0,10.5")
		s.number("pressed", s.turns(s.at(8, 0, 10), 20, "stone_pressure_plate[powered=true"), 3)
		s.do("tp @s $8.5,0,7.5")
		s.number("released", s.turns(s.at(8, 0, 10), 60, "stone_pressure_plate[powered=false"), 6)
		s.number("lamp off", s.turns(s.at(9, 0, 10), 60, "redstone_lamp[lit=false"), 3)
	}},
	{"lever and door by hand", func(s *stage) {
		s.do("setblock $8,0,10 lever[face=floor]", "setblock $9,0,10 redstone_lamp", "setblock $7,0,10 oak_door[half=lower]", "setblock $7,1,10 oak_door[half=upper]")
		s.wait(5)
		s.mark()
		s.press(8, 0, 10, geom.Up)
		s.wait(3)
		s.text("lamp", s.block(s.at(9, 0, 10)))
		s.press(7, 0, 10, geom.North)
		s.wait(3)
		s.text("door", s.block(s.at(7, 0, 10))+s.block(s.at(7, 1, 10)))
		s.text("told", s.told(0))
	}},
}

var flowing = []scene{
	machine("water flows", 60, nil, "setblock $8,0,10 water", [3]int32{9, 0, 10}, [3]int32{10, 0, 10}, [3]int32{12, 0, 10}, [3]int32{14, 0, 10}, [3]int32{15, 0, 10}, [3]int32{16, 0, 10}, [3]int32{9, 0, 11}),
	machine("water dries up", 90, []string{"setblock $8,0,10 water", "say x"}, "setblock $8,0,10 air", [3]int32{9, 0, 10}, [3]int32{10, 0, 10}),
	machine("water dries up between stones", 60, []string{"setblock $9,0,10 stone", "setblock $8,0,12 stone", "setblock $8,0,10 water", "say x"}, "setblock $8,0,10 air",
		[3]int32{7, 0, 10}, [3]int32{8, 0, 9}, [3]int32{8, 0, 11}, [3]int32{7, 0, 9}, [3]int32{7, 0, 11}, [3]int32{9, 0, 9}, [3]int32{9, 0, 11}, [3]int32{6, 0, 10}, [3]int32{8, 0, 8}),
	machine("lava flows", 130, nil, "setblock $8,0,10 lava", [3]int32{9, 0, 10}, [3]int32{10, 0, 10}, [3]int32{11, 0, 10}, [3]int32{12, 0, 10}),
	machine("water falls", 40, []string{"setblock $8,5,10 stone"}, "setblock $8,6,10 water", [3]int32{9, 6, 10}, [3]int32{9, 3, 10}, [3]int32{9, 0, 10}, [3]int32{10, 0, 10}),
	machine("water finds a hole", 60, []string{"setblock $12,-1,10 air"}, "setblock $8,0,10 water", [3]int32{9, 0, 10}, [3]int32{11, 0, 10}, [3]int32{8, 0, 11}, [3]int32{7, 0, 10}, [3]int32{12, -1, 10}),
	machine("cobblestone", 60, []string{"setblock $8,0,10 lava"}, "setblock $9,0,10 water", [3]int32{8, 0, 10}),
	machine("obsidian and stone", 60, []string{"setblock $10,0,10 lava", "setblock $8,-1,12 lava"}, "setblock $8,0,10 water", [3]int32{10, 0, 10}, [3]int32{9, 0, 10}, [3]int32{8, -1, 12}),
	machine("endless water", 30, []string{"fill $7,-1,10 $9,-1,10 air", "setblock $7,-1,10 water"}, "setblock $9,-1,10 water", [3]int32{8, -1, 10}),
	machine("sponge", 10, []string{"fill $6,0,8 $10,2,12 water"}, "setblock $8,1,10 sponge", [3]int32{8, 1, 10}, [3]int32{8, 0, 10}, [3]int32{6, 0, 8}),
	{"sponge in the deep", func(s *stage) {
		s.do("gamemode creative", "tp @s $8.5,0,1.5", "fill $2,0,3 $14,6,15 water")
		s.wait(4)
		s.must(s.Command(s.places("setblock $8,3,9 sponge")))
		s.within(func() bool { return s.block(s.at(8, 2, 9)) == "air" }, "the sponge stays dry")
		var dry []string
		for y := range int32(7) {
			for x := int32(2); x <= 14; x++ {
				for z := int32(3); z <= 15; z++ {
					if s.block(s.at(x, y, z)) == "air" {
						dry = append(dry, fmt.Sprint(x-8, y-3, z-9))
					}
				}
			}
		}
		s.text("dry", strings.Join(dry, ", "))
	}},
	machine("concrete", 10, []string{"setblock $8,0,10 white_concrete_powder"}, "setblock $9,0,10 water", [3]int32{8, 0, 10}),
	machine("fire goes out", 5, []string{"setblock $8,0,10 fire"}, "setblock $8,-1,10 air", [3]int32{8, 0, 10}),
	{"farmland next to water", func(s *stage) {
		s.do("setblock $10,-1,10 water", "setblock $8,-1,10 farmland", "gamerule random_tick_speed 400")
		s.wait(20)
		s.do("gamerule random_tick_speed 0")
		s.text("farmland", s.block(s.at(8, -1, 10)))
	}},
}

// grows lets time run fast and tells what a plant became.
func grows(name string, build []string, places ...[3]int32) scene {
	return scene{"grow " + name, func(s *stage) {
		s.do(build...)
		s.do("time set noon", "gamerule random_tick_speed 1500")
		s.wait(60)
		s.do("gamerule random_tick_speed 0", "time set midnight")
		s.wait(3)
		for _, p := range places {
			s.text(fmt.Sprintf("%d,%d,%d", p[0], p[1], p[2]), s.block(s.at(p[0], p[1], p[2])))
		}
	}}
}

var growing = []scene{
	grows("wheat", []string{"setblock $10,-1,10 water", "setblock $8,-1,10 farmland[moisture=7]", "setblock $8,0,10 wheat"}, [3]int32{8, 0, 10}, [3]int32{8, -1, 10}),
	grows("sugar cane", []string{"setblock $9,-1,10 water", "setblock $8,0,10 sugar_cane"}, [3]int32{8, 0, 10}, [3]int32{8, 1, 10}, [3]int32{8, 2, 10}, [3]int32{8, 3, 10}),
	grows("cactus", []string{"setblock $8,-1,10 sand", "setblock $8,0,10 cactus"}, [3]int32{8, 1, 10}),
	grows("grass", []string{"setblock $8,-1,10 dirt", "setblock $10,-1,10 grass_block", "setblock $10,0,10 stone"}, [3]int32{8, -1, 10}, [3]int32{10, -1, 10}),
	grows("ice", []string{"setblock $8,0,10 ice", "setblock $8,0,11 torch", "setblock $11,0,10 snow", "setblock $11,0,11 glowstone"}, [3]int32{11, 0, 10}),
	grows("leaves", []string{"setblock $8,4,10 oak_leaves[distance=7,persistent=false]", "setblock $10,4,10 oak_leaves[persistent=true]"}, [3]int32{8, 4, 10}, [3]int32{10, 4, 10}),
	grows("nether wart", []string{"setblock $8,-1,10 soul_sand", "setblock $8,0,10 nether_wart"}, [3]int32{8, 0, 10}),
	grows("bamboo", []string{"setblock $8,0,10 bamboo"}, [3]int32{8, 0, 10}),
	grows("kelp", []string{"fill $7,-1,9 $9,-1,11 stone", "fill $7,0,9 $9,4,11 glass", "fill $8,0,10 $8,3,10 water", "setblock $8,0,10 kelp"}, [3]int32{8, 0, 10}, [3]int32{8, 1, 10}),
	grows("copper", []string{"setblock $8,0,10 oxidized_copper", "setblock $10,0,10 waxed_copper_block"}, [3]int32{8, 0, 10}, [3]int32{10, 0, 10}),
	{"bone meal on grass", func(s *stage) {
		s.hold("bone_meal 4")
		s.mark()
		s.press(8, -1, 10, geom.Up)
		s.wait(4)
		s.text("told", s.told(0))
		s.number("left", float64(s.Held().Count), 0)
	}},
}

var storing = []scene{
	{"chest clicks", func(s *stage) {
		s.do(`setblock $8,0,10 chest{Items:[{Slot:0b,id:"minecraft:stone",count:64},{Slot:1b,id:"minecraft:dirt",count:33},{Slot:5b,id:"minecraft:stone",count:10},{Slot:9b,id:"minecraft:iron_sword",count:1}]}`,
			"give @s oak_log 40", "give @s stone 20")
		s.mark()
		s.open(8, 0, 10)
		s.wait(3)
		var opened []string
		for _, e := range s.seen("open_screen", "sound", "block_event") {
			opened = append(opened, e.packet+" "+e.words[min(1, len(e.words)-1)])
		}
		s.text("opened", strings.Join(opened, ", "))
		look := func(name string, list ...[3]int) {
			clicks(s, list...)
			s.wait(2)
			c := s.Cursor()
			s.text(name, fmt.Sprint(s.slots(), " | ", c.Count))
		}
		look("take half", [3]int{1, right, pick})
		look("put one", [3]int{2, right, pick}, [3]int{3, right, pick})
		look("put down", [3]int{4, left, pick})
		look("shift", [3]int{0, left, shift})
		look("shift back", [3]int{54, left, shift})
		look("number key", [3]int{9, 4, swap})
		look("off hand", [3]int{1, 40, swap})
		look("gather", [3]int{5, left, pick}, [3]int{5, left, gather})
		look("throw one", [3]int{client.Outside, right, pick})
		look("throw all", [3]int{client.Outside, left, pick})
		look("throw by key", [3]int{55, 0, throw}, [3]int{55, 1, throw})
		look("drag", [3]int{54, left, pick}, [3]int{client.Outside, 0, drag}, [3]int{10, 1, drag}, [3]int{11, 1, drag}, [3]int{12, 1, drag}, [3]int{client.Outside, 2, drag})
	}},
	{"crafting table", func(s *stage) {
		s.do("setblock $8,0,10 crafting_table", "give @s oak_log 8", "give @s stick 2")
		s.open(8, 0, 10)
		s.wait(3)
		clicks(s, [3]int{37, left, pick}, [3]int{1, right, pick}, [3]int{2, right, pick})
		s.wait(3)
		s.text("result", s.slots())
		clicks(s, [3]int{37, left, pick}, [3]int{0, left, shift})
		s.wait(3)
		s.text("after", s.slots())
		s.must(s.CloseWindow())
		s.wait(4)
		s.text("closed", s.slots())
	}},
	{"inventory crafting", func(s *stage) {
		s.do("give @s oak_log 8")
		clicks(s, [3]int{36, left, pick}, [3]int{1, right, pick}, [3]int{2, right, pick})
		s.wait(3)
		s.text("result", s.slots())
		clicks(s, [3]int{0, left, pick})
		s.wait(3)
		s.text("taken", fmt.Sprint(s.slots(), " | ", s.Cursor().Count))
	}},
	{"armor by shift", func(s *stage) {
		s.do("give @s iron_helmet", "give @s iron_boots", "give @s shield", "give @s iron_chestplate")
		s.mark()
		clicks(s, [3]int{36, left, shift}, [3]int{37, left, shift}, [3]int{38, left, shift}, [3]int{39, left, shift})
		s.wait(4)
		s.text("slots", s.slots())
		var list []string
		for _, e := range s.seen("update_attributes") {
			list = append(list, strings.Join(e.words[1:], " "))
		}
		s.text("attributes", strings.Join(list, "; "))
		s.text("told", s.told(0))
	}},
	{"ender chest and shulker box", func(s *stage) {
		s.do("setblock $8,0,10 ender_chest", `setblock $6,0,10 shulker_box{Items:[{Slot:0b,id:"minecraft:stone",count:3}]}`)
		s.open(8, 0, 10)
		s.must(s.CloseWindow())
		s.wait(4)
		s.open(6, 0, 10)
		s.wait(3)
		s.text("shulker", s.slots())
		s.must(s.CloseWindow())
		s.do("effect give @s haste 1000 255")
		s.mark()
		s.dig(6, 0, 10)
		s.wait(8)
		s.text("drops", s.items())
	}},
	{"items merge", func(s *stage) {
		for i := range 3 {
			s.do(fmt.Sprintf(`summon item $%g,0.2,13.5 {Item:{id:"minecraft:dirt",count:%d}}`, 8.5+float64(i)*0.4, 10+i))
		}
		s.wait(60)
		n := 0
		for _, e := range s.Entities() {
			if e.Type == "minecraft:item" && math.Abs(s.x(e.Pos.X)-8.5) < 4 {
				n++
			}
		}
		s.number("piles", float64(n), 0)
	}},
	{"item pickup", func(s *stage) {
		s.mark()
		s.do(`summon item $8.5,0.2,8.9 {Item:{id:"minecraft:dirt",count:5}}`)
		e, ok := s.until(60, "take_item_entity", nil)
		s.number("picked up", when(e, ok), 3)
		s.wait(3)
		s.text("slots", s.slots())
		s.do("clear @s")
		s.wait(2)
		s.do("give @s dirt 5")
		s.mark()
		s.must(s.Drop(true))
		e, ok = s.until(20, "add_entity", nil)
		s.number("speed", math.Hypot(e.number(6), e.number(8)), 0.05)
		s.number("lift", e.number(7), 0.05)
		s.number("height", e.number(4)-ground, 0.05)
		s.wait(60)
		s.text("back", s.slots())
	}},
	{"experience", func(s *stage) {
		s.mark()
		s.do("summon experience_orb $8.5,0,9.5 {Value:37}")
		e, ok := s.until(80, "set_experience", nil)
		s.number("after", when(e, ok), 15)
		s.wait(3)
		s.text("experience", strings.Join(s.last("set_experience").words, " "))
		s.do("xp add @s 1000 points")
		s.wait(2)
		s.text("levels", strings.Join(s.last("set_experience").words, " "))
		s.text("told", s.told(0))
	}},
	{"anvil", func(s *stage) {
		s.do("setblock $8,0,10 anvil", "give @s iron_sword[damage=100]", "give @s iron_ingot 5", "xp set @s 30 levels")
		s.open(8, 0, 10)
		s.wait(3)
		s.mark()
		clicks(s, [3]int{30, left, shift}, [3]int{31, left, shift})
		s.wait(4)
		s.text("slots", s.slots())
		s.text("cost", strings.Join(s.last("container_set_data").words, " "))
		clicks(s, [3]int{2, left, shift})
		s.wait(4)
		s.text("after", s.slots())
		s.text("levels", strings.Join(s.last("set_experience").words, " "))
	}},
	{"enchanting", func(s *stage) {
		s.do("setblock $8,0,10 enchanting_table", "give @s diamond_sword", "give @s lapis_lazuli 5", "xp set @s 30 levels", "fill $6,0,12 $10,1,12 bookshelf", "fill $6,0,8 $6,1,12 bookshelf")
		s.open(8, 0, 10)
		s.wait(3)
		s.mark()
		clicks(s, [3]int{29, left, shift}, [3]int{30, left, shift})
		s.wait(4)
		s.text("slots", s.slots())
		s.must(s.Choose(0))
		s.wait(4)
		s.text("levels", s.last("set_experience").word(1))
	}},
	{"grindstone and stonecutter", func(s *stage) {
		s.do("setblock $8,0,10 grindstone[face=floor]", "give @s diamond_sword[enchantments={sharpness:3}]", "give @s stone 3", "setblock $6,0,10 stonecutter")
		s.open(8, 0, 10)
		s.wait(3)
		clicks(s, [3]int{30, left, shift})
		s.wait(3)
		s.text("grindstone", s.slots())
		clicks(s, [3]int{2, left, shift})
		s.wait(3)
		s.text("after", s.slots())
		s.must(s.CloseWindow())
		s.open(6, 0, 10)
		s.wait(3)
		clicks(s, [3]int{30, left, shift})
		s.must(s.Choose(0))
		s.wait(4)
		s.text("stonecutter", s.slots())
	}},
}

func (s *stage) last(packet string) event {
	list := s.seen(packet)
	if len(list) == 0 {
		return event{}
	}
	return list[len(list)-1]
}
