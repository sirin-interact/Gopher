package client

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// After a step to the east the last four of the 13 new chunks can come
// in a separate batch. None is inside a circle of radius six.
func TestFinalStatsWaitForOuterBatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := new(Bot)
		b.resetPlay()
		b.spawned, b.windows.known, b.centered = true, true, true
		b.view, b.options.View = 6, 10
		b.body.pos = geom.Vec3{X: 16.5, Z: -0.5}
		b.center = geom.ChunkPos{X: 1, Z: -1}
		pos := func(x, z int32) geom.ChunkPos { return geom.ChunkPos{X: b.center.X + x, Z: b.center.Z + z} }
		b.world.columns = make(map[geom.ChunkPos]*column)
		for z := int32(-6); z <= 6; z++ {
			width := [...]int32{6, 6, 6, 6, 6, 5, 4}[abs(z)]
			for x := -width; x <= width; x++ {
				b.world.columns[pos(x, z)] = &column{}
			}
		}
		last := []geom.ChunkPos{pos(4, -6), pos(6, -4), pos(6, 4), pos(4, 6)}
		for _, p := range last {
			delete(b.world.columns, p)
		}
		b.stats.Chunks = int64(len(b.world.columns))
		if err := b.Settle(t.Context()); err != nil {
			t.Fatal(err)
		}
		done := make(chan Stats, 1)
		go func() {
			stats, err := b.FinalStats(t.Context())
			if err != nil {
				t.Error(err)
			}
			done <- stats
		}()
		waiting := func() {
			t.Helper()
			synctest.Wait()
			select {
			case stats := <-done:
				t.Fatalf("reported %d chunks before the last batch ended", stats.Chunks)
			default:
			}
		}
		waiting()
		b.mu.Lock()
		b.batch = len(last)
		for _, p := range last {
			b.world.columns[p] = &column{}
			b.stats.Chunks++
		}
		b.wake()
		b.mu.Unlock()
		waiting()
		b.mu.Lock()
		b.batch = -1
		b.wake()
		b.stats.Packets++ // A later packet is not part of the snapshot.
		b.mu.Unlock()
		if stats := <-done; stats.Chunks != 157 || stats.Packets != 0 {
			t.Fatalf("wrong snapshot at batch end: %+v", stats)
		}
	})
}

func TestFinalStatsUsesSmallerClientView(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := new(Bot)
		b.resetPlay()
		b.spawned, b.windows.known, b.centered = true, true, true
		b.view, b.options.View = 10, 5
		b.world.columns = make(map[geom.ChunkPos]*column)
		for x := int32(-5); x <= 5; x++ {
			for z := int32(-5); z <= 5; z++ {
				b.world.columns[geom.ChunkPos{X: x, Z: z}] = &column{}
			}
		}
		// At radius five the boundary excludes (4,5) but includes (3,5).
		delete(b.world.columns, geom.ChunkPos{X: 4, Z: 5})
		b.stats.Chunks = int64(len(b.world.columns))
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if _, err := b.FinalStats(ctx); err != nil {
			t.Fatal(err)
		}
		delete(b.world.columns, geom.ChunkPos{X: 3, Z: 5})
		if stats, err := b.FinalStats(ctx); !errors.Is(err, context.DeadlineExceeded) || stats.Chunks != b.stats.Chunks {
			t.Fatalf("missing outer chunk: stats %+v, error %v", stats, err)
		}
	})
}
