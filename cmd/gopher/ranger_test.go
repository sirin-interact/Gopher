package main

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestRanger lets a plugin hear of the ways of mobs, refuse some, and change the mobs themselves.
func TestRanger(t *testing.T) {
	for _, version := range []string{"1.21.11", newest()} {
		t.Run(version, func(t *testing.T) { testRanger(t, version) })
	}
}

func testRanger(t *testing.T, version string) {
	x := eavesdrop(t, version, "ranger")
	x.settles()
	x.order("gamerule minecraft:mob_griefing true")
	x.order("effect give Alice minecraft:resistance infinite 4")
	x.census()
	x.fuses(version)
	x.pets()
	x.nether()
	x.tempers()
	x.changelings()
	x.walks()
	x.doors()
	x.workers()
	x.raids()
	x.dragon()
	if strings.Contains(x.output(), "wrong thread") || strings.Contains(x.output(), "Could not pass event") {
		t.Error("an event did not work")
	}
	(&evening{running: x.running}).end()
}

// field takes away what the last scene has left.
func (x *eavesdropper) field() {
	x.Helper()
	x.order("kill @e[type=!player]")
	x.order("clear Alice")
	x.returns()
}

// tells waits until a selector finds somebody.
func (x *eavesdropper) tells(selector, words string) {
	x.Helper()
	for end := time.Now().Add(patience); !strings.Contains(x.output(), words); time.Sleep(200 * time.Millisecond) {
		if x.order("execute if entity %s run say %s", selector, words); time.Now().After(end) {
			x.Errorf("nobody is %s", selector)
			return
		}
	}
}

// feeds uses what Alice holds on somebody until the plugin has said something.
func (x *eavesdropper) feeds(e client.Entity, text string) {
	x.Helper()
	for end := time.Now().Add(patience); !strings.Contains(x.output(), text); time.Sleep(100 * time.Millisecond) {
		if x.alice.must("feed it", x.alice.Meet(e.ID)); time.Now().After(end) {
			x.Errorf("the plugin did not say %q", text)
			return
		}
	}
}

func (x *eavesdropper) census() {
	x.Helper()
	x.command("ranger census")
	if said := x.expect(regexp.MustCompile(`Counted \d+ and \d+ are wrong`), patience); !strings.HasSuffix(said, " 0 are wrong") {
		x.Errorf("not all values of mobs stay: %s", said)
	}
	x.field()
}

func (x *eavesdropper) pets() {
	x.Helper()
	x.refuses("EntityTameEvent")
	wolf := x.summons("wolf", 1.5, "{NoAI:1b}")
	x.holds("minecraft:bone", " 64")
	x.feeds(wolf, "Refused EntityTameEvent WOLF by Alice false")
	x.tells("@e[type=wolf,nbt=!{Sitting:1b}]", "a wild wolf")
	x.order("execute as @e[type=wolf] if data entity @s Owner run say it has an owner")
	x.allows("EntityTameEvent")
	x.feeds(wolf, "Heard EntityTameEvent WOLF by Alice false")
	x.tells("@e[type=wolf,nbt={Sitting:1b}]", "a tame wolf")
	if strings.Contains(x.output(), "it has an owner") {
		x.Error("a wolf belongs to a player although a plugin refused that")
	}
	x.field()

	horse := x.summons("horse", 1.5, `{Tame:1b,Temper:100,equipment:{saddle:{id:"minecraft:saddle",count:1}}}`)
	x.alice.must("mount", x.alice.Meet(horse.ID))
	x.alice.until("a seat", func() bool { return x.alice.Riding() == horse.ID })
	x.tells("@e[type=horse,nbt={OnGround:1b}]", "a horse on the ground")
	x.alice.must("jump", x.alice.Leap(100))
	x.hears("Heard HorseJumpEvent HORSE 1.0")
	x.alice.must("get off", x.alice.GetOff())
	x.alice.until("the ground", func() bool { return x.alice.Riding() == 0 })
	x.field()

	nest := x.at(3, 1, 3)
	x.sets(nest, "minecraft:bee_nest")
	x.refuses("EntityEnterBlockEvent")
	x.order("summon minecraft:bee %d %d %d {HasNectar:1b,hive_pos:[I;%d,%d,%d]}", nest.X-1, nest.Y, nest.Z, nest.X, nest.Y, nest.Z)
	x.hears("Refused EntityEnterBlockEvent BEE BEE_NEST")
	x.tells("@e[type=bee]", "the bee is outside")
	x.order("kill @e[type=bee]")
	x.allows("EntityEnterBlockEvent")
	x.order("summon minecraft:bee %d %d %d {HasNectar:1b,hive_pos:[I;%d,%d,%d]}", nest.X-1, nest.Y, nest.Z, nest.X, nest.Y, nest.Z)
	x.hears("Heard EntityEnterBlockEvent BEE BEE_NEST")
	x.sets(nest, "minecraft:air")
	x.field()
}

