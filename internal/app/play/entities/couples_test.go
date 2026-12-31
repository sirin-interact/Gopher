package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestCouplesStandStill has some in love who have met. They do not walk into each other again and again until their young are there.
func TestCouplesStandStill(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 24.5)
		for _, name := range []string{"llama", "horse", "cow"} {
			var all []*entity.Entity
			for i := range 12 {
				at := geom.Vec3{X: float64(i/2%3)*12 - 12.5 + 2*float64(i%2), Y: 64, Z: float64(i/6)*12 - 5.5}
				all = append(all, b.load(t, name, at, "InLove", int32(600), "Tame", int8(1)))
			}
			b.pass(30)
			was, way := make([]geom.Vec3, len(all)), 0.0
			for i, e := range all {
				was[i] = e.Body.Pos
				if d := flat(e, all[i^1]); d > 2.3 {
					t.Errorf("two of %s are still %.2f blocks apart", name, d)
				}
			}
			for range 24 {
				b.pass(1)
				for i, e := range all {
					way += math.Hypot(e.Body.Pos.X-was[i].X, e.Body.Pos.Z-was[i].Z)
					was[i] = e.Body.Pos
				}
			}
			if way > 0.5 {
				t.Errorf("12 of %s walk %.2f blocks beside their mates", name, way)
			}
			b.until("they have young", 40, func() bool { return len(b.of(name)) == 18 })
			for _, o := range b.of(name) {
				b.exit(o, entity.Discarded)
			}
		}
	})
}

// TestCouplesMeetWhenAWallOpens has two in love on both sides of a thick wall, who find a way as soon as there is one.
func TestCouplesMeetWhenAWallOpens(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 24.5)
	for _, name := range []string{"cow", "llama", "sheep"} {
		for _, wait := range []int{40, 100, 200} {
			b.blocks.Fill(-4, 64, -1, 4, 66, 1, "stone")
			for _, x := range []float64{-2.5, 3.5} {
				b.blocks.Fill(int32(math.Floor(x)), 64, 0, int32(math.Floor(x)), 66, 0, "air")
				b.load(t, name, geom.Vec3{X: x, Y: 64, Z: 0.5}, "InLove", int32(600), "Tame", int8(1))
			}
			b.pass(wait)
			equal(t, name+": young through the wall", len(b.of(name)), 2)
			b.blocks.Fill(-4, 64, -1, 4, 66, 1, "air")
			b.until(name+" have young", 200, func() bool { return len(b.of(name)) == 3 })
			for _, o := range b.of(name) {
				b.exit(o, entity.Discarded)
			}
		}
	}
}
