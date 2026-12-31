package climate

import (
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// The noises are made on first use. Once made they are read only, so the
// functions below are safe for many goroutines.
var (
	heat   = sync.OnceValue(func() *noise.Simplex { return noise.NewSimplex(random.NewLegacy(1234)) })
	info   = sync.OnceValue(func() *noise.Simplex { return noise.NewSimplex(random.NewLegacy(2345)) })
	frozen = sync.OnceValue(func() [3]*noise.Simplex {
		r := random.NewLegacy(3456)
		var out [3]*noise.Simplex
		for k := range out {
			out[k] = noise.NewSimplex(r)
		}
		return out
	})
)

// octave holds 2^-k and weights holds 2^k, for the three octaves.
var (
	octave  = [3]float64{1, 0.5, 0.25}
	weights = [3]float64{1, 2, 4}
)

// frozenAt is the noise that leaves warmer spots in the frozen oceans.
func frozenAt(x, y float64) float32 {
	ns := frozen()
	sum := float32(0)
	for k := 0; k < 3; k++ {
		w := float32(weights[k] / 7)
		f := octave[k]
		sum += float32(w * float32(ns[k].Get(x*f, y*f)))
	}
	return sum
}

// Info returns a noise that all biomes share. Features use it for how much grows at a place.
func Info(x, z float64) float32 { return float32(info().Get(x, z)) }

// Warmth is the temperature of a place: the base of its biome, the frozen
// ground of the cold ones and the height above the sea.
func Warmth(base float32, freezes bool, x, y, z, sea int32) float32 {
	t := base

	if freezes { // the biome has temperature modifier "frozen"
		if float64(frozenAt(float64(x)*0.05, float64(z)*0.05))*7+float64(Info(float64(x)*0.2, float64(z)*0.2)) < 0.3 &&
			float64(Info(float64(x)*0.09, float64(z)*0.09)) < 0.8 {
			t = 0.2
		}
	}

	if y > sea+17 {
		n := float32(float32(heat().Get(float64(x)/8, float64(z)/8)) * 8)
		t -= float32((n+float32(y)-float32(sea+17))*0.05) / 40
	}
	return t
}

// Snows says whether it snows at a temperature.
func Snows(t float32) bool { return t < 0.15 }

// Melts says whether snow melts at a temperature.
func Melts(t float32) bool { return t > 0.1 }