func (x *eavesdropper) nether() {
	x.Helper()
	x.order("item replace entity Alice armor.head with minecraft:golden_helmet")
	piglin := x.summons("piglin", 1.5, "{IsImmuneToZombification:1b,Age:0}")
	x.order("give Alice minecraft:gold_ingot 1")
	x.alice.until("gold", func() bool { return x.alice.carries("minecraft:gold_ingot") == 1 })
	x.alice.must("hold it", x.alice.Hold(0))
	x.alice.must("barter", x.alice.Meet(piglin.ID))
	x.hears("Heard PiglinBarterEvent PIGLIN for GOLD_INGOT 1 true")
	x.alice.until("diamonds", func() bool { return x.alice.carries("minecraft:diamond") == 7 })
	x.field()

	x.order("item replace entity Alice weapon.mainhand with minecraft:stick")
	brute := x.summons("zombified_piglin", 1.5, "{IsBaby:0b}")
	x.alice.must("hit it", x.alice.Attack(brute.ID))
	x.hears("Heard PigZombieAngerEvent ZOMBIFIED_PIGLIN at Alice true")
	x.field()

	x.summons("strider", 2, "{}")
	x.hears("Heard StriderTemperatureChangeEvent STRIDER true")
	x.field()
}

func (x *eavesdropper) tempers() {
	x.Helper()
	warden := x.summons("warden", 1.5, "{NoAI:1b}")
	x.refuses("WardenAngerChangeEvent")
	x.alice.must("hit it", x.alice.Attack(warden.ID))
	x.hears("Refused WardenAngerChangeEvent WARDEN at Alice from 0 to 100")
	x.allows("WardenAngerChangeEvent")
	time.Sleep(time.Second)
	x.alice.must("hit it", x.alice.Attack(warden.ID))
	x.hears("Heard WardenAngerChangeEvent WARDEN at Alice from 0 to 100")
	time.Sleep(time.Second)
	x.alice.must("hit it", x.alice.Attack(warden.ID))
	x.hears("Heard WardenAngerChangeEvent WARDEN at Alice from 42 to 142")
	x.field()

	x.holds("minecraft:flint_and_steel", "")
	creeper := x.summons("creeper", 1.5, "{NoAI:1b}")
	x.refuses("CreeperIgniteEvent")
	x.alice.must("light it", x.alice.Meet(creeper.ID))
	x.hears("Refused CreeperIgniteEvent CREEPER true")
	x.allows("CreeperIgniteEvent")
	x.tells("@e[type=creeper,nbt={ignited:0b}]", "a creeper that does not burn")
	x.field()
	x.summons("slime", 4, "{Size:0}")
	x.hears("Heard EntityJumpEvent SLIME", "Heard SlimeTargetLivingEntityEvent SLIME after Alice")
	x.field()

	x.summons("evoker", 5, "{}")
	x.hears("Heard EntitySpellCastEvent EVOKER casts")
	x.field()

	roof := x.at(2, 2, 0)
	x.sets(roof, "minecraft:stone")
	x.order("summon minecraft:bat %.1f %.1f %.1f {BatFlags:1b}", float64(roof.X)+0.5, float64(roof.Y)-0.9, float64(roof.Z)+0.5)
	x.hears("Heard BatToggleSleepEvent BAT true")
	x.sets(roof, "minecraft:air")
	x.field()
}

