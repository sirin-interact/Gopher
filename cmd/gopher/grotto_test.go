package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestGrotto lets blocks work by themselves while a plugin watches.
func TestGrotto(t *testing.T) {
	for _, version := range provision.Versions() {
		t.Run(version, func(t *testing.T) { testGrotto(t, version) })
	}
}

func testGrotto(t *testing.T, version string) {
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	grotto := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "grotto.jar")
	if _, err := os.Stat(grotto); err != nil {
		t.Skip("the plugin with the grotto is not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	r := k.start(t, k.pluginFolder(t, "", grotto))
	alice := r.join(client.Options{Name: "Alice"})
	r.command("op Alice")
	r.says("Made Alice a server operator")
	feet := alice.feet()
	at := func(x, y, z int32) geom.BlockPos {
		return geom.BlockPos{X: feet.X + x, Y: feet.Y + y, Z: feet.Z + z}
	}
	place := func(p geom.BlockPos) string { return fmt.Sprintf("%d %d %d", p.X, p.Y, p.Z) }

	r.command("fill " + place(at(-4, 0, -4)) + " " + place(at(8, 5, 4)) + " air")
	r.command("fill " + place(at(-4, -1, -4)) + " " + place(at(8, -1, 4)) + " stone")
	cage := at(6, 0, 0)
	r.command("setblock " + place(cage) + ` spawner{Delay:20s,MinSpawnDelay:10s,MaxSpawnDelay:20s,RequiredPlayerRange:64s,SpawnData:{entity:{id:"minecraft:cow",NoAI:1b},` +
		`custom_spawn_rules:{block_light_limit:{min_inclusive:0,max_inclusive:15},sky_light_limit:{min_inclusive:0,max_inclusive:15}}}}`)
	r.says("Saw the spawner at " + place(cage) + " of COW let out number 1, COW")
	r.says("Saw the spawner at " + place(cage) + " of COW let out number 2, COW")
	r.says("Saw COW come from a spawner after 2")
	alice.sees("minecraft:cow")

	r.command("setblock " + place(cage) + " air")
	r.command("summon spawner_minecart " + place(at(0, 0, 3)) + ` {Delay:20s,MinSpawnDelay:200s,MaxSpawnDelay:300s,RequiredPlayerRange:64s,SpawnData:{entity:{id:"minecraft:sheep",NoAI:1b},` +
		`custom_spawn_rules:{block_light_limit:{min_inclusive:0,max_inclusive:15},sky_light_limit:{min_inclusive:0,max_inclusive:15}}}}`)
	r.says("Saw a minecart let out SHEEP")
	r.says("Saw SHEEP come from a spawner")
	alice.sees("minecraft:sheep")

	r.command("setblock " + place(at(3, 0, 3)) + ` campfire{Items:[{Slot:1b,id:"minecraft:beef",count:1}],CookingTimes:[I;0,580,0,0],CookingTotalTimes:[I;0,600,0,0]}`)
	r.says("Saw BEEF become COOKED_BEEF by minecraft:cooked_beef_from_campfire_cooking")

	trial := at(-3, 0, 0)
	r.command("setblock " + place(trial) + ` trial_spawner{required_player_range:32,normal_config:{total_mobs:1.0f,simultaneous_mobs:1.0f,` +
		`spawn_potentials:[{weight:1,data:{entity:{id:"minecraft:pig",NoAI:1b}}}]}}`)
	r.says("Saw the trial at " + place(trial) + " send PIG")
	alice.sees("minecraft:pig")
	r.command("kill @e[type=pig]")
	alice.seesState(trial, "trial_spawner[ominous=false,trial_spawner_state=cooldown]")

	if version == newest() {
		ice := at(0, -1, 0)
		r.command("fill " + place(at(-1, -1, -1)) + " " + place(at(1, -1, 1)) + " brittle_ice")
		alice.seesBlock(ice, "minecraft:brittle_ice")
		alice.walk(float64(feet.X)+0.6, float64(feet.Z)+0.6)
		r.says("Saw Alice turn BRITTLE_ICE at " + place(ice) + " into BRITTLE_ICE")
		r.says("Saw Alice turn BRITTLE_ICE at " + place(ice) + " into AIR")
		alice.seesBlock(ice, "minecraft:air")
	}
	r.command("stop")
	r.wantEnd(exitOK)
}
