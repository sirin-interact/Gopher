package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestWatcher lets a plugin see what a player does with herself and in windows, and do some of it for her.
func TestWatcher(t *testing.T) {
	for _, version := range []string{"1.21.11", newest()} {
		t.Run(version, func(t *testing.T) { testWatcher(t, version) })
	}
}

func testWatcher(t *testing.T, version string) {
	x := eavesdrop(t, version, "eye")
	x.settles()
	if strings.Contains(x.output(), "this server does not have yet") {
		t.Error("the plugin waits for events that never come")
	}
	x.words()
	x.strangers()
	x.keysAndHands()
	x.gardens()
	x.tables()
	x.shops()
	x.homes()
	x.fights()
	x.acts()
	x.madeWindows()
	if strings.Contains(x.output(), "wrong thread") || strings.Contains(x.output(), "Could not pass event") || strings.Contains(x.output(), "Exception") {
		t.Error("something did not work")
	}
	(&evening{running: x.running}).end()
}

// eye comes from Alice, so that it is behind everything she has done before. The console must be done as well.
func (x *eavesdropper) eye(what string) {
	x.Helper()
	x.asked++
	x.allows(fmt.Sprint(x.asked)) // nothing, but the answer comes after all earlier orders
	x.alice.must("ask", x.alice.Command("eye "+what))
}

func (x *eavesdropper) words() {
	x.Helper()
	s := x.status()
	x.hears(fmt.Sprintf("Saw a client of protocol %d", s.Version.Protocol), "Saw PlayerPreLoginEvent Alice ALLOWED", "Saw ServerTickStartEvent", "Saw ServerTickEndEvent true true true")
	x.alice.must("speak", x.alice.Chat("hello"))
	x.hears("Saw AsyncChatDecorateEvent Alice hello", "Saw AsyncChatEvent hello!", "Saw ChatEvent Alice hello!")
	x.says("<Alice> hello!")
	x.alice.must("speak in private", x.alice.Chat("between us"))
	x.alice.hears("between us")
	if strings.Contains(x.output(), "<Alice> between us!") {
		x.Error("the console shows a line that a plugin has kept from it")
	}
	x.command("minecraft:msg Alice psst")
	x.hears("Saw AsyncChatCommandDecorateEvent nobody psst")
	x.says("Alice: psst!")
	words, err := x.alice.Complete(soon(x.T), "/eye ti")
	if x.alice.must("complete", err); !slices.Equal(words, []string{"time with a tip"}) {
		x.Errorf("Alice can choose from %q", words)
	}
	x.alice.must("write", x.alice.Write(x.at(1, 0, 0), [4]string{"", "no sign here"}))
	x.hears("Saw UncheckedSignChangeEvent FRONT no sign here 4 AIR", "Saw ClientTickEndEvent")
}

// strangers come through a proxy that only a plugin understands.
func (x *eavesdropper) strangers() {
	x.Helper()
	x.hears("Saw PlayerHandshakeEvent 127.0.0.1 127.0.0.1 true")
	bob := x.join(client.Options{Name: "Bob", Forwarded: "play.example.org///192.0.2.44"})
	bob.must("arrive", bob.Ready(soon(x.T)))
	x.eye("who")
	x.hears("Bob is 00000000-0000-000b-0000-00000000000c from 192.0.2.44 at play.example.org with 1")
	bob.Close()
	if _, err := x.dial(client.Options{Name: "Eve", Forwarded: "play.example.org///nobody"}); err == nil || !strings.Contains(err.Error(), "the proxy does not know you") {
		x.Errorf("Eve is not told why she may not join: %v", err)
	}
	if strings.Contains(x.output(), "There is no ") { // before 26.3
		return
	}
	advancement := func(what string) { x.order("advancement %s Alice only minecraft:story/root", what) }
	advancement("grant")
	x.refuses("PlayerAdvancementCriterionRevokeEvent")
	advancement("revoke")
	x.hears("Refused PlayerAdvancementCriterionRevokeEvent")
	x.allows("PlayerAdvancementCriterionRevokeEvent")
	advancement("revoke")
	x.hears("Saw PlayerAdvancementCriterionRevokeEvent", "Saw PlayerAdvancementRevokeEvent")
}

