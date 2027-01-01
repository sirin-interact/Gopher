package climate

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// BenchmarkSpread measures Spread over a whole chunk, where the cells hold 1, 3 and 60000 kinds of biomes.
func BenchmarkSpread(b *testing.B) {
	const bottom, height = -64, 384
	for _, tc := range []struct {
		name  string
		kinds int
		seed  int64
		at    [2]int32
	}{
		// one: nearly the same biome everywhere; few: three kinds, a third of the cells by chance; many: every cell of its own
		{"one", 1, 99, [2]int32{-7, 12}},
		{"few", 3, 1, [2]int32{0, 0}},
		{"many", 60000, 1, [2]int32{0, 0}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			r := rand.New(rand.NewPCG(uint64(tc.seed), 2))
			cells, out := make([]uint16, Size(height)), make([]uint16, height<<8)
			for i := range cells {
				if r.IntN(3) == 0 || tc.kinds > 2 {
					cells[i] = uint16(r.IntN(tc.kinds))
				}
			}
			o := NewZoomer(99)
			o.Spread(tc.at[0], tc.at[1], bottom, height, cells, out)
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				o.Spread(tc.at[0], tc.at[1], bottom, height, cells, out)
			}
		})
	}
}

// climateAt is the value of one of the six climates at a place of a chunk: five numbers that change slowly
// with x and z, and the depth, which falls evenly with the height.
func climateAt(k int, x, y, z int32, tall int) float32 {
	a, b := float64(x)*0.37+float64(z)*0.11, float64(z)*0.41-float64(x)*0.09
	switch k {
	case 0:
		return float32(math.Sin(a/9) * 0.8) // temperature
	case 1:
		return float32(math.Sin(b/7) * 0.8) // vegetation
	case 2:
		return float32(math.Sin(a/13+b/17) * 1.2) // continents
	case 3:
		return float32(math.Sin(b/11) * 1.2) // erosion
	case 5:
		return float32(math.Sin(a/5+b/23) * 0.9) // ridges
	}
	return float32(-0.3 - 0.002*float64(y)) // depth, which falls evenly with the height
}

// BenchmarkColumns measures columns for a tree of 2000 random climates and the climates of one chunk.
func BenchmarkColumns(b *testing.B) {
	r := rand.New(rand.NewPCG(3, 4))
	points := make([]Point, 2000)
	for i := range points {
		for d := range 7 {
			lo, hi := int64(r.IntN(40)-20)*1000, int64(r.IntN(40)-20)*1000
			if d == 6 {
				lo = int64(r.IntN(40)) * 1000
			}
			points[i].Min[d], points[i].Max[d] = min(lo, hi), max(lo, hi)
		}
	}
	t := NewTree(points)
	s := &search{part: make([]int64, len(t.nodes)), column: make([]uint32, len(t.nodes))}

	const bottom, height = -64, 384
	tall := height >> 2
	v := noise.Volume{X: -8, Y: bottom, Z: -8, SX: wide, SY: int32(tall), SZ: wide, DX: 4, DY: 4, DZ: 4}
	var values [6][]float32
	for i := range values {
		values[i] = make([]float32, v.Len())
	}
	for y := range tall {
		for x := range wide {
			for z := range wide {
				at := v.Index(int32(x), int32(y), int32(z))
				for k := range values {
					values[k][at] = climateAt(k, int32(x), int32(y), int32(z), tall)
				}
			}
		}
	}

	s.columns(t, &values, &v) // the memory of the search is taken here, once

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		s.columns(t, &values, &v)
	}
}
