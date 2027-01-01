package building

import (
	"math/rand/v2"
	"testing"
)

// places lists every place of a box in the order the code counts them: y, then z, then x.
func places(b Box) [][3]int32 {
	var out [][3]int32
	for y := b.Y0; y <= b.Y1; y++ {
		for z := b.Z0; z <= b.Z1; z++ {
			for x := b.X0; x <= b.X1; x++ {
				out = append(out, [3]int32{x, y, z})
			}
		}
	}
	return out
}

// corners lists the eight corners of a box.
func corners(b Box) [8][3]int32 {
	var out [8][3]int32
	for i := range out {
		out[i] = [3]int32{
			[]int32{b.X0, b.X1}[i%2],
			[]int32{b.Y0, b.Y1}[i/2%2],
			[]int32{b.Z0, b.Z1}[i/4%2],
		}
	}
	return out
}

func bruteMeets(b, c Box) bool {
	for _, p := range places(b) {
		if c.has(p[0], p[1], p[2]) {
			return true
		}
	}
	return false
}

func bruteHolds(b, c Box) bool {
	for _, p := range places(c) {
		if !b.has(p[0], p[1], p[2]) {
			return false
		}
	}
	return true
}

func bruteSize(b Box) int { return len(places(b)) }

// bruteIndex returns the place of a point in a box, or -1 when the box does not hold it.
func bruteIndex(b Box, p [3]int32) int32 {
	for i, q := range places(b) {
		if q == p {
			return int32(i)
		}
	}
	return -1
}

// bruteWith returns the smallest box that holds both, and whether it is indeed the smallest.
func bruteWith(b, c Box) (Box, bool) {
	r := Box{min(b.X0, c.X0), min(b.Y0, c.Y0), min(b.Z0, c.Z0), max(b.X1, c.X1), max(b.Y1, c.Y1), max(b.Z1, c.Z1)}
	if !r.holds(b) || !r.holds(c) {
		return r, false
	}
	for _, s := range []Box{
		{r.X0 + 1, r.Y0, r.Z0, r.X1, r.Y1, r.Z1}, {r.X0, r.Y0 + 1, r.Z0, r.X1, r.Y1, r.Z1}, {r.X0, r.Y0, r.Z0 + 1, r.X1, r.Y1, r.Z1},
		{r.X0, r.Y0, r.Z0, r.X1 - 1, r.Y1, r.Z1}, {r.X0, r.Y0, r.Z0, r.X1, r.Y1 - 1, r.Z1}, {r.X0, r.Y0, r.Z0, r.X1, r.Y1, r.Z1 - 1},
	} {
		if s.holds(b) && s.holds(c) {
			return s, false
		}
	}
	return r, true
}

