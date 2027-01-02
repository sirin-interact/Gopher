package entities

import (
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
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

// Measured with potions of commands from above, from the side and from below.
func TestWhereLingeringPotionsLeaveClouds(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for i, name := range []string{"cow", "armor_stand", "oak_boat", ""} {
			x := float64(i*12-20) + 0.5
			at := geom.Vec3{X: x + 0.2, Y: 67, Z: 0.5}
			want := geom.Vec3{X: x + 0.2, Y: 64, Z: 0.5} // where it broke
			if name != "" {
				e := b.lay(t, name, x, 64, 0.5)
				if want.Y += float64(e.Body.Size.Height); b.data.Version.Data >= version263 {
					want = e.Body.Pos
				}
			}
			b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:lingering_potion"), Item: b.potion("lingering_potion", "swiftness"), At: at, Way: geom.Vec3{Y: -1}, Force: 0.5})
			b.until("it breaks", 20, func() bool { return len(b.of("area_effect_cloud")) > 0 })
			cloud := b.of("area_effect_cloud")[0]
			if got := cloud.Body.Pos; math.Abs(got.X-want.X) > 0.05 || math.Abs(got.Y-want.Y) > 0.35 || math.Abs(got.Z-want.Z) > 0.05 {
				t.Errorf("the cloud of one at %q is at %v, want %v", name, got, want)
			}
			b.exit(cloud, entity.Discarded)
		}
	})
}

