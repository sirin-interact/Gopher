package building

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// BenchmarkPress puts down the same files as BenchmarkLay, prepared.
func BenchmarkPress(b *testing.B) {
	p, l := layTemplates(b)
	a := flatArea(p.book.Facts, 200)
	markers, err := p.Book.Named("structure_block")
	if err != nil {
		b.Fatal(err)
	}
	for _, t := range l {
		s := p.sheet(t, markers)
		b.Run(t.id, func(b *testing.B) {
			j := &job{p: p, a: a, r: random.NewXoroshiro(3), box: Box{0, -63, 0, 15, 319, 15}}
			b.ReportAllocs()
			for b.Loop() {
				j.press(s, posture{}, geom.BlockPos{}, 1, nil, nil)
				a.Chunks[4].Loose, a.Chunks[4].Ticks, a.Chunks[4].Tiles = a.Chunks[4].Loose[:0], a.Chunks[4].Ticks[:0], a.Chunks[4].Tiles[:0]
			}
		})
	}
}
