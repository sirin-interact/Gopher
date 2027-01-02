package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestEvents lets a plugin hear, change and refuse what happens beside the large events.
func TestEvents(t *testing.T) {
	for _, version := range []string{"1.21.11", newest()} {
		t.Run(version, func(t *testing.T) { testEvents(t, version) })
	}
}

// eavesdropper is a server with a plugin that says once what it hears of each event.
type eavesdropper struct {
	*running
	alice  bot
	spot   geom.BlockPos
	orders string // the command of the plugin
	asked  int
}

// hears waits until the plugin has said something, now or before.
func (x *eavesdropper) hears(texts ...string) {
	x.Helper()
	for _, text := range texts {
		for end := time.Now().Add(patience); !strings.Contains(x.output(), text+"\n") && !strings.Contains(x.output(), text+"\r"); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(end) {
				x.Errorf("the plugin did not say %q", text)
				break
			}
		}
	}
}

func (x *eavesdropper) order(format string, args ...any) {
	x.command("minecraft:" + fmt.Sprintf(format, args...))
}

func (x *eavesdropper) refuses(event string) {
	x.Helper()
	x.command(x.orders + " refuse " + event)
	x.hears("Now to refuse " + event)
}

func (x *eavesdropper) allows(event string) {
	x.Helper()
	x.command(x.orders + " allow " + event)
	x.hears("Now to allow " + event)
}

// emptiesHands takes away what lies around as well, or Alice picks it up in between.
func (x *eavesdropper) emptiesHands() {
	x.Helper()
	x.order("kill @e[type=item]")
	x.order("clear Alice")
	x.alice.until("empty hands", func() bool { return x.alice.Slots()[firstHotbar].Count == 0 })
}

// holds gives Alice nothing but one stack, in the first slot of her hotbar.
func (x *eavesdropper) holds(name key.Key, rest string) {
	x.Helper()
	x.emptiesHands()
	x.order("give Alice %s%s", name, rest)
	x.alice.until("a "+string(name), func() bool { return x.alice.carries(name) > 0 })
	x.alice.must("hold it", x.alice.Hold(0))
}

// at is a place next to where Alice stands.
func (x *eavesdropper) at(dx, dy, dz int32) geom.BlockPos {
	return geom.BlockPos{X: x.spot.X + dx, Y: x.spot.Y + dy, Z: x.spot.Z + dz}
}

func (x *eavesdropper) sets(p geom.BlockPos, block string) {
	x.order("setblock %d %d %d %s", p.X, p.Y, p.Z, block)
}

func (x *eavesdropper) summons(what string, dx float64, tag string) client.Entity {
	x.Helper()
	x.order("summon minecraft:%s %.1f %d %.1f %s", what, float64(x.spot.X)+0.5+dx, x.spot.Y, float64(x.spot.Z)+0.5, tag)
	return x.alice.sees(key.Key("minecraft:" + what))
}

// returns brings Alice back to where she stood in the beginning.
func (x *eavesdropper) returns() {
	x.Helper()
	x.order("tp Alice %.1f %d %.1f", float64(x.spot.X)+0.5, x.spot.Y, float64(x.spot.Z)+0.5)
	x.alice.until("the old place", func() bool { return x.alice.feet() == x.spot })
}

func (x *eavesdropper) looksDown(dx float64) {
	x.Helper()
	x.alice.must("look", x.alice.Aim(geom.Vec3{X: float64(x.spot.X) + 0.5 + dx, Y: float64(x.spot.Y), Z: float64(x.spot.Z) + 0.5}, 0))
}

