package progress

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
)

// randomTab returns an advancement with up to n below it, every one before its descendants. Some are not drawn.
func randomTab(rnd *rand.Rand, n int) []*advancement {
	all := []*advancement{{Advancement: out.Advancement{Display: &out.AdvancementDisplay{}}}}
	for range rnd.IntN(n) {
		x := &advancement{parent: all[rnd.IntN(len(all))]}
		if rnd.IntN(4) > 0 {
			x.Display = &out.AdvancementDisplay{}
		}
		x.parent.children, all = append(x.parent.children, x), append(all, x)
	}
	return all
}

// Drawn advancements are in the column of their depth, a row apart, and beside the middle of their children, whatever is between.
func TestPlaces(t *testing.T) {
	const near = 1e-3
	rnd := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		all := randomTab(rnd, 40)
		place(all[0])
		columns, top := map[float32][]float32{}, all[0].Y
		for _, a := range all {
			if a.Display == nil {
				if a.X != 0 || a.Y != 0 {
					t.Fatalf("an undrawn one is at %v %v", a.X, a.Y)
				}
				continue
			}
			depth := float32(0)
			for p := a.parent; p != nil; p = p.parent {
				if p.Display != nil {
					depth++
				}
			}
			if a.X != depth {
				t.Fatalf("column %v, want %v", a.X, depth)
			}
			columns[a.X], top = append(columns[a.X], a.Y), min(top, a.Y)
			if below := a.shown(); len(below) > 0 {
				if off := a.Y - (below[0].Y+below[len(below)-1].Y)/2; max(off, -off) > near {
					t.Fatalf("%v beside the middle of its children", off)
				}
			}
		}
		for x, rows := range columns {
			slices.Sort(rows)
			for i := range len(rows) - 1 {
				if rows[i+1]-rows[i] < 1-near {
					t.Fatalf("column %v: rows %v", x, rows)
				}
			}
		}
		if top != 0 {
			t.Fatalf("the first row is %v", top)
		}
	}
}

func TestPlacesAgain(t *testing.T) {
	all := randomTab(rand.New(rand.NewPCG(3, 4)), 200)
	var before [][2]float32
	for round := range 2 {
		place(all[0])
		for i, a := range all {
			at := [2]float32{a.X, a.Y}
			if round == 0 {
				before = append(before, at)
			} else if at != before[i] {
				t.Fatalf("%v, before %v", at, before[i])
			}
		}
	}
}
