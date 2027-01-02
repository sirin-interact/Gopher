package main

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestTattler lets a plugin say all that events have to say which only few things in the game cause.
func TestTattler(t *testing.T) {
	for _, version := range []string{"1.21.11", newest()} {
		t.Run(version, func(t *testing.T) {
			seen := &trace{}
			x := eavesdrop(t, version, "tattler", seen)
			x.settles()
			x.order("gamerule minecraft:mob_griefing true")
			x.order("effect give Alice minecraft:resistance infinite 4 true")
			x.escapes()
			x.nests()
			x.potions()
			x.puffs()
			x.breath()
			x.pandas()
			x.bells()
			x.families()
			x.casts()
			x.pangs()
			x.creepers()
			x.hints()
			x.harms(version)
			x.splashes()
			x.searches()
			x.modes(version)
			x.brews(seen)
			x.riders()
			x.takes(seen)
			if version == newest() {
				x.builds()
				x.swallows()
				x.falls()
				x.crowds()
				x.bargains()
				x.rises()
				x.rules()
			}
			x.losesSomebody()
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
	x.order("kill @e[type=ender_dragon]")
	x.fills(x.at(-16, -1, -16), x.at(16, -1, 16), "grass_block") // where the dragon was
	x.field()
}

func (x *eavesdropper) pandas() {
	x.Helper()
	x.refuses("EntityToggleSitEvent")
	const eats = `{equipment:{mainhand:{id:"minecraft:bamboo",count:64}}}`
	x.summons("panda", 2, eats)
	x.hears("Refused EntityToggleSitEvent entity=PANDA sittingstate=true")
	x.allows("EntityToggleSitEvent")
	x.field()
	x.summons("panda", 2, eats)
	x.hears("Heard EntityToggleSitEvent entity=PANDA sittingstate=true")
	x.field()
}

func (x *eavesdropper) bells() {
	x.Helper()
	bell := x.at(2, 0, 2)
	x.summons("pillager", 6, "{NoAI:1b}")
	x.sets(bell, "minecraft:bell[attachment=floor]")
	x.sets(x.at(2, 0, 3), "minecraft:redstone_block")
	x.hears("Heard BellResonateEvent block=BELL resonatedentities=[PILLAGER]", "Heard BellRevealRaiderEvent block=BELL entity=PILLAGER")
	x.tells("@e[type=pillager,nbt={active_effects:[{id:\"minecraft:glowing\"}]}]", "a pillager that a bell shows")
	x.sets(x.at(2, 0, 3), "minecraft:air")
	x.sets(bell, "minecraft:air")
	x.field()
}

func (x *eavesdropper) families() {
	x.Helper()
	x.alters("EntityFertilizeEggEvent", "setExperience", "5")
	for i := range 2 {
		x.summons("turtle", float64(2*i+2), "{InLove:6000}")
	}
	x.hears("Changed EntityFertilizeEggEvent bredwith=nothing breeder=nothing entity=TURTLE experience=5 father=TURTLE mother=TURTLE")
	x.tells("@e[type=turtle,nbt={has_egg:1b}]", "a turtle with eggs")
	x.field()

	x.alters("TameableDeathMessageEvent", "deathMessage", "Farewell")
	x.summons("wolf", 2, "{NoAI:1b}")
	x.order("data modify entity @e[type=wolf,limit=1] Owner set from entity Alice UUID")
	x.order("kill @e[type=wolf]")
	x.hears("Changed TameableDeathMessageEvent deathmessage=Farewell entity=WOLF")
	x.alice.hears("Farewell")
	x.field()

	x.fills(x.at(3, -1, -3), x.at(10, 4, 3), "glass hollow") // or it may hop too far away before its curse is due
	x.order(hurry)
	x.summons("elder_guardian", 6, "{Invulnerable:1b}")
	x.hears("Heard ElderGuardianAppearanceEvent affectedplayer=Alice entity=ELDER_GUARDIAN")
	x.order("tick rate 20")
	x.fills(x.at(3, -1, -3), x.at(10, -1, 3), "grass_block")
	x.fills(x.at(3, 0, -3), x.at(10, 4, 3), "air")
	x.field()
	x.order("effect clear Alice")
	x.order("effect give Alice minecraft:resistance infinite 4 true")
}

func (x *eavesdropper) casts() {
	x.Helper()
	x.summons("cow", 4, "{NoAI:1b}")
	x.holds("minecraft:fishing_rod", "")
	x.alice.must("look at the cow", x.alice.Aim(geom.Vec3{X: float64(x.spot.X) + 4.5, Y: float64(x.spot.Y) + 1, Z: float64(x.spot.Z) + 0.5}, 0))
	x.alice.must("cast", x.alice.Use())
	x.hears("Heard FishHookStateChangeEvent entity=FISHING_BOBBER newhookstate=HOOKED_ENTITY")
	x.field()
}

func (x *eavesdropper) builds() {
	x.Helper()
	low, head := x.at(3, 0, 0), x.at(3, 2, 0)
	build := func() {
		x.fills(low, x.at(3, 1, 0), "snow_block")
		x.sets(head, "minecraft:carved_pumpkin")
	}
	x.refuses("EntityConstructEvent")
	build()
	const said = "EntityConstructEvent blocks=[CARVED_PUMPKIN, SNOW_BLOCK, SNOW_BLOCK] entity=SNOW_GOLEM"
	x.hears("Refused " + said)
	x.alice.seesBlock(head, "minecraft:carved_pumpkin")
	x.allows("EntityConstructEvent")
	x.sets(head, "minecraft:air")
	build()
	x.hears("Heard " + said)
	x.alice.sees("minecraft:snow_golem")
	x.field()

	x.sets(low, "minecraft:chest")
	x.summons("copper_golem", 1.5, `{equipment:{mainhand:{id:"minecraft:cobblestone",count:4}}}`)
	x.hears("Heard ItemTransportingEntitySortEvent containerinventory=CHEST entity=COPPER_GOLEM itemstack=COBBLESTONEx4 result=DEFAULT")
	x.sets(low, "minecraft:air")
	x.field()
}

func (x *eavesdropper) swallows() {
	x.Helper()
	x.alters("SulfurCubeSwallowItemEvent", "setNewItem", "DIRT")
	cube := x.summons("sulfur_cube", 1.5, "{NoAI:1b,Size:2}")
	x.holds("minecraft:stone", " 5")
	x.feeds(cube, "Changed SulfurCubeSwallowItemEvent entity=SULFUR_CUBE newitem=DIRTx1 olditem=AIRx0 player=Alice")
	x.tells(`@e[type=sulfur_cube,nbt={equipment:{body:{id:"minecraft:dirt"}}}]`, "dirt in a cube")
	x.field()
}

func (x *eavesdropper) pangs() {
	x.Helper()
	x.refuses("EntityEffectTickEvent")
	x.summons("cow", 2, "{NoAI:1b}")
	x.order("effect give @e[type=cow] minecraft:poison 100 1")
	x.hears("Refused EntityEffectTickEvent amplifier=1 entity=COW type=poison")
	x.tells("@e[type=cow,nbt={Health:10f}]", "a cow that poison spares")
	x.allows("EntityEffectTickEvent")
	x.hears("Heard EntityEffectTickEvent amplifier=1 entity=COW type=poison")
	x.tells("@e[type=cow,nbt=!{Health:10f}]", "a cow that poison hurts")
	x.field()

	x.alters("EntityDamageItemEvent", "setDamage", "7")
	x.order("time set noon")
	x.summons("zombie", 4, `{NoAI:1b,IsBaby:0b,equipment:{head:{id:"minecraft:leather_helmet",count:1}}}`)
	x.hears("Heard EntityDamageItemEvent damage=1 entity=ZOMBIE item=LEATHER_HELMETx1")
	x.tells("@e[type=zombie,nbt={equipment:{head:{components:{\"minecraft:damage\":7}}}}]", "a worn helmet")
	x.field()
}

func (x *eavesdropper) splashes() {
	x.Helper()
	x.refuses("WaterBottleSplashEvent")
	throw := func() {
		x.order(`summon minecraft:splash_potion %d %d %d {Item:{id:"minecraft:splash_potion",count:1,components:{"minecraft:potion_contents":"minecraft:water"}}}`,
			x.spot.X+4, x.spot.Y+2, x.spot.Z)
	}
	x.summons("blaze", 4, "{NoAI:1b}")
	throw()
	const said = "WaterBottleSplashEvent"
	x.expect(regexp.MustCompile("Refused "+said+" .*todamage=\\[BLAZE\\]"), patience)
	x.tells("@e[type=blaze,nbt={Health:20f}]", "a blaze that is dry")
	x.allows("WaterBottleSplashEvent")
	throw()
	x.expect(regexp.MustCompile("Heard "+said+" .*todamage=\\[BLAZE\\]"), patience)
	x.tells("@e[type=blaze,nbt=!{Health:20f}]", "a blaze that is wet")
	x.field()
}

func (x *eavesdropper) falls() {
	x.Helper()
	x.refuses("EntityLandEvent")
	drop := func() {
		x.order("summon minecraft:cow %d %d %d", x.spot.X+3, x.spot.Y+9, x.spot.Z)
	}
	drop()
	x.expect(regexp.MustCompile("Refused EntityLandEvent block=GRASS_BLOCK entity=COW falldistance=9"), patience)
	x.tells("@e[type=cow,nbt={Health:10f}]", "a cow that fell softly")
	x.field()
	x.allows("EntityLandEvent")
	x.alters("EntityLandEvent", "setFallDistance", "5")
	drop()
	x.expect(regexp.MustCompile("Heard EntityLandEvent block=GRASS_BLOCK entity=COW falldistance=9"), patience)
	x.tells("@e[type=cow,nbt={Health:8f}]", "a cow that fell five blocks")
	x.allows("EntityLandEvent")
	x.field()
}

func (x *eavesdropper) crowds() {
	x.Helper()
	x.summons("pig", 4, "{}")
	x.summons("sheep", 4.2, "{}")
	x.hears("Heard EntityCollideWithEntityEvent entities=[PIG, SHEEP]")
	x.field()
}

func (x *eavesdropper) bargains() {
	x.Helper()
	trader := x.summons("wandering_trader", 1.5, `{NoAI:1b,Offers:{Recipes:[{buy:{id:"minecraft:emerald",count:1},sell:{id:"minecraft:bread",count:3},maxUses:9}]}}`)
	x.holds("minecraft:emerald", " 5")
	x.alice.must("trade", x.alice.Meet(trader.ID))
	x.expect(regexp.MustCompile("Heard TradeResultUpdateEvent .*recipe=nothing result=nothing"), patience)
	x.alice.until("the offers", func() bool { return x.alice.Window() != 0 })
	x.alice.must("choose bread", x.alice.Raw("select_trade", func(w *wire.Writer) { w.VarInt(0) }))
	x.expect(regexp.MustCompile("Heard TradeResultUpdateEvent .*recipe=an offer of BREADx3 result=BREADx3"), patience)
	x.alice.must("close the window", x.alice.CloseWindow())
	x.field()
}

func (x *eavesdropper) searches() {
	x.Helper()
	x.refuses("StructuresLocateEvent")
	x.order("locate structure #minecraft:village")
	x.expect(regexp.MustCompile("Refused StructuresLocateEvent .*radius=100 result=nothing .*findunexplored=false"), patience)
	x.allows("StructuresLocateEvent")
	x.alters("StructuresLocateEvent", "setRadius", "3")
	x.order("locate structure #minecraft:village")
	x.expect(regexp.MustCompile("Changed StructuresLocateEvent .*radius=3 result=nothing .*findunexplored=false"), patience)
	x.allows("StructuresLocateEvent")
	x.alters("StructuresLocateEvent", "setFindUnexplored", "true")
	x.order("locate structure #minecraft:village")
	x.expect(regexp.MustCompile("Changed StructuresLocateEvent .*radius=100 result=nothing .*findunexplored=true"), patience)
	x.allows("StructuresLocateEvent")
	x.command("tattler locate")
	x.expect(regexp.MustCompile("Heard StructuresLocateEvent .*radius=7 result=nothing .*findunexplored=true"), patience)
	x.hears("Found nothing")
}

func (x *eavesdropper) rises() {
	x.Helper()
	x.sets(x.at(4, -2, 0), "minecraft:lava")
	x.sets(x.at(4, -1, 0), "minecraft:potent_sulfur")
	x.sets(x.at(4, 0, 0), "minecraft:water")
	x.order("summon minecraft:pig %.1f %d %.1f", float64(x.spot.X)+4.5, x.spot.Y+1, float64(x.spot.Z)+0.5)
	x.expect(regexp.MustCompile("Heard EntityPotentSulfurLaunchEvent entity=PIG .*sulfurblock=POTENT_SULFUR"), patience)
	x.fills(x.at(-2, 0, -6), x.at(10, 0, 6), "air")
	x.fills(x.at(4, -2, 0), x.at(4, -1, 0), "dirt")
	x.field()
}

func (x *eavesdropper) rules() {
	x.Helper()
	x.command("tattler change PlayerCodeOfConductSendEvent setCodeOfConduct kindness")
	x.hears("Now to change PlayerCodeOfConductSendEvent")
	x.join(client.Options{Name: "Bert"})
	x.expect(regexp.MustCompile("Changed PlayerCodeOfConductSendEvent codeofconduct=kindness"), patience)
}
