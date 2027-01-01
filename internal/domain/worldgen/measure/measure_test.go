package measure

import (
	"cmp"
	"math/rand"
	"slices"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

const bottom = -64

// chunk makes a chunk of bare ground at a place, every state the same.
func chunk(cx, cz int32, state uint16) *oracle.Chunk {
	c := &oracle.Chunk{X: cx, Z: cz, Bottom: bottom, States: make([]uint16, 4096)}
	for i := range c.States {
		c.States[i] = state
	}
	return c
}

// at sets one place of a chunk.
func at(c *oracle.Chunk, x, y, z int32, state uint16) {
	c.States[(y-bottom)<<8|z<<4|x] = state
}

// index of a place of a chunk in the way the states lie.
func index(x, y, z int32) int { return int((y-bottom)<<8 | z<<4 | x) }

func TestCompare(t *testing.T) {
	ground := []*oracle.Chunk{chunk(0, 0, 7), chunk(1, 0, 7), chunk(0, 1, 7)}
	built := []*oracle.Chunk{chunk(0, 0, 7), chunk(1, 0, 7), chunk(0, 1, 7), chunk(5, 5, 7)}
	at(built[0], 3, -60, 5, 9)  // inside the chunk
	at(built[0], 15, -64, 0, 9) // at the edge of the chunk
	at(built[1], 0, bottom, 0, 9)
	at(built[0], 5, -60, 5, 9) // set and put back again is no change
	at(built[0], 5, -60, 5, 7) //
	want := []Change{
		{X: 15, Y: -64, Z: 0, From: 7, To: 9},
		{X: 3, Y: -60, Z: 5, From: 7, To: 9},
		{X: 16, Y: -64, Z: 0, From: 7, To: 9},
	}
	got := Compare(ground, built)
	if !slices.Equal(got, want) {
		t.Errorf("Compare = %v, want %v", got, want)
	}

	// nothing at all
	if got := Compare(ground, []*oracle.Chunk{chunk(0, 0, 7)}); len(got) != 0 {
		t.Errorf("Compare of the same ground = %v, want none", got)
	}
	// a built chunk without ground and a ground chunk without a built one
	if got := Compare(ground, []*oracle.Chunk{chunk(9, 9, 7)}); len(got) != 0 {
		t.Errorf("Compare without ground = %v, want none", got)
	}
	// chunks of another length: only the places both hold are compared
	short := chunk(0, 0, 7)
	short.States = short.States[:index(2, -60, 2)+1]
	at(short, 2, -60, 2, 9)
	if got := Compare(ground, []*oracle.Chunk{short}); !slices.Equal(got, []Change{{X: 2, Y: -60, Z: 2, From: 7, To: 9}}) {
		t.Errorf("Compare of a short chunk = %v", got)
	}
}

func TestGroups(t *testing.T) {
	// Two changes on the edge of two chunks that touch are one group.
	edge := []Change{{X: 15, Y: 0, Z: 0}, {X: 16, Y: 0, Z: 0}}
	if g := Groups(edge, 1); len(g) != 1 || len(g[0]) != 2 {
		t.Errorf("Groups of two changes at the edge of chunks = %v, want one group", g)
	}
	if g := Groups(edge, 0); len(g) != 2 {
		t.Errorf("Groups of two changes one apart with reach 0 = %v, want two groups", g)
	}

	// A chain links changes that are further apart than the reach.
	chain := []Change{{X: 0, Y: 0, Z: 0}, {X: 2, Y: 0, Z: 0}, {X: 4, Y: 0, Z: 0}}
	if g := Groups(chain, 2); len(g) != 1 {
		t.Errorf("Groups of a chain = %v, want one group", g)
	}
	if g := Groups(chain, 1); len(g) != 3 {
		t.Errorf("Groups of a chain with reach 1 = %v, want three groups", g)
	}

	// What is further apart on one axis only stays apart, also when the others are near.
	apart := []Change{{X: 0, Y: 0, Z: 0}, {X: 3, Y: 0, Z: 0}}
	if g := Groups(apart, 2); len(g) != 2 {
		t.Errorf("Groups three apart with reach 2 = %v, want two groups", g)
	}
	above := []Change{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 3, Z: 0}}
	if g := Groups(above, 2); len(g) != 2 {
		t.Errorf("Groups three higher with reach 2 = %v, want two groups", g)
	}

	// The groups come by the first change of each, and the changes of a group keep
	// the order they were given in.
	mixed := []Change{{X: 20, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}}
	g := Groups(mixed, 2)
	if len(g) != 2 || g[0][0].X != 20 || len(g[1]) != 2 || g[1][0].X != 0 || g[1][1].X != 1 {
		t.Errorf("Groups of a scattered set = %v", g)
	}

	if got := Groups(nil, 2); got != nil {
		t.Errorf("Groups of nothing = %v, want nil", got)
	}
}

