package block

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestAlongFindsWhatLiesOnTheWay(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	some := func(far float64) geom.Vec3 {
		return geom.Vec3{X: (r.Float64() - 0.5) * far, Y: (r.Float64() - 0.5) * far, Z: (r.Float64() - 0.5) * far}
	}
	for range 200 {
		at, way, half := some(8), some(16), r.Float64()
		box := geom.AABB{Min: geom.Vec3{X: at.X - half, Y: at.Y, Z: at.Z - half}, Max: geom.Vec3{X: at.X + half, Y: at.Y + half, Z: at.Z + half}}
		found := map[geom.BlockPos]int{}
		for p := range Along(box, way) {
			found[p]++
		}
		low, high := At(geom.Vec3{X: -14, Y: -14, Z: -14}), At(geom.Vec3{X: 14, Y: 14, Z: 14})
		for p := low; p.X <= high.X; p.X++ {
			for p.Y = low.Y; p.Y <= high.Y; p.Y++ {
				for p.Z = low.Z; p.Z <= high.Z; p.Z++ {
					room := Placed(Cube, p)
					room.Min, room.Max = geom.Vec3{X: room.Min.X - box.Max.X + 1e-4, Y: room.Min.Y - box.Max.Y + 1e-4, Z: room.Min.Z - box.Max.Z + 1e-4},
						geom.Vec3{X: room.Max.X - box.Min.X - 1e-4, Y: room.Max.Y - box.Min.Y - 1e-4, Z: room.Max.Z - box.Min.Z - 1e-4}
					if _, _, meets := Clip(room, geom.Vec3{}, way); meets && found[p] != 1 || found[p] > 1 {
						t.Fatalf("%v is found %d times on the way %v of %v", p, found[p], way, box)
					}
				}
			}
		}
	}
}

func TestAlongIsNeverLong(t *testing.T) {
	box := geom.AABB{Min: geom.Vec3{X: 0.25, Y: 0, Z: 0.25}, Max: geom.Vec3{X: 0.75, Y: 0.5, Z: 0.75}}
	for _, x := range []struct {
		way  geom.Vec3
		most int
	}{{geom.Vec3{}, 1}, {geom.Vec3{X: 60, Y: 60, Z: 60}, 1000}, {geom.Vec3{X: 1e6, Z: 1e6}, 0}, {geom.Vec3{X: math.NaN()}, 0}, {geom.Vec3{Y: math.Inf(1)}, 0}} {
		n := 0
		for range Along(box, x.way) {
			n++
		}
		if n > x.most || n == 0 && x.most > 0 {
			t.Errorf("%d blocks on the way %v", n, x.way)
		}
	}
}
