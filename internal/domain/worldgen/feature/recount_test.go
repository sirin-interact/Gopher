package feature

import (
	"cmp"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// TestPlaceSet puts places into the set and takes them out, and does the same with a plain list that is sorted as the table of Java goes.
func TestPlaceSet(t *testing.T) {
	type entry struct {
		at   [3]int32
		hash uint32
		came int
	}
	r := random.NewXoroshiro(7)
	for round := range 200 {
		var s placeSet
		s.clear()
		var l []entry
		room, came := uint32(firstTable), 0
		for range 300 {
			if len(l) > 0 && r.IntN(3) == 0 {
				slices.SortFunc(l, func(p, q entry) int {
					return cmp.Or(cmp.Compare(p.hash&(room-1), q.hash&(room-1)), cmp.Compare(p.came, q.came))
				})
				if got := s.take(); got != l[0].at {
					t.Fatalf("round %d: %v comes first, want %v", round, got, l[0].at)
				}
				l = l[1:]
				continue
			}
			p := [3]int32{r.IntN(12) - 30, 60 + r.IntN(9), r.IntN(12) + 100}
			s.add(p[0], p[1], p[2])
			if slices.ContainsFunc(l, func(e entry) bool { return e.at == p }) {
				continue
			}
			h := uint32((p[1]+p[2]*31)*31 + p[0])
			came++
			l = append(l, entry{p, h ^ h>>16, came})
			chain := 0
			for _, e := range l {
				if (e.hash^l[len(l)-1].hash)&(room-1) == 0 {
					chain++
				}
			}
			if chain > longChain && room < treeTable { // the table grows in place of a tree
				room *= 2
			}
			if len(l) > int(room*3/4) {
				room *= 2
			}
		}
		if s.n != len(l) {
			t.Fatalf("round %d: %d places, want %d", round, s.n, len(l))
		}
	}
}

func TestRecount(t *testing.T) {
	f, a, parse := grove(t)
	a.grown.mark()
	a.recount()
	got := ""
	for x := int32(1); x < 10; x++ {
		got += f.Value(a.Get(x, 70, 8), "distance")
	}
	if got != "123454321" {
		t.Errorf("the leaves of a row are %s steps away", got)
	}

	// Two leaves beside the same trunk and each other: the one that is met second counts one more, but no log is further away than it says.
	a = flatArea(f, 60)
	a.grown.clear()
	for y := int32(70); y < 72; y++ {
		a.Set(8, y, 8, parse("oak_log"))
		a.Set(9, y, 8, parse("oak_leaves[distance=7]"))
		a.grown.logs = append(a.grown.logs, [3]int32{8, y, 8})
		a.grown.leaves = append(a.grown.leaves, [3]int32{9, y, 8})
	}
	a.grown.mark()
	a.recount()
	if low, high := f.Value(a.Get(9, 70, 8), "distance"), f.Value(a.Get(9, 71, 8), "distance"); low+high != "12" && low+high != "21" {
		t.Errorf("two leaves beside a trunk are %s and %s steps away", low, high)
	}
	if n := testing.AllocsPerRun(20, a.recount); n != 0 {
		t.Errorf("the count takes memory %v times", n)
	}
}

func TestMushroomsInTheLight(t *testing.T) {
	_, a, parse := grove(t)
	mushroom := parse("brown_mushroom")
	for _, c := range []struct {
		ground    string
		dark, lit bool
	}{{"podzol", true, true}, {"mycelium", true, true}, {"stone", true, false}, {"oak_log", true, false}, {"glass", false, false}} {
		a.Set(8, 59, 8, parse(c.ground))
		for _, a.Bright = range []bool{false, true} {
			want := c.dark
			if a.Bright {
				want = c.lit
			}
			if got := a.survives(mushroom, 8, 60, 8); got != want {
				t.Errorf("a mushroom on %s, lit %v: %v", c.ground, a.Bright, got)
			}
		}
	}
}

// TestCocoaMindsOneSide looks at a pod that hangs on soil, as the lowest ones of a tree may, from all sides.
func TestCocoaMindsOneSide(t *testing.T) {
	_, a, parse := grove(t)
	pod := parse("cocoa[age=0,facing=west]")
	a.Set(7, 70, 12, parse("dirt"))
	for side := geom.Down; side <= geom.East; side++ {
		a.Set(8, 70, 12, pod)
		a.refit(8, 70, 12, side)
		if got := a.Get(8, 70, 12); (got == pod) != (side != geom.West) {
			t.Errorf("asked from side %d there is %v", side, got)
		}
	}
}

// TestOlderLeavesWake asks leaves that know their distance from a neighbour, and settles a tree whose leaves the count does not reach.
func TestOlderLeavesWake(t *testing.T) {
	_, a, parse := grove(t)
	ticks := func() int { return len(a.chunk(8, 8).Ticks) }
	for _, c := range []struct {
		own, near string
		now, old  int
	}{{"1", "oak_log", 0, 0}, {"3", "oak_leaves[distance=2]", 0, 1}, {"3", "oak_leaves[distance=3]", 1, 1}, {"1", "air", 1, 1}, {"7", "oak_leaves[distance=6]", 0, 1}} {
		a.Set(8, 75, 8, parse("oak_leaves[distance="+c.own+"]"))
		a.Set(7, 75, 8, parse(c.near))
		for _, a.Older = range []bool{false, true} {
			want, before := c.now, ticks()
			if a.Older {
				want = c.old
			}
			if a.refit(8, 75, 8, geom.West); ticks()-before != want {
				t.Errorf("leaves %s away beside %s wake %d times, want %d (older: %v)", c.own, c.near, ticks()-before, want, a.Older)
			}
		}
	}
	a.grown.clear()
	a.Set(8, 80, 8, parse("oak_leaves[distance=7]"))
	a.grown.leaves = append(a.grown.leaves, [3]int32{8, 80, 8})
	for _, a.grown.old = range []bool{true, false} {
		before := ticks()
		a.grown.mark()
		if a.grown.old {
			a.recount()
		} else {
			a.countLeaves()
		}
		if a.settle(); (ticks() > before) == a.grown.old {
			t.Errorf("leaves without wood wake %d times (older: %v)", ticks()-before, a.grown.old)
		}
	}
}