// slowGroups puts the changes into groups by comparing every pair of them.
func slowGroups(changes []Change, reach int32) [][]Change {
	parent := make([]int32, len(changes))
	for i := range parent {
		parent[i] = int32(i)
	}
	var root func(int) int
	root = func(i int) int {
		for parent[i] != int32(i) {
			i = int(parent[i])
		}
		return i
	}
	for i := range changes {
		for j := i + 1; j < len(changes); j++ {
			if abs(changes[i].X-changes[j].X) > reach || abs(changes[i].Y-changes[j].Y) > reach || abs(changes[i].Z-changes[j].Z) > reach {
				continue
			}
			a, b := root(i), root(j)
			if a != b {
				parent[b] = int32(a)
			}
		}
	}
	at := map[int32]int{}
	groups := make([][]Change, 0, len(changes))
	for i := range changes {
		r := int32(root(i))
		g, ok := at[r]
		if !ok {
			g = len(groups)
			at[r] = g
			groups = append(groups, nil)
		}
		groups[g] = append(groups[g], changes[i])
	}
	return groups
}

// sameGroups holds that two ways of grouping put every change in the same group.
// A group is named by the change of it that comes first, so that the two ways
// may number their groups as they like.
func sameGroups(t *testing.T, want, got [][]Change) {
	t.Helper()
	less := func(a, b Change) bool {
		return cmp.Or(
			cmp.Compare(a.X, b.X), cmp.Compare(a.Y, b.Y), cmp.Compare(a.Z, b.Z),
			cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To),
		) < 0
	}
	name := func(groups [][]Change) map[Change]Change {
		at := map[Change]Change{}
		for _, group := range groups {
			if len(group) == 0 {
				continue
			}
			first := group[0]
			for _, c := range group {
				if less(c, first) {
					first = c
				}
			}
			for _, c := range group {
				at[c] = first
			}
		}
		return at
	}
	w, o := name(want), name(got)
	for c, g := range w {
		if o[c] != g {
			t.Errorf("change %v is with %v in the slow way and with %v in the fast one", c, g, o[c])
		}
	}
	for c := range o {
		if _, ok := w[c]; !ok {
			t.Errorf("the fast way has a change %v that the slow one does not", c)
		}
	}
}

func TestGroupsAgainstTheSlowWay(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	var changes []Change
	for range 4000 {
		changes = append(changes, Change{
			X: int32(r.Intn(32)) - 16, Y: int32(r.Intn(32)), Z: int32(r.Intn(32)) - 16,
			From: uint16(r.Intn(4)), To: uint16(r.Intn(4)),
		})
	}
	sameGroups(t, slowGroups(changes, 2), Groups(changes, 2))
	sameGroups(t, slowGroups(changes, 5), Groups(changes, 5))
	sameGroups(t, slowGroups(changes, 0), Groups(changes, 0))
}

func TestGroupsIsFast(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	changes := make([]Change, 200000)
	for i := range changes {
		changes[i] = Change{
			X: int32(r.Intn(1024)) - 512, Y: int32(r.Intn(320)) - 64, Z: int32(r.Intn(1024)) - 512,
			From: uint16(r.Intn(64)), To: uint16(r.Intn(64)),
		}
	}
	start := time.Now()
	groups := Groups(changes, 2)
	spent := time.Since(start)
	if n := len(groups); n == 0 {
		t.Error("Groups found no group")
	}
	total := 0
	for _, g := range groups {
		total += len(g)
	}
	if total != len(changes) {
		t.Errorf("the groups hold %d of %d changes", total, len(changes))
	}
	if spent > time.Minute { // it takes less than a second on a machine that does nothing else, and the slow way takes hours
		t.Errorf("Groups of %d changes took %v", len(changes), spent)
	}
	t.Logf("%d changes in %d groups took %v", len(changes), len(groups), spent)

	// A small part of the same changes is compared with the slow way. The part is
	// kept away from the edge of the rest by more than the reach, so that no chain
	// of the whole set can lead through it from outside.
	const low, high = 40, 400
	var part []Change
	for _, c := range changes {
		if c.X > low && c.X < high && c.Z > low && c.Z < high {
			part = append(part, c)
		}
	}
	sameGroups(t, slowGroups(part, 2), inside(Groups(changes, 2), low, high))
}

// inside returns the changes of the groups that lie between low and high on x
// and on z, and only those groups.
func inside(groups [][]Change, low, high int32) [][]Change {
	var out [][]Change
	for _, g := range groups {
		keep := false
		for _, c := range g {
			if c.X <= low || c.X >= high || c.Z <= low || c.Z >= high {
				continue
			}
			keep = true
		}
		if !keep {
			continue
		}
		var held []Change
		for _, c := range g {
			if c.X > low && c.X < high && c.Z > low && c.Z < high {
				held = append(held, c)
			}
		}
		out = append(out, held)
	}
	return out
}

