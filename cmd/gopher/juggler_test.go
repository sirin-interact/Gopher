package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestJuggler lets a plugin hear of crystals, boxes, buckets, maces, tridents and gateways.
func TestJuggler(t *testing.T) {
	for _, version := range []string{"1.21.11", newest()} {
		t.Run(version, func(t *testing.T) { testJuggler(t, version) })
	}
}

func testJuggler(t *testing.T, version string) {
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	juggler := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "juggler.jar")
	if _, err := os.Stat(juggler); err != nil {
		t.Skip("the plugin that juggles is not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	r := k.start(t, k.pluginFolder(t, "level-type=flat\ndifficulty=normal\nspawn-protection=0\ngenerate-structures=false\n", juggler))
	x := &eavesdropper{running: r, alice: r.join(client.Options{Name: "Alice"}), orders: "ear"}
	alice := x.alice
	x.order("gamerule minecraft:spawn_mobs false")
	alice.must("arrive", alice.Ready(soon(t)))
	const ground = -60
	alice.until("ground", func() bool { return alice.Position().Y == ground })
	x.spot = alice.feet()
	x.order("kill @e[type=!player]")

	x.command("juggle")
	x.hears("Juggles ENDER_EYE true 0 12 10", "The timer is 75", "The crystal shows false true",
		"The lectern shows page 2 of minecraft:lectern[facing=north,has_book=true,powered=true]", "Without its book it is minecraft:lectern[facing=north,has_book=false,powered=false]")
	if version == "1.21.11" { // where only those who have its inventory still see what was in a chest
		x.hears("The chest that went has ItemStack{DIAMOND x 5} and ItemStack{DIAMOND x 5}, the new one null", "Items on the ground: 0")
	} else {
		x.hears("The chest that went has null and null, the new one null", "Items on the ground: 5")
	}
	x.crystals()
	x.boxes()
	x.buckets()
	x.weapons()
	x.gateways()
	if strings.Contains(r.output(), "wrong thread") || strings.Contains(r.output(), "Could not pass event") {
		t.Error("an event did not work")
	}
	(&evening{running: r}).end()
}

func (x *eavesdropper) crystals() {
	x.Helper()
	x.order("effect give Alice minecraft:resistance infinite 4")
	below := x.at(3, -1, 0)
	x.sets(below, "minecraft:obsidian")
	x.holds("minecraft:end_crystal", " 2")
	put := func() {
		x.Helper()
		x.alice.must("put it down", x.alice.Press(soon(x.T), below, geom.Up))
	}
	x.refuses("EntityPlaceEvent")
	put()
	x.hears("Refused EntityPlaceEvent Alice END_CRYSTAL on OBSIDIAN")
	x.allows("EntityPlaceEvent")
	put()
	x.hears("Heard EntityPlaceEvent Alice END_CRYSTAL on OBSIDIAN")
	crystal := x.alice.sees("minecraft:end_crystal")
	x.refuses("ExplosionPrimeEvent")
	x.alice.must("hit it", x.alice.Attack(crystal.ID))
	x.hears("Heard EntityDamageByEntityEvent END_CRYSTAL by ENTITY_ATTACK", "Refused ExplosionPrimeEvent END_CRYSTAL 6.0")
	x.allows("ExplosionPrimeEvent")
	x.alice.must("hit it again", x.alice.Attack(crystal.ID))
	x.hears("Heard EntityExplodeEvent END_CRYSTAL DESTROY_WITH_DECAY nothing", "Heard EntityDamageByEntityEvent Alice by ENTITY_EXPLOSION")
	x.alice.until("nothing is left of it", func() bool { return x.alice.count("minecraft:end_crystal") == 0 })
	x.order("fill %d %d %d %d %d %d minecraft:grass_block", x.spot.X-8, x.spot.Y-1, x.spot.Z-8, x.spot.X+8, x.spot.Y-1, x.spot.Z+8)
	x.order("fill %d %d %d %d %d %d minecraft:dirt replace air", x.spot.X-8, x.spot.Y-3, x.spot.Z-8, x.spot.X+8, x.spot.Y-2, x.spot.Z+8)
	x.returns()
}

// boxes puts down a full box, into which the plugin puts something more meanwhile.
func (x *eavesdropper) boxes() {
	x.Helper()
	at := x.at(3, 0, 0)
	x.holds("minecraft:shulker_box", `[minecraft:container=[{slot:0,item:{id:"minecraft:diamond",count:5}}]]`)
	x.alice.must("put it down", x.alice.Press(soon(x.T), x.at(3, -1, 0), geom.Up))
	x.hears("Heard BlockPlaceEvent with ItemStack{DIAMOND x 5}")
	x.alice.seesBlock(at, "minecraft:shulker_box")
	x.command(fmt.Sprintf(`minecraft:execute if data block %d %d %d {Items:[{Slot:0b,id:"minecraft:diamond",count:5},{Slot:1b,id:"minecraft:emerald",count:2}],PublicBukkitValues:{"juggler:mark":1}} run say all of it is in the box`,
		at.X, at.Y, at.Z))
	x.says("all of it is in the box")
	x.sets(at, "minecraft:air")
	x.returns()
}

func (x *eavesdropper) buckets() {
	x.Helper()
	x.order("kill @e[type=!player]")
	fish := x.summons("axolotl", 2, "{NoAI:1b,Variant:4}")
	x.holds("minecraft:water_bucket", "")
	x.refuses("PlayerBucketEntityEvent")
	x.alice.must("catch", x.alice.Meet(fish.ID))
	x.hears("Refused PlayerBucketEntityEvent AXOLOTL by Alice WATER_BUCKET to AXOLOTL_BUCKET")
	x.allows("PlayerBucketEntityEvent")
	fish = x.alice.sees("minecraft:axolotl")
	x.alice.must("catch again", x.alice.Meet(fish.ID))
	x.alice.until("a full bucket", func() bool { return x.alice.carries("minecraft:axolotl_bucket") == 1 })
	x.command(`minecraft:execute if items entity Alice hotbar.0 minecraft:axolotl_bucket[minecraft:axolotl/variant=blue] run say it is a blue one`)
	x.says("it is a blue one")
	x.looksDown(1)
	x.alice.must("pour", x.alice.Use())
	x.hears("Heard PlayerBucketEmptyEvent Alice AXOLOTL_BUCKET", "Heard CreatureSpawnEvent AXOLOTL by BUCKET")
	x.alice.until("an empty bucket", func() bool { return x.alice.carries("minecraft:bucket") == 1 })
	x.command(`minecraft:execute if entity @e[type=axolotl,nbt={Variant:4,FromBucket:1b}] run say it is blue again`)
	x.says("it is blue again")
	x.order("kill @e[type=!player]")
	x.order("fill %d %d %d %d %d %d minecraft:air", x.spot.X-8, x.spot.Y, x.spot.Z-8, x.spot.X+8, x.spot.Y+1, x.spot.Z+8)
	x.returns()
}

func (x *eavesdropper) weapons() {
	x.Helper()
	x.order("kill @e[type=!player]")
	zombie := x.summons("husk", 2, "{NoAI:1b,Health:20f}")
	x.holds("minecraft:mace", "")
	x.alice.must("hit", x.alice.Attack(zombie.ID))
	x.hears("Heard EntityAttemptSmashAttackEvent Alice at HUSK false")

	x.order("fill %d %d %d %d %d %d minecraft:water", x.spot.X, x.spot.Y, x.spot.Z, x.spot.X, x.spot.Y+1, x.spot.Z)
	x.holds("minecraft:trident", `[minecraft:enchantments={"minecraft:riptide":1}]`)
	x.alice.must("look", x.alice.Aim(geom.Vec3{X: float64(x.spot.X) + 10, Y: float64(x.spot.Y) + 1, Z: float64(x.spot.Z) + 0.5}, 0))
	x.alice.must("aim", x.alice.Use())
	time.Sleep(time.Second)
	x.alice.must("let go", x.alice.Release())
	x.alice.walk(float64(x.spot.X)+2.4, float64(x.spot.Z)+0.5)
	x.hears("Heard PlayerRiptideEvent Alice TRIDENT true", "Heard EntityAttemptSpinAttackEvent Alice at HUSK")
	x.order("fill %d %d %d %d %d %d minecraft:air", x.spot.X-8, x.spot.Y, x.spot.Z-8, x.spot.X+8, x.spot.Y+1, x.spot.Z+8)
	x.order("kill @e[type=!player]")
	x.returns()

	pool := x.at(3, -1, 0)
	x.order("fill %d %d %d %d %d %d minecraft:water", pool.X, pool.Y, pool.Z-3, pool.X+5, pool.Y, pool.Z+3)
	x.order(`item replace entity Alice armor.feet with minecraft:iron_boots[minecraft:enchantments={"minecraft:frost_walker":2}]`)
	x.alice.walk(float64(pool.X)-0.5, float64(pool.Z)+0.5)
	x.hears("Heard EntityBlockFormEvent Alice FROSTED_ICE")
	x.order("fill %d %d %d %d %d %d minecraft:grass_block", pool.X, pool.Y, pool.Z-3, pool.X+5, pool.Y, pool.Z+3)
	x.order("clear Alice")
	x.returns()
}

// lands waits until the player stands in land that may have to be made first.
func (x *eavesdropper) lands(what string) {
	x.Helper()
	ctx, cancel := context.WithTimeout(x.Context(), landLimit)
	defer cancel()
	x.alice.must(what, x.alice.Ready(ctx))
}

func (x *eavesdropper) gateways() {
	x.Helper()
	x.order("execute in minecraft:the_end run tp Alice 100.5 80 0.5")
	x.alice.until("the End", func() bool { return x.alice.World() == "minecraft:the_end" })
	x.lands("arrive")
	x.order("execute in minecraft:the_end run forceload add 100 0")
	below := geom.BlockPos{X: 100, Y: 79}
	x.alice.within(landLimit, "the land of the End", func() bool { _, there := x.alice.Block(below); return there })
	x.order("execute in minecraft:the_end run setblock 100 79 0 minecraft:stone")
	x.order("execute in minecraft:the_end run tp Alice 100.5 80 0.5")
	x.alice.seesBlock(below, "minecraft:stone")
	x.order("execute in minecraft:the_end run setblock 100 79 20 minecraft:stone")
	x.order("execute in minecraft:the_end run setblock 105 82 0 minecraft:end_gateway{exit_portal:[I;100,85,20],ExactTeleport:1b}")
	x.holds("minecraft:ender_pearl", "")
	x.alice.must("look", x.alice.Aim(geom.Vec3{X: 105.5, Y: 82.7, Z: 0.5}, 0))
	x.alice.must("throw", x.alice.Use())
	x.hears("Heard EntityTeleportEndGatewayEvent ENDER_PEARL END_GATEWAY 20")
	x.alice.within(landLimit, "the other side of the gateway", func() bool { return x.alice.Position().Z > 15 })
	x.lands("arrive with the pearl")
	x.order("execute in minecraft:the_end run tp Alice 100.5 80 0.5")
	x.alice.seesBlock(geom.BlockPos{X: 100, Y: 79}, "minecraft:stone")
	x.order("execute in minecraft:the_end run setblock 100 80 0 minecraft:end_gateway")
	x.alice.within(landLimit, "the outer islands", func() bool { at := x.alice.Position(); return math.Hypot(at.X, at.Z) > 700 })
	x.hears("Heard PlayerTeleportEndGatewayEvent Alice END_GATEWAY END_GATEWAY")
	x.lands("arrive again")
	time.Sleep(time.Second) // no portal works for somebody who has just come out of one
	x.order("execute at Alice run setblock ~ ~ ~ minecraft:end_portal")
	x.alice.until("the way home after the credits", func() bool { return x.alice.World() == "minecraft:overworld" })
	x.hears("Heard PlayerRespawnEvent Alice by END_PORTAL", "Heard PlayerPostRespawnEvent Alice by END_PORTAL")
	x.lands("come home")
	x.order("kill Alice")
	x.hears("Heard PlayerRespawnEvent Alice by DEATH")
	x.lands("come back")
	x.command("juggle revive")
	x.hears("Heard PlayerRespawnEvent Alice by PLUGIN")
}

// TestEyesFindStrongholds throws an eye of ender in the land of the game.
func TestEyesFindStrongholds(t *testing.T) {
	for _, version := range []string{"1.21.11", newest()} {
		t.Run(version, func(t *testing.T) {
			k := endToEnd(t, version)
			r := k.startLand(t, k.landFolder(t, "difficulty=peaceful\n"))
			r.command("gamerule fall_damage false") // she falls until there is a floor
			alice := r.join(client.Options{Name: "Alice"})
			r.command("minecraft:tp Alice 6.5 280 8.5")
			at := geom.BlockPos{X: 6, Y: 279, Z: 8}
			alice.within(landLimit, "the land", func() bool { _, loaded := alice.Block(at); return loaded && alice.feet().X == 6 })
			r.command("fill 4 279 4 12 279 12 minecraft:stone")
			r.command("minecraft:tp Alice 6.5 280 8.5")
			r.command("gamemode survival Alice")
			r.command("give Alice minecraft:ender_eye 2")
			alice.until("eyes", func() bool { return alice.carries("minecraft:ender_eye") == 2 })
			alice.must("hold them", alice.Hold(0))
			alice.must("throw", alice.Use())
			began := time.Now()
			alice.within(landLimit, "an eye", func() bool { return alice.count("minecraft:eye_of_ender") > 0 })
			t.Logf("the eye flies after %v", time.Since(began).Round(10*time.Millisecond))
			alice.until("one eye less", func() bool { return alice.carries("minecraft:ender_eye") == 1 })
			r.stop()
		})
	}
}
