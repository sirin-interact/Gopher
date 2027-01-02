package entities

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestPowderSnow(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			b.blocks.Fill(-1, 64, -1, 1, 65, 1, "powder_snow")
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			q, _ := b.join("Bela", 0.5, 64, 0.5)
			q.Inventory.Set(inventorySlots[Feet], b.stack("leather_boots", 1))
			_, cow := b.put("cow", 0.5, 64, 0.5)
			cow.Still = true
			b.pass(100)
			ticks := func(e *entity.Entity) int32 { n, _ := e.Meta[b.known.frozen].(int32); return n }
			equal(t, "Anna and Bela", [2]int32{ticks(p.Entity), ticks(q.Entity)}, [2]int32{100, 0})
			if p.Value(b.known.speed) > 0.07 {
				t.Errorf("Anna walks with %v", p.Value(b.known.speed))
			}
			b.pass(110)
			if p.Health >= 20 || q.Health != 20 || cow.Health >= 10 {
				t.Errorf("Anna has %v, Bela %v and the cow %v", p.Health, q.Health, cow.Health)
			}
			equal(t, "saved ticks", first(b.SavePlayer(p).Int32("TicksFrozen")), int32(140))
			b.Move(p.Entity, at(b, 6.5, 64, 0.5))
			b.pass(75)
			equal(t, "ticks outside", ticks(p.Entity), int32(0))
			near(t, "speed", p.Value(b.known.speed), 0.1)

			// Snow puts out a fire and melts.
			b.Ignite(p.Entity, 200)
			b.Move(p.Entity, at(b, 0.5, 64, 0.5))
			b.pass(1)
			equal(t, "burns in snow", p.Fire > 0, false)
			equal(t, "snow", string(b.blockAt(0, 64, 0)) != "minecraft:powder_snow" || string(b.blockAt(0, 65, 0)) != "minecraft:powder_snow", true)
		})
	}
}

func TestRainPutsOutFires(t *testing.T) {
	b, _ := newRealLab(t, 2)
	b.env.Sky = &testSky{raining: true}
	b.data.Reg[biomes].Values = []*nbt.Compound{nbt.NewCompound().PutBool("has_precipitation", true).Put("temperature", float32(0.8))}
	b.place(-16, 60, -16, 15, 63, 15, "stone")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	q, _ := b.join("Bela", 8.5, 64, 0.5)
	b.place(6, 68, -2, 10, 68, 2, "stone")
	z, m := b.put("cow", 0.5, 64, 6.5)
	rider, _ := b.jockey("cow", "cow", 0.5, -6.5)
	for _, e := range []*entity.Entity{p.Entity, q.Entity, z, rider} {
		b.Ignite(e, 200)
	}
	b.pass(2)
	equal(t, "Anna, Bela below a roof, the cow and the rider burn", [4]bool{p.Fire > 0, q.Fire > 0, m.Fire > 0, LivingOf(rider).Fire > 0}, [4]bool{false, true, false, false})
}

// TestFiresGoOut: water hurts nobody less in the tick in which it puts out a fire, and everybody hears it.
func TestFiresGoOut(t *testing.T) {
	inUndeadLabs(t, "husk", func(t *testing.T, b *lab) {
		for i, in := range []string{"water", "powder_snow"} {
			x := int32(16 * i)
			b.place(x, 64, 0, x, 65, 0, in)
			e, m := b.put("husk", float64(x)+0.5, 64, 0.5)
			b.pass(1)
			m.Fire = 200
			b.audience.near = nil
			b.pass(1)
			equal(t, in, [3]any{m.Fire, m.Health, b.heard("minecraft:entity.generic.extinguish_fire")}, [3]any{int32(0), float32(19), 1})
			equal(t, in+" breaks", b.events("PARTICLES_AND_SOUND_DESTROY_BLOCK"), i)
			b.exit(e, entity.Discarded)
		}
		e, m := b.put("husk", 48.5, 64, 0.5)
		m.Fire = 200
		b.audience.near = nil
		equal(t, "a cauldron", [3]any{b.Douse(e), m.Fire, b.heard("minecraft:entity.generic.extinguish_fire")}, [3]any{true, int32(0), 1})
		equal(t, "nothing burns", b.Douse(e), false)
	})
}