// check compares a box and another against the slow way, on probe points and on all places.
func check(t *testing.T, b, c Box) {
	t.Helper()
	if got, want := b.size(), bruteSize(b); got != want {
		t.Errorf("%v has %d places, want %d", b, got, want)
	}
	if got, want := c.size(), bruteSize(c); got != want {
		t.Errorf("%v has %d places, want %d", c, got, want)
	}
	// meets and holds talk about places, so they mean something only when both boxes have some.
	if bruteSize(b) > 0 && bruteSize(c) > 0 {
		if got, want := b.meets(c), bruteMeets(b, c); got != want {
			t.Errorf("%v meets %v is %v, want %v", b, c, got, want)
		}
		if got, want := b.holds(c), bruteHolds(b, c); got != want {
			t.Errorf("%v holds %v is %v, want %v", b, c, got, want)
		}
		want, ok := bruteWith(b, c)
		if got := b.with(c); !ok || got != want {
			t.Errorf("%v with %v is %v, want %v (smallest: %v)", b, c, got, want, ok)
		}
	}
	// tall is the count of places along y for a box that has any.
	if n := bruteSize(b); n > 0 {
		lo, hi := int32(0), int32(0)
		first := true
		for _, p := range places(b) {
			if first || p[1] < lo {
				lo = p[1]
			}
			if first || p[1] > hi {
				hi = p[1]
			}
			first = false
		}
		if got, want := b.tall(), hi-lo+1; got != want {
			t.Errorf("%v is %d tall, want %d", b, got, want)
		}
	}
	// move shifts every place by the same amount.
	for _, p := range [][3]int32{{0, 0, 0}, {3, -7, 5}, {-2, 9, -4}, {b.X0, b.Y0, b.Z0}, {c.X1, c.Y1, c.Z1}} {
		m := b.move(p[0], p[1], p[2])
		for _, q := range corners(b) {
			if got, want := m.has(q[0]+p[0], q[1]+p[1], q[2]+p[2]), b.has(q[0], q[1], q[2]); got != want {
				t.Errorf("%v moved by %v holds %v at %v, but %v holds it at %v", b, p, m, [3]int32{q[0] + p[0], q[1] + p[1], q[2] + p[2]}, b, q)
			}
		}
	}
	// has and side on the probe points, index on all places and around them.
	bc, cc := corners(b), corners(c)
	probe := make([][3]int32, 0, 32)
	probe = append(probe, bc[:]...)
	probe = append(probe, cc[:]...)
	for _, p := range probe {
		for _, d := range [][3]int32{{0, 0, 0}, {1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1}} {
			probe = append(probe, [3]int32{p[0] + d[0], p[1] + d[1], p[2] + d[2]})
		}
	}
	for _, p := range probe {
		if got, want := b.has(p[0], p[1], p[2]), bruteIndex(b, p) >= 0; got != want {
			t.Errorf("%v holds %v is %v, want %v", b, p, got, want)
		}
		if got, want := b.index(p[0], p[1], p[2]), bruteIndex(b, p); got != want {
			t.Errorf("%v puts %v at %d, want %d", b, p, got, want)
		}
		any := false
		for y := b.Y0; y <= b.Y1; y++ {
			if b.has(p[0], y, p[2]) {
				any = true
				break
			}
		}
		wantSide := any || (b.tall() <= 0 && p[0] >= b.X0 && p[0] <= b.X1 && p[2] >= b.Z0 && p[2] <= b.Z1)
		if got := b.side(p[0], p[2]); got != wantSide {
			t.Errorf("%v has %v from the side, is %v, want %v", b, p, got, wantSide)
		}
	}
	// index runs from 0 to size-1, each once, in the order y, then z, then x.
	seen := map[int32]bool{}
	i := 0
	for y := b.Y0; y <= b.Y1; y++ {
		for z := b.Z0; z <= b.Z1; z++ {
			for x := b.X0; x <= b.X1; x++ {
				got := b.index(x, y, z)
				if got != int32(i) || seen[got] {
					t.Errorf("%v puts %v at %d, want %d (seen before: %v)", b, [3]int32{x, y, z}, got, i, seen[got])
				}
				seen[got] = true
				i++
			}
		}
	}
	if len(seen) != b.size() {
		t.Errorf("%v has %d places but %d indexes", b, b.size(), len(seen))
	}
	if s := b.save(); len(s) != 6 || s[0] != b.X0 || s[1] != b.Y0 || s[2] != b.Z0 || s[3] != b.X1 || s[4] != b.Y1 || s[5] != b.Z1 {
		t.Errorf("%v saves as %v", b, s)
	}
}

var boxTable = []Box{
	{0, 0, 0, 0, 0, 0},
	{0, 60, 0, 15, 90, 15},
	{-4, -8, -2, 3, 3, 5},
	{2, 5, 2, 1, 4, 1}, // empty: the end lies before the beginning
	{-7, -7, -7, -5, -5, -5},
	{5, 1, 5, -3, 6, 2}, // empty in x
}

func TestBox(t *testing.T) {
	for _, b := range boxTable {
		for _, c := range boxTable {
			check(t, b, c)
		}
	}
}

// TestBoxRandom compares 2,000 pairs of random small boxes with the slow way.
func TestBoxRandom(t *testing.T) {
	r := rand.New(rand.NewPCG(0x5eed, 0x5ea5))
	corner := func() int32 { return int32(-6 + r.IntN(13)) }
	for range 2000 {
		b := Box{corner(), corner(), corner(), corner(), corner(), corner()}
		c := Box{corner(), corner(), corner(), corner(), corner(), corner()}
		check(t, b, c)
	}
}

// TestBoxMemory wants no allocation for meets, has and index.
func TestBoxMemory(t *testing.T) {
	b, c := Box{-3, 60, -2, 4, 90, 5}, Box{0, 61, 0, 2, 63, 2}
	if n := testing.AllocsPerRun(100, func() { _ = b.meets(c) }); n != 0 {
		t.Errorf("meets takes %.0f allocations a run, want 0", n)
	}
	if n := testing.AllocsPerRun(100, func() { _ = b.has(1, 62, 3) }); n != 0 {
		t.Errorf("has takes %.0f allocations a run, want 0", n)
	}
	if n := testing.AllocsPerRun(100, func() { _ = b.index(1, 62, 3) }); n != 0 {
		t.Errorf("index takes %.0f allocations a run, want 0", n)
	}
}

func BenchmarkBoxMeets(b *testing.B) {
	x, y := Box{-3, 60, -2, 4, 90, 5}, Box{0, 61, 0, 2, 63, 2}
	b.ReportAllocs()
	for range b.N {
		_ = x.meets(y)
	}
}

func BenchmarkBoxIndex(b *testing.B) {
	x := Box{-3, 60, -2, 4, 90, 5}
	b.ReportAllocs()
	for range b.N {
		_ = x.index(1, 62, 3)
	}
}
