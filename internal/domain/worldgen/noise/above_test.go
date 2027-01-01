package noise

import (
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// TestFillAbove compares the quick bound with the noise of the overworld: it must never be below it, and it has to be near enough to be of use.
func TestFillAbove(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	var room Room
	far, n := 0.0, 0
	for seed := range int64(6) {
		b := NewBlended(random.NewLegacy(seed), BlendedParams{XZScale: 0.25, YScale: 0.125, XZFactor: 80, YFactor: 160, Smear: 8})
		for range 60 {
			v := Volume{X: r.Int32N(4e6) - 2e6, Y: r.Int32N(300) - 64, Z: r.Int32N(4e6) - 2e6, SX: 1 + r.Int32N(4), SY: 1 + r.Int32N(12), SZ: 1 + r.Int32N(4), DX: 4, DY: 8, DZ: 4}
			above, is := make([]float32, v.Len()), make([]float32, v.Len())
			b.FillAbove(&room, above, &v)
			b.Fill(&room, is, &v)
			for i, a := range above {
				if a < is[i] {
					t.Fatalf("seed %d, place %d of %+v: %v is said to be the most, and it is %v", seed, i, v, a, is[i])
				}
				far += float64(a - is[i])
				n++
			}
		}
	}
	if far /= float64(n); far > 0.5 {
		t.Errorf("the bound is %v above the noise, as a mean", far)
	} else {
		t.Logf("%d places, the bound is %.3f above the noise as a mean", n, far)
	}
}
