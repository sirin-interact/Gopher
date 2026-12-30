package main

import (
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestTattler lets a plugin say all that events have to say which only few things in the game cause.
func TestTattler(t *testing.T) {
	for _, version := range []string{"1.21.11", newest()} {
		t.Run(version, func(t *testing.T) {
			x := eavesdrop(t, version, "tattler")
			x.settles()
			x.order("gamerule minecraft:mob_griefing true")
			x.order("effect give Alice minecraft:resistance infinite 4 true")
			x.escapes()
			x.nests()
			x.potions()
			x.puffs()
			x.breath()
			if strings.Contains(x.output(), "wrong thread") || strings.Contains(x.output(), "Could not pass event") {
				t.Error("an event did not work")
			}
			(&evening{running: x.running}).end()
		})
	}
}

// alters lets the plugin call a setter of each event of a kind.
func (x *eavesdropper) alters(event, setter, value string) {
	x.Helper()
	x.command("tattler change " + event + " " + setter + " " + value)
	x.hears("Now to change " + event)
}

// repeats gives an order until the plugin has said something.
func (x *eavesdropper) repeats(order, text string) {
	x.Helper()
	for end := time.Now().Add(patience); !strings.Contains(x.output(), text); time.Sleep(200 * time.Millisecond) {
		if x.order("%s", order); time.Now().After(end) {
			x.Errorf("the plugin did not say %q", text)
			return
		}
	}
}

func (x *eavesdropper) fills(from, to geom.BlockPos, block string) {
	x.order("fill %d %d %d %d %d %d minecraft:%s", from.X, from.Y, from.Z, to.X, to.Y, to.Z, block)
}

func (x *eavesdropper) escapes() {
	x.Helper()
	x.refuses("EndermanEscapeEvent")
	x.summons("enderman", 6, "{}")
	const hurt = "damage @e[type=enderman,limit=1] 1 minecraft:cactus"
	x.repeats(hurt, "Refused EndermanEscapeEvent entity=ENDERMAN reason=CRITICAL_HIT")
	x.allows("EndermanEscapeEvent")
	x.repeats(hurt, "Heard EndermanEscapeEvent entity=ENDERMAN reason=CRITICAL_HIT")
	x.field()
}

func (x *eavesdropper) nests() {
	x.Helper()
	x.fills(x.at(-3, -1, -3), x.at(8, -1, 3), "sand")
	x.order(hurry)
	nest := x.at(2, 0, 0)
	x.alters("TurtleLayEggEvent", "setEggCount", "3")
	x.refuses("TurtleGoHomeEvent")
	x.order("summon minecraft:turtle %d %d %d {has_egg:1b,home_pos:[I;%d,%d,%d]}", nest.X+12, nest.Y, nest.Z, nest.X, nest.Y, nest.Z)
	x.hears("Refused TurtleGoHomeEvent entity=TURTLE")
	x.allows("TurtleGoHomeEvent")
	x.hears("Heard TurtleGoHomeEvent entity=TURTLE", "Heard TurtleStartDiggingEvent entity=TURTLE location=AIR",
		"Changed TurtleLayEggEvent eggcount=3 entity=TURTLE location=AIR")
	x.order("tick rate 20")
	x.fills(x.at(-3, -1, -3), x.at(8, -1, 3), "grass_block")
	x.fills(x.at(-3, 0, -3), x.at(8, 0, 3), "air")
	x.field()
}

func (x *eavesdropper) potions() {
	x.Helper()
	x.alters("WitchReadyPotionEvent", "setPotion", "HONEY_BOTTLE")
	x.summons("witch", 4, "{Health:5f}")
	x.hears("Heard WitchReadyPotionEvent entity=WITCH potion=POTIONx1", "Changed WitchReadyPotionEvent entity=WITCH potion=HONEY_BOTTLEx1")
	x.tells(`@e[type=witch,nbt={equipment:{mainhand:{id:"minecraft:honey_bottle"}}}]`, "honey for the witch")
	x.allows("WitchReadyPotionEvent")
	x.hears("Heard WitchConsumePotionEvent entity=WITCH potion=POTIONx1", "Heard WitchThrowPotionEvent entity=WITCH potion=SPLASH_POTIONx1 target=Alice")
	x.field()
	x.order("effect clear Alice")
	x.order("effect give Alice minecraft:resistance infinite 4 true")
}

func (x *eavesdropper) puffs() {
	x.Helper()
	x.fills(x.at(1, 0, -1), x.at(2, 1, 1), "water")
	x.summons("pufferfish", 1.5, "{}")
	x.hears("Heard PufferFishStateChangeEvent entity=PUFFERFISH newpuffstate=1 deflating=false inflating=true")
	x.fills(x.at(1, 0, -1), x.at(2, 1, 1), "air")
	x.field()
}

func (x *eavesdropper) breath() {
	x.Helper()
	x.order("summon minecraft:dragon_fireball %d %d %d {Motion:[0d,-0.5d,0d]}", x.spot.X, x.spot.Y+6, x.spot.Z)
	x.hears("Heard EnderDragonFireballHitEvent areaeffectcloud=AREA_EFFECT_CLOUD entity=DRAGON_FIREBALL targets=[Alice]")
	x.tells("@e[type=area_effect_cloud]", "a cloud of a dragon")
	x.field()
	x.order("summon minecraft:ender_dragon %d %d %d {DragonPhase:5}", x.spot.X, x.spot.Y, x.spot.Z)
	x.hears("Heard EnderDragonFlameEvent areaeffectcloud=AREA_EFFECT_CLOUD entity=ENDER_DRAGON")
	x.field()
}
