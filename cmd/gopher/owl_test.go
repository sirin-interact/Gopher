package main

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/auth"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// owl is a server with a plugin that hears of the small things that happen to blocks, beings and worlds.
type owl struct{ *eavesdropper }

func (x *owl) tells(order, event string) {
	x.Helper()
	x.command("owl " + order + " " + event)
	x.hears("Now to " + order + " " + event)
}

// while tells the plugin to refuse or change an event as long as f runs.
func (x *owl) while(order, event string, f func()) {
	x.Helper()
	x.tells(order, event)
	f()
	x.tells("leave", event)
}

// TestSmallThings lets a plugin hear, change and refuse what few plugins ask for.
func TestSmallThings(t *testing.T) {
	for _, version := range []string{"1.21.11", newest()} {
		t.Run(version, func(t *testing.T) { testSmallThings(t, version) })
	}
}

func testSmallThings(t *testing.T, version string) {
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "owl.jar")
	if _, err := os.Stat(jar); err != nil {
		t.Skip("the plugin that listens is not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	r := k.start(t, k.pluginFolder(t, "level-type=flat\ndifficulty=easy\nspawn-protection=0\ngenerate-structures=false\n", jar))
	x := &owl{&eavesdropper{running: r, alice: r.join(client.Options{Name: "Alice"})}}
	alice := x.alice
	x.order("gamerule minecraft:spawn_mobs false")
	x.order("gamerule minecraft:advance_time false")
	x.order("time set noon")
	alice.must("arrive", alice.Ready(soon(t)))
	const ground = -60
	alice.until("ground", func() bool { return alice.Position().Y == ground })
	x.spot = alice.feet()
	x.order("kill @e[type=!player]")

	x.digging()
	x.placing()
	x.redstone()
	x.water()
	x.machines()
	x.beings()
	x.cushions()
	x.villagers()
	x.vehicles()
	x.worlds()
	x.deaths()
	if strings.Contains(r.output(), "wrong thread") || strings.Contains(r.output(), "Could not pass event") {
		t.Error("an event did not work")
	}
	(&evening{running: r}).end()
}

func (x *owl) digging() {
	x.Helper()
	alice, stone := x.alice, x.at(2, 0, 0)
	x.holds("minecraft:iron_pickaxe", "")
	x.sets(stone, "minecraft:stone")
	x.sets(x.at(2, 1, 0), "minecraft:torch")
	alice.seesBlock(x.at(2, 1, 0), "minecraft:torch")
	x.while("change", "BlockDropItemEvent", func() {
		alice.must("dig", alice.Dig(soon(x.T), stone, geom.Up))
		x.hears("Heard BlockDropItemEvent Alice STONE now AIR [COBBLESTONE, TORCH]", "Heard BlockDestroyEvent TORCH to AIR drops true")
		alice.collects("minecraft:emerald", 3)
	})
	if n := alice.carries("minecraft:torch") + alice.carries("minecraft:cobblestone"); n != 0 {
		x.Errorf("Alice got %d things that the plugin has taken away", n)
	}
	x.sets(stone, "minecraft:stone")
	alice.seesBlock(stone, "minecraft:stone")
	x.while("refuse", "BlockDropItemEvent", func() {
		alice.must("dig", alice.Dig(soon(x.T), stone, geom.Up))
		x.hears("Refused BlockDropItemEvent Alice STONE now AIR [COBBLESTONE]")
	})
	x.sets(stone, "minecraft:obsidian")
	alice.seesBlock(stone, "minecraft:obsidian")
	alice.must("begin", alice.Strike(stone, geom.Up))
	alice.must("stop", alice.Stop(stone, geom.Up))
	x.hears("Heard BlockBreakProgressUpdateEvent Alice OBSIDIAN 0.0", "Heard BlockDamageAbortEvent Alice OBSIDIAN with IRON_PICKAXE")
	x.sets(stone, "minecraft:air")
	x.returns() // from where the emeralds were
}

func (x *owl) placing() {
	x.Helper()
	alice, floor := x.alice, x.at(2, -1, 0)
	x.holds("minecraft:oak_door", "")
	alice.seesBlock(x.at(2, 0, 0), "minecraft:air")
	x.while("change", "BlockCanBuildEvent", func() {
		alice.must("click", alice.Press(soon(x.T), floor, geom.Up))
		x.hears("Heard BlockCanBuildEvent Alice OAK_DOOR true")
	})
	alice.seesBlock(x.at(2, 0, 0), "minecraft:air")
	_, err := alice.Place(soon(x.T), floor, geom.Up)
	alice.must("put a door", err)
	x.hears("Heard BlockMultiPlaceEvent OAK_DOOR over [AIR, AIR] 2")
	x.sets(x.at(2, 1, 0), "minecraft:air")
	x.hears("Heard BlockDestroyEvent OAK_DOOR to AIR drops true")
	x.order("kill @e[type=item]")
}

func (x *owl) redstone() {
	x.Helper()
	alice, block, power := x.alice, x.at(2, 0, 0), x.at(3, 0, 0)
	x.sets(block, "minecraft:tnt")
	x.while("refuse", "TNTPrimeEvent", func() {
		x.sets(power, "minecraft:redstone_block")
		x.hears("Refused TNTPrimeEvent REDSTONE by nobody at nothing")
	})
	alice.seesBlock(block, "minecraft:tnt")
	x.sets(power, "minecraft:air")
	x.holds("minecraft:flint_and_steel", "")
	alice.must("light it", alice.Press(soon(x.T), block, geom.Up))
	x.hears("Heard TNTPrimeEvent PLAYER by Alice at nothing")
	const older = "Heard TNTPrimeEvent of Paper ITEM by Alice"
	if x.kit.version != "26.4.1" {
		x.hears(older)
	}
	x.order("kill @e[type=tnt]")

	x.sets(block, "minecraft:note_block[note=3]")
	x.sets(power, "minecraft:redstone_block")
	x.hears("Heard NotePlayEvent PIANO 3")
	if x.kit.version == "26.4.1" && strings.Contains(x.output(), older) { // it would have come before the note
		x.Error("plugins hear twice of lit TNT")
	}
	x.sets(power, "minecraft:air")

	x.sets(block, "minecraft:dispenser[facing=up]")
	x.sets(power, "minecraft:redstone_block")
	x.hears("Heard BlockFailedDispenseEvent DISPENSER true")
	x.sets(power, "minecraft:air")
	x.order("tp Alice %d %d %d", block.X, block.Y+1, block.Z)
	alice.until("the dispenser", func() bool { return alice.feet() == x.at(2, 1, 0) })
	x.sets(block, `minecraft:dispenser[facing=up]{Items:[{Slot:4b,id:"minecraft:iron_boots",count:1}]}`)
	x.while("refuse", "BlockPreDispenseEvent", func() {
		x.sets(power, "minecraft:redstone_block")
		x.hears("Refused BlockPreDispenseEvent IRON_BOOTS from 4")
	})
	x.sets(power, "minecraft:air")
	x.sets(power, "minecraft:redstone_block")
	x.hears("Heard BlockDispenseArmorEvent IRON_BOOTS on Alice")
	alice.until("boots", func() bool { return alice.carries("minecraft:iron_boots") == 1 })
	x.sets(power, "minecraft:air")
	x.sets(block, "minecraft:air")
	x.returns()

	x.sets(block, "minecraft:target")
	x.order("summon minecraft:arrow %.1f %d %.1f {Motion:[0.0d,-1.0d,0.0d]}", float64(block.X)+0.5, block.Y+3, float64(block.Z)+0.5)
	x.hears("Heard TargetHitEvent ARROW on TARGET true")
	x.sets(block, "minecraft:air")
	x.order("kill @e[type=arrow]")
}

func (x *owl) water() {
	x.Helper()
	alice := x.alice
	source, torch := x.at(3, 0, 3), x.at(4, 0, 3)
	x.sets(torch, "minecraft:torch")
	x.sets(source, "minecraft:water")
	x.hears("Heard BlockBreakBlockEvent TORCH by WATER with 1")
	x.sets(source, "minecraft:air")
	x.hears("Heard FluidLevelChangeEvent WATER to nothing")
	alice.within(patience, "dry land", func() bool { return alice.block(torch) == "minecraft:air" })
	x.order("fill %d %d %d %d %d %d minecraft:stone", x.spot.X+2, x.spot.Y, x.spot.Z+2, x.spot.X+6, x.spot.Y, x.spot.Z+4)
	for _, p := range []geom.BlockPos{x.at(3, 0, 3), x.at(5, 0, 3)} {
		x.sets(p, "minecraft:water")
	}
	x.sets(torch, "minecraft:sponge")
	x.hears("Heard SpongeAbsorbEvent 2 blocks of WATER to AIR")
	alice.seesBlock(source, "minecraft:air")
	alice.seesBlock(x.at(5, 0, 3), "minecraft:water")
	x.order("fill %d %d %d %d %d %d minecraft:air", x.spot.X-5, x.spot.Y, x.spot.Z-5, x.spot.X+12, x.spot.Y+1, x.spot.Z+12)
	x.order("kill @e[type=item]")
}

func (x *owl) machines() {
	x.Helper()
	alice, block := x.alice, x.at(2, 0, 0)
	x.sets(block, `minecraft:brewing_stand{Fuel:5b,Items:[{Slot:0b,id:"minecraft:potion",count:1,components:{"minecraft:potion_contents":{potion:"minecraft:water"}}},`+
		`{Slot:3b,id:"minecraft:nether_wart",count:1}]}`)
	x.hears("Heard BrewingStartEvent NETHER_WART for 400")
	x.sets(block, "minecraft:composter")
	x.holds("minecraft:wheat_seeds", " 9")
	alice.seesBlock(block, "minecraft:composter")
	for range 7 {
		alice.must("fill it", alice.Press(soon(x.T), block, geom.Up))
	}
	x.hears("Heard EntityCompostItemEvent WHEAT_SEEDS by Alice")
	alice.until("a full composter", func() bool { return strings.Contains(alice.state(block), "level=8") })
	x.sets(block, "minecraft:air")

	from, to := x.at(2, 1, 2), x.at(2, 0, 2)
	x.sets(to, "minecraft:hopper")
	x.while("change", "InventoryMoveItemEvent", func() {
		x.sets(from, `minecraft:barrel{Items:[{Slot:0b,id:"minecraft:clay",count:1}]}`)
		x.hears("Heard InventoryMoveItemEvent CLAY")
	})
	x.order("data get block %d %d %d Items", to.X, to.Y, to.Z)
	x.says(`minecraft:diamond`)
	x.sets(from, "minecraft:air")
	x.sets(to, "minecraft:air")
	x.order("kill @e[type=item]")

	x.order("fill %d %d %d %d %d %d minecraft:iron_block", x.spot.X+6, x.spot.Y, x.spot.Z-1, x.spot.X+8, x.spot.Y, x.spot.Z+1)
	x.sets(x.at(7, 1, 0), "minecraft:beacon")
	x.hears("Heard BeaconActivatedEvent at BEACON")
	x.sets(x.at(7, 0, 0), "minecraft:stone")
	x.hears("Heard BeaconDeactivatedEvent")
	x.sets(x.at(7, 1, 0), "minecraft:air")
}

func (x *owl) deaths() {
	x.Helper()
	alice := x.alice
	x.order("clear Alice")
	x.order("experience set Alice 30 levels")
	x.order("give Alice minecraft:diamond 5")
	x.order("give Alice minecraft:dirt 5")
	alice.until("dirt", func() bool { return alice.carries("minecraft:dirt") == 5 })
	x.while("refuse", "PlayerDeathEvent", func() {
		x.order("kill Alice")
		x.hears("Refused PlayerDeathEvent Alice with 100 shown true entity.player.death health 20.0")
		alice.until("some health", func() bool { return alice.Health() == 5 })
	})
	time.Sleep(time.Second) // nothing hurts twice in half a second
	x.order("kill Alice")
	x.says("An owl has seen it")
	alice.until("a new life", func() bool { return alice.Health() == 20 && alice.carries("minecraft:stick") == 2 })
	if diamonds, dirt := alice.carries("minecraft:diamond"), alice.carries("minecraft:dirt"); diamonds != 5 || dirt != 0 {
		x.Errorf("Alice has kept %d diamonds and %d pieces of dirt", diamonds, dirt)
	}
	x.order("experience query Alice levels")
	x.says("Alice has 7 experience levels")
	x.returns()
	x.order("kill @e[type=item]")

	cow := x.summons("cow", 3, "{NoAI:1b}")
	x.while("refuse", "EntityDeathEvent", func() {
		x.order("kill @e[type=cow]")
		x.hears("Refused EntityDeathEvent COW by nobody with nobody entity.cow.death")
	})
	x.order("data get entity @e[type=cow,limit=1] Health")
	x.says("4.0f")
	time.Sleep(time.Second) // as above
	x.order("summon minecraft:arrow %.1f %.1f %.1f {Motion:[0.0d,-2.0d,0.0d],damage:9.0d,crit:1b,Owner:%s}", cow.Pos.X, cow.Pos.Y+4, cow.Pos.Z, x.uuidOf("Alice"))
	x.hears("Heard EntityDamageByEntityEvent COW by ARROW critical", "Heard EntityDeathEvent COW by Alice with ARROW entity.cow.death")
}

// uuidOf is what an offline player has, in the form of commands.
func (x *owl) uuidOf(name string) string {
	who, err := auth.Offline{}.Verify(x.Context(), name, "", netip.Addr{})
	if err != nil {
		x.Fatal(err)
	}
	u := who.ID
	at := func(i int) int32 {
		return int32(uint32(u[i])<<24 | uint32(u[i+1])<<16 | uint32(u[i+2])<<8 | uint32(u[i+3]))
	}
	return fmt.Sprintf("[I;%d,%d,%d,%d]", at(0), at(4), at(8), at(12))
}

func (x *owl) beings() {
	x.Helper()
	alice, block := x.alice, x.at(3, 0, 0)
	x.summons("cow", 3, "{NoAI:1b}")
	x.hears("Heard EntityAddToWorldEvent COW in world true")
	x.while("refuse", "EntityPortalEnterEvent", func() {
		x.sets(block, "minecraft:end_portal")
		x.hears("Heard EntityInsideBlockEvent COW in END_PORTAL", "Refused EntityPortalEnterEvent COW ENDER END_PORTAL")
		time.Sleep(200 * time.Millisecond)
		if alice.count("minecraft:cow") != 1 {
			x.Error("the cow has gone through a portal that the plugin has closed")
		}
	})
	x.hears("Heard EntityPortalExitEvent COW from world to world_the_end")
	x.sets(block, "minecraft:air")
	x.order("summon minecraft:pig %d %d %d", block.X, block.Y+4, block.Z)
	x.hears("Heard EntityMoveEvent PIG down")
	x.order("kill @e[type=pig]")
	x.hears("Heard EntityRemoveEvent PIG by DEATH", "Heard EntityRemoveFromWorldEvent PIG from world")

	x.while("refuse", "PreSpawnerSpawnEvent", func() {
		x.sets(block, `minecraft:spawner{Delay:1s,MinSpawnDelay:1s,MaxSpawnDelay:1s,SpawnCount:4s,SpawnData:{entity:{id:"minecraft:goat"}}}`)
		x.hears("Refused PreSpawnerSpawnEvent GOAT from SPAWNER")
	})
	x.sets(block, "minecraft:air")

	x.summons("sheep", 2, "{NoAI:1b}")
	x.holds("minecraft:shears", "")
	alice.must("shear", alice.Meet(alice.sees("minecraft:sheep").ID))
	x.hears("Heard EntityDropItemEvent SHEEP WHITE_WOOL")
	x.order("kill @e[type=!player]")
	x.hears("Heard EntityRemoveEvent AIR by PICKUP") // of the emeralds before, whose stack is empty then

	alice.Sneak(true)
	x.hears("Heard EntityPoseChangeEvent Alice SNEAKING")
	alice.Sneak(false)
	x.sets(x.at(0, 1, 0), "minecraft:water")
	x.hears("Heard EntityAirChangeEvent Alice gets less")
	x.sets(x.at(0, 1, 0), "minecraft:air")
	x.hears("Heard EntityAirChangeEvent Alice has enough")
	alice.within(patience, "dry land", func() bool { return alice.block(x.spot) == "minecraft:air" })

	x.holds("minecraft:egg", "")
	x.looksDown(3)
	alice.must("throw", alice.Use())
	x.hears("Heard ThrownEggHatchEvent EGG")
	alice.sees("minecraft:rabbit")
	x.holds("minecraft:splash_potion", `[minecraft:potion_contents="minecraft:swiftness"]`)
	x.order("fill %d %d %d %d %d %d minecraft:stone", x.spot.X+1, x.spot.Y-1, x.spot.Z-1, x.spot.X+3, x.spot.Y-1, x.spot.Z+1)
	x.looksDown(2)
	alice.must("throw", alice.Use())
	x.hears("Heard PotionSplashEvent at STONE UP")
	x.holds("minecraft:bow", "")
	x.order("give Alice minecraft:arrow 3")
	alice.until("arrows", func() bool { return alice.carries("minecraft:arrow") == 3 })
	shots := strings.Count(x.output(), "Heard EntityAddToWorldEvent ")
	x.while("change", "EntityShootBowEvent", func() {
		alice.must("draw", alice.Use())
		time.Sleep(500 * time.Millisecond)
		alice.must("shoot", alice.Release())
		x.hears("Heard EntityShootBowEvent Alice ARROW", "Heard EntityAddToWorldEvent SNOWBALL in world true")
	})
	if n := alice.count("minecraft:arrow"); n != 0 || strings.Count(x.output(), "Heard EntityAddToWorldEvent ") != shots+1 {
		x.Errorf("%d arrows fly that the plugin has replaced", n)
	}
	x.order("kill @e[type=!player]")
	x.order("clear Alice")
}

// villagers: a plugin that listens to trades has the last word about them.
func (x *owl) villagers() {
	x.Helper()
	v := x.summons("villager", 2, "{NoAI:1b,VillagerData:{type:\"minecraft:plains\",profession:\"minecraft:farmer\",level:1}}")
	x.alice.must("trade", x.alice.Meet(v.ID))
	x.says("Heard VillagerAcquireTradeEvent VILLAGER")
	x.command("data get entity @e[type=villager,limit=1] Offers.Recipes[0].maxUses")
	x.says("has the following entity data: 77")
	x.alice.must("close", x.alice.CloseWindow())
	x.order("kill @e[type=!player]")
}

func (x *owl) cushions() {
	x.Helper()
	if strings.Contains(x.output(), "This version cannot break cushions") {
		return
	}
	cushion := x.summons("cushion", 2, "")
	x.while("refuse", "EntityBreakByEntityEvent", func() {
		x.alice.must("hit the cushion", x.alice.Attack(cushion.ID))
		x.hears("Refused EntityBreakByEntityEvent CUSHION by ENTITY Alice")
	})
	x.sets(x.at(2, -1, 0), "minecraft:air")
	x.hears("Heard EntityBreakEvent CUSHION by PHYSICS")
	x.alice.until("no cushion", func() bool { return x.alice.count("minecraft:cushion") == 0 })
	x.sets(x.at(2, -1, 0), "minecraft:grass_block")
	x.order("kill @e[type=!player]")
}

func (x *owl) vehicles() {
	x.Helper()
	x.sets(x.at(2, 0, 2), "minecraft:stone")
	x.order("summon minecraft:minecart %.1f %d %.1f {Motion:[0.6d,0.0d,0.0d]}", float64(x.spot.X)+1, x.spot.Y, float64(x.spot.Z)+2.5)
	x.hears("Heard VehicleUpdateEvent MINECART", "Heard VehicleBlockCollisionEvent MINECART into STONE true")
	x.order("summon minecraft:goat %.1f %d %.1f {NoAI:1b}", float64(x.spot.X)+1.2, x.spot.Y, float64(x.spot.Z)+2.5)
	x.hears("Heard VehicleEntityCollisionEvent MINECART into GOAT")
	x.sets(x.at(2, 0, 2), "minecraft:air")
	x.order("kill @e[type=!player]")
}

func (x *owl) worlds() {
	x.Helper()
	alice := x.alice
	x.hears("Heard ServerTickStartEvent now", "Heard ServerTickEndEvent in time")
	x.while("change", "TimeSkipEvent", func() {
		x.order("time set 1000")
		x.hears("Heard TimeSkipEvent COMMAND back")
	})
	x.order("time query day")
	x.order("time set 18000")
	x.hears("Heard TimeSkipEvent COMMAND ahead")
	bed := x.at(2, 0, 0)
	x.sets(bed, "minecraft:red_bed[part=foot,facing=east]")
	x.sets(x.at(3, 0, 0), "minecraft:red_bed[part=head,facing=east]")
	alice.seesBlock(bed, "minecraft:red_bed")
	x.order("gamerule minecraft:advance_time true")
	alice.must("sleep", alice.Press(soon(x.T), bed, geom.Up))
	x.hears("Heard TimeSkipEvent NIGHT_SKIP ahead")
	x.order("gamerule minecraft:advance_time false")
	x.returns()
	x.order("fill %d %d %d %d %d %d minecraft:air", x.spot.X+2, x.spot.Y, x.spot.Z, x.spot.X+3, x.spot.Y, x.spot.Z)

	x.order("setworldspawn %d %d %d", x.spot.X, x.spot.Y, x.spot.Z)
	x.order("setworldspawn %d %d %d", x.spot.X, x.spot.Y+1, x.spot.Z)
	x.hears(fmt.Sprintf("Heard SpawnChangeEvent from %d", x.spot.Y))
	x.order("setworldspawn %d %d %d", x.spot.X, x.spot.Y, x.spot.Z)

	chest := x.at(2, 0, 0)
	x.sets(chest, `minecraft:barrel{LootTable:"minecraft:chests/simple_dungeon"}`)
	alice.seesBlock(chest, "minecraft:barrel")
	alice.must("open the barrel", alice.Open(soon(x.T), chest, geom.Up))
	x.hears("Heard LootGenerateEvent minecraft:chests/simple_dungeon for Alice in BARREL true false")
	alice.until("the loot of the plugin", func() bool { return alice.inWindow("minecraft:emerald", 27) == 7 })
	alice.must("close the barrel", alice.CloseWindow())
	x.sets(chest, "minecraft:air")

	x.order("whitelist on")
	x.hears("Heard WhitelistToggleEvent true")
	x.order("whitelist off")
	x.hears("Heard WhitelistToggleEvent false")
	x.while("refuse", "WhitelistStateUpdateEvent", func() {
		x.order("whitelist add Alice")
		x.hears("Refused WhitelistStateUpdateEvent Alice ADDED")
		x.says("A plugin does not want this")
	})
	x.order("whitelist list")
	x.says("no whitelisted players")
	x.order("whitelist add Alice")
	x.order("whitelist remove Alice")
	x.hears("Heard WhitelistStateUpdateEvent Alice ADDED", "Heard WhitelistStateUpdateEvent Alice REMOVED")

	x.order("difficulty hard")
	x.hears("Heard WorldDifficultyChangeEvent HARD by CONSOLE")
	x.order("difficulty easy")
	x.while("change", "WorldGameRuleChangeEvent", func() {
		x.order("gamerule minecraft:random_tick_speed 9")
		x.hears("Heard WorldGameRuleChangeEvent random_tick_speed 9 by CONSOLE")
		x.says("random_tick_speed is now set to")
	})
	x.order("gamerule minecraft:random_tick_speed")
	x.expect(regexp.MustCompile(`random_tick_speed is currently set to:? 7`), patience)

	x.order("worldborder center 3 3")
	x.hears("Heard WorldBorderCenterChangeEvent 3 after 0")
	x.order("worldborder center 0 0")
	x.order("worldborder set 60")
	x.hears("Heard WorldBorderBoundsChangeEvent INSTANT_MOVE from 59999968 to 60.0 in 0")
	x.order("worldborder get")
	x.says("70 block(s) wide")
	x.order("worldborder set 80 1s")
	x.hears("Heard WorldBorderBoundsChangeEvent STARTED_MOVE from 70 to 80.0 in 20", "Heard WorldBorderBoundsChangeFinishEvent 70.0 to 80.0")
	x.order("worldborder set 59999968")
}
