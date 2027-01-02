package main

import (
	"regexp"

	"github.com/sirin-interact/gopher/tools/bots/client"
)

func (x *eavesdropper) creepers() {
	x.Helper()
	x.summons("creeper", 6, "{NoAI:1b}")
	x.refuses("CreeperPowerEvent")
	x.command("tattler power true")
	x.hears("Refused CreeperPowerEvent cause=SET_ON entity=CREEPER lightning=nothing", "A creeper after power true: false")
	x.allows("CreeperPowerEvent")
	x.command("tattler power true")
	x.hears("Heard CreeperPowerEvent cause=SET_ON entity=CREEPER lightning=nothing", "A creeper after power true: true")
	x.command("tattler power false")
	x.hears("Heard CreeperPowerEvent cause=SET_OFF entity=CREEPER lightning=nothing", "A creeper after power false: false")
	x.field()

	x.command("tattler pause 40")
	x.expect(regexp.MustCompile("Heard PlayerExpCooldownChangeEvent .*newcooldown=40 .*reason=PLUGIN"), patience)
	x.hears("A pause of 40 lasts 40")
	x.alters("PlayerExpCooldownChangeEvent", "setNewCooldown", "700")
	x.command("tattler pause 50")
	x.expect(regexp.MustCompile("A pause of 50 lasts (700|699)"), patience)
	x.allows("PlayerExpCooldownChangeEvent")
}

// hints is about what the table shows, which a plugin has made something that it never gives by itself.
func (x *eavesdropper) hints() {
	x.Helper()
	x.order("experience set Alice 30 levels")
	x.station("enchanting_table", "iron_sword", "lapis_lazuli 3")
	const hotbar = 29
	for i := range 2 {
		x.alice.must("put it in", x.alice.Click(hotbar+i, 0, client.QuickMove))
	}
	x.expect(regexp.MustCompile("Heard PrepareItemEnchantEvent .*item=IRON_SWORDx1"), patience)
	x.alice.must("choose the first offer", x.alice.Choose(0))
	x.expect(regexp.MustCompile("Heard EnchantItemEvent .*enchantmenthint=mending"), patience)
	x.alice.must("close it", x.alice.CloseWindow())
	x.sets(x.at(2, 0, 0), "minecraft:air")
	x.field()
}

func (x *eavesdropper) harms(version string) {
	x.Helper()
	targets := []string{"item_frame", "oak_boat"}
	if version == newest() {
		targets = append(targets, "cushion")
	}
	x.summons("cow", 6, "{NoAI:1b}")
	for i, what := range targets {
		x.summons(what, float64(2+i), "{Facing:1b}")
		x.order("damage @e[type=%s,limit=1] 50 minecraft:arrow by @e[type=cow,limit=1] from Alice", what)
	}
	if version != newest() { // its events do not name the source
		x.expect(regexp.MustCompile("Heard VehicleDestroyEvent attacker=Alice"), patience)
		x.field()
		return
	}
	const source = "damagesource=arrow of Alice by COW"
	for _, event := range []string{"HangingBreakByEntityEvent", "VehicleDamageEvent", "VehicleDestroyEvent", "EntityBreakByEntityEvent"} {
		x.expect(regexp.MustCompile("Heard "+event+" .*"+source), patience)
	}
	x.field()
}
