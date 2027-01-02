package game

import (
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
)

// TestPartsOfCommands has a line for everything that the game lends to execute, data, loot and function.
func TestPartsOfCommands(t *testing.T) {
	d := newDisk(testData())
	files := map[string]string{
		"data/minecraft/tags/function/load.json": `{"values":["a:load"]}`, "data/a/function/load.mcfunction": "whitelist list\ndata modify storage a:b load set value 1",
		"data/minecraft/tags/function/tick.json": `{"values":["a:tick"]}`, "data/a/function/tick.mcfunction": "data modify storage a:b tick set value 1",
		"data/a/predicate/cow.json":                   `{"condition":"entity_properties","entity":"this","predicate":{"type":"cow"}}`,
		"data/a/predicate/rain.json":                  `{"condition":"weather_check","raining":true}`,
		"data/minecraft/loot_table/entities/cow.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"stone"}]}]}`,
	}
	for _, path := range d.data.Dir("") {
		doc, _ := d.data.Files(path)
		files[path] = string(doc)
	}
	itemtest.Files(d.data, files)
	r := start(t, d, func(o *Options) { o.FunctionLevel = new(3) })
	alice := r.join("Alice").person().body.Entity
	cow := r.put("minecraft:cow", geom.Vec3{X: 9, Y: 4, Z: 9})
	r.do(func() {
		by := r.entities.Damage("minecraft:magic")
		by.By = alice
		r.entities.Hurt(cow, by, 1)
		r.entities.Lead(cow, alice)
	})
	r.run("scoreboard objectives add done dummy")
	try := func(line string) {
		t.Helper()
		r.run("scoreboard players reset it done")
		if answer := r.run("execute store success score it done run " + line); r.score("done", "it") != 1 {
			t.Errorf("%s: %s", line, answer)
		}
	}
	for _, line := range []string{
		"execute if data storage a:b load", "execute if data storage a:b tick",
		"execute as @e[predicate=a:cow] if predicate a:cow", "weather rain", "execute if predicate a:rain",
		"setblock 7 4 7 chest", "data merge block 7 4 7 {CustomName:\"b\"}", "loot insert 7 4 7 loot entities/cow", "execute if items block 7 4 7 container.* stone",
		"loot spawn 8 4 8 kill @e[type=cow,limit=1]", "execute if entity @e[type=item]",
		"loot replace entity Alice armor.head loot entities/cow", "execute if items entity Alice armor.head stone",
		"loot replace entity @e[type=cow] weapon.offhand loot entities/cow", "execute if items entity @e[type=cow] weapon.offhand stone",
		"data merge entity @e[type=cow,limit=1] {Tags:[\"b\"]}", "execute as @e[tag=b] on attacker if entity @s[name=Alice]", "execute as @e[tag=b] on leasher if entity @s[name=Alice]",
		"summon oak_boat 8 4 12 {Passengers:[{id:\"cow\",Pos:[8d,4d,12d]}]}", "execute as @e[type=oak_boat] on passengers if entity @s[type=cow]",
		"data modify storage a:b kept set value 1",
	} {
		try(line)
	}
	r.stop(server.ExitOK)
	r = start(t, d, nil)
	try("execute if data storage a:b kept")
}

