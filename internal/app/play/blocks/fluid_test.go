package blocks

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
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

// TestWaterDriesUpInTheOrderOfTheGame follows what an official server showed after the source had gone, between two stones. Which place changes first
// depends on the order in which water has flowed to the sides.
func TestWaterDriesUpInTheOrderOfTheGame(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(1, 1, 0), "stone")
	s.put(p3(0, 1, 2), "stone")
	s.put(p3(0, 1, 0), "water")
	s.run(13)
	s.put(p3(0, 1, 0), "air")
	now := map[[2]int32]string{}
	for after, changes := range [...]map[[2]int32]string{
		2:  {{-2, 0}: "water[level=4]", {-1, 0}: "water[level=3]", {0, -1}: "water[level=3]", {0, 1}: "water[level=3]", {1, -1}: "water[level=4]", {1, 1}: "water[level=4]"},
		7:  {{-1, -1}: "water[level=4]", {-1, 1}: "water[level=4]", {0, -2}: "water[level=4]"},
		12: {{-2, 0}: "water[level=6]", {-1, 0}: "water[level=5]", {-1, 1}: "water[level=6]", {0, -1}: "water[level=5]", {0, 1}: "water[level=5]", {1, -1}: "water[level=6]"},
		17: {{-1, -1}: "water[level=6]", {-1, 0}: "water[level=7]", {0, -2}: "water[level=6]", {1, 1}: "water[level=6]"},
		22: {{-2, 0}: "air", {-1, -1}: "air", {-1, 1}: "air", {0, -1}: "water[level=7]", {0, 1}: "water[level=7]", {1, -1}: "air"},
		27: {{-1, 0}: "air", {0, -2}: "air", {1, 1}: "air"},
		32: {{0, -1}: "air", {0, 1}: "air"},
		33: nil,
	} {
		for at, text := range changes {
			now[at] = text
		}
		for at, text := range now {
			if got := s.text(p3(at[0], 1, at[1])); got != text {
				t.Errorf("after %d ticks there is %s at %v, not %s", after, got, at, text)
			}
		}
		s.run(1)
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
	x := &soaking{}
	s.b.env.Listener = x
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
	if soaked := 9*9*4 - 1 - left; soaked != 74 {
		t.Errorf("%d blocks were soaked up, want 74", soaked)
	}
	if !slices.Equal(x.n, []int{64, 64}) {
		t.Errorf("plugins hear of %v blocks", x.n)
	}
}

// soaking counts what sponges take.
type soaking struct {
	Quiet
	n []int
}

func (x *soaking) Soaking(_ Place, changes *[]Change) bool {
	x.n = append(x.n, len(*changes))
	return true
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

// A high column costs each of its blocks a tick or two when it comes, is cut, heals or goes. Then it rests.
func TestHighColumnRests(t *testing.T) {
	const high = 60
	s := newScene(t).floor()
	s.fill(p3(-1, 1, -1), p3(1, high+1, 1), "glass")
	s.fill(p3(0, 1, 0), p3(0, high, 0), "water")
	for _, step := range []struct {
		at         pos
		is         string
		below, top string
	}{
		{p3(0, 0, 0), "soul_sand", "bubble_column[drag=false]", "bubble_column[drag=false]"},
		{p3(0, 30, 0), "stone", "bubble_column[drag=false]", "water[level=0]"},
		{p3(0, 30, 0), "water", "bubble_column[drag=false]", "bubble_column[drag=false]"},
		{p3(0, 0, 0), "stone", "water[level=0]", "water[level=0]"},
	} {
		s.put(step.at, step.is)
		made, waiting := 0, 0
		for range 40 {
			s.run(1)
			now := s.l.world.BlockTicks.Len() + s.l.world.FluidTicks.Len()
			made, waiting = made+max(0, now-waiting), now
		}
		s.expect(p3(0, 29, 0), step.below)
		s.expect(p3(0, high, 0), step.top)
		if made > 2*high+10 || waiting != 0 {
			t.Errorf("%s at %v: %d ticks, and %d still wait", step.is, step.at, made, waiting)
		}
	}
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
	s.fill(p3(3, 1, -5), p3(5, 4, -3), "stone")
	s.raw(p3(4, 1, -4), "magma_block")
	for y := range int32(3) {
		s.raw(p3(4, 2+y, -4), "water")
	}
	s.run(20)
	s.expect(p3(0, 1, 0), "air")
	s.expect(p3(4, 2, -4), "water[level=0]")
	s.b.Finish(s.l.Level, []pos{p3(-1, 2, 0), p3(5, 1, 5), p3(6, 1, 5), p3(8, 5, 8), p3(4, 2, -4)})
	for y := range int32(3) { // the whole column at once
		s.expect(p3(4, 2+y, -4), "bubble_column[drag=true]")
	}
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