// eavesdrop starts a server with one of our plugins and a player, whose client can write down what it gets.
func eavesdrop(t *testing.T, version, plugin string, tapes ...*trace) *eavesdropper {
	t.Helper()
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	jar := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", plugin+".jar")
	if _, err := os.Stat(jar); err != nil {
		t.Skip("the plugin that listens is not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	r := k.start(t, k.pluginFolder(t, "level-type=flat\ndifficulty=easy\nspawn-protection=0\ngenerate-structures=false\n", jar))
	alice := client.Options{Name: "Alice"}
	for _, tape := range tapes {
		tape.names, alice.Record = k.data.Packets["play.clientbound"], tape.record
	}
	return &eavesdropper{running: r, alice: r.join(alice), orders: plugin}
}

// settles brings Alice to the ground, in a world where nothing happens by itself.
func (x *eavesdropper) settles() {
	x.Helper()
	x.order("gamerule minecraft:spawn_mobs false")
	x.order("gamerule minecraft:advance_time false")
	x.order("time set noon")
	x.alice.must("arrive", x.alice.Ready(soon(x.T)))
	const ground = -60
	x.alice.until("ground", func() bool { return x.alice.Position().Y == ground })
	x.spot = x.alice.feet()
	x.order("kill @e[type=!player]")
}

func testEvents(t *testing.T, version string) {
	x := eavesdrop(t, version, "ear")
	r := x.running
	x.hears("EarPlugin listens to events that this server does not have yet: AsyncStructureGenerateEvent",
		"Heard PlayerSpawnLocationEvent Alice", "Heard PlayerChunkLoadEvent", "Heard EntitiesLoadEvent", "Heard PlayerClientLoadedWorldEvent")
	x.settles()

	x.effects()
	x.belongings()
	x.stations()
	x.animals()
	x.vehicles()
	x.missiles()
	x.places()
	x.hands()
	if strings.Contains(r.output(), "wrong thread") || strings.Contains(r.output(), "Could not pass event") {
		t.Error("an event did not work")
	}
	(&evening{running: r}).end()
}

func (x *eavesdropper) effects() {
	x.Helper()
	x.order("effect give Alice minecraft:speed 100 1")
	x.hears("Heard EntityPotionEffectEvent Alice ADDED speed by COMMAND new")
	x.order("effect give Alice minecraft:speed 200 1")
	x.hears("Heard EntityPotionEffectEvent Alice CHANGED speed by COMMAND old new")
	x.order("effect clear Alice")
	x.hears("Heard EntityPotionEffectEvent Alice CLEARED speed by COMMAND old")
	x.order("effect give Alice minecraft:luck 1")
	x.hears("Heard EntityPotionEffectEvent Alice REMOVED luck by EXPIRATION old")
	x.refuses("EntityPotionEffectEvent")
	x.order("effect give Alice minecraft:levitation 5 100")
	x.hears("Refused EntityPotionEffectEvent Alice ADDED levitation by COMMAND new")
	x.allows("EntityPotionEffectEvent")

	x.order("weather rain")
	x.hears("Heard WeatherChangeEvent true by COMMAND")
	x.order("weather thunder")
	x.hears("Heard ThunderChangeEvent true by COMMAND")
	x.refuses("WeatherChangeEvent")
	x.order("weather clear")
	x.hears("Refused WeatherChangeEvent false by COMMAND", "Heard ThunderChangeEvent false by COMMAND")
	x.allows("WeatherChangeEvent")
	x.order("weather clear")
	x.hears("Heard WeatherChangeEvent false by COMMAND")

	x.order("summon minecraft:experience_orb %d %d %d {Value:5}", x.spot.X, x.spot.Y, x.spot.Z)
	x.hears("Heard PlayerPickupExperienceEvent something", "Heard PlayerExpChangeEvent Alice 5 from EXPERIENCE_ORB", "Heard PlayerLevelChangeEvent Alice from 0 to 1")
}

func (x *eavesdropper) belongings() {
	x.Helper()
	alice := x.alice
	x.order("give Alice minecraft:iron_helmet")
	alice.until("a helmet", func() bool { return alice.carries("minecraft:iron_helmet") == 1 })
	alice.must("put it on", alice.Click(alice.slotOf("minecraft:iron_helmet"), 0, client.QuickMove))
	x.hears("Heard PlayerArmorChangeEvent Alice HEAD AIR to IRON_HELMET", "Heard EntityEquipmentChangedEvent Alice [HAND, HEAD]")

	stone := x.at(2, 0, 0)
	x.holds("minecraft:iron_pickaxe", "[minecraft:damage=248]")
	for _, heard := range []string{"Heard PlayerItemDamageEvent Alice IRON_PICKAXE 1", "Heard PlayerItemBreakEvent Alice IRON_PICKAXE"} {
		x.sets(stone, "minecraft:stone")
		alice.seesBlock(stone, "minecraft:stone")
		alice.must("dig", alice.Dig(soon(x.T), stone, geom.Up))
		x.hears(heard)
	}
	alice.until("a broken pickaxe", func() bool { return alice.carries("minecraft:iron_pickaxe") == 0 })
	x.hears("Heard PlayerArmSwingEvent Alice HAND")

	x.holds("minecraft:iron_pickaxe", `[minecraft:damage=100,minecraft:enchantments={"minecraft:mending":1}]`)
	x.order("summon minecraft:experience_orb %d %d %d {Value:3}", x.spot.X, x.spot.Y, x.spot.Z)
	x.hears("Heard PlayerItemMendEvent IRON_PICKAXE in HAND by 6")

	// The plugin lets sticks be diamonds.
	x.holds("minecraft:oak_planks", " 2")
	const result, first, third = 0, 1, 3
	alice.must("take the planks", alice.Click(firstHotbar, 0, client.Pickup))
	alice.must("leave one", alice.Click(first, 1, client.Pickup))
	alice.must("leave the other", alice.Click(third, 1, client.Pickup))
	x.hears("Heard PrepareItemCraftEvent OAK_BUTTON", "Heard PrepareItemCraftEvent STICK")
	alice.until("a diamond", func() bool {
		s := alice.Slots()[result]
		return s.Count == 1 && s.Item == int32(x.alice.k.data.ID("minecraft:item", "minecraft:diamond"))
	})
	alice.must("take it", alice.Click(result, 0, client.QuickMove))
	alice.until("a diamond of her own", func() bool {
		return alice.carries("minecraft:diamond") == 1 && alice.carries("minecraft:oak_planks") == 0
	})

	x.order("summon minecraft:item %d %d %d {Item:{id:\"minecraft:dirt\",count:1},PickupDelay:32767s,Age:5990s}", x.spot.X+4, x.spot.Y, x.spot.Z)
	x.hears("Heard ItemDespawnEvent DIRT")
	for range 2 {
		x.order("summon minecraft:item %d %d %d {Item:{id:\"minecraft:clay\",count:1},PickupDelay:100s}", x.spot.X+6, x.spot.Y, x.spot.Z)
	}
	x.hears("Heard ItemMergeEvent CLAY into CLAY")
	x.order("kill @e[type=item]")
}

func (x *eavesdropper) stations() {
	x.Helper()
	alice, t, block := x.alice, x.T, x.at(2, 0, 0)
	x.sets(block, `minecraft:furnace{Items:[{Slot:0b,id:"minecraft:raw_iron",count:1},{Slot:1b,id:"minecraft:coal",count:1}]}`)
	x.hears("Heard FurnaceBurnEvent COAL for 1600", "Heard FurnaceStartSmeltEvent RAW_IRON for 200")
	x.hears("Heard FurnaceSmeltEvent RAW_IRON to IRON_INGOT by minecraft:iron_ingot_from_smelting_raw_iron")
	alice.seesBlock(block, "minecraft:furnace")
	alice.must("open the furnace", alice.Open(soon(t), block, geom.Up))
	alice.must("take what is done", alice.Click(2, 0, client.QuickMove))
	alice.until("gold", func() bool { return alice.carries("minecraft:gold_ingot") == 2 })
	alice.must("close the furnace", alice.CloseWindow())

	x.sets(block, `minecraft:brewing_stand{BrewTime:20s,Items:[{Slot:0b,id:"minecraft:potion",count:1,components:{"minecraft:potion_contents":{potion:"minecraft:water"}}},`+
		`{Slot:3b,id:"minecraft:nether_wart",count:1},{Slot:4b,id:"minecraft:blaze_powder",count:1}]}`)
	x.hears("Heard BrewingStandFuelEvent BLAZE_POWDER for 20", "Heard BrewEvent NETHER_WART makes 3")
	alice.seesBlock(block, "minecraft:brewing_stand")
	alice.must("open the stand", alice.Open(soon(t), block, geom.Up))
	alice.must("take the bottle", alice.Click(0, 0, client.QuickMove))
	alice.until("honey", func() bool { return alice.carries("minecraft:honey_bottle") == 1 })
	alice.must("close the stand", alice.CloseWindow())

	x.sets(block, "minecraft:enchanting_table")
	alice.seesBlock(block, "minecraft:enchanting_table")
	x.holds("minecraft:book", "")
	x.order("give Alice minecraft:lapis_lazuli 3")
	alice.until("lapis lazuli", func() bool { return alice.carries("minecraft:lapis_lazuli") == 3 })
	alice.must("open the table", alice.Open(soon(t), block, geom.Up))
	const tableHotbar = 29
	alice.must("give it a book", alice.Click(tableHotbar, 0, client.QuickMove))
	alice.must("pay", alice.Click(tableHotbar+1, 0, client.QuickMove))
	x.hears("Heard PrepareItemEnchantEvent BOOK with 0 at ENCHANTING_TABLE")
	alice.must("choose the first offer", alice.Choose(0))
	x.hears("Heard EnchantItemEvent BOOK with something for button 0 at ENCHANTING_TABLE")
	alice.until("a book with magic", func() bool { return alice.carries("minecraft:enchanted_book") == 1 })
	alice.must("close the table", alice.CloseWindow())

	x.sets(block, "minecraft:grindstone")
	alice.seesBlock(block, "minecraft:grindstone")
	x.holds("minecraft:iron_sword", `[minecraft:enchantments={"minecraft:sharpness":1}]`)
	alice.must("open the grindstone", alice.Open(soon(t), block, geom.Up))
	const stoneHotbar, stoneResult = 30, 2
	alice.must("put the sword in", alice.Click(stoneHotbar, 0, client.QuickMove))
	x.hears("Heard PrepareGrindstoneEvent IRON_SWORD")
	alice.must("take what comes out", alice.Click(stoneResult, 0, client.QuickMove))
	alice.until("an emerald", func() bool { return alice.carries("minecraft:emerald") == 1 })
	alice.must("close the grindstone", alice.CloseWindow())

	x.sets(block, "minecraft:cauldron")
	alice.seesBlock(block, "minecraft:cauldron")
	x.refuses("CauldronLevelChangeEvent")
	x.holds("minecraft:water_bucket", "")
	alice.must("fill the cauldron", alice.Press(soon(t), block, geom.Up))
	x.hears("Refused CauldronLevelChangeEvent Alice BUCKET_EMPTY WATER_CAULDRON")
	x.allows("CauldronLevelChangeEvent")
	alice.must("fill it again", alice.Press(soon(t), block, geom.Up))
	x.hears("Heard CauldronLevelChangeEvent Alice BUCKET_EMPTY WATER_CAULDRON")
	alice.seesBlock(block, "minecraft:water_cauldron")
	x.sets(block, "minecraft:air")
}

func (x *eavesdropper) animals() {
	x.Helper()
	alice := x.alice
	sheep := x.summons("sheep", 1.5, "{NoAI:1b,Color:0b}")
	x.holds("minecraft:red_dye", "")
	alice.must("dye the sheep", alice.Meet(sheep.ID))
	x.hears("Heard SheepDyeWoolEvent Alice RED")
	x.holds("minecraft:shears", "")
	alice.must("shear the sheep", alice.Meet(sheep.ID))
	x.hears("Heard PlayerShearEntityEvent Alice SHEEP with SHEARS")
	alice.sees("minecraft:item")
	x.order("tp @e[type=sheep] ~ ~ ~")
	x.hears("Heard EntityTeleportEvent SHEEP")
	x.order("kill @e[type=!player]")

	x.holds("minecraft:wheat", " 2")
	a, b := x.summons("cow", 1.5, "{Tags:[\"a\"]}"), client.Entity{}
	x.order("summon minecraft:cow %d %d %d {Tags:[\"b\"]}", x.spot.X+1, x.spot.Y, x.spot.Z+1)
	alice.until("two cows", func() bool {
		for _, e := range alice.near("minecraft:cow") {
			if e.ID != a.ID {
				b = e
			}
		}
		return b.ID != 0
	})
	alice.must("feed a cow", alice.Meet(a.ID))
	alice.must("feed the other", alice.Meet(b.ID))
	x.hears("Heard EntityEnterLoveModeEvent COW by Alice for 600", "Heard EntityBreedEvent COW of COW by Alice with WHEAT")
	x.order("kill @e[type=!player]")

	x.order("summon minecraft:slime %d %d %d {Size:1,Health:0.1f,NoAI:1b}", x.spot.X+3, x.spot.Y, x.spot.Z)
	alice.sees("minecraft:slime")
	x.order("kill @e[type=slime]")
	x.hears("Heard SlimeSplitEvent SLIME", "Heard EntityTransformEvent SLIME SPLIT into 2")
	x.order("kill @e[type=!player]")
	x.order("kill @e[type=!player]")
}

func (x *eavesdropper) vehicles() {
	x.Helper()
	alice := x.alice
	x.holds("minecraft:oak_boat", " 2")
	x.looksDown(2)
	x.refuses("EntityPlaceEvent")
	alice.must("place the boat", alice.Use())
	x.hears("Refused EntityPlaceEvent Alice OAK_BOAT on UP")
	x.allows("EntityPlaceEvent")
	alice.must("place the boat", alice.Use())
	x.hears("Heard EntityPlaceEvent Alice OAK_BOAT on UP", "Heard VehicleCreateEvent OAK_BOAT")
	boat := alice.sees("minecraft:oak_boat")
	if n := len(alice.near("minecraft:oak_boat")); n != 1 {
		x.Errorf("there are %d boats", n)
	}
	alice.must("get into the boat", alice.Meet(boat.ID))
	x.hears("Heard EntityMountEvent Alice on OAK_BOAT")
	alice.until("a seat", func() bool { return alice.Riding() == boat.ID })
	alice.must("get off", alice.GetOff())
	x.hears("Heard EntityDismountEvent Alice from OAK_BOAT")
	alice.until("the shore", func() bool { return alice.Riding() == 0 })
	x.holds("minecraft:diamond_axe", "")
	alice.until("a wreck", func() bool {
		if _, there := alice.Entity(boat.ID); !there {
			return true
		}
		alice.must("hit the boat", alice.Attack(boat.ID))
		time.Sleep(300 * time.Millisecond)
		return false
	})
	x.hears("Heard VehicleDestroyEvent OAK_BOAT by Alice")
	x.order("kill @e[type=!player]")
}

func (x *eavesdropper) missiles() {
	x.Helper()
	alice := x.alice
	x.returns()
	x.looksDown(3)
	x.holds("minecraft:egg", "")
	alice.must("throw the egg", alice.Use())
	x.hears("Heard PlayerEggThrowEvent Alice")
	alice.until("two pigs", func() bool { return len(alice.near("minecraft:pig")) == 2 })
	x.order("kill @e[type=!player]")
	x.holds("minecraft:experience_bottle", "")
	alice.must("throw the bottle", alice.Use())
	x.hears("Heard ExpBottleEvent 3 shown true")
	x.holds("minecraft:lingering_potion", `[minecraft:potion_contents={potion:"minecraft:swiftness"}]`)
	x.looksDown(1)
	alice.must("throw the potion", alice.Use())
	x.hears("Heard LingeringPotionSplashEvent AREA_EFFECT_CLOUD of LINGERING_POTION", "Heard AreaEffectCloudApplyEvent 1 in AREA_EFFECT_CLOUD",
		"Heard EntityPotionEffectEvent Alice ADDED speed by AREA_EFFECT_CLOUD new")
	x.order("kill @e[type=!player]")
	x.order("summon minecraft:arrow %.1f %d %.1f {pickup:1b}", float64(x.spot.X)+0.5, x.spot.Y+1, float64(x.spot.Z)+0.5)
	x.hears("Heard PlayerPickupArrowEvent Alice ARROW as ARROW")
	alice.until("the arrow", func() bool { return alice.carries("minecraft:arrow") == 1 })

	x.summons("zombie", 2, `{IsBaby:0b,equipment:{head:{id:"minecraft:leather_helmet",count:1}}}`)
	x.hears("Heard EntityKnockbackByEntityEvent Alice by ZOMBIE ENTITY_ATTACK", "Heard PlayerVelocityEvent Alice")
	x.order("kill @e[type=!player]")
	x.order("effect give Alice minecraft:instant_health 1 10")
}

func (x *eavesdropper) places() {
	x.Helper()
	alice, t := x.alice, x.T
	x.returns()
	x.holds("minecraft:oak_sign", " 2")
	_, err := alice.Place(soon(t), beneath(x.at(2, 0, 0)), geom.Up)
	alice.must("place a sign", err)
	x.hears("Heard PlayerOpenSignEvent Alice PLACE FRONT OAK_SIGN", "Heard PlayerSignOpenEvent Alice PLACE")
	x.sets(x.at(2, 0, 0), "minecraft:air")

	frame := x.at(3, 0, -1)
	x.order("fill %d %d %d %d %d %d minecraft:obsidian", frame.X, frame.Y, frame.Z, frame.X, frame.Y+4, frame.Z+3)
	x.order("fill %d %d %d %d %d %d minecraft:air", frame.X, frame.Y+1, frame.Z+1, frame.X, frame.Y+3, frame.Z+2)
	x.refuses("PortalCreateEvent")
	inside := geom.BlockPos{X: frame.X, Y: frame.Y + 1, Z: frame.Z + 1}
	alice.seesBlock(inside, "minecraft:air")
	x.sets(inside, "minecraft:fire")
	x.hears("Refused PortalCreateEvent FIRE with 6")
	x.allows("PortalCreateEvent")
	x.sets(inside, "minecraft:air")
	x.sets(inside, "minecraft:fire")
	x.hears("Heard PortalCreateEvent FIRE with 6")
	alice.seesBlock(inside, "minecraft:nether_portal")
	x.order("fill %d %d %d %d %d %d minecraft:air", frame.X, frame.Y, frame.Z, frame.X, frame.Y+4, frame.Z+3)

	step := x.at(-2, 0, 0)
	x.sets(step, "minecraft:stone")
	alice.seesBlock(step, "minecraft:stone")
	alice.walk(float64(step.X)+0.5, float64(step.Z)+0.5)
	x.hears("Heard PlayerJumpEvent Alice")

	bed := x.at(1, 0, 0)
	x.returns()
	x.sets(geom.BlockPos{X: bed.X + 1, Y: bed.Y, Z: bed.Z}, "minecraft:red_bed[facing=east,part=head]")
	x.sets(bed, "minecraft:red_bed[facing=east,part=foot]")
	alice.seesBlock(bed, "minecraft:red_bed")
	x.order("time set midnight")
	time.Sleep(time.Second)
	alice.must("go to bed", alice.Press(soon(t), bed, geom.Up))
	time.Sleep(time.Second)
	x.order("time set day")
	x.hears("Heard PlayerBedLeaveEvent Alice RED_BED")

	x.order("tp Alice %d %d %d", x.spot.X+600, x.spot.Y, x.spot.Z)
	x.hears("Heard PlayerChunkUnloadEvent")
}
