package world

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func BenchmarkTickDeadlines(b *testing.B) {
	w, _ := testWorld(b, 2)
	q := &w.BlockTicks
	for x := range int32(4096) {
		addColumn(b, w, x, 0)
		q.Schedule(geom.BlockPos{X: x * 16}, 1, 1000000, 0)
	}
	b.ReportAllocs()
	for b.Loop() {
		q.Run(100, always, nil)
	}
}

// A repeated short deadline among many future ticks in one chunk.
func BenchmarkTickBacklog(b *testing.B) {
	w, _ := testWorld(b, 24)
	addColumn(b, w, 0, 0)
	q := &w.BlockTicks
	for i := range int32(8192) {
		q.Schedule(geom.BlockPos{X: i & 15, Y: i >> 8, Z: i >> 4 & 15}, 1, i+1, 0)
	}
	b.ReportAllocs()
	for b.Loop() {
		q.Schedule(geom.BlockPos{Y: 100}, 1, 0, 0)
		q.Run(1, always, func(ScheduledTick) {})
	}
}
