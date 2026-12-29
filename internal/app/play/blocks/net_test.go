package blocks

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// asked counts who hears of a change.
type asked struct {
	Quiet
	n int
}

func (*asked) Wants() Frequent                      { return Updates }
func (a *asked) Updating(Place, geom.BlockPos) bool { a.n++; return true }

func wired(t *testing.T, w Wires) (*scene, *asked) {
	a := &asked{}
	return newScene(t, func(e *Env) { e.Settings, e.Listener = decided(func(set *Settings) { set.Wires = w }), a }).floor(), a
}

func power(s *scene, at pos) int { return s.b.table.Get(s.l.get(at), block.Power) }

// TestNetsOfWires builds the same machines with both kinds of redstone wire and wants the same power everywhere.
func TestNetsOfWires(t *testing.T) {
	for seed := range uint64(200) {
		usual, _ := wired(t, Wires{})
		quick, _ := wired(t, Wires{Quick: true, Inward: seed%2 == 1, Vertical: seed%4 > 1})
		r := rand.New(rand.NewPCG(seed, 1))
		parts := []string{"stone", "redstone_wire", "redstone_wire", "redstone_wire", "redstone_wire", "redstone_block", "glass", "air", "air", "redstone_lamp", "oak_slab[type=top]"}
		size := pos{X: 7, Y: 3, Z: 7}
		check := func(step string) {
			for x := range size.X {
				for y := range size.Y {
					for z := range size.Z {
						at := p3(x, 1+y, z)
						want, got := power(usual, at), power(quick, at)
						if usual.name(at) != quick.name(at) || want != got {
							t.Fatalf("seed %d, %s: %v is %s, want %s", seed, step, at, quick.text(at), usual.text(at))
						}
						if quick.name(at) == "redstone_lamp" && quick.is(at, block.Lit) != quick.l.powered(at) && usual.is(at, block.Lit) == usual.l.powered(at) {
							t.Fatalf("seed %d, %s: %v is %s", seed, step, at, quick.text(at))
						}
					}
				}
			}
		}
		for i := range 250 {
			at := p3(r.Int32N(size.X), 1+r.Int32N(size.Y), r.Int32N(size.Z))
			part := parts[r.IntN(len(parts))]
			for _, s := range []*scene{usual, quick} {
				if s.name(at) != part {
					s.put(at, part)
				}
				if i%5 == 0 {
					s.run(5)
				}
			}
			if i%5 == 0 {
				check(fmt.Sprintf("%d: %s at %v", i, part, at))
			}
		}
	}
}

func TestQuickWiresTellFewer(t *testing.T) {
	count := func(w Wires) int {
		s, a := wired(t, w)
		for x := range int32(15) {
			s.put(p3(x, 1, 0), "redstone_wire")
		}
		a.n = 0
		s.put(p3(-1, 1, 0), "redstone_block")
		s.expect(p3(14, 1, 0), "redstone_wire[power=1]")
		s.put(p3(-1, 1, 0), "air")
		s.expect(p3(14, 1, 0), "redstone_wire[power=0]")
		return a.n
	}
	if usual, quick := count(Wires{}), count(Wires{Quick: true}); quick*8 > usual {
		t.Errorf("%d blocks hear of it, %d usually", quick, usual)
	}
}

func TestQuickWiresWorkMachines(t *testing.T) {
	s, _ := wired(t, Wires{Quick: true})
	s.put(p3(3, 2, 0), "stone")
	s.put(p3(3, 3, 0), "redstone_wire") // above the block above a piston
	s.put(p3(2, 1, 0), "stone")
	s.put(p3(2, 2, 0), "redstone_wire")
	s.put(p3(4, 2, 0), "piston[facing=east]")
	s.put(p3(1, 2, 0), "redstone_block")
	s.run(4)
	s.expect(p3(3, 3, 0), "redstone_wire[power=14]")
	s.expect(p3(4, 2, 0), "piston[extended=true]")
	s.put(p3(1, 2, 0), "air")
	s.run(4)
	s.expect(p3(3, 3, 0), "redstone_wire[power=0]")
	s.expect(p3(4, 2, 0), "piston[extended=false]")
}
