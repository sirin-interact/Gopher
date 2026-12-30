package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// TestCloudsOfCreepers: the numbers are those of the official 1.21.11 and 26.4.1.
func TestCloudsOfCreepers(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.env.Blasts = &testBlasts{}
		g := b.visitorsAsk(nil)
		blow := func(effects ...Effect) *entity.Entity {
			e, m := b.put("creeper", 0.5, 64, 0.5)
			for _, x := range effects {
				b.AddEffect(e, x, ByOrder, nil)
			}
			explodes(b.Entities, e, m, nil)
			if list := b.of("area_effect_cloud"); len(list) == 1 {
				return list[0]
			}
			t.Fatal("no cloud")
			return nil
		}
		speed, poison := Effect{ID: b.effect("speed"), Level: 1, Ticks: 599, Flags: Visible | Icon}, Effect{ID: b.effect("poison"), Ticks: 199, Flags: Visible | Icon}
		cloud := blow(speed, poison)
		equal(t, "why it is there", g.why[FromBlast], 1)
		equal(t, "place", cloud.Body.Pos, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
		saved := b.Save(cloud)
		for name, want := range map[string]any{
			"Radius": float32(2.5), "RadiusOnUse": float32(-0.5), "RadiusPerTick": float32(-2.5 / 300.), "Duration": int32(300), "WaitTime": int32(10), "ReapplicationDelay": int32(20), "potion_duration_scale": float32(0.25),
		} {
			got, _ := saved.Get(name)
			equal(t, name, got, want)
		}
		equal(t, "belongs to somebody", saved.Has("Owner"), false)

		pig, m := b.put("pig", 1, 64, 0.5)
		b.LivingStill(pig)
		b.until("the pig is touched", 20, func() bool { return m.Effect(speed.ID) > 0 })
		for _, x := range m.Effects() {
			want := map[int32]int32{1: 149, 0: 49}[x.Level]
			if x.Ticks > want || x.Ticks < want-1 {
				t.Errorf("effect %d lasts for %d ticks, want %d", x.ID, x.Ticks, want)
			}
		}
		b.exit(cloud, entity.Discarded)
		b.exit(pig, entity.Discarded)

		cloud = blow(Effect{ID: speed.ID, Ticks: Endless, Flags: Visible})
		equal(t, "an effect without end", cloud.Logic.(*Cloud).list[0].Ticks, int32(Endless))
	})
}

// TestOwnEffectsOfLingeringPotions: they last a quarter of their time, like those of the kind of potion.
func TestOwnEffectsOfLingeringPotions(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		own := nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:speed").Put("duration", int32(400)), nbt.NewCompound().Put("id", "minecraft:slowness").Put("duration", int32(Endless)))
		e, _ := b.put("pig", 0.5, 64, 0.5)
		potion := b.with(b.stack("lingering_potion", 1), "minecraft:potion_contents", nbt.NewCompound().Put("potion", "minecraft:strength").Put("custom_effects", own))
		lingers(b.Entities, e, &Projectile{Item: potion}, nil)
		var got []int32
		for _, x := range b.of("area_effect_cloud")[0].Logic.(*Cloud).list {
			got = append(got, x.Ticks)
		}
		equal(t, "ticks of its effects", len(got) == 3 && got[0] == 900 && got[1] == 100 && got[2] == Endless, true)
	})
}

// TestOwnEffectsOfItems: the scale of the item counts for custom effects too. The shares are those of the official 1.21.11 and 26.4.1.
func TestOwnEffectsOfItems(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		own := nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:speed").Put("duration", int32(8000)), nbt.NewCompound().Put("id", "minecraft:haste").Put("duration", int32(Endless)))
		contents := nbt.NewCompound().Put("potion", "minecraft:strength").Put("custom_effects", own)
		for _, c := range []struct {
			name            string
			scale           float32
			speed, strength int32
		}{{"tipped_arrow", 0, 1000, 450}, {"splash_potion", 0, 8000, 3600}, {"splash_potion", 0.25, 2000, 900}} {
			st := b.with(b.stack(c.name, 1), "minecraft:potion_contents", contents)
			if c.scale > 0 {
				st = b.with(st, "minecraft:potion_duration_scale", c.scale)
			}
			cow, m := b.put("cow", 0.5, 64, 0.5)
			if x := (&Projectile{Item: st}); c.name == "tipped_arrow" {
				poisons(b.Entities, x, cow, nil)
			} else {
				splashes(b.Entities, cow, x, cow)
			}
			got := map[int32]int32{}
			for _, x := range m.Effects() {
				got[int32(x.ID)] = x.Ticks
			}
			for name, want := range map[string]int32{"speed": c.speed, "strength": c.strength, "haste": Endless} {
				if ticks := got[int32(b.effect(name))]; ticks != want {
					t.Errorf("%s of a %s with the scale %v lasts for %d ticks, want %d", name, c.name, c.scale, ticks, want)
				}
			}
			b.exit(cow, entity.Discarded)
		}
	})
}
