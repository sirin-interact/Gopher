package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
)

func TestHurtMountsRear(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 5.5)
		for name, want := range map[string]float64{"horse": 1.0 / 3, "donkey": 1.0 / 3, "zombie_horse": 1.0 / 3, "llama": 0, "camel": 0} {
			e, m := b.put(name, 0.5, 64, 0.5)
			const many = 600
			n := 0
			for range many {
				m.Health, m.pause, steedOf(m).rears = 20, 0, 0
				b.Hurt(e, b.Damage(Fall), 1)
				n += int(switched(steedOf(m).rears > e.Age))
			}
			if got := float64(n) / many; math.Abs(got-want) > 0.07 {
				t.Errorf("%.2f of the hits make a %s rear, want %.2f", got, name, want)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestHorsesGraze counts the meals of horses that stand on grass.
func TestHorsesGraze(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 0.5)
	b.blocks.Fill(-20, 63, -20, 20, 63, 20, "grass_block")
	eats := func(name string) float64 {
		const many, ticks = 12, 2400
		n, was := 0, [many]bool{}
		var all [many]*Mob
		var them [many]*entity.Entity
		for i := range many {
			them[i], all[i] = b.put(name, float64(i%4)*5-8, 64, float64(i/4)*5-6)
		}
		for range ticks {
			b.pass(1)
			for i, e := range them {
				now, _ := b.Save(e).Bool("EatingHaystack")
				n += int(switched(now && !was[i]))
				was[i] = now
			}
		}
		for _, e := range them {
			b.exit(e, entity.Discarded)
		}
		return float64(n) / many
	}
	if got := eats("horse"); got < 5 || got > 9 {
		t.Errorf("a horse eats %.1f times in two minutes, want 7", got)
	}
	equal(t, "meals of llamas", eats("llama"), 0)
}

func TestHorsesAreLoudWhenTheyRear(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("horse", 4.5, 64, 0.5)
		loud := func(does func()) float32 {
			b.audience.near = nil
			does()
			x, _ := last[*out.Sound](b.audience.near)
			return x.Volume
		}
		equal(t, "usual volume", loud(func() { b.call(e, "ambient") }), float32(horseLoud))
		equal(t, "volume when it rears", loud(func() { horseStands(b.Entities, e, m, nil) }), 1)
	})
}
