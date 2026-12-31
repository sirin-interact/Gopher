package climate

import (
	"math/rand"
	"testing"
)

// TestFindIsNearest checks Find against a plain search over every point, for
// random small lists of random climates.
func TestFindIsNearest(t *testing.T) {
	r := rand.New(rand.NewSource(26_41))

	for round := range 200 {
		n := 1 + r.Intn(40)
		points := make([]Point, n)
		for i := range points {
			var p Point
			for d := range 6 {
				lo, hi := int64(r.Intn(9)-4), int64(r.Intn(9)-4)
				if lo > hi {
					lo, hi = hi, lo
				}
				p.Min[d], p.Max[d] = lo*1000, hi*1000
			}
			points[i] = p
		}
		tree := NewTree(points)

		for range 50 {
			var target [6]int64
			for i := range target {
				target[i] = int64(r.Intn(21)-10) * 1000
			}

			got := tree.Find(&target, -1)
			if got < 0 || got >= n {
				t.Fatalf("round %d: Find returned %d for %d points", round, got, n)
			}
			want := far(points[0], target)
			for _, p := range points[1:] {
				want = min(want, far(p, target))
			}
			if d := far(points[got], target); d != want {
				t.Fatalf("round %d: Find took %d at %d, the nearest is at %d", round, got, d, want)
			}

			// With the memory of the search before, Find may only do better
			// than what that search took.
			last := tree.Find(&target, got)
			if d, prev := far(points[last], target), far(points[got], target); d > prev {
				t.Fatalf("round %d: Find with memory took %d at %d after %d", round, last, d, prev)
			}
		}
	}
}

// TestOnePoint checks that a tree of one point works.
func TestOnePoint(t *testing.T) {
	tree := NewTree([]Point{{Min: [7]int64{-1, 0, 0, 0, 0, 0, 0}, Max: [7]int64{1, 0, 0, 0, 0, 0, 0}}})
	var target [6]int64
	if got := tree.Find(&target, -1); got != 0 {
		t.Errorf("Find: want 0, got %d", got)
	}
}

// TestFindDoesNotAllocate checks that a search takes nothing.
func TestFindDoesNotAllocate(t *testing.T) {
	points := make([]Point, 500)
	for i := range points {
		var p Point
		for d := range 6 {
			p.Min[d], p.Max[d] = int64(i*7+d)*100, int64(i*7+d+3)*100
		}
		points[i] = p
	}
	tree := NewTree(points)

	var target [6]int64
	copy(target[:], []int64{1, 2, 3, 4, 5, 6})
	if n := testing.AllocsPerRun(100, func() { tree.Find(&target, -1) }); n != 0 {
		t.Errorf("Find: %v allocations per search, want none", n)
	}
}

// TestZoom checks Zoom against the cells the reference took, for a seed of 0.
func TestZoom(t *testing.T) {
	s := Scramble(0)
	if s != 8794265229978523055 {
		t.Errorf("Scramble(0) = %d, want 8794265229978523055", s)
	}
	for _, c := range []struct {
		x, y, z    int32
		cx, cy, cz int32
	}{
		{0, 0, 0, -1, 0, -1},
		{-1, -1, -1, -1, -1, -1},
		{3, 64, -7, 0, 16, -2},
		{1000, 64, -2000, 249, 16, -501},
		{6_000_000, -32, 12_345_678, 1_500_000, -8, 3_086_419},
	} {
		if cx, cy, cz := Zoom(s, c.x, c.y, c.z); cx != c.cx || cy != c.cy || cz != c.cz {
			t.Errorf("Zoom(%d, %d, %d) = %d, %d, %d, want %d, %d, %d", c.x, c.y, c.z, cx, cy, cz, c.cx, c.cy, c.cz)
		}
	}
}