// Measured with arrows of commands that stick in a block, in all versions alike.
func TestDippedArrowsDryUp(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for i, c := range []struct {
			kind  string
			item  item.Stack
			want  string
			dries bool
		}{
			{"arrow", b.withPart(b.potion("tipped_arrow", "poison"), namePart, "Hello"), "arrow", true},
			{"arrow", b.potion("tipped_arrow", "water"), "arrow", true},
			{"arrow", b.potion("arrow", "poison"), "arrow", true},
			{"arrow", b.stack("tipped_arrow", 1), "tipped_arrow", false},
			{"spectral_arrow", b.stack("spectral_arrow", 1), "spectral_arrow", false},
		} {
			at := geom.Vec3{X: float64(i*3) + 0.5, Y: 64.5, Z: 0.5}
			e := b.load(t, c.kind, at, "Motion", doubles(geom.Vec3{Y: -0.8}), "item", b.env.Items.Encode(c.item))
			x := e.Logic.(*Projectile)
			b.until("it sticks", 10, func() bool { return x.stuck })
			b.pass(598)
			b.quiet()
			was := x.Item
			b.pass(1)
			equal(t, fmt.Sprint(i, " a tick too early"), [2]any{x.life, x.Item}, [2]any{int32(599), was})
			b.pass(1)
			equal(t, fmt.Sprint(i, " item"), string(b.data.Items[x.Item.Item].Key), "minecraft:"+c.want)
			equal(t, fmt.Sprint(i, " has nothing else"), x.Item.Patch == nil, true)
			m, told := last[*out.EntityStatus](b.audience.watchers)
			equal(t, fmt.Sprint(i, " clients hear of it"), told && m.ID == int32(e.ID) && m.Code.Number == 0, c.dries)
			b.exit(e, entity.Discarded)
		}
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

// passersby counts how many a cloud is about to touch each time that plugins hear of it.
type passersby struct {
	Quiet
	heard map[int]int
}

func (x *passersby) Clouding(_ *entity.Entity, near []*entity.Entity) []*entity.Entity {
	x.heard[len(near)]++
	return near
}

// TestPluginsHearOfCloudsInEveryRound compares with Paper 1.21.11 and 26.4.1: every five ticks while somebody is in the box of a cloud.
func TestPluginsHearOfCloudsInEveryRound(t *testing.T) {
	onEveryMeadow(t, func(t *testing.T, b *lab) {
		x := &passersby{heard: map[int]int{}}
		b.env.Listener = x
		cloud := b.lay(t, "area_effect_cloud", 0.5, 64, 0.5)
		c := cloud.Logic.(*Cloud)
		c.Lasts, c.Waits, c.Pauses = 400, 0, 40
		c.list = []Effect{{ID: b.effect("speed"), Ticks: 100}} // plugins do not hear of others
		b.pass(20)
		equal(t, "heard without anybody", len(x.heard), 0)
		_, m := b.put("pig", 0.5, 64, 0.5)
		m.Still = true
		b.pass(80)
		equal(t, "heard with a pig", fmt.Sprint(x.heard), "map[0:14 1:2]")
	})
}

// Measured: a mob that is older than the cloud, potion or arrow has had its turn already in the tick in which it gets the effect. Players
// have theirs at the end.
func TestEffectsLastATickLongerForOlderMobs(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		luck := b.effect("luck")
		given := func(name string) *entity.Entity {
			potion := b.env.Items.With(b.one(key.MC(name)), b.data.ID(components, "minecraft:potion_contents"),
				nbt.NewCompound().Put("custom_effects", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:luck").Put("duration", int32(300)))))
			if name == "tipped_arrow" {
				name = "arrow"
			}
			return b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(name)), Item: potion, At: geom.Vec3{X: 0.5, Y: 67, Z: 0.5}, Way: geom.Vec3{Y: -1}, Force: 0.5})
		}
		cloud := func() *entity.Entity {
			return b.load(t, "area_effect_cloud", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "Radius", float32(2), "Duration", int32(40), "WaitTime", int32(5), "potion_contents",
				nbt.NewCompound().Put("custom_effects", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:luck").Put("duration", int32(300)))))
		}
		for _, x := range []struct {
			what  string
			from  func() *entity.Entity
			ticks int32
		}{{"cloud", cloud, 300}, {"splash", func() *entity.Entity { return given("splash_potion") }, 300}, {"arrow", func() *entity.Entity { return given("tipped_arrow") }, 37}} {
			for _, who := range []string{"older", "younger", "player"} {
				var from, e *entity.Entity
				if who == "younger" {
					from = x.from()
				}
				if e, _ = b.put("pig", 0.5, 64, 0.5); who == "player" {
					b.exit(e, entity.Discarded)
					p, _ := b.join("Anna", 0.5, 64, 0.5)
					e = p.Entity
				}
				if from == nil {
					from = x.from()
				}
				l, want := LivingOf(e), x.ticks
				if who != "older" {
					want--
				}
				b.until(x.what+" reaches the "+who, 30, func() bool { return l.Effect(luck) > 0 })
				for _, a := range l.Effects() {
					equal(t, fmt.Sprintf("ticks left of a %s for the %s", x.what, who), a.Ticks, want)
				}
				b.pass(1)
				for _, a := range l.Effects() {
					equal(t, fmt.Sprintf("a tick later, %s, %s", x.what, who), a.Ticks, want-1)
				}
				if alive(from) {
					b.exit(from, entity.Discarded)
				}
				if p, ok := b.playerOf(e); ok {
					b.Leave(p)
				} else {
					b.exit(e, entity.Discarded)
				}
			}
		}
	})
}

// Measured on the official server: a cloud gets smaller with everybody it touches, and may be too small for the next one.
func TestCloudsShrinkWhileTheyTouch(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.place(-8, 63, -8, 8, 63, 8, "stone")
		for _, c := range []struct {
			far     float64
			touched int
		}{{2, 1}, {1.5, 2}, {0.6, 4}} {
			var husks []*Mob
			for i := range 4 {
				_, m := b.put("husk", 0.5+c.far*float64(i%2*2-1), 64, 0.5+c.far*float64(i/2*2-1))
				m.Still = true
				husks = append(husks, m)
			}
			b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:lingering_potion"), Item: b.potion("lingering_potion", "swiftness"), At: geom.Vec3{X: 0.5, Y: 67, Z: 0.5}, Way: geom.Vec3{Y: -1}, Force: 0.6})
			b.pass(50)
			n := 0
			for _, m := range husks {
				if len(m.ailments) > 0 {
					n++
				}
			}
			equal(t, fmt.Sprintf("touched at %v", c.far), n, c.touched)
			for _, e := range b.all() {
				b.exit(e, entity.Discarded)
			}
		}
	})
}