// Measured: plates, strings and cauldrons feel whatever flies into them. What burns goes out in a cauldron.
func TestBlocksFeelShots(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		if b.data.ID("minecraft:block", "minecraft:water_cauldron") == registry.None {
			t.Skip("no cauldrons")
		}
		feels := &bobberFeels{asks: b.data.ID("minecraft:block", "minecraft:water_cauldron")}
		b.SetFeeling(feels)
		b.blocks.Fill(0, 64, 0, 0, 64, 0, "water_cauldron")
		for _, kind := range []string{"arrow", "trident", "snowball", "egg"} {
			for _, burns := range []int32{0, 200} {
				feels.inside = nil
				e := b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(kind)), At: geom.Vec3{X: 0.5, Y: 65.4, Z: 0.5}, Way: geom.Vec3{Y: -1}, Force: 0.6})
				e.Logic.(*Projectile).Fire = burns
				b.pass(1)
				if b.pass(2); len(feels.inside) == 0 {
					t.Errorf("%s with %d ticks of fire: its cauldron hears nothing", kind, burns)
				}
				equal(t, kind+" was on fire", b.Douse(e), burns > 0)
				equal(t, kind+" still burns", Burns(e), false)
				b.Erase(e, Erased)
			}
		}
	})
}

// TestFiresOfRidersGoOut: their mounts carry them through the water.
func TestFiresOfRidersGoOut(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.place(-3, 64, -3, 3, 66, 3, "water")
		for _, x := range []struct {
			at   float64
			goes bool
		}{{0.5, true}, {32.5, false}} {
			e, _ := b.jockey("zombie", "skeleton_horse", x.at, 0.5)
			m := e.Logic.(*Mob)
			m.Dull = true
			b.pass(1)
			m.Fire = 199
			b.audience.near = nil
			b.pass(3)
			equal(t, "rides", e.Vehicle != 0, true)
			equal(t, "goes out", [2]any{m.Fire <= 0, b.heard("minecraft:entity.generic.extinguish_fire")}, [2]any{x.goes, int(switched(x.goes))})
		}
	})
}

func TestFreezingPotionsAndIceBalls(t *testing.T) {
	b, _ := newSpellLab(t, "26.4.1")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	equal(t, "freezing", b.afflict(p.Entity, "freezing", 0, 400), true)
	b.pass(200)
	if p.Health >= 20 {
		t.Error("the effect does nothing")
	}
	e, m := b.put("cow", 4.5, 64, 0.5)
	m.Still = true
	b.Look(p.Entity, geom.Rot{Yaw: -90, Pitch: 10})
	b.hold(p, "ice_ball", 1)
	equal(t, "throws", b.UseItem(p, false), true)
	b.pass(6)
	equal(t, "health of the cow", m.Health, float32(8))
	if e.Body.Vel == (geom.Vec3{}) {
		t.Error("the cow is not pushed")
	}
}

type dousedGround struct {
	struckGround
	list []geom.BlockPos
}

func (g *dousedGround) Douse(_ *tick.Level, at geom.BlockPos, _ *entity.Entity) {
	g.list = append(g.list, at)
}

// Since 26.3 a plugin that spares the beings around spares the fire, too, as on Paper.
func TestWaterBottlesPutOutFires(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.place(-8, 63, -8, 8, 63, 8, "stone")
		for _, kind := range []string{"splash_potion", "lingering_potion"} {
			for _, refuse := range []bool{false, true} {
				ground := &dousedGround{}
				b.SetFeeling(ground)
				b.env.Listener = &ranger{refuse: refuse}
				b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(kind)), Item: b.potion(kind, "water"), At: geom.Vec3{X: 0.5, Y: 66, Z: 0.5}, Way: geom.Vec3{Y: -1}, Force: 1})
				b.pass(5)
				places := 6
				if refuse && b.data.Version.Data >= version263 {
					places = 0
				}
				equal(t, "places", len(ground.list), places)
				if places == 6 && len(ground.list) == 6 && (ground.list[0] != geom.BlockPos{Y: 64} || ground.list[1] != geom.BlockPos{Y: 63}) {
					t.Errorf("douses %v", ground.list)
				}
			}
		}
	})
}

// bottled notes in which order plugins hear of a bottle, and when it puts out the fire.
type bottled struct {
	Quiet
	said []string
	bare bool
}

