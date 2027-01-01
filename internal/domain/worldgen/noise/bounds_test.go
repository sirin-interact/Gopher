package noise

import (
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// TestMostIsNeverExceeded asks a Normal at 20,000 places for every seed, amplitude and first octave, and checks that no value is
// farther from zero than Most: the land leaves out whole cells where the bound says that nothing can be there.
func TestMostIsNeverExceeded(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	multipliers := [][]float64{{1}, {1, 1, 1, 1}, {1, 0, 2, 0, 0, 1, 1, 0.5, 1}}
	for seed := range int64(8) {
		for _, mods := range multipliers {
			for _, base := range []int{-7, -3} {
				n := NewNormal(random.NewXoroshiro(seed), Params{BaseAmplitude: 1, BaseOctave: base, Modifiers: mods})
				most := n.Most()
				for range 20_000 {
					x, y, z := r.Int32N(6e7)-3e7, r.Int32N(384)-64, r.Int32N(6e7)-3e7
					if v := n.Get(float64(x), float64(y), float64(z)); v > most || v < -most {
						t.Fatalf("seed %d, %v, first octave %d: %v is outside -%v..%v", seed, mods, base, v, most, most)
					}
				}
			}
		}
	}
}

// TestBlendedStaysBelowMost asks a Blended at 20,000 places for every seed, as above_test.go makes them, and checks that no value is
// farther from zero than Most.
func TestBlendedStaysBelowMost(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for seed := range int64(8) {
		b := NewBlended(random.NewXoroshiro(seed), BlendedParams{XZScale: 0.25, YScale: 0.125, XZFactor: 80, YFactor: 160, Smear: 8})
		most := b.Most()
		for range 20_000 {
			x, y, z := r.Int32N(6e7)-3e7, r.Int32N(384)-64, r.Int32N(6e7)-3e7
			if v := b.Get(float64(x), float64(y), float64(z)); v > most || v < -most {
				t.Fatalf("seed %d, place %v %v %v: %v is outside -%v..%v", seed, x, y, z, v, most, most)
			}
		}
	}
}

// TestSimplexIsBounded asks a Simplex at 20,000 places for every seed: the value must stay in the range that a simplex noise can
// reach, and the noise must not keep anything between two asks.
func TestSimplexIsBounded(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for seed := range int64(8) {
		s := NewSimplex(random.NewXoroshiro(seed))
		places := make([][2]float64, 20_000)
		for i := range places {
			places[i] = [2]float64{float64(r.Int32N(200_000) - 100_000), float64(r.Int32N(200_000) - 100_000)}
		}
		were := make([]float64, len(places))
		for i, p := range places {
			if v := s.Get(p[0], p[1]); v < -1.01 || v > 1.01 {
				t.Fatalf("seed %d, place %v: %v is outside -1.01..1.01", seed, p, v)
			}
			were[i] = s.Get(p[0], p[1])
		}
		for i := range 100 {
			if v := s.Get(places[i][0], places[i][1]); v != were[i] {
				t.Fatalf("seed %d, place %v: asking it again gives %v instead of %v", seed, places[i], v, were[i])
			}
		}
	}
}
