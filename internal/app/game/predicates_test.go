package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestPredicatesOfPlaces asks where a cow is, which stands in the west of its block.
func TestPredicatesOfPlaces(t *testing.T) {
	r := start(t, newDisk(testData(map[string]string{
		"data/a/predicate/west.json":  `{"condition":"location_check","predicate":{"position":{"x":{"max":9.3}}}}`,
		"data/a/predicate/here.json":  `{"condition":"location_check","predicate":{"dimension":"overworld","smokey":false}}`,
		"data/a/predicate/below.json": `{"condition":"location_check","predicate":{"dimension":"the_nether"}}`,
		"data/a/predicate/cow.json":   `{"condition":"entity_properties","entity":"this","predicate":{"location":{"dimension":"overworld","smokey":false}}}`,
		"data/a/predicate/near.json":  `{"condition":"entity_properties","entity":"this","predicate":{"distance":{"absolute":{"max":1}}}}`,
	})), nil)
	r.join("Alice")
	r.put("minecraft:cow", geom.Vec3{X: 9.2, Y: 4, Z: 9})
	r.run("scoreboard objectives add done dummy")
	for line, want := range map[string]int32{
		"execute if entity @e[type=cow,predicate=a:west]":                     1,
		"execute if entity @e[type=cow,predicate=a:here]":                     1,
		"execute if entity @e[type=cow,predicate=a:below]":                    0,
		"execute if entity @e[type=cow,predicate=!a:below]":                   1,
		"execute if entity @e[type=cow,predicate=a:cow]":                      1,
		"execute if entity @e[type=cow,predicate=a:near]":                     1,
		"execute if predicate a:here":                                         1,
		"execute as @e[type=cow] if predicate a:cow":                          1,
		"execute as @e[type=cow] at @s if predicate a:west":                   1,
		"execute as @e[type=cow] at @s if predicate a:near":                   1,
		"execute as @e[type=cow] at @s positioned ~3 ~ ~ if predicate a:near": 0,
	} {
		r.run("scoreboard players reset it done")
		if answer := r.run("execute store success score it done run " + line); r.score("done", "it") != want {
			t.Errorf("%s: %s", line, answer)
		}
	}
	r.stop(server.ExitOK)
}
