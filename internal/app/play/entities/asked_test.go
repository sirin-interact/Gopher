package entities

import (
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestWeights compares what things say they lose in a tick with how fast they fall.
func TestWeights(t *testing.T) {
	b := newMeadow(t, nil)
	at := geom.Vec3{X: -40, Y: 90, Z: 0.5}
	things := map[string]*entity.Entity{"item": b.DropItem(b.level, at, geom.Vec3{}, b.stack("stone", 1), 10)}
	for _, name := range []string{"cow", "armor_stand", "experience_orb", "oak_boat", "minecart", "arrow", "snowball", "splash_potion", "wind_charge", "area_effect_cloud"} {
		at.X += 8 // out of the way of the others
		things[name] = b.load(t, name, at, "Value", int32(5))
	}
	things["cow"].Logic.(*Mob).Dull = true
	for name, want := range map[string]float64{
		"item": 0.04, "cow": 0.08, "armor_stand": 0.08, "experience_orb": 0.03, "oak_boat": 0.04, "minecart": 0.04, "arrow": 0.05, "snowball": 0.03,
		"splash_potion": 0.05, "wind_charge": 0, "area_effect_cloud": 0,
	} {
		e := things[name]
		near(t, name, b.Weight(e), want)
		e.Set(b.known.noGravity, true)
		near(t, name+" that hovers", b.Weight(e), want)
		e.Set(b.known.noGravity, false)
	}
	b.pass(1)
	for name, e := range things {
		if v, weight := -e.Body.Vel.Y, b.Weight(e); v > weight+1e-9 || v < 0.9*weight {
			t.Errorf("%s with a weight of %v falls with %v", name, weight, v)
		}
	}
	LivingOf(things["cow"]).SetBase(b.known.gravity, 0.02)
	near(t, "a light cow", b.Weight(things["cow"]), 0.02)
}

func TestWhoIsAlone(t *testing.T) {
	b := newMeadow(t, nil)
	cow, _ := b.put("cow", 0.5, 64, 0.5)
	is := func(what string, want int32) {
		t.Helper()
		if n, ok := LeftAlone(cow); !ok || n != want {
			t.Errorf("%s: %d, %v, want %d", what, n, ok, want)
		}
	}
	is("a new cow", 0)
	equal(t, "takes it", SetLeftAlone(cow, 700), true)
	is("as a plugin says", 700)
	b.Hurt(cow, b.Damage("minecraft:generic"), 1)
	is("after a hit", 0)
	SetLeftAlone(cow, 700)
	p, _ := b.join("Anna", 2.5, 64, 0.5)
	b.pass(watchEvery)
	is("with a player", 0)
	equal(t, "a player takes it", SetLeftAlone(p.Entity, 5), true)
	n, ok := LeftAlone(p.Entity)
	equal(t, "a player has it", ok && n == 5, true)
	SetLeftAlone(p.Entity, math.MaxInt32)
	b.pass(2)
	n, _ = LeftAlone(p.Entity)
	equal(t, "a player has it for ever", n, math.MaxInt32)
}

// TestWhatAnimalsTell gives a cow the nature of others, which the test data lack.
func TestWhatAnimalsTell(t *testing.T) {
	b := newMeadow(t, nil)
	cow, m := b.put("cow", 0.5, 64, 0.5)
	if _, ok := Soaked(cow); ok || SetSinceSting(cow, 3) || b.SetBeam(cow, 3) {
		t.Error("a cow is a wolf, a bee or a guardian")
	}
	_, dances := DancesTo(cow)
	equal(t, "a cow dances", dances, false)

	for _, x := range []struct {
		wolf Wolf
		want bool
	}{{Wolf{}, false}, {Wolf{wet: true}, true}, {Wolf{shakes: 3}, true}} {
		m.Nature = &x.wolf
		wet, ok := Soaked(cow)
		equal(t, "wet fur", [2]bool{wet, ok}, [2]bool{x.want, true})
	}

	jukebox := geom.BlockPos{X: 3, Y: 64, Z: 1}
	for _, on := range []bool{false, true} {
		m.Nature = &Allay{music: jukebox, dances: on}
		at, ok := DancesTo(cow)
		equal(t, "dances", ok, on)
		equal(t, "where", at == jukebox, on)
	}
	allay := m.Nature.(*Allay)
	allay.rereads(b.Entities, &Allay{})
	equal(t, "dances on with something else changed", allay.dances && allay.music == jukebox, true)

	bee := &Bee{Stung: true, stung: 7}
	m.Nature = bee
	ticks, _ := SinceSting(cow)
	equal(t, "ticks since it has stung", ticks, 7)
	equal(t, "takes others", SetSinceSting(cow, 40), true)
	equal(t, "ticks then", bee.stung, 40)
	bee.rereads(b.Entities, &Bee{Stung: true})
	equal(t, "ticks with something else changed", bee.stung, 40)

	witch := &Witch{Raider: Raider{Dull: 12}, care: 5}
	witch.rereads(b.Entities, &Witch{})
	equal(t, "looks of its raid with something else changed", witch.Dull, 12)
	equal(t, "pause of a witch with something else changed", witch.care, 5)

	x := &Guardian{}
	m.Nature = x
	beam := func(what string, want int32) {
		t.Helper()
		if ticks, lasts, ok := b.Beam(cow); !ok || ticks != want || lasts != guardianCharge {
			t.Errorf("%s: %d of %d, %v, want %d", what, ticks, lasts, ok, want)
		}
	}
	beam("one that never was", 0)
	x.whom, x.aims = 1, guardianCharge+guardianAims+1
	beam("one that begins", -10)
	for ticks, want := range map[int32]int32{30: 30, -10: -10, -99: -10, guardianCharge: guardianCharge - 1, 1000: guardianCharge - 1} {
		b.SetBeam(cow, ticks)
		beam("one that a plugin sets", want)
	}
	x.aims = 30
	x.rereads(b.Entities, &Guardian{})
	equal(t, "ticks of a beam with something else changed", x.aims, 30)
	x.aims = 0
	beam("one that has hurt", guardianCharge)
}

// TestPluginsLightBeams has the answers of Paper: without prey no beam shines, and it goes out with the prey.
func TestPluginsLightBeams(t *testing.T) {
	for _, v := range versions {
		b, p := seaLab(t, v)
		e, _ := b.put("guardian", 0.5, 56, 0.5)
		shines := func(what string, want entity.ID) {
			t.Helper()
			at, _ := e.Meta[b.Types.Of(e.Type, "Guardian", "DATA_ID_ATTACK_TARGET")].(int32)
			equal(t, v+": "+what, entity.ID(at), want)
		}
		equal(t, v+": without prey", b.ShowBeam(e, true), false)
		b.SetTarget(e, p.Entity, AimByPlugin)
		equal(t, v+": with prey", b.ShowBeam(e, true), true)
		shines("lit", p.Entity.ID)
		equal(t, v+": out", b.ShowBeam(e, false), true)
		shines("out", 0)
		b.ShowBeam(e, true)
		b.SetTarget(e, nil, AimByPlugin)
		shines("without prey any more", 0)
		equal(t, v+": a player", b.ShowBeam(p.Entity, true), false)
	}
}

// A beam that a plugin lights goes out with the prey, also before the guardian has lit it itself.
func TestLitBeamsGoOut(t *testing.T) {
	for _, v := range versions {
		for _, wait := range []int{0, 1, 4, guardianAims + 4} {
			b, p := seaLab(t, v)
			e, _ := b.put("guardian", 0.5, 56, 0.5)
			b.seaGo(p.Entity, 8.5, 56, 0.5)
			b.SetTarget(e, p.Entity, AimByPlugin)
			slot := b.Types.Of(e.Type, "Guardian", "DATA_ID_ATTACK_TARGET")
			equal(t, v+": the beam is lit", b.ShowBeam(e, true), true)
			b.pass(wait)
			equal(t, v+": whom it shines at", e.Meta[slot], any(int32(p.ID)))
			if wait == 0 {
				b.blocks.Fill(5, 50, -20, 5, 63, 20, "stone")
				b.pass(3)
				equal(t, v+": the beam behind a wall", e.Meta[slot], any(int32(0)))
				continue
			}
			p.Mode = Creative
			p.Abilities.Invulnerable = true
			b.pass(8)
			equal(t, v+": whom it hunts then", TargetOf(e), entity.ID(0))
			equal(t, fmt.Sprintf("%s: the beam, %d ticks later", v, wait), e.Meta[slot], any(int32(0)))
		}
	}
}

// A bee that no plugin keeps rolling any more stops, although it hunts nobody.
func TestBeesStopToRoll(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		b.blocks.Fill(-8, 63, -8, 8, 63, 8, "grass_block")
		e, m := b.put("bee", 0.5, 66, 0.5)
		x := m.Nature.(*Bee)
		b.SetRolling(e, entity.Always)
		b.pass(5)
		equal(t, v+": rolls as it is told", x.rolls, true)
		b.SetRolling(e, entity.Unsaid)
		b.pass(2)
		equal(t, v+": rolls when it may decide", x.rolls, false)
	}
}