func TestSummarise(t *testing.T) {
	group := []Change{
		{X: 4, Y: 10, Z: 2, From: 1, To: 2},
		{X: 1, Y: 7, Z: 9, From: 1, To: 2},
		{X: 4, Y: 10, Z: 2, From: 3, To: 2},
	}
	s := Summarise(group)
	if s.Count != 3 {
		t.Errorf("Count = %d, want 3", s.Count)
	}
	if s.Box != (Box{MinX: 1, MinY: 7, MinZ: 2, MaxX: 4, MaxY: 10, MaxZ: 9}) {
		t.Errorf("Box = %v", s.Box)
	}
	if s.Box.Width() != 4 || s.Box.Height() != 4 || s.Box.Depth() != 8 {
		t.Errorf("the box is %dx%dx%d", s.Box.Width(), s.Box.Height(), s.Box.Depth())
	}
	if len(s.Pairs) != 2 || s.Pairs[0] != (Pair{From: 1, To: 2, Count: 2}) || s.Pairs[1] != (Pair{From: 3, To: 2, Count: 1}) {
		t.Errorf("Pairs = %v", s.Pairs)
	}
	if empty := Summarise(nil); empty.Count != 0 || len(empty.Pairs) != 0 {
		t.Errorf("Summarise of nothing = %v", empty)
	}
}

// TestCompareDoesNotAllocatePerPlace holds that comparing costs nothing more
// for a place that changed than for one that did not.
func TestCompareDoesNotAllocatePerPlace(t *testing.T) {
	few, many := []*oracle.Chunk{chunk(0, 0, 7)}, []*oracle.Chunk{chunk(0, 0, 7)}
	after := chunk(0, 0, 7)
	at(after, 0, bottom, 0, 9)
	few = append(few, after)
	full := chunk(0, 0, 7)
	for i := range full.States {
		full.States[i] = 9
	}
	many = append(many, full)

	small := testing.AllocsPerRun(20, func() { _ = Compare(few, few) })
	big := testing.AllocsPerRun(20, func() { _ = Compare(many, many) })
	if small != big {
		t.Errorf("comparing one changed place costs %v allocations, one chunk of them %v", small, big)
	}
	t.Logf("Compare of a chunk: %v allocations for 1 and for 4096 changed places", small)
}

// TestGroupsDoesNotAllocatePerPlace holds that grouping costs the same whether
// the changes are many or few, as long as they form the same groups.
func TestGroupsDoesNotAllocatePerPlace(t *testing.T) {
	making := func(n int) []Change {
		changes := make([]Change, n)
		for i := range changes {
			changes[i] = Change{X: int32(i % 3), Y: int32((i / 3) % 3), Z: int32((i / 9) % 3), From: uint16(i), To: uint16(i + 1)}
		}
		return changes
	}
	small := testing.AllocsPerRun(10, func() { _ = Groups(making(300), 2) })
	big := testing.AllocsPerRun(10, func() { _ = Groups(making(3000), 2) })
	if small != big {
		t.Errorf("grouping 300 changes costs %v allocations, 3000 of them %v", small, big)
	}
	t.Logf("Groups: %v allocations for 300 and for 3000 changes in one group", small)
}

func BenchmarkCompare(b *testing.B) {
	ground, built := make([]*oracle.Chunk, 8), make([]*oracle.Chunk, 8)
	r := rand.New(rand.NewSource(11))
	for i := range ground {
		ground[i] = chunk(int32(i%4)*16, int32(i/4)*16, 7)
		built[i] = chunk(int32(i%4)*16, int32(i/4)*16, 7)
		for range 500 { // a feature that touches many places
			at(built[i], int32(r.Intn(16)), int32(r.Intn(16))+bottom, int32(r.Intn(16)), uint16(r.Intn(5)))
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = Compare(ground, built)
	}
}

func BenchmarkGroups(b *testing.B) {
	r := rand.New(rand.NewSource(13))
	changes := make([]Change, 200000)
	for i := range changes {
		changes[i] = Change{
			X: int32(r.Intn(1024)) - 512, Y: int32(r.Intn(320)) - 64, Z: int32(r.Intn(1024)) - 512,
			From: uint16(r.Intn(64)), To: uint16(r.Intn(64)),
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = Groups(changes, 2)
	}
}

func BenchmarkSummarise(b *testing.B) {
	r := rand.New(rand.NewSource(17))
	group := make([]Change, 20000)
	for i := range group {
		group[i] = Change{X: int32(r.Intn(16)), Y: int32(r.Intn(64)), Z: int32(r.Intn(16)), From: uint16(r.Intn(9)), To: uint16(r.Intn(9))}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		_ = Summarise(group)
	}
}
