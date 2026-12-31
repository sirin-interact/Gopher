package blocks

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestWaterFlowsSevenBlocks(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "water")
	s.run(5)
	s.expect(p3(1, 1, 0), "water[level=1]")
	s.expect(p3(2, 1, 0), "air")
	s.run(35)
	for x := int32(1); x <= 7; x++ {
		s.expect(p3(x, 1, 0), fmt.Sprintf("water[level=%d]", x))
	}
	s.expect(p3(4, 1, 3), "water[level=7]")
	s.expect(p3(4, 1, 4), "air")
	s.expect(p3(8, 1, 0), "air")
	s.put(p3(0, 1, 0), "air")
	s.run(100)
	for x := int32(0); x <= 7; x++ {
		s.expect(p3(x, 1, 0), "air")
	}
}

func TestLavaIsSlow(t *testing.T) {
	for dimension, want := range map[string]struct {
		delay int
		reach int32
	}{"overworld": {30, 3}, "the_nether": {10, 7}} {
		s := sceneOf(t, newScene(t).data, "minecraft:"+keyName(dimension))
		s.floor()
		s.put(p3(0, 1, 0), "lava")
		s.run(want.delay - 1)
		s.expect(p3(1, 1, 0), "air")
		s.run(1)
		s.expect(p3(1, 1, 0), "lava")
		s.run(want.delay * 10)
		if s.name(p3(want.reach, 1, 0)) != "lava" || s.name(p3(want.reach+1, 1, 0)) != "air" {
			t.Errorf("%s: lava reaches %s and %s", dimension, s.text(p3(want.reach, 1, 0)), s.text(p3(want.reach+1, 1, 0)))
		}
	}
}

func TestSourcesMultiply(t *testing.T) {
	s := newScene(t).floor()
	s.fill(p3(-1, 1, -1), p3(3, 1, 1), "stone")
	s.fill(p3(0, 1, 0), p3(2, 1, 0), "air")
	s.put(p3(0, 1, 0), "water")
	s.put(p3(2, 1, 0), "water")
	s.run(10)
	s.expect(p3(1, 1, 0), "water[level=0]")
	s.rules["minecraft:water_source_conversion"] = 0
	s.put(p3(1, 1, 0), "air")
	s.run(10)
	s.expect(p3(1, 1, 0), "water[level=1]")
}

func TestWaterFindsTheShortestWayDown(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(3, 0, 0), "air")
	s.put(p3(0, 1, 0), "water")
	s.run(60)
	s.expect(p3(1, 1, 0), "water[level=1]")
	s.expect(p3(-1, 1, 0), "air")
	s.expect(p3(0, 1, 1), "air")
	s.expect(p3(3, 0, 0), "water[level=8]")
}

func TestFluidsTurnToStone(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "lava")
	s.put(p3(1, 1, 0), "water")
	s.expect(p3(0, 1, 0), "obsidian")
	s.put(p3(10, 1, 0), "lava[level=2]")
	s.put(p3(11, 1, 0), "water")
	s.expect(p3(10, 1, 0), "cobblestone")
	// Lava that falls into water becomes stone.
	s.fill(p3(-10, 1, -1), p3(-8, 1, 1), "stone")
	s.raw(p3(-9, 1, 0), "water")
	s.put(p3(-9, 3, 0), "lava")
	s.run(200)
	s.expect(p3(-9, 1, 0), "stone")
}

func TestWaterloggedBlocksLeak(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "oak_slab[type=bottom,waterlogged=true]")
	s.run(10)
	s.expect(p3(0, 1, 0), "oak_slab[waterlogged=true]")
	s.expect(p3(1, 1, 0), "water[level=1]")
	s.put(p3(5, 1, 5), "oak_slab[type=bottom]")
	s.put(p3(6, 1, 5), "water")
	s.run(5)
	s.expect(p3(5, 1, 5), "oak_slab[waterlogged=false]")
}

func TestWaterWashesPlantsAway(t *testing.T) {
	s := newScene(t)
	s.fill(p3(-8, 0, -8), p3(8, 0, 8), "grass_block")
	s.put(p3(1, 1, 0), "poppy")
	s.put(p3(0, 1, 1), "stone")
	s.put(p3(0, 1, 0), "water")
	s.run(5)
	s.expect(p3(1, 1, 0), "water")
	s.expect(p3(0, 1, 1), "stone")
	if s.crowd.dropped["poppy"] != 1 {
		t.Errorf("dropped %v", s.crowd.dropped)
	}
}