func (x *eavesdropper) fuses(version string) {
	x.Helper()
	x.command("ranger fuses")
	x.hears("Heard CreeperIgniteEvent CREEPER true", "A creeper burns true false", "Heard CreeperIgniteEvent CREEPER false",
		"The fuse of a creeper has burnt for 295", "The rest of it burns long false")
	if version == "1.21.11" {
		x.hears("A minecart burns true 80")
	} else {
		x.hears("Heard EntityIgniteEvent TNT_MINECART 80 false", "A minecart burns true 300")
	}
	rail, under := x.at(3, 0, 0), x.at(3, -1, 0)
	x.sets(under, "minecraft:redstone_block")
	x.sets(rail, "minecraft:activator_rail")
	x.summons("tnt_minecart", 3, "{}")
	if version == "1.21.11" { // its plugin API has no event for that
		x.tells("@e[type=tnt_minecart,nbt=!{fuse:-1}]", "a minecart that burns")
	} else {
		x.hears("Heard EntityIgniteEvent TNT_MINECART 80 false", "It burns long true")
	}
	x.sets(rail, "minecraft:air")
	x.sets(under, "minecraft:stone")
	x.field()
}

func (x *eavesdropper) changelings() {
	x.Helper()
	for _, one := range []struct{ kind, tag, heard string }{
		{"piglin", "{TimeInOverworld:290}", "PIGLIN PIGLIN_ZOMBIFIED into ZOMBIFIED_PIGLIN"},
		{"zombie_villager", "{ConversionTime:5}", "ZOMBIE_VILLAGER CURED into VILLAGER"},
		{"zombie", "{DrownedConversionTime:5}", "ZOMBIE DROWNED into DROWNED"},
		{"tadpole", "{Age:23995}", "TADPOLE METAMORPHOSIS into FROG"},
	} {
		x.order("summon minecraft:%s %d %d %d %s", one.kind, x.spot.X+4, x.spot.Y, x.spot.Z, one.tag)
		x.hears("Heard EntityTransformEvent " + one.heard)
		x.field()
	}
}

func (x *eavesdropper) walks() {
	x.Helper()
	x.command("ranger walk")
	x.hears("A pig finds true true true, goes true true true", "The pig is there",
		"The errand of a COW begins, runs 1", "The errand of a COW ends true", "It has 0 errands", "The sheep runs false", "Heard EntityPathfindEvent PIG after nobody")
	x.command("ranger goals")
	x.hears("A pig had its goals true, lost one true, got it back true, is blind true, follows true, does not any more true, has 0")
	x.field()
}

func (x *eavesdropper) doors() {
	x.Helper()
	x.command("ranger doors")
	x.hears("A cow goes through doors false true true, then true true false, then false")
}

func (x *eavesdropper) workers() {
	x.Helper()
	work := x.at(2, 0, 2)
	x.sets(work, "minecraft:composter")
	x.order("summon minecraft:villager %d %d %d {Invulnerable:1b}", x.spot.X+3, x.spot.Y, x.spot.Z+3)
	x.hears("Heard VillagerCareerChangeEvent farmer EMPLOYED")
	x.refuses("VillagerCareerChangeEvent")
	x.sets(work, "minecraft:air")
	x.hears("Refused VillagerCareerChangeEvent none LOSING_JOB")
	x.allows("VillagerCareerChangeEvent")
	x.hears("Heard VillagerCareerChangeEvent none LOSING_JOB")
	x.field()

	x.summons("enderman", 4, "{}")
	x.hears("Heard EndermanAttackPlayerEvent ENDERMAN at Alice false")
	x.field()
}

