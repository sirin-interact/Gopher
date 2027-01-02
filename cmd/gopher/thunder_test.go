package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestThunderNoiseAndOrders plays with lightning, sculk and command blocks while a plugin listens.
func TestThunderNoiseAndOrders(t *testing.T) {
	for _, version := range []string{"1.21.11", newest()} {
		t.Run(version, func(t *testing.T) { testThunder(t, version) })
	}
}

func testThunder(t *testing.T, version string) {
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	ear := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "ear.jar")
	if _, err := os.Stat(ear); err != nil {
		t.Skip("the plugin that listens is not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	dir := k.pluginFolder(t, "level-type=flat\ndifficulty=normal\nspawn-protection=0\ngenerate-structures=false\n", ear)
	if err := os.WriteFile(filepath.Join(dir, "spigot.yml"), []byte("world-settings:\n  default:\n    thunder-chance: 200\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := k.start(t, dir)
	x := &eavesdropper{running: r, alice: r.join(client.Options{Name: "Alice"}), orders: "ear"}
	alice := x.alice
	alice.must("arrive", alice.Ready(soon(t)))
	x.order("gamerule minecraft:spawn_mobs false")
	x.order("gamerule minecraft:advance_time false")
	x.order("gamerule minecraft:advance_weather false")
	x.order("gamerule minecraft:fire_damage false")
	x.order("op Alice")
	x.order("gamemode creative Alice")
	const ground = -60
	alice.until("ground", func() bool { return alice.Position().Y == ground })
	x.spot = alice.feet()
	x.order("kill @e[type=!player]")

	x.commandBlocks()
	x.sculk()
	x.lightning()
	if strings.Contains(r.output(), "wrong thread") || strings.Contains(r.output(), "Could not pass event") {
		t.Error("an event did not work")
	}
}

func (x *eavesdropper) lightning() {
	x.command("ear strike effect")
	x.alice.sees("minecraft:lightning_bolt")
	x.hears("Heard LightningStrikeEvent CUSTOM for show", "Struck true true true")
	x.command("ear refuse LightningStrikeEvent")
	x.hears("Now to refuse LightningStrikeEvent")
	x.command("ear strike really")
	x.hears("Refused LightningStrikeEvent CUSTOM", "Struck false false true")
	x.allows("LightningStrikeEvent")

	far := x.at(0, 0, 16)
	for _, c := range []struct{ being, event, into string }{
		{"pig", "PigZapEvent PIG into ZOMBIFIED_PIGLIN by LIGHTNING_BOLT as a pig", "zombified_piglin"},
		{"villager", "EntityZapEvent VILLAGER into WITCH by LIGHTNING_BOLT", "witch"},
		{"creeper", "CreeperPowerEvent CREEPER LIGHTNING by LIGHTNING_BOLT", "creeper"},
	} {
		x.order("summon minecraft:%s %d %d %d {NoAI:1b}", c.being, far.X, far.Y, far.Z)
		x.alice.sees(key.Key("minecraft:" + c.being))
		x.order("summon minecraft:lightning_bolt %d %d %d", far.X, far.Y, far.Z)
		x.hears("Heard " + c.event)
		x.alice.sees(key.Key("minecraft:" + c.into))
		x.order("kill @e[type=!player]")
	}
	x.hears("Heard LightningStrikeEvent COMMAND", "Heard EntityTransformEvent PIG LIGHTNING into 1")

	x.order("weather thunder")
	x.hears("Heard LightningStrikeEvent WEATHER")
	x.order("weather clear")
}

func (x *eavesdropper) commandBlocks() {
	at, switched := x.at(2, 0, 0), x.at(2, 0, 1)
	x.sets(at, "command_block[facing=up]")
	x.alice.seesBlock(at, "minecraft:command_block")
	x.alice.must("open the command block", x.alice.Press(soon(x.T), at, geom.West))
	x.alice.must("write a command", x.alice.Program(at, "say from a block", 2, true, false, false))
	x.alice.hears("advMode.setCommand.success say from a block")
	x.sets(switched, "redstone_block")
	x.hears("Heard ServerCommandEvent say from a block by @ in COMMAND_BLOCK")
	x.alice.hears("chat.type.announcement @ from a block")
	x.order("data get block %d %d %d", at.X, at.Y, at.Z)
	x.sets(switched, "air")

	x.alice.must("write a command of a plugin", x.alice.Program(at, "/ear who", 2, true, false, false))
	x.sets(switched, "redstone_block")
	x.hears("Asked by @ true true")
	x.sets(switched, "air")

	x.alice.must("make it repeat", x.alice.Program(at, "scoreboard players add ticks beats 1", 1, true, false, true))
	x.order("scoreboard objectives add beats dummy")
	x.alice.seesBlock(at, "minecraft:repeating_command_block")
	x.order("scoreboard objectives setdisplay sidebar beats")
	x.order("execute as Alice run say ready")
	x.sets(at, "air")

	rail := x.at(-2, 0, 0)
	x.sets(x.at(-2, -1, 0), "redstone_block")
	x.sets(rail, "activator_rail[powered=true]")
	x.order("summon minecraft:command_block_minecart %d %d %d {Command:\"say from a cart\"}", rail.X, rail.Y, rail.Z)
	x.hears("Heard ServerCommandEvent say from a cart by a minecart")
	x.alice.hears("chat.type.announcement @ from a cart")
	cart := x.alice.sees("minecraft:command_block_minecart")
	x.alice.must("change the minecart", x.alice.ProgramCart(cart.ID, "say changed", true))
	x.hears("Heard ServerCommandEvent say changed by a minecart")
	x.alice.must("give it a command of a plugin", x.alice.ProgramCart(cart.ID, "/ear who", true))
	x.hears("Asked by @ true false")
	x.order("kill @e[type=!player]")

	x.order("gamemode survival Alice")
	x.sets(at, "command_block")
	x.alice.seesBlock(at, "minecraft:command_block")
	x.alice.must("try to write a command", x.alice.Program(at, "say not allowed", 2, true, false, true))
	x.alice.hears("advMode.notAllowed")
	x.order("gamemode creative Alice")
	x.sets(at, "air")
}

func (x *eavesdropper) sculk() {
	sensor, stone := x.at(3, 0, 0), x.at(1, 0, 2)
	x.sets(sensor, "sculk_sensor")
	x.sets(stone, "stone")
	x.alice.seesBlock(stone, "minecraft:stone")
	x.alice.must("break the stone", x.alice.Dig(soon(x.T), stone, geom.Up))
	x.hears("Heard BlockReceiveGameEvent block_destroy at SCULK_SENSOR by Alice", "Heard GenericGameEvent block_destroy by Alice within 16 of a block",
		"Heard GenericGameEvent sculk_sensor_tendrils_clicking by Alice within 16 of a block")
	x.sets(sensor, "air")

	catalyst := x.at(4, 0, 0)
	x.sets(catalyst, "sculk_catalyst")
	x.order("summon minecraft:cow %d %d %d {NoAI:1b}", catalyst.X+2, catalyst.Y, catalyst.Z)
	x.alice.sees("minecraft:cow")
	x.order("kill @e[type=cow]")
	x.hears("Heard SculkBloomEvent at AIR")
	x.alice.until("sculk veins", func() bool {
		name := fmt.Sprint(x.alice.block(geom.BlockPos{X: catalyst.X + 2, Y: catalyst.Y, Z: catalyst.Z}))
		return strings.Contains(name, "sculk") || strings.Contains(fmt.Sprint(x.alice.block(geom.BlockPos{X: catalyst.X + 2, Y: catalyst.Y - 1, Z: catalyst.Z})), "sculk")
	})
	x.sets(catalyst, "air")
}
