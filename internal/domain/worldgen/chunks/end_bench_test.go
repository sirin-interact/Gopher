package chunks_test

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
)

// BenchmarkEndIslands measures the ground of the end, far from the middle and near it.
func BenchmarkEndIslands(b *testing.B) {
	for _, at := range []struct {
		name string
		x, z int32
	}{
		{"far", 1140, -1290},
		{"near", 0, 0},
	} {
		b.Run(at.name, func(b *testing.B) {
			o := options(b, "end", "bare")
			o.Seed = 21
			g, err := chunks.New(o)
			if err != nil {
				b.Fatal(err)
			}
			m, err := g.NewMaker()
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			for b.Loop() {
				m.Ground(at.x, at.z)
			}
		})
	}
}
