package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

const travelLimit = 5 * time.Minute // for the first land of another dimension on a busy machine

// TestTravel goes to the nether and the end and back again, in the land that Minecraft makes there.
func TestTravel(t *testing.T) {
	for _, version := range []string{provision.Versions()[0], newest()} {
		t.Run(version, func(t *testing.T) { testTravel(t, endToEnd(t, version)) })
	}
}

// goes waits until a bot is in another world.
func (b bot) goes(what string, there func(geom.BlockPos) bool) geom.BlockPos {
	b.t.Helper()
	for end := time.Now().Add(travelLimit); ; time.Sleep(50 * time.Millisecond) {
		if at := b.feet(); there(at) {
			return at
		}
		if err := b.Err(); err != nil || time.Now().After(end) {
			b.t.Fatalf("%s does not come to %s, but is at %v with health %v: %v", b.Name(), what, b.feet(), b.Health(), err)
		}
	}
}

// looksAround waits for all chunks around a bot, however long they take.
func (b bot) looksAround() {
	b.t.Helper()
	ctx, cancel := context.WithTimeout(b.t.Context(), landLimit)
	defer cancel()
	b.must("see everything", b.Settle(ctx))
}

func testTravel(t *testing.T, k *kit) {
	dir := k.landFolder(t, "")
	r := k.startLand(t, dir)
	r.command("gamerule spawn_mobs false")
	r.command("gamerule fall_damage false")
	alice := r.join(client.Options{Name: "Alice", View: 6})

	// A nether portal high in the air: the closest free ground in the nether could be on its roof.
	const high = 150
	x, z := alice.feet().X+100, alice.feet().Z+100
	r.command(fmt.Sprintf("tp Alice %d %d %d", x+1, high+20, z+4))
	alice.goes("the place of the portal", func(at geom.BlockPos) bool { return at.X == x+1 && at.Z == z+4 })
	alice.looksAround()
	r.command(fmt.Sprintf("fill %d %d %d %d %d %d obsidian", x-1, high-1, z-2, x+2, high+3, z+2))
	r.command(fmt.Sprintf("fill %d %d %d %d %d %d air", x-1, high, z+1, x+2, high+3, z+2))
	r.command(fmt.Sprintf("fill %d %d %d %d %d %d air", x-1, high, z-2, x+2, high+3, z-1))
	r.command(fmt.Sprintf("fill %d %d %d %d %d %d air", x, high, z, x+1, high+2, z))
	r.command(fmt.Sprintf("setblock %d %d %d fire", x, high, z))
	home := geom.BlockPos{X: x, Y: high, Z: z}
	alice.seesBlock(home, "minecraft:nether_portal")
	enter := func(at geom.BlockPos) {
		r.command("gamemode survival Alice")
		r.command(fmt.Sprintf("tp Alice %d %d %d.5", at.X, at.Y, at.Z))
	}
	away := func(from geom.BlockPos) func(geom.BlockPos) bool {
		return func(at geom.BlockPos) bool { return max(at.X-from.X, from.X-at.X, at.Z-from.Z, from.Z-at.Z) > 50 }
	}
	enter(home)
	alice.goes("her portal", func(at geom.BlockPos) bool { return at == home })
	there := alice.goes("the nether", away(home))
	alice.looksAround()
	if there.Y < 1 || there.Y > 122 || alice.block(there) != "minecraft:nether_portal" || alice.block(geom.BlockPos{X: there.X, Y: 0, Z: there.Z}) != "minecraft:bedrock" {
		t.Errorf("Alice is in the nether at %v in %s", there, alice.block(there))
	}
	t.Logf("%v leads to %v", home, there)

	// After a new start nobody knows the portals, so the files tell where the way back ends.
	time.Sleep(time.Second)
	r.stop()
	r = k.start(t, dir)
	alice = r.join(client.Options{Name: "Alice", View: 6})
	back := alice.goes("the overworld", away(there))
	alice.looksAround()
	if max(back.X-home.X, home.X-back.X, back.Z-home.Z, home.Z-back.Z) > 1 || back.Y != high {
		t.Errorf("Alice comes back to %v instead of %v", back, home)
	}

	// Below the portals of strongholds there is lava, and the land of the end takes its time.
	x, z = home.X+20, home.Z
	r.command("gamemode creative Alice")
	r.command(fmt.Sprintf("tp Alice %d %d %d", x, high+20, z+6))
	alice.goes("the place of the end portal", func(at geom.BlockPos) bool { return at.X == x && at.Z == z+6 })
	alice.looksAround()
	r.command(fmt.Sprintf("fill %d %d %d %d %d %d obsidian", x-2, high-4, z-2, x+2, high, z+2))
	r.command(fmt.Sprintf("fill %d %d %d %d %d %d lava", x-1, high-3, z-1, x+1, high-2, z+1))
	r.command(fmt.Sprintf("fill %d %d %d %d %d %d air", x-1, high-1, z-1, x+1, high-1, z+1))
	r.command(fmt.Sprintf("fill %d %d %d %d %d %d end_portal", x-1, high, z-1, x+1, high, z+1))
	alice.seesBlock(geom.BlockPos{X: x, Y: high, Z: z}, "minecraft:end_portal")
	r.command("gamemode survival Alice")
	r.command(fmt.Sprintf("tp Alice %d.5 %d %d.5", x, high+2, z))
	platform := geom.BlockPos{X: 100, Y: 49}
	alice.goes("the end", func(at geom.BlockPos) bool { return at == platform })
	alice.looksAround()
	time.Sleep(2 * time.Second)
	if alice.Health() < 20 || alice.feet() != platform || alice.block(beneath(platform)) != "minecraft:obsidian" {
		t.Errorf("Alice arrives in the end at %v on %s with health %v", alice.feet(), alice.block(beneath(alice.feet())), alice.Health())
	}

	// Gateways lead to the place that they know.
	r.command("op Alice")
	r.says("Made Alice a server operator")
	alice.runs(fmt.Sprintf("setblock %d %d %d end_gateway{exit_portal:[I;0,70,0]}", platform.X, platform.Y+1, platform.Z))
	middle := alice.goes("the middle of the end", func(at geom.BlockPos) bool { return max(at.X, -at.X, at.Z, -at.Z) <= 5 })
	alice.looksAround()
	if alice.Health() < 20 || alice.block(beneath(middle)) != "minecraft:end_stone" {
		t.Errorf("Alice comes out of the gateway at %v on %s with health %v", middle, alice.block(beneath(middle)), alice.Health())
	}
	r.stop()
}
