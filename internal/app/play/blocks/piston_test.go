package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestPistonPushesAndPulls(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "sticky_piston[facing=east]")
	s.put(p3(1, 1, 0), "stone")
	s.put(p3(2, 1, 0), "oak_planks")
	s.put(p3(-1, 1, 0), "redstone_block")
	s.run(1)
	s.expect(p3(0, 1, 0), "sticky_piston[extended=true]")
	s.expect(p3(1, 1, 0), "moving_piston[type=sticky]")
	s.expect(p3(3, 1, 0), "moving_piston")
	s.run(2)
	s.expect(p3(1, 1, 0), "piston_head[facing=east,type=sticky]")
	s.expect(p3(2, 1, 0), "stone")
	s.expect(p3(3, 1, 0), "oak_planks")
	s.put(p3(-1, 1, 0), "air")
	s.run(3)
	s.expect(p3(0, 1, 0), "sticky_piston[extended=false,facing=east]")
	s.expect(p3(1, 1, 0), "stone")
	s.expect(p3(2, 1, 0), "air")
	s.expect(p3(3, 1, 0), "oak_planks")
	if len(s.l.tickers) != 0 {
		t.Errorf("%d block entities still tick", len(s.l.tickers))
	}
}

func TestPistonLimit(t *testing.T) {
	for _, n := range []int32{12, 13} {
		s := newScene(t).floor()
		s.put(p3(0, 1, 0), "piston[facing=east]")
		s.fill(p3(1, 1, 0), p3(n, 1, 0), "stone")
		s.put(p3(0, 2, 0), "redstone_block")
		s.run(3)
		if out := s.is(p3(0, 1, 0), block.Extended); out != (n == 12) {
			t.Errorf("piston with %d blocks extended: %t", n, out)
		}
	}
}

func TestPistonIsStoppedOrBreaks(t *testing.T) {
	for _, c := range []struct {
		block, after string
		out          bool
	}{{"obsidian", "obsidian", false}, {"chest", "chest", false}, {"torch", "air", true}, {"bedrock", "bedrock", false}, {"piston", "piston", true}} {
		s := newScene(t).floor()
		s.put(p3(0, 1, 0), "piston[facing=east]")
		s.put(p3(1, 1, 0), c.block)
		s.put(p3(0, 1, 1), "redstone_block")
		s.run(3)
		if out := s.is(p3(0, 1, 0), block.Extended); out != c.out {
			t.Errorf("%s: extended is %t", c.block, out)
		}
		if c.after == c.block && c.out {
			s.expect(p3(2, 1, 0), c.after)
		}
	}
}

// Power for the place above a piston counts, but the piston notices it only with the next update.
func TestPistonPowerFromAbove(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "piston[facing=east]")
	s.put(p3(1, 2, 0), "redstone_block")
	s.run(3)
	s.expect(p3(0, 1, 0), "piston[extended=false]")
	s.put(p3(-1, 1, 0), "stone")
	s.run(3)
	s.expect(p3(0, 1, 0), "piston[extended=true]")
}

func TestSlimeTakesNeighboursAlong(t *testing.T) {
	s := newScene(t)
	s.put(p3(0, 1, 0), "sticky_piston[facing=up]")
	s.put(p3(0, 2, 0), "slime_block")
	s.put(p3(1, 2, 0), "stone")
	s.put(p3(-1, 2, 0), "honey_block")
	s.put(p3(0, 2, 1), "slime_block")
	s.put(p3(0, 2, 2), "oak_planks")
	s.put(p3(0, 0, 0), "redstone_block")
	s.run(3)
	s.expect(p3(0, 3, 0), "slime_block")
	s.expect(p3(1, 3, 0), "stone")
	s.expect(p3(-1, 2, 0), "honey_block")
	s.expect(p3(0, 3, 2), "oak_planks")
	s.put(p3(0, 0, 0), "air")
	s.run(3)
	s.expect(p3(1, 2, 0), "stone")
	s.expect(p3(0, 2, 2), "oak_planks")
}

func TestShortPulseLeavesBlockBehind(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "sticky_piston[facing=east]")
	s.put(p3(1, 1, 0), "stone")
	s.put(p3(-1, 1, 0), "redstone_block")
	s.run(1)
	s.put(p3(-1, 1, 0), "air")
	s.run(4)
	s.expect(p3(0, 1, 0), "sticky_piston[extended=false]")
	s.expect(p3(1, 1, 0), "air")
	s.expect(p3(2, 1, 0), "stone")
}

// Two pairs of sticky pistons open and close a door of two by two blocks.
func TestPistonDoor(t *testing.T) {
	s := newScene(t).floor()
	for y := int32(1); y <= 2; y++ {
		s.put(p3(-3, y, 0), "sticky_piston[facing=east]")
		s.put(p3(-2, y, 0), "stone")
		s.put(p3(4, y, 0), "sticky_piston[facing=west]")
		s.put(p3(3, y, 0), "stone")
		s.put(p3(-4, y, 0), "stone")
		s.put(p3(5, y, 0), "stone")
	}
	switchDoor := func(on bool) {
		text := "air"
		if on {
			text = "redstone_block"
		}
		for y := int32(1); y <= 2; y++ {
			s.put(p3(-3, y, 1), text)
			s.put(p3(4, y, 1), text)
		}
		s.run(4)
	}
	for range 5 {
		switchDoor(true)
		for y := int32(1); y <= 2; y++ {
			s.expect(p3(-1, y, 0), "stone")
			s.expect(p3(2, y, 0), "stone")
			s.expect(p3(-2, y, 0), "piston_head")
		}
		switchDoor(false)
		for y := int32(1); y <= 2; y++ {
			s.expect(p3(-2, y, 0), "stone")
			s.expect(p3(-1, y, 0), "air")
			s.expect(p3(3, y, 0), "stone")
			s.expect(p3(2, y, 0), "air")
		}
	}
}

func TestPistonCarriesEntities(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "piston[facing=east]")
	cow := s.crowd.add("cow", geom.Vec3{X: 1.5, Y: 1, Z: 0.5})
	s.put(p3(-1, 1, 0), "redstone_block")
	s.run(3)
	if x := cow.Body.Pos.X; x < 2.49 || x > 2.6 {
		t.Errorf("the cow stands at %v", x)
	}
}

func TestBrokenPistonTakesItsOtherHalfAlong(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	build := func() {
		s.put(p3(2, 1, 0), "piston[facing=up]")
		s.put(p3(1, 1, 0), "redstone_block")
		s.run(3)
		s.expect(p3(2, 2, 0), "piston_head")
	}
	build()
	s.b.breakBy(p, p3(2, 2, 0))
	s.expect(p3(2, 1, 0), "air")
	build()
	s.b.breakBy(p, p3(2, 1, 0))
	s.expect(p3(2, 2, 0), "air")
	if n := s.crowd.dropped["piston"]; n != 2 {
		t.Errorf("%d pistons dropped, want 2", n)
	}
}
