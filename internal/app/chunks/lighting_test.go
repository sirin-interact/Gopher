package chunks

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestSaveSplitIsland(t *testing.T) {
	f := open(t, func(f *fixture) { f.generator = hills{} })
	f.Ticket(f.level(0), at(0, 0), 3, 2)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 3) })
	f.Relight(f.level(0), at(0, 0), 3)
	must(t, f.save())
	if len(f.Service.jobs) < 2 || f.interrupted() {
		t.Fatalf("expected several completed tasks, got %d", len(f.Service.jobs))
	}
	f.checkLight(3)
}

func TestInterruptedSplitIsland(t *testing.T) {
	f := open(t)
	f.Ticket(f.level(0), at(0, 0), 3, 2)
	f.until("loaded", func() bool { return f.allIn(at(0, 0), 3) })
	must(t, f.save())
	around(at(0, 0), 1, func(p geom.ChunkPos, _ int) {
		f.put(geom.BlockPos{X: p.X << 4, Y: 40, Z: p.Z << 4}, torch)
	})
	l := lighting{f.Service}
	if n := l.Items(nil); n != 2 {
		t.Fatalf("expected two strips, got %d jobs", n)
	}
	l.Run(nil, 0, 0) // the other strip never runs, so neither can publish
	must(t, f.save())
	around(at(0, 0), 3, func(p geom.ChunkPos, _ int) {
		outside := max(p.X, -p.X, p.Z, -p.Z) > 2
		if valid := f.disk.image("minecraft:overworld", p).LightValid; valid != outside {
			t.Errorf("after an interruption at %v: light valid %v", p, valid)
		}
	})
}

// BenchmarkLightIsland uses the tick pool on a contiguous 7x7 square.
// Measure a full relight and the addition and removal of lights at corners.
func BenchmarkLightIsland(b *testing.B) {
	for _, name := range []string{"relight", "corners"} {
		for _, workers := range []int{1, 3} {
			b.Run(fmt.Sprintf("%s/%d", name, workers), func(b *testing.B) {
				f := open(b, func(f *fixture) { f.generator = hills{} })
				f.Ticket(f.level(0), at(0, 0), 3, 2)
				f.until("loaded", func() bool { return f.allIn(at(0, 0), 3) })
				f.lights = f.lights[:workers]
				l := lighting{f.Service}
				run := func(worker, item int) { l.Run(nil, worker, item) }
				b.ReportAllocs()
				for n := 0; b.Loop(); n++ {
					if name == "relight" {
						f.Relight(f.level(0), at(0, 0), 3)
					} else {
						v := []registry.State{torch, air}[n&1]
						around(at(0, 0), 3, func(p geom.ChunkPos, _ int) {
							f.level(0).Blocks.Set(geom.BlockPos{X: p.X << 4, Y: 40, Z: p.Z << 4}, v)
						})
					}
					items := l.Items(nil)
					if workers == 1 {
						for i := range items {
							run(0, i)
						}
					} else {
						f.pool.Do(items, workers, run)
					}
					f.publish()
					f.arena.Reclaim()
				}
			})
		}
	}
}