func TestSponge(t *testing.T) {
	s := newScene(t).floor()
	s.fill(p3(-4, 1, -4), p3(4, 4, 4), "water")
	s.put(p3(0, 2, 0), "sponge")
	s.expect(p3(0, 2, 0), "wet_sponge")
	left := 0
	for x := int32(-4); x <= 4; x++ {
		for y := int32(1); y <= 4; y++ {
			for z := int32(-4); z <= 4; z++ {
				if s.b.table.Liquid(s.l.get(p3(x, y, z))) == block.Water {
					left++
				}
			}
		}
	}
	if soaked := 9*9*4 - 1 - left; soaked != 65 {
		t.Errorf("%d blocks were soaked up, want 65", soaked)
	}
}

func TestBubbles(t *testing.T) {
	s := newScene(t).floor()
	s.fill(p3(0, 1, 0), p3(0, 6, 0), "water")
	s.put(p3(0, 0, 0), "soul_sand")
	s.run(21)
	for y := int32(1); y <= 6; y++ {
		s.expect(p3(0, y, 0), "bubble_column[drag=false]")
	}
	s.put(p3(0, 0, 0), "magma_block")
	s.run(30)
	s.expect(p3(0, 6, 0), "bubble_column[drag=true]")
	s.put(p3(0, 0, 0), "stone")
	s.run(10)
	s.expect(p3(0, 1, 0), "water[level=0]")
	s.expect(p3(0, 6, 0), "water[level=0]")
}

// A stream carries on around a corner and over an edge, the same every time.
func TestStreamIsStable(t *testing.T) {
	s := newScene(t).floor()
	s.fill(p3(-2, 1, -2), p3(12, 4, 2), "stone")
	s.fill(p3(0, 4, 0), p3(5, 4, 0), "air")
	s.fill(p3(6, 2, 0), p3(11, 4, 0), "air")
	s.put(p3(0, 4, 0), "water")
	s.run(200)
	s.expect(p3(5, 4, 0), "water[level=5]")
	s.expect(p3(6, 4, 0), "water[level=6]")
	s.expect(p3(6, 3, 0), "water[level=8]")
	s.expect(p3(6, 2, 0), "water[level=8]")
	s.expect(p3(7, 2, 0), "water[level=1]")
	s.expect(p3(11, 2, 0), "water[level=5]")
	if waiting := len(s.l.world.Column(p3(0, 0, 0).Chunk()).FluidTicks); waiting != 0 {
		t.Errorf("%d fluid ticks wait in still water", waiting)
	}
}

func TestSourcesFillWhatStandsBetween(t *testing.T) {
	s := newScene(t).floor()
	s.fill(p3(-1, 1, -1), p3(3, 1, 1), "stone")
	s.fill(p3(0, 1, 0), p3(2, 1, 0), "air")
	s.put(p3(1, 1, 0), "oak_slab")
	s.put(p3(0, 1, 0), "water")
	s.run(20)
	s.expect(p3(1, 1, 0), "oak_slab[waterlogged=false]")
	s.put(p3(2, 1, 0), "water")
	s.run(20)
	s.expect(p3(1, 1, 0), "oak_slab[waterlogged=true]")
}

// TestFinish: the generator puts springs into walls and fences beside each other, and leaves the rest to the game.
func TestFinish(t *testing.T) {
	s := newScene(t).floor()
	s.fill(p3(-1, 1, -1), p3(-1, 3, 1), "stone")
	s.raw(p3(-1, 2, 0), "water")
	s.raw(p3(5, 1, 5), "oak_fence")
	s.raw(p3(6, 1, 5), "oak_fence")
	s.raw(p3(8, 5, 8), "torch")
	s.run(20)
	s.expect(p3(0, 1, 0), "air")
	s.b.Finish(s.l.Level, []pos{p3(-1, 2, 0), p3(5, 1, 5), p3(6, 1, 5), p3(8, 5, 8)})
	s.run(20)
	s.expect(p3(-1, 2, 0), "water[level=0]")
	s.expect(p3(0, 1, 0), "water")
	s.expect(p3(5, 1, 5), "oak_fence[east=true,west=false]")
	s.expect(p3(6, 1, 5), "oak_fence[east=false,west=true]")
	s.expect(p3(8, 5, 8), "air")
	if len(s.crowd.dropped) != 0 {
		t.Errorf("dropped %v", s.crowd.dropped)
	}
}

