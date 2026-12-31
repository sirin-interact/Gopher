package entities

import (
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// TestWhatVillagersFear puts each monster half a block closer than villagers notice it, and half a block farther away.
func TestWhatVillagersFear(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		for _, w := range []scare{
			{"zombie", 8}, {"husk", 8}, {"drowned", 8}, {"zombie_villager", 8}, {"frostbite", 8}, {"vex", 8}, {"vindicator", 10}, {"zoglin", 10},
			{"evoker", 12}, {"illusioner", 12}, {"ravager", 12}, {"pillager", 15}, {"zombified_piglin", 0}, {"witch", 0}, {"skeleton", 0},
		} {
			if !b.has(key.MC(w.class)) {
				continue
			}
			for _, far := range []float64{4, w.reach - 0.5, w.reach + 0.5} {
				if far < 0 {
					continue
				}
				b.threat(w.class, 0.5, 5.5)
				e, _, x := b.villager(0.5+far, 5.5)
				at, afraid := e.Body.Pos, false
				for range dreadLooks {
					b.pass(1)
					afraid = afraid || x.fears.of != 0
					b.Move(e, Place{Level: b.level, Pos: at}) // or it would stroll
				}
				equal(t, fmt.Sprintf("%s %v blocks away: afraid", w.class, far), afraid, far < w.reach)
				b.exit(e, entity.Discarded)
				b.exit(b.of(w.class)[0], entity.Discarded)
			}
		}
	})
}

// TestVillagersFearWhatTheySee has a wall between a villager and a zombie, which falls later.
func TestVillagersFearWhatTheySee(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.place(-20, 64, 8, 20, 68, 8, "stone")
		b.threat("zombie", 0.5, 5.5)
		_, _, x := b.villager(0.5, 10.5)
		for range 5 * dreadLooks {
			if b.pass(1); x.fears.of != 0 {
				t.Fatal("it is afraid of a zombie behind a wall")
			}
		}
		b.exit(b.of("villager")[0], entity.Discarded)
		b.place(-20, 64, 8, 20, 68, 8, "air")
		e, _, x := b.villager(0.5, 10.5)
		b.until("it is afraid", dreadLooks+1, func() bool { return x.fears.of != 0 })
		b.until("it runs", 10, func() bool { return runs(e) })
	})
}

// runs reports whether a being goes faster than one that strolls.
func runs(e *entity.Entity) bool { return math.Hypot(e.Body.Vel.X, e.Body.Vel.Z) > 0.12 }

// TestVillagersCalmDown takes the monster away. They walk to the end of their way and live on then.
func TestVillagersCalmDown(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.threat("husk", 0.5, 5.5)
		e, m, x := b.villager(4.5, 5.5)
		b.until("it runs", dreadLooks+10, func() bool { return runs(e) })
		equal(t, "in panic", x.fears.of != 0, true)
		b.exit(b.of("husk")[0], entity.Discarded)
		b.until("it is not afraid any more", dreadLooks+1, func() bool { return x.fears.of == 0 })
		b.until("it stops", 100, func() bool { return m.mind.at >= len(m.mind.way) })
		b.pass(5)
		for range 100 {
			if b.pass(1); runs(e) {
				t.Fatal("it runs without a reason")
			}
		}
	})
}

// TestFrightenedVillagersStopForCustomers opens the window of a villager that runs around in a pen and sees a husk all the time.
func TestFrightenedVillagersStopForCustomers(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.place(-3, 64, 3, 3, 64, 9, "oak_fence")
		b.place(-2, 64, 4, 2, 64, 8, "air")
		b.threat("husk", 5.5, 6.5)
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		e, _, x := b.villager(0.5, 6.5)
		b.until("it runs", dreadLooks+10, func() bool { return runs(e) })
		x.customer = p.ID
		b.pass(2 * dreadLooks) // it gets to the end of its way
		at := e.Body.Pos
		for range 10 * dreadLooks {
			if b.pass(1); x.fears.of == 0 || x.customer != p.ID {
				t.Fatal("it is not afraid any more, or has lost its customer")
			}
			if between(at, e.Body.Pos) > 0.01 {
				t.Fatalf("it runs away from its customer to %v", e.Body.Pos)
			}
		}
		x.customer = 0
		b.until("it runs again", 2*dreadLooks, func() bool { return runs(e) })
	})
}

// TestVillagersRunAfterAHit compares those who were hit by a player, and run far away, with those who were hurt by nobody.
func TestVillagersRunAfterAHit(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		p, _ := b.join("Anna", 0.5, 64, 6.5)
		from, sums := p.Body.Pos, map[bool]float64{}
		for i := range 20 {
			hit := i%2 == 0
			e, m, _ := b.villager(2.5, 6.5)
			if hit {
				b.hits(p, e, 1)
			} else {
				b.Hurt(e, b.Damage("minecraft:cactus"), 1)
			}
			ran := 0
			far := 0.0
			for range fright {
				b.pass(1)
				far = max(far, between(e.Body.Pos, from))
				if runs(e) {
					ran++
				}
			}
			if ran < fright/3 {
				t.Errorf("hit by a player: %v, it runs for %d ticks", hit, ran)
			}
			b.until("it stops", 2*fright, func() bool { return m.mind.at >= len(m.mind.way) })
			away := math.Sqrt(between(e.Body.Pos, from))
			if sums[hit] += away; hit && max(math.Sqrt(far), away) < 7 {
				t.Errorf("it only gets %.1f blocks away from the player", max(math.Sqrt(far), away))
			}
			b.exit(e, entity.Discarded)
		}
		if sums[true] < 1.5*sums[false] {
			t.Errorf("they run %.1f blocks away from a player and %.1f from nobody", sums[true]/10, sums[false]/10)
		}
	})
}

// TestBurningVillagersRunToWater has a pool four blocks away, which they reach long before the fire goes out by itself.
func TestBurningVillagersRunToWater(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.place(4, 63, 4, 6, 63, 6, "water")
		for range 5 {
			e, m, _ := b.villager(1.5, 1.5)
			m.Fire = 1000
			b.until("it is in the water", 100, func() bool { return m.Fire <= 0 })
			b.exit(e, entity.Discarded)
		}
	})
}