func (x *eavesdropper) keysAndHands() {
	x.Helper()
	alice := x.alice
	alice.must("press keys", alice.Raw("player_input", func(w *wire.Writer) { w.U8(1 | 16) }))
	x.hears("Saw PlayerInputEvent forward jump  after")
	alice.must("let go", alice.Raw("player_input", func(w *wire.Writer) { w.U8(0) }))
	alice.must("change the settings", alice.Raw("client_information", func(w *wire.Writer) {
		w.String("de_de")
		w.U8(5)
		w.VarInt(0)
		w.Bool(true)
		w.U8(0x7E)
		w.VarInt(1)
		w.Bool(false)
		w.Bool(true)
		w.VarInt(0)
	}))
	x.hears("Saw PlayerClientOptionsChangeEvent de_de is new, 5 is new with other skin")
	x.eye("options")
	x.hears("Options 5 false FULL")

	x.holds("minecraft:snowball", " 2")
	x.hears("Saw PlayerInventorySlotChangeEvent 0 or 36 from AIR to SNOWBALL")
	x.looksDown(3)
	x.refuses("PlayerLaunchProjectileEvent")
	alice.must("throw", alice.Use())
	x.hears("Refused PlayerLaunchProjectileEvent SNOWBALL out of SNOWBALL")
	x.allows("PlayerLaunchProjectileEvent")
	alice.must("throw", alice.Use())
	x.hears("Saw PlayerLaunchProjectileEvent SNOWBALL out of SNOWBALL")
	time.Sleep(300 * time.Millisecond)
	if n := alice.carries("minecraft:snowball"); n != 2 {
		x.Errorf("Alice has %d of 2 snowballs that a plugin lets her keep", n)
	}
	x.holds("minecraft:ender_pearl", " 1")
	alice.must("throw a pearl", alice.Use())
	x.hears("Saw PlayerItemCooldownEvent ENDER_PEARL for 20")
	time.Sleep(time.Second)
	x.returns()

	x.holds("minecraft:fishing_rod", "")
	alice.must("cast", alice.Use())
	x.hears("Saw PlayerFishEvent FISHING with HAND")
	x.holds("minecraft:bow", "")
	x.order("give Alice minecraft:arrow")
	alice.until("an arrow", func() bool { return alice.carries("minecraft:arrow") == 1 })
	alice.must("draw", alice.Use())
	time.Sleep(700 * time.Millisecond)
	alice.must("shoot", alice.Release())
	x.hears("Saw PlayerReadyArrowEvent ARROW for BOW", "Saw PlayerStopUsingItemEvent BOW after a while")

	x.holds("minecraft:leather_boots", "")
	x.refuses("PlayerSwapWithEquipmentSlotEvent")
	alice.must("put them on", alice.Use())
	x.hears("Refused PlayerSwapWithEquipmentSlotEvent LEATHER_BOOTS in FEET for AIR")
	x.allows("PlayerSwapWithEquipmentSlotEvent")
	alice.must("put them on", alice.Use())
	x.hears("Saw PlayerInventorySlotChangeEvent 36 or 8 from AIR to LEATHER_BOOTS")
}

func (x *eavesdropper) gardens() {
	x.Helper()
	alice, at := x.alice, x.at(2, 0, 0)
	x.holds("minecraft:stick", "")
	x.sets(beneath(at), "minecraft:grass_block")
	x.sets(at, "minecraft:sweet_berry_bush[age=3]")
	alice.seesBlock(at, "minecraft:sweet_berry_bush")
	alice.must("pick berries", alice.Press(soon(x.T), at, geom.Up))
	x.hears("Saw PlayerHarvestBlockEvent SWEET_BERRY_BUSH with HAND")
	x.proves(`if entity @e[type=item,nbt={Item:{id:"minecraft:diamond"}}]`, "a diamond falls out of the bush")
	x.order("kill @e[type=item]") // or Alice picks it up in the middle of something else
	x.sets(at, "minecraft:flower_pot")
	alice.seesBlock(at, "minecraft:flower_pot")
	x.holds("minecraft:poppy", "")
	x.refuses("PlayerFlowerPotManipulateEvent")
	alice.must("plant", alice.Press(soon(x.T), at, geom.Up))
	x.hears("Refused PlayerFlowerPotManipulateEvent POPPY into FLOWER_POT")
	x.allows("PlayerFlowerPotManipulateEvent")
	x.sets(at, "minecraft:pumpkin")
	alice.seesBlock(at, "minecraft:pumpkin")
	x.holds("minecraft:shears", "")
	alice.must("carve", alice.Press(soon(x.T), at, geom.West))
	x.hears("Saw PlayerShearBlockEvent PUMPKIN drops 1")
	alice.seesBlock(at, "minecraft:carved_pumpkin")
	x.holds("minecraft:iron_pickaxe", "")
	x.sets(at, "minecraft:stone")
	alice.seesBlock(at, "minecraft:stone")
	alice.must("dig", alice.Dig(soon(x.T), at, geom.Up))
	x.hears("Saw PlayerStatisticIncrementEvent MINE_BLOCK STONE by 1", "Saw EntityExhaustionEvent BLOCK_MINED")
	x.order("kill @e[type=item]")
}