// Whom "execute on" finds is what the official servers said.
func TestRelations(t *testing.T) {
	const (
		cow    = `summon cow 8 4 8 {UUID:[I;1,2,3,%d],Tags:["w"],NoAI:1b}` // each has its own, for the dead ones stay a while
		rider  = `,Tags:["v"],NoAI:%s,Passengers:[{id:"%s",Tags:["w"],NoAI:1b,NoGravity:1b}]}`
		saddle = `,Tags:["v"],Tame:1b,NoAI:1b,equipment:{saddle:{id:"saddle"}}}`
	)
	inHaste(t, 5, func(t *testing.T, r *rig, _ *host) {
		vex := r.data.Version.Protocol >= protocol26_2
		alice := r.join("Alice")
		run := func(line string) (ok bool) {
			t.Helper()
			r.do(func() { _, ok = r.commands.Run(r.commands.ConsoleSource(true), line) })
			return ok
		}
		find := func(what, relation string, want bool) {
			t.Helper()
			run("tag @e remove found")
			run("execute as @e[tag=v] on " + relation + " run tag @s add found")
			if found := run("execute if entity @e[tag=found,tag=w]"); found != want {
				t.Errorf("%s: on %s finds somebody: %v", what, relation, found)
			}
		}
		clean := func() {
			run("ride Alice dismount")
			run("kill @e[type=!player]")
			run("tag Alice add w")
			run("clear Alice")
			run("tp Alice 8 4 4")
		}
		run("execute in the_nether run forceload add 8 4")
		for i, x := range []struct {
			what          string // with a hole for the end of a UUID
			owner, origin bool
		}{
			{`wolf 9 4 9 {Owner:[I;1,2,3,%d]`, true, false}, {`horse 9 4 9 {Owner:[I;1,2,3,%d]`, true, false}, {`parrot 9 4 9 {Owner:[I;1,2,3,%d]`, true, false}, {`nautilus 9 4 9 {Owner:[I;1,2,3,%d]`, true, false}, {`cat 9 4 9 {Owner:[I;9,2,3,%d]`, false, false},
			{`ocelot 9 4 9 {Owner:[I;1,2,3,%d]`, false, false}, {`fox 9 4 9 {Owner:[I;1,2,3,%d]`, false, false}, {`pig 9 4 9 {Owner:[I;1,2,3,%d]`, false, false}, {`happy_ghast 9 9 9 {Owner:[I;1,2,3,%d]`, false, false},
			{`vex 9 4 9 {owner:[I;1,2,3,%d]`, vex, true}, {`vex 9 4 9 {Owner:[I;1,2,3,%d]`, false, false}, {`arrow 9 9 9 {Owner:[I;1,2,3,%d]`, false, true}, {`snowball 9 9 9 {Owner:[I;1,2,3,%d]`, false, true},
			{`shulker_bullet 9 9 9 {Owner:[I;1,2,3,%d]`, false, true}, {`llama_spit 9 9 9 {Owner:[I;1,2,3,%d]`, false, true}, {`dragon_fireball 9 9 9 {Owner:[I;1,2,3,%d]`, false, true}, {`evoker_fangs 9 4 9 {warmup:1000,Owner:[I;1,2,3,%d]`, false, true},
			{`area_effect_cloud 9 4 9 {Duration:1000,Owner:[I;1,2,3,%d]`, false, true}, {`item 9 4 9 {Thrower:[I;1,2,3,%d],Item:{id:"stone"}`, false, true}, {`tnt 9 4 9 {fuse:1000,owner:[I;1,2,3,%d]`, false, true},
		} {
			for j, dimension := range []string{"overworld", "the_nether"} {
				clean()
				id := 100*(j+1) + i
				if !run("execute in "+dimension+" run "+fmt.Sprintf(cow, id)) || !run("summon "+fmt.Sprintf(x.what, id)+`,Tags:["v"],NoAI:1b,NoGravity:1b}`) {
					t.Fatalf("%s or its owner in %s do not appear", x.what, dimension)
				}
				find(x.what+" with somebody in "+dimension, "owner", x.owner)
				find(x.what+" with somebody in "+dimension, "origin", x.origin)
			}
		}
		for i, x := range []struct {
			who, what     string
			owner, origin bool
		}{
			{"armor_stand", `wolf 9 4 9 {Owner:[I;1,2,3,%d]`, true, false}, {"marker", `wolf 9 4 9 {Owner:[I;1,2,3,%d]`, false, false}, {"armor_stand", `vex 9 4 9 {owner:[I;1,2,3,%d]`, vex, vex},
			{"marker", `arrow 9 9 9 {Owner:[I;1,2,3,%d]`, false, true}, {"marker", `item 9 4 9 {Thrower:[I;1,2,3,%d],Item:{id:"stone"}`, false, true}, {"marker", `tnt 9 4 9 {fuse:1000,owner:[I;1,2,3,%d]`, false, false},
			{"marker", `evoker_fangs 9 4 9 {warmup:1000,Owner:[I;1,2,3,%d]`, false, false}, {"marker", `area_effect_cloud 9 4 9 {Duration:1000,Owner:[I;1,2,3,%d]`, false, false}, {"marker", `llama_spit 9 9 9 {Owner:[I;1,2,3,%d]`, false, true},
		} {
			clean()
			run(strings.Replace(fmt.Sprintf(cow, 300+i), "cow", x.who, 1))
			run("summon " + fmt.Sprintf(x.what, 300+i) + `,Tags:["v"],NoAI:1b,NoGravity:1b}`)
			find(x.what+" with "+x.who, "owner", x.owner)
			find(x.what+" with "+x.who, "origin", x.origin)
		}
		for _, x := range []struct {
			vehicle, still, by string
			want               bool
		}{
			{"cow", "0b", "zombie", true}, {"cow", "1b", "zombie", false}, {"cow", "0b", "armor_stand", false}, {"oak_boat", "0b", "item_display", false}, {"minecart", "0b", "zombie", false},
			{"oak_boat", "0b", "armor_stand", r.data.Version.Protocol < protocol26_3}, {"oak_boat", "0b", "cow", r.data.Version.Protocol < protocol26_3}, {"cow", "0b", "slime", false},
		} {
			clean()
			run("summon " + x.vehicle + ` 9 4 9 {a:1` + fmt.Sprintf(rider, x.still, x.by))
			find(x.by+" on "+x.vehicle, "controller", x.want)
		}
		for _, x := range []struct {
			vehicle, held string
			want          bool
		}{
			{"horse", "", true}, {"camel", "", true}, {"zombie_nautilus", "", true}, {"llama", "", false}, {"camel 9 4 9 {Age:-9000", "", false},
			{"pig", "", false}, {"pig", "carrot_on_a_stick", true}, {"strider", "carrot_on_a_stick", false}, {"strider", "warped_fungus_on_a_stick", true}, {"happy_ghast", "", false},
			{`happy_ghast 9 4 9 {equipment:{body:{id:"white_harness"}}`, "", true},
		} {
			clean()
			line := x.vehicle
			if !strings.Contains(line, "{") {
				line += " 9 4 9 {a:1"
			}
			if strings.Contains(line, "equipment") {
				line += `,Tags:["v"],NoAI:1b}`
			} else {
				line += saddle
			}
			run("summon " + line)
			if x.held != "" {
				run("item replace entity Alice weapon.offhand with " + x.held)
			}
			run("ride Alice mount @e[tag=v,limit=1]")
			find("Alice on "+line+" with "+x.held, "controller", x.want)
		}

		clean()
		run("summon tnt 9 4 9 {fuse:1000}")
		r.do(func() { // before the TNT ticks again
			src := r.commands.ConsoleSource(true)
			r.commands.Run(src, "data modify entity @e[type=tnt,limit=1] owner set from entity Alice UUID")
			if _, ok := r.commands.Run(src, "execute as @e[type=tnt] on origin if entity @s[name=Alice]"); !ok {
				t.Error("TNT has forgotten who lit it")
			}
		})

		clean()
		run(fmt.Sprintf(cow, 20))
		run(`summon pig 9 4 9 {Tags:["v"],NoAI:1b}`)
		run("damage @e[tag=v,limit=1] 1 mob_attack by @e[type=cow,limit=1]")
		find("a pig", "attacker", true)
		run("execute in the_nether run tp @e[tag=w,type=cow] 8 4 8")
		find("a pig", "attacker", true)
		run("tag @e[type=cow] remove w")
		run("damage @e[tag=v,limit=1] 1 mob_attack_no_aggro by Alice")
		find("a pig that is not angry", "attacker", false)

		id := entity.UUID(alice.person().body.UUID)
		click := make([]string, 4)
		for i := range click {
			click[i] = fmt.Sprint(int32(binary.BigEndian.Uint32(id[4*i:])))
		}
		for i, x := range []struct{ kept, relation string }{{"attack", "attacker"}, {"interaction", "target"}} {
			clean()
			run(`summon interaction 9 4 9 {Tags:["v"],` + x.kept + `:{player:[I;` + strings.Join(click, ",") + `],timestamp:5L}}`)
			find("an interaction", x.relation, true)
			clean()
			run(fmt.Sprintf(cow, 21+i))
			run(`summon interaction 9 4 9 {Tags:["v"],` + x.kept + `:{player:[I;1,2,3,` + fmt.Sprint(21+i) + `],timestamp:5L}}`)
			find("an interaction that a cow has touched", x.relation, false)
			clean()
			run(`summon interaction 9 4 9 {Tags:["v"]}`)
			find("a new interaction", x.relation, false)
		}
	})
}

