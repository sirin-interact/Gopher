package blocks

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// Each source searches for a hole on a flat floor. The water beside
// it already flows, so repeating the tick needs no reset of the world.
func stillPonds(s *scene, layers int) []pos {
	w := s.l.world
	stone, water, running := s.state("stone"), s.state("water"), s.state("water[level=1]")
	var sources []pos
	for c := range w.All() {
		for layer := range int32(layers) {
			p := p3(c.Pos.X*16+8, 1+layer*3, c.Pos.Z*16+8)
			for x := int32(-5); x <= 5; x++ {
				for z := int32(-5); z <= 5; z++ {
					w.Set(block.Add(p, x, -1, z), stone)
				}
			}
			w.Set(p, water)
			for _, side := range block.Sides {
				w.Set(block.Next(p, side), running)
			}
			sources = append(sources, p)
		}
	}
	return sources
}

func BenchmarkRegionTicks(b *testing.B) {
	for _, name := range []string{"fluid", "farmland", "irrigate", "leaves", "beacons"} {
		for _, workers := range []int{1, 4, 8} {
			b.Run(fmt.Sprintf("%s/workers=%d", name, workers), func(b *testing.B) {
				s := newScene(b)
				w := s.l.world
				pool := work.NewPool(workers)
				defer pool.Close()
				s.b.survey.flows = make([]flow, workers)
				var sys surveyed
				var start func()
				switch name {
				case "fluid":
					sys = surveyed{system{name, s.b.runFluidTicks}, s.b, perLevel((*level).surveyFluids)}
					all := stillPonds(s, 4)
					target := s.b.table.Fluid(s.state("water")).Fluid
					start = func() {
						for _, p := range all {
							w.FluidTicks.Schedule(p, target, 0, 0)
						}
					}
				case "farmland", "irrigate":
					sys = surveyed{system{name, s.b.runRandomTicks}, s.b, (*Blocks).surveyPlants}
					soil, water := s.state("farmland[moisture=7]"), s.state("water")
					if name == "irrigate" {
						soil = s.state("farmland[moisture=0]")
					}
					var all picks
					for c := range w.All() {
						from := len(all.list)
						for y := range int32(8) {
							p := p3(c.Pos.X*16+8, y*3, c.Pos.Z*16+8)
							w.Set(p, soil)
							w.Set(block.Add(p, 4, 1, 4), water)
							all.list = append(all.list, pick{pickBlock, p, soil})
						}
						all.chunks = append(all.chunks, picked{0, c.Pos, 0, from, len(all.list)})
					}
					start = func() {
						if name == "irrigate" {
							// Each pick changes the soil, invalidating later
							// searches in the same column.
							for _, p := range all.list {
								w.Set(p.at, soil)
							}
						}
						s.b.picks[0] = all
					}
				case "leaves":
					sys = surveyed{system{name, s.b.runBlockTicks}, s.b, perLevel((*level).surveyBlocks)}
					leaf := s.state("oak_leaves[distance=7]")
					id := s.b.table.Block(leaf)
					var all []pos
					for c := range w.All() {
						for y := range int32(16) {
							p := p3(c.Pos.X*16+8, y*3, c.Pos.Z*16+8)
							w.Set(p, leaf)
							all = append(all, p)
						}
					}
					start = func() {
						for _, p := range all {
							w.BlockTicks.Schedule(p, id, 0, 0)
						}
					}
				case "beacons":
					sys = surveyed{system{name, s.b.runBlockEntities}, s.b, perLevel((*level).surveyEntities)}
					for c := range w.All() {
						p := p3(c.Pos.X*16+8, 5, c.Pos.Z*16+8)
						for y := int32(1); y <= beaconLayers; y++ {
							s.fill(block.Add(p, -y, -y, -y), block.Add(p, y, -y, y), "iron_block")
						}
						s.put(p, "beacon")
					}
					start = func() {
						w.Time += beaconEvery
						s.news.sounds, s.news.except = s.news.sounds[:0], s.news.except[:0]
					}
				}
				step := &tick.Tick{}
				do := func(w, i int) { sys.Ahead(step, w, i) }
				start()
				n := sys.Items(step)
				if workers > 1 && n < 2 {
					b.Fatal("no independent work")
				}
				pool.Do(n, workers, do)
				sys.Run(step)
				b.ReportAllocs()
				for b.Loop() {
					start()
					pool.Do(sys.Items(step), workers, do)
					sys.Run(step)
				}
			})
		}
	}
}
