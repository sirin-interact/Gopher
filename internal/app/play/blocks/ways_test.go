package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// waysPlainly tries every way to a hole one after the other, however often they meet.
func (l *level) waysPlainly(p pos, s state, n *nature) (ways uint8) {
	best := 1000
	for i, side := range flowSides {
		at := block.Next(p, side)
		beside := l.get(at)
		if !l.loaded(at) || !l.runsPlainly(s, beside, side, n.liquid) && !l.soaks(s, at, beside, side, n) {
			continue
		}
		distance := 0
		if !l.isHole(beside, l.get(block.Next(at, geom.Down)), n.liquid) {
			distance = l.slopePlainly(at, beside, 1, block.Opposite(side), n)
		}
		if distance < best {
			best, ways = distance, 0
		}
		if distance == best {
			ways |= 1 << i
		}
	}
	return ways
}

func (l *level) runsPlainly(from, to state, side face, kind block.Liquid) bool {
	t := l.b.table
	return !(t.Liquid(to) == kind && t.Fluid(to).Source) && l.admitsRunning(to, kind) && l.passes(from, to, side)
}

func (l *level) slopePlainly(at pos, s state, steps int, back face, n *nature) int {
	best := 1000
	for _, side := range flowSides {
		next := block.Next(at, side)
		beside := l.get(next)
		if side == back || !l.loaded(next) || !l.runsPlainly(s, beside, side, n.liquid) {
			continue
		}
		if l.isHole(beside, l.get(block.Next(next, geom.Down)), n.liquid) {
			return steps
		}
		if steps < int(n.search) {
			best = min(best, l.slopePlainly(next, beside, steps+1, block.Opposite(side), n))
		}
	}
	return best
}

func TestFlowAcrossAFlatFloor(t *testing.T) {
	s := newScene(t).floor()
	l := s.l
	p := p3(15, 1, -2) // the search crosses two chunk boundaries
	water, n := s.state("water"), l.nature(block.Water)
	s.raw(p, "water")
	for _, side := range block.Sides {
		s.raw(block.Next(p, side), "water[level=1]")
	}
	var f flow
	if r := f.route(l, p, water, &n); r != (route{}) || f.search != 0 {
		t.Fatal("searched for a route without a dry side")
	}
	s.raw(block.Next(p, geom.East), "air")
	if r := f.route(l, p, water, &n); r.ways != 15 {
		t.Fatalf("the four ways across the floor should tie, got %04b", r.ways)
	}
	// A hole at maximum reach breaks the tie. Two directions lead to
	// it, one through running water, one through the empty cell.
	s.raw(block.Add(p, 3, -1, 2), "air")
	want := l.waysPlainly(p, water, &n)
	if r := f.route(l, p, water, &n); r.ways != want || want == 15 || want == 0 {
		t.Fatalf("got %04b, want %04b", r.ways, want)
	}
}

func TestSingleDrainPaths(t *testing.T) {
	s := newScene(t).floor()
	p := p3(-1, 1, 15)
	stone, w := s.state("stone"), s.l.world
	for _, kind := range []block.Liquid{block.Water, block.Lava} {
		n := s.l.nature(kind)
		fluid := s.l.source(kind)
		w.Set(p, fluid)
		// Give every candidate the only drain. Obstacles can block the
		// straight path and change which first steps tie.
		reach := int32(n.search) + 1
		for x := -reach; x <= reach; x++ {
			width := reach - max(x, -x)
			for z := -width; z <= width; z++ {
				gap := block.Add(p, x, -1, z)
				w.Set(gap, block.Air)
				check := func() {
					got, want := s.l.ways(p, fluid, &n), s.l.waysPlainly(p, fluid, &n)
					if got != want {
						t.Fatalf("fluid %d with drain at %v took %04b, want %04b", kind, gap, got, want)
					}
				}
				check()
				for _, side := range block.Sides {
					wall := block.Far(p, side, 2)
					w.Set(wall, stone)
					check()
					w.Set(wall, block.Air)
				}
				w.Set(gap, stone)
			}
		}
	}
}

func TestFluidsFindTheSameWays(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		var found [16]int
		middle := 0
		for seed := range uint64(12) {
			s, r := sceneOf(t, d, "minecraft:overworld"), dice(seed)
			var pool []state
			for _, text := range []string{
				"water[level=0]", "water[level=3]", "water[level=8]", "lava[level=0]", "lava[level=4]", "oak_stairs[facing=east]", "oak_stairs[facing=south,waterlogged=true]", "oak_slab[type=bottom]",
				"oak_door[half=lower,facing=north]", "oak_fence", "glass_pane[east=true,west=true]", "short_grass", "stone", "oak_trapdoor[open=true]", "snow[layers=4]",
			} {
				pool = append(pool, s.state(text))
			}
			// Some places have few obstacles and some many, and holes are rare in some.
			full, deep := r.IntN(60), 1+r.IntN(40)
			for x := int32(-32); x < 32; x++ {
				for z := int32(-32); z < 32; z++ {
					here, under := state(block.Air), s.state("stone")
					if r.IntN(100) < full {
						here = pool[r.IntN(len(pool))]
					}
					if r.IntN(100) < deep {
						under = []state{block.Air, pool[r.IntN(len(pool))]}[r.IntN(2)]
					}
					s.l.world.Set(p3(x, 1, z), here)
					s.l.world.Set(p3(x, 0, z), under)
				}
			}
			for range 4000 {
				p := p3(r.Int32N(68)-34, 1, r.Int32N(68)-34)
				kind := []block.Liquid{block.Water, block.Lava}[r.IntN(2)]
				n := s.l.nature(kind)
				if r.IntN(3) == 0 {
					n.search = 4 // as in the Nether
				}
				here := s.l.flowing(kind, 1+r.IntN(8), r.IntN(4) == 0)
				if s.l.loaded(p) && r.IntN(2) == 0 {
					s.l.world.Set(p, here)
				}
				if s.l.isHole(s.l.get(p), s.l.get(block.Next(p, geom.Down)), kind) {
					middle++
				}
				got, want := s.l.ways(p, here, &n), s.l.waysPlainly(p, here, &n)
				if got != want {
					t.Fatalf("seed %d: from %v fluid %d takes the ways %04b, want %04b", seed, p, kind, got, want)
				}
				found[got]++
			}
		}
		for ways, times := range found {
			if times < 20 {
				t.Errorf("the ways %04b came %d times", ways, times)
			}
		}
		if middle < 1000 {
			t.Errorf("only %d started over a hole", middle)
		}
	})
}

// A pool of water that has come to rest looks around once more, far from any hole.
func BenchmarkWaterOnFlatGround(b *testing.B) {
	s := newScene(b).floor()
	s.put(p3(0, 1, 0), "water")
	s.run(100)
	var pool []pos
	for x := int32(-7); x <= 7; x++ {
		for z := int32(-7); z <= 7; z++ {
			if p := p3(x, 1, z); s.name(p) == "water" {
				pool = append(pool, p)
			}
		}
	}
	for b.Loop() {
		for _, p := range pool {
			s.l.spreadFluid(p, s.l.get(p))
		}
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*len(pool)), "ns/block")
}
