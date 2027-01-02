package main

import (
	"regexp"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// count returns how many packets of a name have come.
func (t *trace) count(name string) (n int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, p := range t.packets {
		if p.name == name {
			n++
		}
	}
	return n
}

func (x *eavesdropper) modes(version string) {
	x.Helper()
	x.refuses("PlayerGameModeChangeEvent")
	x.alters("PlayerGameModeChangeEvent", "cancelMessage", "NotHere")
	x.order("gamemode creative Alice")
	x.expect(regexp.MustCompile(`INFO\]: NotHere`), patience)
	x.order("op Alice")
	x.alice.runs("gamemode adventure")
	x.alice.hears("NotHere")
	if version == newest() {
		x.alters("PlayerGameModeChangeEvent", "cancelMessage", "NotByKeys")
		x.alice.must("press the keys", x.alice.Raw("change_game_mode", func(w *wire.Writer) { w.VarInt(1) }))
		x.alice.hears("NotByKeys")
	}
	x.allows("PlayerGameModeChangeEvent")
	x.tells("@a[gamemode=survival]", "she stays as she was")
	x.order("deop Alice")
}

func (x *eavesdropper) brews(seen *trace) {
	x.Helper()
	x.alters("BrewingStartEvent", "setRecipeBrewTime", "800")
	x.alters("BrewingStartEvent", "setBrewingTime", "600")
	x.station("brewing_stand", `potion[minecraft:potion_contents="minecraft:water"]`, "nether_wart", "blaze_powder")
	const hotbar = 32
	for i := range 3 {
		x.alice.must("fill the stand", x.alice.Click(hotbar+i, 0, client.QuickMove))
	}
	x.hears("Changed BrewingStartEvent block=BREWING_STAND brewingtime=600 recipebrewtime=800 source=NETHER_WARTx1")
	shown := map[byte]int16{0: 600, 2: 800} // by the numbers that clients know
	if x.kit.data.Version.Protocol < 777 {  // who know only brewing that takes 400 ticks
		shown = map[byte]int16{0: 300}
	}
	for number, value := range shown {
		x.alice.until("how long it takes", func() bool {
			return seen.has("container_set_data", string([]byte{0, number, byte(value >> 8), byte(value)}))
		})
	}
	x.alice.must("close it", x.alice.CloseWindow())
	x.sets(x.at(2, 0, 0), "minecraft:air")
	x.field()
}

func (x *eavesdropper) riders() {
	x.Helper()
	x.fills(x.at(2, 0, 0), x.at(6, 0, 0), "rail")
	rolls := func(said string) {
		x.summons("cow", 4.5, "{NoAI:1b}") // a cart stops at one 2 blocks away
		x.summons("minecart", 2, "{Motion:[0.4d,0d,0d]}")
		x.expect(regexp.MustCompile(said+" VehicleEntityCollisionEvent entity=COW vehicle=MINECART"), patience)
		x.order("execute as @e[type=cow] on vehicle run tag @s add full")
	}
	rolls("Heard")
	x.tells("@e[type=minecart,tag=full]", "a cart with a cow")
	x.field()
	x.alters("VehicleEntityCollisionEvent", "setPickupCancelled", "true")
	rolls("Changed")
	x.tells("@e[type=minecart,tag=!full]", "a cart without a cow")
	x.field()
	x.allows("VehicleEntityCollisionEvent")
	x.fills(x.at(2, 0, 0), x.at(6, 0, 0), "air")
}

func (x *eavesdropper) takes(seen *trace) {
	x.Helper()
	const flight, event = "take_item_entity", "PlayerAttemptPickupItemEvent"
	drop := func(item string) { // which Alice has to see before she takes it
		x.order(`summon minecraft:item %d %d %d {Item:{id:"minecraft:%s",count:3},PickupDelay:20}`, x.spot.X, x.spot.Y, x.spot.Z, item)
	}
	x.refuses(event)
	x.alters(event, "setFlyAtPlayer", "true")
	before := seen.count(flight)
	drop("stone")
	x.hears("Changed PlayerAttemptPickupItemEvent flyatplayer=true item=ITEM player=Alice remaining=0")
	x.alice.until("how the item flies", func() bool { return seen.count(flight) > before })
	x.tells("@e[type=item]", "an item that stays all the same")
	x.allows(event)
	x.field()
	hears := func() {
		_, err := x.alice.Ping(soon(x.T))
		x.alice.must("hear all that has happened", err)
	}
	hears() // of the stone, which she may have taken in the end

	x.alters(event, "setFlyAtPlayer", "false")
	x.alters("PlayerPickupArrowEvent", "setFlyAtPlayer", "false")
	before = seen.count(flight)
	drop("dirt")
	x.alice.until("dirt", func() bool { return x.alice.carries("minecraft:dirt") == 3 })
	x.order("summon minecraft:arrow %d %d %d {pickup:1b}", x.spot.X, x.spot.Y+1, x.spot.Z)
	x.alice.until("an arrow", func() bool { return x.alice.carries("minecraft:arrow") == 1 })
	if hears(); seen.count(flight) != before {
		x.Errorf("%d items fly that should not", seen.count(flight)-before)
	}
	x.allows(event)
	x.allows("PlayerPickupArrowEvent")
	drop("cobblestone")
	x.alice.until("how the next item flies", func() bool { return seen.count(flight) > before })
	x.field()
}