// TestPluginsRollBees whatever they do, until they may decide again.
func TestPluginsRollBees(t *testing.T) {
	b := newMeadow(t, nil)
	e, m := b.put("cow", 0.5, 64, 0.5)
	x := &Bee{}
	m.Nature = x
	for _, c := range []struct {
		says  entity.Verdict
		rolls bool
	}{{entity.Always, true}, {entity.Unsaid, true}, {entity.Never, false}, {entity.Unsaid, false}} {
		b.SetRolling(e, c.says)
		says, _ := Rolling(e)
		equal(t, fmt.Sprintf("what it is told %v", c.says), says, c.says)
		equal(t, fmt.Sprintf("rolls, told %v", c.says), x.rolls, c.rolls)
	}
	m.Nature = nil
	equal(t, "a cow rolls", b.SetRolling(e, entity.Always), false)
}

func TestWhoNeverDrowns(t *testing.T) {
	b := newMeadow(t, nil)
	cow, _ := b.put("cow", 0.5, 64, 0.5)
	zombie, _ := b.put("zombie", 5.5, 64, 0.5)
	b.data.Tags[entityTypes] = map[key.Key][]registry.ID{"minecraft:can_breathe_under_water": {zombie.Type}}
	equal(t, "a cow", b.BreathesWater(cow), false)
	equal(t, "a zombie", b.BreathesWater(zombie), true)
	b.AddEffect(cow, Effect{ID: b.effect("water_breathing"), Ticks: 100}, ByOrder, nil)
	equal(t, "a cow with a potion", b.BreathesWater(cow), false)
}