// station puts a block next to Alice and opens it with some items in her hotbar.
func (x *eavesdropper) station(block string, items ...string) {
	x.Helper()
	at := x.at(2, 0, 0)
	x.emptiesHands()
	x.sets(at, "minecraft:air")
	x.sets(at, "minecraft:"+block)
	name, _, _ := strings.Cut(block, "[")
	name, _, _ = strings.Cut(name, "{")
	x.alice.seesBlock(at, key.Key("minecraft:"+name))
	for i, item := range items {
		x.order("item replace entity Alice hotbar.%d with minecraft:%s", i, item)
	}
	x.alice.until("her items", func() bool { return len(items) == 0 || x.alice.Slots()[firstHotbar+len(items)-1].Count > 0 })
	x.alice.must("open the "+name, x.alice.Open(soon(x.T), at, geom.Up))
}

func (x *eavesdropper) tables() {
	x.Helper()
	alice := x.alice
	take := func(slot int, mode client.Mode) {
		x.Helper()
		alice.must("click", alice.Click(slot, 0, mode))
	}
	shift := client.QuickMove
	x.station("crafting_table", "oak_planks 2")
	take(37, client.Pickup)
	alice.must("leave one", alice.Click(2, 1, client.Pickup))
	alice.must("leave the other", alice.Click(5, 1, client.Pickup))
	take(0, shift)
	x.hears("Saw ItemCraftedEvent 4 STICK")

	x.station("smithing_table", "netherite_upgrade_smithing_template", "diamond_sword", "netherite_ingot")
	for i := range 3 {
		take(31+i, shift)
	}
	x.refuses("SmithItemEvent")
	take(3, shift)
	x.hears("Refused SmithItemEvent NETHERITE_SWORD in slot 3 by SHIFT_LEFT")
	x.allows("SmithItemEvent")
	take(3, shift)
	x.hears("Saw SmithItemEvent NETHERITE_SWORD in slot 3 by SHIFT_LEFT")
	alice.until("a better sword", func() bool { return alice.carries("minecraft:netherite_sword") == 1 })

	x.station("stonecutter", "stone")
	take(29, shift)
	alice.must("choose", alice.Choose(0))
	x.eye("look")
	x.hears("Saw PlayerStonecutterRecipeSelectEvent CHISELED_STONE_BRICKS out of STONE")

	x.station("loom", "white_banner", "red_dye")
	take(31, shift)
	take(32, shift)
	alice.must("choose", alice.Choose(2))
	x.hears("Saw PlayerLoomPatternSelectEvent WHITE_BANNER")

	x.station(`furnace{Items:[{Slot:2b,id:"minecraft:iron_ingot",count:3}],RecipesUsed:{"minecraft:iron_ingot_from_smelting_raw_iron":3}}`)
	x.eye("look")
	x.hears("Looks at true 0.5 0.5")
	take(2, shift)
	x.hears("Saw FurnaceExtractEvent 3 IRON_INGOT from FURNACE")
	x.proves("if entity @a[level=5..]", "she learned a lot")

	x.station("enchanting_table", "book")
	take(29, shift)
	x.eye("look")
	x.hears("Looks at offers, now unbreaking true")

	used := `iron_sword[minecraft:damage=200,minecraft:repair_cost=60]`
	x.station("anvil", used, used, used)
	take(30, shift)
	take(31, shift)
	x.hears("Saw PrepareAnvilEvent nothing for 122 of 40")
	x.eye("lift")
	take(1, shift)
	take(3, shift)
	x.hears("Saw PrepareAnvilEvent IRON_SWORD for 122 of 1000")
	x.order("experience set Alice 200 levels")
	time.Sleep(200 * time.Millisecond)
	take(2, shift)
	x.proves("if entity @a[level=78]", "she paid 122 levels")
	alice.must("close it", alice.CloseWindow())
	x.sets(x.at(2, 0, 0), "minecraft:air")
}

// proves waits until a condition of /execute holds. The text has to be a new one.
func (x *eavesdropper) proves(condition, text string) {
	x.Helper()
	x.alice.until(text, func() bool {
		x.order("execute %s run say %s", condition, text)
		return strings.Contains(x.output(), "] "+text)
	})
}

