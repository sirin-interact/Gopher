package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func (b *lab) youngster(x, z float64) (*entity.Entity, *Mob, *Villager) {
	e, m, v := b.villager(x, z)
	b.SetGrowth(e, -childhood)
	return e, m, v
}

// TestChildrenPlayTag has three of them, of whom one is chased by the others.
func TestChildrenPlayTag(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = 4000
		var kids []*entity.Entity
		var minds []*Villager
		for _, x := range []float64{-3.5, 0.5, 3.5} {
			e, _, v := b.youngster(x, 4.5)
			kids, minds = append(kids, e), append(minds, v)
		}
		adult, _, _ := b.rooted(6.5, 6.5)
		chased := func() entity.ID {
			var who entity.ID
			n := 0
			for _, v := range minds {
				if v.games.after == 0 {
					n++
				} else if who != 0 && who != v.games.after {
					return 0
				} else {
					who = v.games.after
				}
			}
			if n != 1 {
				return 0
			}
			return who
		}
		b.until("two run after the third", 400, func() bool { return chased() != 0 })
		if chased() == adult.ID {
			t.Error("they play with an adult")
		}
		start, far := kids[0].Body.Pos, 0.0
		for range 200 {
			b.pass(1)
			far = max(far, between(kids[0].Body.Pos, start))
		}
		if far < 9 {
			t.Errorf("a child gets %v blocks away", far)
		}
		sky.day = 7000
		b.pass(2 * dutyEvery)
		for i, v := range minds {
			equal(t, "whom child "+string(rune('0'+i))+" runs after at noon", v.games.after, 0)
		}
	})
}

func TestLonelyChildrenJumpOnBeds(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = 4000
		b.villageBed(5, 64, 5)
		e, _, _ := b.youngster(2.5, 2.5)
		high, last := 0, e.Body.Pos.Y
		b.until("five jumps on the bed", 2500, func() bool {
			at := e.Body.Pos
			if at.Y > 65 && last <= 65 && between(geom.Vec3{X: at.X, Y: 64, Z: at.Z}, geom.Vec3{X: 5.5, Y: 64, Z: 5}) < 4 {
				high++
			}
			last = at.Y
			return high >= 5
		})
	})
}

func TestAdultsDoNotPlay(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = 4000
		b.villageBed(5, 64, 5)
		e, _, x := b.villager(2.5, 2.5)
		b.youngster(4.5, 2.5)
		for range 400 {
			b.pass(1)
			if x.games.after != 0 || x.games.hops != 0 || e.Body.Pos.Y > 65 {
				t.Fatalf("an adult plays: %+v", x.games)
			}
		}
	})
}