func TestWhoBreathesWater(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 9.5)
		equal(t, "a player", b.BreathesWater(p.Entity), false)
		for name, want := range map[string]bool{"cow": false, "dolphin": false, "zombie": true, "cod": true, "turtle": true, "squid": true, "axolotl": true, "guardian": true} {
			e, _ := b.put(name, 0.5, 64, 0.5)
			equal(t, name, b.BreathesWater(e), want)
		}
	})
}

// TestIgniter: whoever has lit a creeper is known as long as it burns.
func TestIgniter(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("creeper", 2.5, 64, 0.5)
		m.Still = true
		cow, _ := b.put("cow", 4.5, 64, 0.5)
		equal(t, "nobody", b.Igniter(e), nil)
		b.hold(p, "flint_and_steel", 1)
		equal(t, "lights it", b.Interact(p, e, Touch{}), true)
		equal(t, "the player", b.Igniter(e), p.Entity)
		equal(t, "a plugin", SetIgniter(e, cow), true)
		equal(t, "the cow", b.Igniter(e), cow)
		m.Nature.(*Creeper).Lit = false
		equal(t, "it is out", b.Igniter(e), nil)
		equal(t, "a cow", [2]any{b.Igniter(cow), SetIgniter(cow, e)}, [2]any{(*entity.Entity)(nil), false})
	})
}

// TestInSnowFor counts on while the snow turns a skeleton into a stray.
func TestInSnowFor(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.blocks.Fill(-1, 64, -1, 1, 66, 1, "powder_snow")
		e, m := b.put("skeleton", 0.5, 64, 0.5)
		m.Dull = true
		b.pass(100)
		was, ok := InSnowFor(e)
		if !ok || was < 95 || was > 100 {
			t.Errorf("after 100 ticks: %d, %t", was, ok)
		}
		b.pass(100)
		if now, _ := InSnowFor(e); now < was+98 || now > was+100 {
			t.Errorf("after 100 ticks more: %d, before it was %d", now, was)
		}
		b.setPlace(e, geom.Vec3{X: 8.5, Y: 64, Z: 0.5}, geom.Rot{})
		b.pass(2)
		equal(t, "outside", first(InSnowFor(e)), int32(0))
		cow, _ := b.put("cow", 20.5, 64, 0.5)
		_, ok = InSnowFor(cow)
		equal(t, "a cow counts", ok, false)
	})
}
