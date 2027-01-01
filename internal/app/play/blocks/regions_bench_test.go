package blocks

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// Run just the registered system, including grouping, barriers and commit.
// This also works against a revision in which the system is entirely serial.
type testSystems map[string]tick.Serial

func (r testSystems) AddSerial(s tick.Serial)               { r[s.Name()] = s }
func (r testSystems) AddCommit(_ tick.Stage, s tick.Serial) { r.AddSerial(s) }
func (r testSystems) AddParallel(tick.Stage, tick.Parallel) {}

func (s *scene) phase(name string, workers int) func() {
	all := testSystems{}
	s.b.Install(all, workers)
	sys := all[name]
	t := &tick.Tick{}
	pool := work.NewPool(workers)
	s.t.Cleanup(pool.Close)
	a, _ := sys.(tick.Ahead)
	run := func(w, i int) { a.Ahead(t, w, i) }
	return func() {
		t.Number++
		if a != nil {
			if n := a.Items(t); n != 0 {
				pool.Do(n, workers, run)
			}
		}
		sys.Run(t)
	}
}

// Eight separated flat terraces. The water spreads over already flowing
// water, so each source searches for a drop again under the same conditions.
func BenchmarkRegionalTicks(b *testing.B) {
	for _, kind := range []string{"block ticks", "fluid ticks", "random ticks"} {
		for _, workers := range []int{1, 4} {
			b.Run(fmt.Sprintf("%s/%d", kind, workers), func(b *testing.B) {
				s := newScene(b)
				run := s.phase(kind, workers)
				var positions []pos
				var chosen picks
				w := s.l.world
				for i := range int32(8) {
					base := (i + 1) * 128
					for x := range int32(4) {
						for z := range int32(4) {
							if err := w.Add(w.Dim.NewColumn(geom.ChunkPos{X: base>>4 + x, Z: z})); err != nil {
								b.Fatal(err)
							}
						}
					}
					switch kind {
					case "block ticks":
						s.fill(p3(base, 1, 0), p3(base+63, 1, 63), "oak_leaves[distance=7]")
					case "fluid ticks":
						s.fill(p3(base, 0, 0), p3(base+63, 0, 63), "stone")
						s.fill(p3(base, 1, 0), p3(base+63, 1, 63), "water[level=1]")
					case "random ticks":
						s.fill(p3(base, 1, 0), p3(base+63, 1, 63), "farmland[moisture=7]")
						for x := int32(4); x < 64; x += 9 {
							for z := int32(4); z < 64; z += 9 {
								s.raw(p3(base+x, 1, z), "water")
							}
						}
					}
					for x := int32(8); x < 56; x += 3 {
						for z := int32(8); z < 56; z += 3 {
							p := p3(base+x, 1, z)
							positions = append(positions, p)
							if kind == "fluid ticks" {
								s.raw(p, "water")
							}
							here := len(chosen.list)
							chosen.list = append(chosen.list, pick{pickBlock, p, s.l.get(p)})
							if n := len(chosen.chunks); n > 0 && chosen.chunks[n-1].chunk == p.Chunk() {
								chosen.chunks[n-1].to++
							} else {
								chosen.chunks = append(chosen.chunks, picked{chunk: p.Chunk(), from: here, to: here + 1})
							}
						}
					}
				}
				fluid, leaves := s.b.table.Fluid(s.state("water")).Fluid, s.b.table.Block(s.state("oak_leaves"))
				b.ReportAllocs()
				for b.Loop() {
					w.Time++
					switch kind {
					case "block ticks":
						for _, p := range positions {
							w.BlockTicks.Schedule(p, leaves, 0, 0)
						}
					case "fluid ticks":
						for _, p := range positions {
							w.FluidTicks.Schedule(p, fluid, 0, 0)
						}
					case "random ticks":
						s.b.picks[0] = chosen
					}
					run()
				}
			})
		}
	}
}

// Include the cost of making a plan and dispatching workers, even for
// farms in which every hopper or furnace has gone to sleep.
func BenchmarkRegionalMachines(b *testing.B) {
	for _, kind := range []string{"furnace", "hopper", "hopper with cooldown"} {
		for _, workers := range []int{1, 4} {
			b.Run(fmt.Sprintf("%s/%d", kind, workers), func(b *testing.B) {
				s := newScene(b)
				run := s.phase("block entities", workers)
				name := kind
				if kind == "hopper with cooldown" {
					name, s.l.settings.HopperCheck = "hopper", 8
				}
				for i := range int32(4) {
					base := (i + 1) * 128
					for x := range int32(4) {
						for z := range int32(4) {
							if err := s.l.world.Add(s.l.Dim.NewColumn(geom.ChunkPos{X: base>>4 + x, Z: z})); err != nil {
								b.Fatal(err)
							}
						}
					}
					for x := int32(16); x < 48; x++ {
						for z := int32(16); z < 48; z++ {
							s.put(p3(base+x, 1, z), name)
						}
					}
				}
				for range 80 {
					s.l.world.Time++
					run()
				}
				if n := len(s.l.tickers); n != 4096 {
					b.Fatalf("got %d machines", n)
				}
				b.ReportAllocs()
				for b.Loop() {
					s.l.world.Time++
					run()
				}
			})
		}
	}
}