func (x *eavesdropper) shops() {
	x.Helper()
	alice := x.alice
	x.order("clear Alice")
	x.order(`summon minecraft:villager %d %d %d {NoAI:1b,VillagerData:{profession:"minecraft:farmer",level:1,type:"minecraft:plains"},Offers:{Recipes:[{buy:{id:"minecraft:dirt",count:1},sell:{id:"minecraft:bread",count:1},maxUses:9,rewardExp:0b}]}}`,
		x.spot.X+2, x.spot.Y, x.spot.Z)
	trader := alice.sees("minecraft:villager")
	x.holds("minecraft:dirt", " 5")
	alice.must("trade", alice.Meet(trader.ID))
	alice.until("a shop", func() bool { return alice.Window() != 0 })
	x.trades("VILLAGER sells BREAD", "PlayerTradeEvent", "minecraft:bread")
	alice.must("close it", alice.CloseWindow())
	x.order("kill @e[type=villager]")

	x.holds("minecraft:dirt", " 5")
	x.eye("open merchant")
	x.hears("Opened merchant MERCHANT")
	alice.until("a shop", func() bool { return alice.Window() != 0 })
	x.trades("1 offers, sells EMERALD", "PlayerPurchaseEvent", "minecraft:emerald")
	alice.must("close it", alice.CloseWindow())
}

func (x *eavesdropper) trades(what, event string, goods key.Key) {
	x.Helper()
	alice := x.alice
	alice.must("select", alice.Raw("select_trade", func(w *wire.Writer) { w.VarInt(0) }))
	x.hears("Saw TradeSelectEvent 0 of 1")
	time.Sleep(200 * time.Millisecond)
	x.refuses(event)
	alice.must("buy", alice.Click(2, 0, client.Pickup))
	x.hears("Refused " + event + " " + what)
	x.allows(event)
	time.Sleep(200 * time.Millisecond)
	alice.must("buy", alice.Click(2, 0, client.QuickMove))
	x.hears("Saw " + event + " " + what)
	alice.until("goods", func() bool { return alice.carries(goods) == 5 })
}

func (x *eavesdropper) homes() {
	x.Helper()
	alice, bed := x.alice, x.at(1, 0, 0)
	x.order("clear Alice")
	x.sets(geom.BlockPos{X: bed.X + 1, Y: bed.Y, Z: bed.Z}, "minecraft:red_bed[facing=east,part=head]")
	x.sets(bed, "minecraft:red_bed[facing=east,part=foot]")
	alice.seesBlock(bed, "minecraft:red_bed")
	alice.must("go to bed by day", alice.Press(soon(x.T), bed, geom.Up))
	x.hears("Saw PlayerBedFailEnterEvent NOT_POSSIBLE_NOW RED_BED false", "Saw PlayerSpawnChangeEvent BED false", "Saw PlayerSetSpawnEvent BED RED_BED true")
	for _, said := range []string{"home, sweet home", "no sleep for you"} {
		_, err := alice.Hear(soon(x.T), func(m client.Message) bool { return strings.Contains(m.Text, said) })
		alice.must("hear "+said, err)
	}
	x.order("time set midnight")
	time.Sleep(time.Second)
	alice.must("go to bed", alice.Press(soon(x.T), bed, geom.Up))
	x.hears("Saw PlayerDeepSleepEvent Alice")
	x.order("time set noon")
	x.refuses("PlayerSetSpawnEvent")
	x.order("spawnpoint Alice %d %d %d", x.spot.X, x.spot.Y, x.spot.Z)
	x.hears("Refused PlayerSetSpawnEvent COMMAND AIR false", "Saw PlayerSpawnChangeEvent COMMAND true")
	x.allows("PlayerSetSpawnEvent")
	x.sets(bed, "minecraft:air")
	x.sets(geom.BlockPos{X: bed.X + 1, Y: bed.Y, Z: bed.Z}, "minecraft:air")
	x.returns()
}

