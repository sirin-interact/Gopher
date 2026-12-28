package blocks

import (
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestPowerForPlugins(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 0)
	s.put(at, "stone")
	s.put(p3(0, 1, 1), "stone")
	s.put(p3(0, 2, 1), "redstone_wire[power=9]")
	s.put(p3(1, 1, 0), "redstone_block")
	power := func(at pos, side geom.Face, strong bool) int { return s.b.Power(s.l.Level, at, side, strong) }
	if n, m := power(at, geom.East, false), power(at, noFace, false); n != 15 || m != 15 {
		t.Errorf("next to a block of redstone: %d, %d", n, m)
	}
	if n := power(at, geom.West, false); n != 0 {
		t.Errorf("%d from the empty side", n)
	}
	if n := power(at, noFace, true); n != 0 {
		t.Errorf("a block of redstone powers a stone with %d", n)
	}
}

func TestLidsOfPlugins(t *testing.T) {
	s := newScene(t).floor()
	chest, barrel := p3(0, 1, 0), p3(5, 1, 5)
	s.put(chest, "trapped_chest")
	s.put(p3(1, 1, 0), "redstone_wire")
	s.put(barrel, "barrel")
	hold := func(at pos, open bool) bool { return s.b.HoldLid(s.l.Level, at, open) }
	if !hold(chest, true) || !hold(chest, true) || !hold(barrel, true) || hold(p3(0, 0, 0), true) {
		t.Error("the wrong blocks have lids")
	}
	s.b.Opened(s.l.Level, chest)
	s.expect(p3(1, 1, 0), "redstone_wire[power=2]")
	if !s.is(barrel, block.Open) {
		t.Error("the barrel is shut")
	}
	hold(chest, false)
	hold(chest, false)
	s.expect(p3(1, 1, 0), "redstone_wire[power=1]")
	if hold(barrel, false); s.is(barrel, block.Open) {
		t.Error("the barrel stays open")
	}
}

// clerk is a listener that hears why somebody writes.
type clerk struct {
	Quiet
	why     string
	refuses bool
}

func (c *clerk) Signing(_ Player, _ Place, _ bool, why string) bool {
	c.why = why
	return !c.refuses
}

func TestSignsForPlugins(t *testing.T) {
	c := &clerk{refuses: true}
	s := newScene(t, func(e *Env) { e.Listener = c }).floor()
	at := p3(0, 1, 2)
	s.put(at, "oak_sign")
	p := s.player()
	p.stand(0.5, 1, 0.5, south, 50)
	if !s.b.EditSign(p, at, true) || c.why != signByPlugin || len(p.windows) != 0 {
		t.Errorf("after a refusal of %q: %+v", c.why, p.windows)
	}
	c.refuses = false
	if s.b.EditSign(p, p3(0, 0, 2), true) || !s.b.EditSign(p, at, false) || len(p.windows) != 1 || p.windows[0].Front {
		t.Fatalf("windows %+v", p.windows)
	}
	s.b.Write(p, &in.SignText{Pos: at, Lines: [4]string{"back"}})
	if lines, _, _ := s.sign(at, "back_text"); lines[0] != "back" {
		t.Errorf("the back says %v", lines)
	}
}

func TestTreesForPlugins(t *testing.T) {
	s := newScene(t, func(e *Env) { e.Flora = bush{} }).floor()
	r := rand.New(rand.NewPCG(1, 1))
	for species, want := range map[int]bool{0: false, 2: true, len(Species): false} {
		changes, known := s.b.Tree(s.l.Level, p3(0, 1, 0), species, r)
		if known != want || known != (len(changes) > 0) {
			t.Errorf("species %d: %d changes, %v", species, len(changes), known)
		}
	}
	s.expect(p3(0, 1, 0), "air")
}