// everyWay finds the sides of ways as fluids did before they looked at each place once: by trying every way that does not
// turn back.
func (l *level) everyWay(p pos, s state, n *nature) (ways uint8) {
	best := noHole
	for i, side := range block.Sides {
		at := block.Next(p, side)
		beside := l.get(at)
		if !l.loaded(at) || !l.runs(s, beside, side, n.liquid) && !l.soaks(s, at, beside, side, n) {
			continue
		}
		distance := 0
		if !l.isHole(beside, l.get(block.Next(at, geom.Down)), n.liquid) {
			distance = l.everySlope(at, beside, 1, block.Opposite(side), n)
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

func (l *level) everySlope(at pos, s state, steps int, back face, n *nature) int {
	best := noHole
	for _, side := range block.Sides {
		if side == back {
			continue
		}
		next := block.Next(at, side)
		beside := l.get(next)
		if !l.loaded(next) || !l.runs(s, beside, side, n.liquid) {
			continue
		}
		if l.isHole(beside, l.get(block.Next(next, geom.Down)), n.liquid) {
			return steps
		}
		if steps < n.search {
			best = min(best, l.everySlope(next, beside, steps+1, block.Opposite(side), n))
		}
	}
	return best
}

// Fluids look at each place around them once, and still take the sides that trying every way finds.
func TestFluidsFindTheNearestHoles(t *testing.T) {
	s := newScene(t)
	r := rand.New(rand.NewPCG(1, 2))
	walls := []string{"air", "air", "air", "air", "stone", "stone", "oak_slab[type=bottom]", "oak_slab[type=top]", "oak_fence", "ladder",
		"water", "water[level=3]", "water[level=7]", "lava", "lava[level=4]", "oak_slab[type=bottom,waterlogged=true]", "oak_trapdoor[half=top]"}
	floors := []string{"stone", "stone", "stone", "stone", "stone", "stone", "air", "water", "water[level=2]", "lava", "oak_slab[type=top]", "oak_fence"}
	fluids := []string{"water", "water[level=1]", "water[level=4]", "water[level=7]", "water[level=8]", "lava", "lava[level=2]", "lava[level=6]"}
	const edge = size*16 - 1 // beyond it nothing is loaded
	found := map[uint8]int{}
	for round := range 3000 {
		at := p3(0, 1, 0)
		switch round % 8 {
		case 0:
			at = p3(edge-r.Int32N(3), 1, r.Int32N(5))
		case 1:
			at = p3(r.Int32N(5), 1, -edge-1+r.Int32N(3))
		}
		rare := 1 + r.IntN(4) // how seldom something else than air and stone is there
		for dx := int32(-7); dx <= 7; dx++ {
			for dz := int32(-7); dz <= 7; dz++ {
				wall, floor := walls[r.IntN(6)], floors[r.IntN(6)]
				if r.IntN(rare) == 0 {
					wall = walls[r.IntN(len(walls))]
				}
				if r.IntN(rare+2) == 0 {
					floor = floors[r.IntN(len(floors))]
				}
				s.raw(p3(at.X+dx, 1, at.Z+dz), wall)
				s.raw(p3(at.X+dx, 0, at.Z+dz), floor)
			}
		}
		name := fluids[r.IntN(len(fluids))]
		fluid := s.state(name)
		s.raw(at, name)
		for _, n := range []nature{s.l.nature(block.Water), {block.Lava, 30, 2, 2, true}, {block.Lava, 10, 1, 4, false}} {
			if n.liquid != s.b.table.Liquid(fluid) {
				continue
			}
			got, want := s.l.ways(at, fluid, &n), s.l.everyWay(at, fluid, &n)
			if got != want {
				t.Fatalf("round %d: a fluid that looks %d blocks far flows to the sides %04b, want %04b", round, n.search, got, want)
			}
			if len(s.l.flow.marked) != 0 || s.l.flow.spots != [searchSize * searchSize]spot{} {
				t.Fatalf("round %d: the search keeps what it knew", round)
			}
			found[got]++
		}
	}
	if len(found) < 12 {
		t.Errorf("the scenes led to %d kinds of ways only: %v", len(found), found)
	}
}

// BenchmarkFluidWays is water on an even floor that looks for a hole where there is none, which is what most of it does.
func BenchmarkFluidWays(b *testing.B) {
	s := newScene(b).floor()
	at, water := p3(0, 1, 0), s.state("water[level=1]")
	s.raw(at, "water[level=1]")
	n := s.l.nature(block.Water)
	for name, ways := range map[string]func(pos, state, *nature) uint8{"each place once": s.l.ways, "every way": s.l.everyWay} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				if ways(at, water, &n) != 0b1111 {
					b.Fatal("it does not flow to all sides")
				}
			}
		})
	}
}