func (x *eavesdropper) fights() {
	x.Helper()
	alice := x.alice
	x.order("kill @e[type=!player]")
	cow := x.summons("cow", 1.5, "{NoAI:1b,attributes:[{id:\"minecraft:max_health\",base:100}],Health:100f}")
	x.refuses("PrePlayerAttackEntityEvent")
	alice.must("hit the cow", alice.Attack(cow.ID))
	x.hears("Refused PrePlayerAttackEntityEvent COW true")
	x.allows("PrePlayerAttackEntityEvent")
	alice.must("hit the cow", alice.Attack(cow.ID))
	x.hears("Saw PrePlayerAttackEntityEvent COW true", "Saw PlayerAttackEntityCooldownResetEvent COW", "Saw EntityDamageByEntityEvent COW by Alice ENTITY_ATTACK of Alice",
		"Saw EntityExhaustionEvent ATTACK")
	x.order("summon minecraft:experience_orb %d %d %d {Value:5}", x.spot.X, x.spot.Y, x.spot.Z)
	x.hears("Saw PlayerExpCooldownChangeEvent PICKUP_ORB 2")

	time.Sleep(time.Second)
	x.holds("minecraft:iron_sword", "")
	x.eye("hurt")
	x.hears("Hurt", "Saw EntityDamageByEntityEvent COW by ARROW PROJECTILE of Alice")
	time.Sleep(time.Second)
	x.eye("hit")
	x.hears("Hit")
	x.proves(`if items entity Alice weapon.mainhand minecraft:iron_sword[minecraft:damage=1]`, "the sword is worn")
	x.eye("hide")
	x.hears("Saw PlayerHideEntityEvent COW", "Saw PlayerShowEntityEvent COW")
	x.order("kill @e[type=!player]")
	x.hears("Saw PlayerTrackEntityEvent COW", "Saw PlayerUntrackEntityEvent COW")
	x.refuses("PlayerTrackEntityEvent")
	x.order("summon minecraft:pig %d %d %d {NoAI:1b}", x.spot.X+2, x.spot.Y, x.spot.Z)
	x.hears("Refused PlayerTrackEntityEvent PIG")
	x.allows("PlayerTrackEntityEvent")
	x.summons("sheep", 1.5, "{NoAI:1b}")
	if len(alice.near("minecraft:pig")) != 0 {
		x.Error("Alice sees a pig that a plugin keeps from her")
	}
	x.order("kill @e[type=!player]")
}

func (x *eavesdropper) acts() {
	x.Helper()
	at := x.at(2, 0, 0)
	forget := func() {
		x.order("kill @e[type=!player]")
		x.order("experience set Alice 0 levels")
		x.order("experience set Alice 0 points")
	}
	forget()
	x.holds("minecraft:iron_pickaxe", "")
	x.sets(at, "minecraft:diamond_ore")
	x.refuses("BlockBreakEvent")
	x.eye("mine")
	x.hears("Refused BlockBreakEvent Alice DIAMOND_ORE for some", "Mined false DIAMOND_ORE")
	x.allows("BlockBreakEvent")
	x.eye("mine")
	x.hears("Saw BlockBreakEvent Alice DIAMOND_ORE for some", "Mined true AIR")
	x.proves("unless entity @a[level=0,nbt={XpP:0.0f}]", "she learns from what she mined")
	forget()
	x.sets(at, "minecraft:diamond_ore")
	x.eye("break")
	x.hears("Broke true")
	x.proves("unless entity @a[level=0,nbt={XpP:0.0f}]", "she learns from what broke")
	forget()
	x.order("gamerule minecraft:natural_health_regeneration false")
	x.eye("heal")
	x.hears("Saw EntityRegainHealthEvent Alice 3.0 CUSTOM", "Healed to 13.0")
	x.order("clear Alice")
	x.eye("give")
	x.hears("Gave, left 0, dropped the rest true")
	x.order("clear Alice")
	x.order("kill @e[type=item]")
}

func (x *eavesdropper) madeWindows() {
	x.Helper()
	alice := x.alice
	x.command("eye open anvil")
	x.hears("Made anvil with IRON_SWORD up to 99", "Opened anvil true IRON_SWORD up to 99")
	alice.until("an anvil", func() bool { return alice.Window() != 0 && len(alice.Slots()) == 39 && alice.Slots()[0].Count == 1 })
	alice.must("close it", alice.CloseWindow())
	x.command("eye open chest")
	x.hears("Opened chest true 18")
	alice.until("a chest", func() bool { return alice.Window() != 0 && len(alice.Slots()) == 54 && alice.Slots()[3].Count == 7 })
	alice.must("take the sticks", alice.Click(3, 0, client.QuickMove))
	alice.until("sticks", func() bool { return alice.carries("minecraft:stick") == 7 })
	x.command("eye open far")
	x.hears("Opened far SMITHING")
	alice.until("no window", func() bool { return alice.Window() == 0 })
	x.command("eye open all")
	x.hears("Made all but 0")
}
