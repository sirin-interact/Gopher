package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestBearsFindFoxes: on the official servers a polar bear aims at a fox after 7.3 ticks on average.
func TestBearsFindFoxes(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		_, m := b.put("fox", 4.5, 64, 0.5)
		m.Still = true
		const tries = 100
		ticks := 0
		for range tries {
			e, m := b.put("polar_bear", 0.5, 64, 0.5)
			ticks += b.until("it hunts the fox", 400, func() bool { return m.mind.target != 0 })
			b.exit(e, entity.Discarded)
		}
		if mean := float64(ticks) / tries; mean < 4 || mean > 12 {
			t.Errorf("a bear needs %.1f ticks", mean)
		}
	})
}

// TestStalkersSetOutOnceTheyStand: on the official servers cats and ocelots that see their prey while they fall set out 2 to 5 ticks later.
func TestStalkersSetOutOnceTheyStand(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, name := range []string{"cat", "ocelot"} {
			c := b.load(t, "chicken", geom.Vec3{X: 6.5, Y: 64, Z: 0.5}, "NoAI", int8(1))
			e, m := b.put(name, 0.5, 64.6, 0.5)
			m.mind.target = c.ID
			b.until(name+" stands", 10, func() bool { return e.Body.OnGround })
			b.until(name+" sets out", 6, func() bool { return e.Body.Pos.X > 0.52 })
			b.exit(e, entity.Discarded)
			b.exit(c, entity.Discarded)
		}
	})
}

// TestArchersSetOutWhereTheyLand hits skeletons from afar, so that they are in the air when they choose whom to hunt.
func TestArchersSetOutWhereTheyLand(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for late := range 2 {
			e, m := b.put("skeleton", 0.5, 64, 0.5)
			m.Gear[Head], m.Gear[MainHand] = b.stack("iron_helmet", 1), b.stack("bow", 1) // against the sun
			foe, f := b.put("husk", 12.5, 64, 0.5)
			f.Still = true
			b.pass(5 + late)
			b.Hurt(e, Source{Type: b.Damage(mobAttack).Type, By: foe}, 1)
			b.until("it leaves the ground", 3, func() bool { return !e.Body.OnGround })
			b.until("it lands", 30, func() bool { return e.Body.OnGround })
			equal(t, "hunts", TargetOf(e), foe.ID)
			b.pass(2)
			equal(t, "walks", len(m.mind.way) > 0, true)
			b.exit(e, entity.Discarded)
			b.exit(foe, entity.Discarded)
		}
	})
}
