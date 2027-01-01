package blocktest

import (
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// CheckFaces compares what a table says about faces with what the boxes say, for every shape and for pairs of states.
func CheckFaces(t testing.TB, table *block.Table, r *rand.Rand, pairs int) {
	t.Helper()
	d := table.Data
	random := func() (rect block.Rect) {
		rect.A0, rect.B0 = float64(r.IntN(16))/16, float64(r.IntN(16))/16
		rect.A1, rect.B1 = rect.A0+float64(1+r.IntN(16-int(rect.A0*16)))/16, rect.B0+float64(1+r.IntN(16-int(rect.B0*16)))/16
		return rect
	}
	for i, boxes := range d.Shapes {
		for side := geom.Down; side <= geom.East; side++ {
			for _, rect := range []block.Rect{block.Whole, random(), random(), random()} {
				p := block.PatchOf(rect)
				if got, want := table.Hides(uint16(i), side, &p), block.Covers(rect, side, boxes, nil); got != want {
					t.Fatalf("%v hides %v of side %d: %t", boxes, rect, side, got)
				}
			}
		}
	}
	// Most states look like another one, so the pairs are made of one for each shape.
	var states []registry.State
	seen := map[uint16]bool{}
	for s := range d.States {
		if shape := d.States[s].Collision; !seen[shape] {
			seen[shape] = true
			states = append(states, registry.State(s))
		}
	}
	sealed := 0
	for range pairs {
		a, b, side := states[r.IntN(len(states))], states[r.IntN(len(states))], geom.Face(r.IntN(6))
		want := block.Covers(block.Whole, side, table.Walls(a), table.Walls(b))
		if got := table.Sealed(a, b, side); got != want {
			t.Fatalf("%v and %v seal side %d: %t", table.Walls(a), table.Walls(b), side, got)
		}
		if want {
			sealed++
		}
	}
	if sealed == 0 || sealed == pairs {
		t.Fatalf("%d of %d pairs are sealed", sealed, pairs)
	}
}
