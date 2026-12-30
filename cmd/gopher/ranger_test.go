package main

import (
	"regexp"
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
	x.pets()
	x.nether()
	x.tempers()
	x.changelings()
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