// What fits into which slot is what the official servers said.
func TestSlotsOfEntities(t *testing.T) {
	inHaste(t, 5, func(t *testing.T, r *rig, _ *host) {
		r.join("Alice")
		run := func(line string) (ok bool) {
			t.Helper()
			r.do(func() { _, ok = r.commands.Run(r.commands.ConsoleSource(true), line) })
			return ok
		}
		bag, piglin := "mob.inventory.", r.data.Version.Protocol >= protocol26_1
		if !piglin {
			bag = "villager."
		}
		for _, x := range []struct {
			who, slot, with string
			want            bool
		}{
			{"zombie", "armor.head", "stone", true}, {"zombie", "armor.chest", "stone", false}, {"zombie", "armor.chest", "diamond_chestplate", true}, {"zombie", "armor.feet", "diamond_chestplate", false},
			{"zombie", "weapon.offhand", "stone", true}, {"zombie", "armor.body", "wolf_armor", true}, {"zombie", "armor.body", "stone", false}, {"zombie", "saddle", "saddle", true}, {"zombie", "contents", "stone", false},
			{"armor_stand", "armor.legs", "diamond_leggings", true}, {"armor_stand", "armor.body", "wolf_armor", false}, {"armor_stand", "saddle", "saddle", false}, {"armor_stand", "saddle", "air", true},
			{"nautilus", "saddle", "saddle", false}, {"nautilus {Owner:[I;1,2,3,4]", "saddle", "saddle", true}, {"zombie_nautilus", "armor.body", "diamond_nautilus_armor", false},
			{"donkey", "saddle", "saddle", false}, {"mule {Tame:1b", "saddle", "saddle", true}, {"horse", "saddle", "saddle", true}, {"horse", "horse.chest", "chest", false},
			{"donkey", "horse.0", "stone", false}, {"donkey {ChestedHorse:1b", "horse.14", "stone", true}, {"llama {ChestedHorse:1b,Strength:2", "horse.5", "stone", true}, {"llama {ChestedHorse:1b,Strength:2", "horse.6", "stone", false},
			{"mule", "horse.chest", "stone", false}, {"mule", "horse.chest", "chest", true}, {"mule {ChestedHorse:1b", "horse.chest", "air", true},
			{"villager", bag + "7", "stone", true}, {"wandering_trader", bag + "7", "stone", true}, {"pillager", bag + "4", "stone", true}, {"pillager", bag + "5", "stone", false}, {"piglin", bag + "7", "stone", piglin}, {"allay", bag + "0", "stone", false},
			{"item_frame", "contents", "stone", true}, {"item_display", "container.0", "stone", true}, {"item_display", "container.1", "stone", false}, {`item {Item:{id:"dirt"}`, "contents", "stone", true}, {"trident", "contents", "stone", true}, {"snowball", "contents", "stone", false},
			{"mannequin", "weapon", "stone", true}, {"mannequin", "weapon.offhand", "stone", true}, {"mannequin", "armor.head", "stone", true}, {"mannequin", "armor.chest", "elytra", true}, {"mannequin", "armor.chest", "stone", false},
			{"mannequin", "armor.legs", "diamond_leggings", true}, {"mannequin", "armor.feet", "diamond_boots", true}, {"mannequin", "armor.feet", "diamond_leggings", false}, {"mannequin", "saddle", "saddle", true}, {"mannequin", "saddle", "stone", false},
			{"mannequin", "armor.body", "iron_horse_armor", true}, {"mannequin", "armor.body", "white_carpet", true}, {"mannequin", "armor.body", "wolf_armor", true}, {"mannequin", "armor.body", "stone", false}, {"mannequin", "contents", "stone", false},
			{"mannequin", "inventory.0", "stone", false}, {`mannequin {equipment:{saddle:{id:"saddle"}}`, "saddle", "air", true}, {"chest_minecart", "container.26", "stone", true}, {"hopper_minecart", "container.5", "stone", false}, {"painting", "contents", "stone", false},
			{"sulfur_cube", "armor.body", "dirt", true}, {"sulfur_cube", "armor.body", "oak_planks", true}, {"sulfur_cube", "armor.body", "wolf_armor", true}, {"sulfur_cube", "armor.body", "stick", false}, {"sulfur_cube", "armor.body", "bookshelf", false},
			{"sulfur_cube", "armor.head", "dirt", true}, {"sulfur_cube", "saddle", "dirt", false}, {"cow", "armor.body", "dirt", false}, {"slime", "armor.body", "dirt", false},
		} {
			if x.who == "sulfur_cube" && r.data.ID("minecraft:entity_type", "minecraft:sulfur_cube") < 0 {
				continue
			}
			run("kill @e[tag=v]")
			run("tag @e remove v")
			kind, data, _ := strings.Cut(x.who, " {")
			if data != "" {
				data += ","
			}
			if !run("summon " + kind + " 9 4 9 {" + data + `Tags:["v"],NoAI:1b,NoGravity:1b,Facing:3b,facing:3b,Invulnerable:1b}`) {
				t.Fatalf("%s does not appear", x.who)
			}
			if got := run("item replace entity @e[tag=v,limit=1] " + x.slot + " with " + x.with); got != x.want {
				t.Errorf("%s takes %s at %s: %v", x.who, x.with, x.slot, got)
			}
			if got := run("execute if items entity @e[tag=v] " + x.slot + " " + x.with); x.want && x.with != "air" && !got {
				t.Errorf("%s does not have %s at %s", x.who, x.with, x.slot)
			}
		}
		for _, x := range []struct {
			slot, with string
			want       bool
		}{
			{"armor.chest", "stone", false}, {"armor.chest", "elytra", true}, {"armor.chest", "air", true}, {"armor.head", "stone", true}, {"player.crafting.3", "stone", true}, {"horse.4", "stone", false}, {"player.cursor", "stone", true},
			{"armor.body", "stone", false}, {"armor.body", "iron_horse_armor", true}, {"saddle", "stone", false}, {"saddle", "saddle", true},
			{"container.41", "stone", false}, {"container.42", "stone", false},
			{"container.35", "stone", true}, {"container.36", "stone", false}, {"enderchest.26", "stone", true},
		} {
			if got := run("item replace entity Alice " + x.slot + " with " + x.with); got != x.want {
				t.Errorf("Alice takes %s at %s: %v", x.with, x.slot, got)
			}
			if got := run("execute if items entity Alice " + x.slot + " " + x.with); x.want && x.with != "air" && !got {
				t.Errorf("Alice does not have %s at %s", x.with, x.slot)
			}
		}

		if !run("loot replace entity Alice armor.feet 8 loot {}") ||
			run("execute if items entity Alice armor.body *") || run("execute if items entity Alice saddle *") {
			t.Error("replacing equipment with empty loot left items in the extra slots")
		}

		// A chest goes with all that is in it, and a flying thing without an item looks as usual.
		for _, line := range []string{
			`summon donkey 9 4 9 {Tags:["d"],NoAI:1b,ChestedHorse:1b,Items:[{Slot:3b,id:"stone",count:5}]}`, `execute if items entity @e[tag=d] horse.3 stone`, `execute if items entity @e[tag=d] horse.chest chest`,
			`item replace entity @e[tag=d] horse.chest with chest`, `execute if items entity @e[tag=d] horse.3 stone`,
			`item replace entity @e[tag=d] horse.chest with air`, `execute unless items entity @e[tag=d] horse.chest *`, `execute unless data entity @e[tag=d,limit=1] Items`,
			`item replace entity @e[tag=d] horse.chest with chest`, `execute unless items entity @e[tag=d] horse.* *`,
			`summon arrow 9 9 9 {Tags:["a"],NoGravity:1b}`, `execute if items entity @e[tag=a] contents arrow`, `item replace entity @e[tag=a] contents with stone 5`, `execute if data entity @e[tag=a,limit=1] item{count:5}`,
			`item replace entity @e[tag=a] contents with air`, `execute if items entity @e[tag=a] contents arrow`,
			`summon fireball 9 20 9 {Tags:["b"]}`, `execute if items entity @e[tag=b] contents fire_charge`, `item replace entity @e[tag=b] contents with stone 5`, `execute if data entity @e[tag=b,limit=1] Item{id:"minecraft:stone",count:1}`,
			`item replace entity @e[tag=b] contents with air`, `execute if items entity @e[tag=b] contents fire_charge`,
			`summon mannequin 9 4 9 {Tags:["m"],equipment:{head:{id:"minecraft:stone"}}}`, `item replace entity @e[tag=m] weapon with dirt 5`, `execute if data entity @e[tag=m,limit=1] equipment{mainhand:{id:"minecraft:dirt",count:5},head:{id:"minecraft:stone"}}`,
			`item replace entity @e[tag=m] weapon with air`, `execute unless data entity @e[tag=m,limit=1] equipment.mainhand`, `item replace entity @e[tag=m] armor.head with air`, `execute unless data entity @e[tag=m,limit=1] equipment`,
			`summon item_display 9 4 9 {Tags:["c"],item:{id:"dirt"}}`, `item replace entity @e[tag=c] contents with air`, `execute unless items entity @e[tag=c] contents *`,
		} {
			if !run(line) {
				t.Errorf("%s fails", line)
			}
		}
	})
}

// What the surroundings say goes with the time and the weather.
func TestSurroundingsChange(t *testing.T) {
	inHaste(t, 1, func(t *testing.T, r *rig, _ *host) {
		if r.data.Version.Protocol < protocol26_4 {
			return
		}
		r.run("scoreboard objectives add light dummy")
		light := func(now string) int32 {
			r.run(now)
			r.run(`execute store result score #sky light run compute default float {type:"environment_attribute",attribute:"gameplay/sky_light_level"}`)
			return r.score("light", "#sky")
		}
		r.run("weather clear")
		if day, night := light("time set noon"), light("time set midnight"); day != 15 || night != 4 {
			t.Errorf("the light of the sky is %d by day and %d at night", day, night)
		}
	})
}