func (x *bottled) Drenching(_ *entity.Entity, d *Drench) bool {
	x.said = append(x.said, fmt.Sprintf("water for %d %d %d", len(d.Hurts), len(d.Quenches), len(d.Wets)))
	return true
}
func (x *bottled) Splashing(*entity.Entity, []Splash) bool {
	x.said = append(x.said, "splash")
	return true
}
func (x *bottled) Lingering(_, _, _ *entity.Entity, bare *bool) bool {
	x.said, *bare = append(x.said, "cloud"), *bare || x.bare
	return true
}

type bottledGround struct {
	struckGround
	x *bottled
}

func (g *bottledGround) Douse(*tick.Level, geom.BlockPos, *entity.Entity) {
	if !slices.Contains(g.x.said, "fire") {
		g.x.said = append(g.x.said, "fire")
	}
}

// Asked real Paper: since 26.3 it tells of water with every bottle and of the potion with water, before it tells of one of them. Water reaches
// those whose feet are near. Empty clouds stay only if plugins say so.
func TestPluginsHearOfBottles(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.place(-8, 63, -8, 8, 63, 8, "stone")
		beings := map[string]*Mob{}
		for name, at := range map[string]geom.Vec3{"blaze": {X: 0.5, Z: 1.5}, "husk": {X: 1.5, Z: 0.5}, "axolotl": {X: -0.5, Z: 0.5}, "strider": {X: 4.6, Z: 0.5}} {
			_, beings[name] = b.put(name, at.X, 64, at.Z)
			beings[name].Still = true
		}
		late := b.data.Version.Data >= version263
		for _, c := range []struct {
			kind, name string
			old, now   []string
			clouds     int
		}{
			{"splash_potion", "water", []string{"fire", "water for 1 1 1"}, []string{"water for 1 1 1", "fire", "splash"}, 0},
			{"splash_potion", "thick", []string{"splash"}, []string{"water for 0 0 0", "splash"}, 0},
			{"splash_potion", "swiftness", []string{"splash"}, []string{"water for 0 0 0", "splash"}, 0},
			{"lingering_potion", "water", []string{"fire", "water for 1 1 1"}, []string{"water for 1 1 1", "fire", "cloud"}, 0},
			{"lingering_potion", "thick", []string{"cloud"}, []string{"water for 0 0 0", "cloud"}, 0},
			{"lingering_potion", "swiftness", []string{"cloud"}, []string{"water for 0 0 0", "cloud"}, 1},
		} {
			for _, bare := range []bool{false, true} {
				x := &bottled{bare: bare}
				b.env.Listener = x
				b.SetFeeling(&bottledGround{x: x})
				beings["husk"].Fire = 200
				b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(c.kind)), Item: b.potion(c.kind, c.name), At: geom.Vec3{X: 0.5, Y: 66, Z: 0.5}, Way: geom.Vec3{Y: -1}, Force: 1})
				b.pass(5)
				want, clouds := c.old, c.clouds
				if late {
					want = c.now
				}
				if bare && slices.Contains(want, "cloud") {
					clouds = 1
				}
				if !slices.Equal(x.said, want) {
					t.Errorf("%s of %s: %q, want %q", c.kind, c.name, x.said, want)
				}
				b.pass(30)
				for _, e := range b.of("area_effect_cloud") {
					clouds--
					if least := cloudRadius - 0.3; c.name != "swiftness" && e.Logic.(*Cloud).Radius < least {
						t.Errorf("a cloud without effects has touched somebody: radius %v", e.Logic.(*Cloud).Radius)
					}
					b.exit(e, entity.Discarded)
				}
				equal(t, c.kind+" of "+c.name+": clouds too few", clouds, 0)
			}
		}
	})
}

