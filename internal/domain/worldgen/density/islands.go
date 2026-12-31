package density

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// newIslandNoise draws the permutation. The three offsets of a Perlin noise are
// drawn as well, since they take numbers of the stream, but the noise has none.
func newIslandNoise(seed int64) *noise.Simplex {
	r := random.NewLegacy(seed)
	r.Consume(17292)
	return noise.NewSimplex(r)
}

// islands is the outer islands of the end, which reach far into the sky.
type islands struct{ n *noise.Simplex }

func (is *islands) at(x, y, z int32) float32 {
	n := is.n
	x8, z8 := int64(x)/8, int64(z)/8 // toward zero
	cx, cz := x8/2, z8/2
	rx, rz := x8%2, z8%2 // toward zero

	best := float32(-100)
	for i := int64(-12); i <= 12; i++ {
		for j := int64(-12); j <= 12; j++ {
			a, b := cx+i, cz+j
			if a*a+b*b > 4096 && n.Get(float64(a), float64(b)) < float64(float32(-0.9)) {
				size := float32(math.Mod(float64(float32(float32(absCell(a))*3439)+float32(float32(absCell(b))*147)), 13)) + 9
				dx, dz := float32(rx-i*2), float32(rz-j*2)
				best = max(best, clamp(float32(100-float32(math.Sqrt(float64(float32(dx*dx)+float32(dz*dz))))*size), -100, 80))
			}
		}
	}
	return (best - 8) * 0.0078125
}

// absCell is the absolute value of the distance of a cell from the middle.
func absCell(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// islandsNode reads {"type": "end_outer_islands"}.
func (b *Builder) islandsNode(f fields, s *parseState) (node, error) {
	return &islands{n: newIslandNoise(b.seed)}, known(f)
}