func (x *eavesdropper) raids() {
	x.Helper()
	x.order("summon minecraft:wither %d %d %d {NoAI:1b}", x.spot.X+6, x.spot.Y, x.spot.Z)
	x.alice.sees("minecraft:wither")
	x.command("ranger bar")
	x.hears("The wither hunts Alice", "The wither has Mine PURPLE false 0", "Its bar is back for true Mine", "Then it is gone for true")
	x.field()

	x.sets(x.at(3, 0, 3), "minecraft:composter")
	for i := range int32(3) {
		x.order("summon minecraft:villager %d %d %d {NoAI:1b,Invulnerable:1b,%s}", x.spot.X+3+i, x.spot.Y, x.spot.Z, claimed("job_site", x.at(3, 0, 3)))
	}
	x.order(hurry) // an omen takes half a minute
	x.refuses("RaidTriggerEvent")
	x.order("effect give Alice minecraft:bad_omen 1000")
	x.hears("Refused RaidTriggerEvent Alice ONGOING 0 false 1")
	x.allows("RaidTriggerEvent")
	x.order("effect give Alice minecraft:bad_omen 1000")
	x.hears("Heard RaidTriggerEvent Alice ONGOING 0 false 1")
	// A quarter of the first waves has a vindicator, who leads them.
	x.expect(regexp.MustCompile(`Heard RaidSpawnWaveEvent (PILLAGER|VINDICATOR) true true ONGOING 1 true 1\r?\n`), patience)
	x.order("tick rate 20")
	x.command("ranger raid")
	x.hears("The raid 1 true 3 4 3 true true kept 0 true", "Its bar is GREEN SEGMENTED_10")
	x.order("item replace entity Alice weapon.mainhand with minecraft:netherite_sword[enchantments={sharpness:255}]")
	x.order("tp @e[type=pillager,limit=1] %.1f %d %.1f", float64(x.spot.X)+2, x.spot.Y, float64(x.spot.Z)+0.5)
	var close client.Entity
	x.alice.until("a pillager in front of her", func() bool {
		list := x.alice.near("minecraft:pillager")
		i := slices.IndexFunc(list, func(e client.Entity) bool { return distance(e.Pos, x.alice.Position()) < 3 })
		if i >= 0 {
			close = list[i]
		}
		return i >= 0
	})
	x.alice.slays(close)
	x.order("kill @e[type=#minecraft:raiders]")
	x.hears("Heard RaidFinishEvent [Alice] VICTORY")
	x.order(hurry)
	x.order("effect give Alice minecraft:bad_omen 1000")
	x.tells("@a[nbt={active_effects:[{id:\"minecraft:raid_omen\"}]}]", "the omen has come")
	x.tells("@a[nbt=!{active_effects:[{id:\"minecraft:raid_omen\"}]}]", "the omen is over")
	x.order("tick rate 20")
	x.order("difficulty peaceful")
	x.hears("Heard RaidStopEvent PEACE STOPPED")
	x.order("difficulty easy")
	x.sets(x.at(3, 0, 3), "minecraft:air")
	x.field()
}

func (x *eavesdropper) dragon() {
	x.Helper()
	x.order("gamemode spectator Alice")
	x.order("execute in minecraft:the_end run tp Alice 0.5 90 0.5")
	x.alice.until("the End", func() bool { return x.alice.World() == "minecraft:the_end" })
	const long = 4 * time.Minute // so much land has to be made before the dragon comes
	ctx, cancel := context.WithTimeout(x.Context(), long)
	defer cancel()
	x.alice.must("arrive", x.alice.Ready(ctx))
	x.alice.within(long, "the dragon", func() bool { return x.alice.count("minecraft:ender_dragon") > 0 })
	x.command("ranger dragon")
	x.hears("The fight true true true false NONE 10 0 true", "The dragon goes FLY_TO_PORTAL true true 1 Ender Dragon")
	const lands = "Heard EnderDragonChangePhaseEvent FLY_TO_PORTAL to LAND_ON_PORTAL" // which takes up to half a minute before 26.4
	x.alice.within(2*patience, "the dragon above its perch", func() bool { return strings.Contains(x.output(), lands) })
}