// Measured: only water does anything besides its effects, and since 26.3 what the tags name.
func TestPacksChooseWhatBottlesDo(t *testing.T) {
	type does struct{ fires, burning, sore bool }
	bottles := []string{"water", "thick", "mundane", "awkward", "swiftness", "strength", "leaping", "nothing", "water with an effect"}
	check := func(t *testing.T, b *lab, want map[string]does) {
		ground := &dousedGround{}
		b.SetFeeling(ground)
		_, hot := b.put("blaze", 0.5, 64, 1.5)
		_, burning := b.put("husk", 1.5, 64, 0.5)
		hot.Still, burning.Still = true, true
		for _, kind := range []string{"splash_potion", "lingering_potion"} {
			for _, name := range bottles {
				hot.Health, hot.pause, burning.Fire, ground.list = 20, 0, 200, nil
				contents := nbt.NewCompound()
				if name != "nothing" {
					contents.Put("potion", "minecraft:"+strings.Fields(name)[0])
				}
				if strings.Contains(name, " with ") {
					effects := nbt.NewList(nbt.CompoundKind)
					effects.Append(nbt.NewCompound().Put("id", "minecraft:speed").Put("duration", int32(200)))
					contents.Put("custom_effects", effects)
				}
				bottle := b.env.Items.With(b.stack(kind, 1), b.data.ID(components, "minecraft:potion_contents"), contents)
				b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(kind)), Item: bottle, At: geom.Vec3{X: 0.5, Y: 66, Z: 0.5}, Way: geom.Vec3{Y: -1}, Force: 1})
				b.pass(5)
				equal(t, kind+" of "+name, does{len(ground.list) > 0, burning.Fire <= 0, hot.Health < 20}, want[name])
			}
		}
	}
	usual := map[string]does{"water": {true, true, true}}
	everyVersion(t, func(t *testing.T, b *lab) { check(t, b, usual) })
	everyVersion(t, func(t *testing.T, was *lab) {
		d := was.data
		all, tags := maps.Clone(d.AllTags()), map[key.Key][]registry.ID{}
		for tag, names := range map[key.Key][2]key.Key{
			"minecraft:douses_fire": {"minecraft:thick", "minecraft:swiftness"}, "minecraft:extinguishes_entities": {"minecraft:mundane", "minecraft:strength"},
			"minecraft:hurts_water_sensitive_entities": {"minecraft:awkward", "minecraft:leaping"},
		} {
			tags[tag] = []registry.ID{d.ID(potions, names[0]), d.ID(potions, names[1])}
			slices.Sort(tags[tag])
		}
		all[potions] = tags
		b := newLabWith(t, d.With(&registry.Fresh{Tags: all, File: d.Files, List: d.Dir}), nil)
		b.place(-12, 63, -12, 12, 63, 12, "stone")
		want := map[string]does{"thick": {fires: true}, "swiftness": {fires: true}, "mundane": {burning: true}, "strength": {burning: true}, "awkward": {sore: true}, "leaping": {sore: true}}
		if b.data.Version.Data < version263 {
			want = usual
		}
		check(t, b, want)
	})
}

// TestLockedFrost has beings whose frost a plugin holds where it is, in snow and outside, and others beside them.
func TestLockedFrost(t *testing.T) {
	b, _ := newSpellLab(t, "26.4.1")
	b.place(0, 64, 0, 0, 65, 0, "powder_snow")
	ticks := func(e *entity.Entity) int32 { n, _ := e.Meta[b.known.frozen].(int32); return n }
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	p.Kept().PutBool(frostLock, true)
	q, _ := b.join("Bela", 6.5, 64, 0.5)
	q.Kept().PutBool(frostLock, true)
	q.SetInt(b.known.frozen, frozenAt)
	cow, m := b.put("cow", 12.5, 64, 0.5)
	m.Still = true
	if err := b.Rewrite(cow, b.Save(cow).PutBool(frostLock, true).Put("TicksFrozen", int32(30))); err != nil {
		t.Fatal(err)
	}
	b.pass(50)
	equal(t, "in snow, frozen and a little cold", [3]int32{ticks(p.Entity), ticks(q.Entity), ticks(cow)}, [3]int32{0, frozenAt, 30})
	equal(t, "the cow is slower", m.Value(b.known.speed), 0.18928571697324514) // as on the official server with these ticks
	equal(t, "who is frozen gets hurt, the others not", [3]bool{p.Health < 20, q.Health < 20, m.Health < 10}, [3]bool{false, true, false})
	q.Kept().Delete(frostLock)
	p.Kept().Delete(frostLock)
	b.pass(10)
	equal(t, "let go", [2]int32{ticks(p.Entity), ticks(q.Entity)}, [2]int32{10, frozenAt - 20})
}
