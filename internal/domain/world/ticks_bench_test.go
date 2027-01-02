package world

import (
	"runtime"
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

// newLand gives a column so many ticks as new land has them, in a slice that has grown one by one.
func newLand(c *Column, n int32) {
	c.BlockTicks = nil
	for i := range n {
		c.BlockTicks = append(c.BlockTicks, ScheduledTick{Pos: geom.BlockPos{X: c.Pos.X<<4 | i&15, Y: i >> 8, Z: c.Pos.Z<<4 | i>>4&15}, Target: 1, At: 1, Seq: uint32(i)})
	}
}

// BenchmarkNewLandWaits is a server with 10,000 loaded chunks where nobody is near: what their ticks take of the memory, and how long it takes to add one of them.
func BenchmarkNewLandWaits(b *testing.B) {
	const chunks, ticks = 10000, 120
	alive := func() uint64 {
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return m.HeapAlloc
	}
	for b.Loop() {
		w, _ := testWorld(b, 1)
		cols := make([]*Column, chunks)
		for i := range cols {
			cols[i] = w.Dim.NewColumn(geom.ChunkPos{X: int32(i % 100), Z: int32(i / 100)})
		}
		b.StopTimer()
		empty := alive()
		for _, c := range cols {
			newLand(c, ticks)
		}
		b.StartTimer()
		for _, c := range cols {
			must(b, w.Add(c))
		}
		b.StopTimer()
		b.ReportMetric(float64(alive()-empty)/chunks, "bytes/chunk")
		runtime.KeepAlive(w)
		b.StartTimer()
	}
}

// BenchmarkNewLandRuns is somebody who comes near: all ticks of a chunk run at once, and each asks for the next one.
func BenchmarkNewLandRuns(b *testing.B) {
	w, _ := testWorld(b, 1)
	c := addColumn(b, w, 0, 0)
	q := &w.BlockTicks
	b.ReportAllocs()
	for b.Loop() {
		q.detach(c)
		newLand(c, 120)
		q.attach(c)
		for range 4 {
			w.Time++
			q.Run(1<<16, always, func(t ScheduledTick) { q.Schedule(t.Pos, t.Target, 1, 0) })
		}
	}
}
