package entities

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// TestCamelsStopBeforeFood holds a cactus out to camels that have stood for long.
func TestCamelsStopBeforeFood(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	const many = 40
	near, sit := 0, 0
	for i := range many {
		p, _ := b.join(fmt.Sprint("Anna", i), 7.5, 64, 0.5)
		b.hold(p, "cactus", 1)
		e, m := b.put("camel", 0.5, 64, 0.5)
		x := m.Nature.(*Camel)
		x.Since = 1 << 40 // which counts as long ago
		b.pass(200)
		if far := flat(p.Entity, e); far < 2.9 {
			t.Errorf("it stands %.2f blocks away, want 3.17", far)
		} else if far > 3.16 && far < 3.19 {
			near++
		}
		sit += int(switched(x.Since < 0))
		b.exit(e, entity.Discarded)
		b.exit(p.Entity, entity.Discarded)
	}
	if near < many/4 {
		t.Errorf("%d of %d stand 3.17 blocks away", near, many)
	}
	if sit < many/2 {
		t.Errorf("%d of %d sit down before the food in 200 ticks, want 79 %%", sit, many)
	}
}

// TestCamelCalvesComeCloser: on the official servers a calf stops 2.2 blocks from a player with food, a grown one 3.2.
func TestCamelCalvesComeCloser(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 7.5, 64, 0.5)
		b.hold(p, "cactus", 1)
		e, m := b.put("camel", 0.5, 64, 0.5)
		keepsOnly(m, "tempt")
		b.SetGrowth(e, -childhood)
		if b.pass(300); flat(p.Entity, e) < 2 || flat(p.Entity, e) > 2.5 {
			t.Errorf("it stands %.2f blocks away", flat(p.Entity, e))
		}
	})
}

// TestCamelsInLoveSitDown counts those that lie down within 100 ticks: 53 % on the official server.
func TestCamelsInLoveSitDown(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 12.5)
	const pairs = 40
	sit := 0
	for range pairs {
		var both [2]*entity.Entity
		for i := range both {
			e, m := b.put("camel", float64(i)*2, 64, 0.5)
			m.Nature.(*Camel).Since, m.Love, both[i] = 1<<40, 600, e
		}
		b.pass(100)
		for _, e := range both {
			sit += int(switched(e.Logic.(*Mob).Nature.(*Camel).Since < 0))
		}
		for _, o := range b.of("camel") {
			b.exit(o, entity.Discarded)
		}
	}
	if share := float64(sit) / pairs / 2; share < 0.3 || share > 0.75 {
		t.Errorf("%.2f of the camels sit, want 0.53", share)
	}
}

// TestCamelsFleeOnlyWithoutAMob hurts camel husks with and without a husk on them. The official ones do not care as long as one rides them.
func TestCamelsFleeOnlyWithoutAMob(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 24.5)
		by := b.load(t, "zombie", geom.Vec3{X: 3.5, Y: 64, Z: 8.5}, "NoAI", int8(1))
		for _, ridden := range []bool{false, true} {
			for range 6 {
				e, m := b.put("camel_husk", 0.5, 64, 0.5)
				if ridden {
					husk, _ := b.put("husk", 0.5, 64, 0.5)
					b.Mount(husk, e)
				}
				b.pass(5)
				b.Hurt(e, Source{Type: b.Damage("minecraft:mob_attack").Type, By: by}, 1)
				flees := false
				for range 60 {
					b.pass(1)
					flees = flees || m.mind.goals>>1&1 != 0 // its panic
				}
				equal(t, fmt.Sprintf("a camel husk flees, with a husk on it: %v", ridden), flees, !ridden)
				for _, r := range slices.Clone(e.Riders) {
					b.exit(b.level.Ents.ByID(r), entity.Discarded)
				}
				b.exit(e, entity.Discarded)
			}
		}
	})
}

// TestMountsStrollOnWithRiders has a player on a horse without a saddle and a husk on a camel husk.
func TestMountsStrollOnWithRiders(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		horse, m := b.tamely("horse", 0.5, 0.5)
		m.Gear[Saddle] = item.Stack{}
		b.Mount(p.Entity, horse)
		camel, _ := b.put("camel_husk", 0.5, 64, 10.5)
		husk, h := b.put("husk", 0.5, 64, 10.5)
		b.Mount(husk, camel)
		cow, _ := b.put("cow", 0.5, 64, -10.5)
		other, o := b.put("husk", 0.5, 64, -10.5)
		b.Mount(other, cow)
		h.Still, o.Still = true, true // so that they steer nothing
		for _, c := range []struct {
			e     *entity.Entity
			walks bool
		}{{horse, true}, {camel, true}, {cow, false}} {
			from, way := c.e.Body.Pos, 0.0
			for i := 0; i < 2000 && way < 2; i++ {
				b.pass(1)
				way = max(way, math.Hypot(c.e.Body.Pos.X-from.X, c.e.Body.Pos.Z-from.Z))
			}
			equal(t, b.Types.Info(c.e.Type).Class+" strolls", way >= 2, c.walks)
		}
	})
}

func TestCamelHusksHaveNoYoung(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 24.5)
		for x := range 2 {
			b.load(t, "camel_husk", geom.Vec3{X: 1.5 + 2*float64(x), Y: 64, Z: 0.5}, "InLove", int32(600))
		}
		b.pass(400)
		equal(t, "camel husks in love, and their young", len(b.of("camel_husk")), 2)
	})
}

func TestCamelsFloatInTime(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 72, 12.5)
	b.place(-4, 63, -4, 4, 70, 4, "minecraft:glass")
	b.place(-3, 64, -3, 3, 71, 3, "minecraft:air")
	b.place(-3, 64, -3, 3, 69, 3, "minecraft:water")
	for _, name := range []string{"camel", "camel_husk"} {
		deep, rises := 0, 0
		for range 10 {
			e, m := b.put(name, 0.5, 69.6, 0.5)
			for range 400 {
				was := e.Body.Vel.Y
				if b.pass(1); m.fluids.Water > 0.4 {
					if deep++; e.Body.Vel.Y > was {
						rises++
					}
				}
			}
			b.exit(e, entity.Discarded)
		}
		if share := float64(rises) / float64(deep); deep < 200 || share < 0.72 || share > 0.88 {
			t.Errorf("%s rises in %d of %d ticks in which it is too deep, want 4 of 5", name, rises, deep)
		}
	}
}
