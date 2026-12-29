package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/server"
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
		"summon oak_boat 8 4 12 {Passengers:[{id:\"cow\",Pos:[8d,4d,12d]}]}", "execute as @e[type=oak_boat] on controller if entity @s[type=cow]",
		"data modify storage a:b kept set value 1",
	} {
		try(line)
	}
	r.stop(server.ExitOK)
	r = start(t, d, nil)
	try("execute if data storage a:b kept")
}
