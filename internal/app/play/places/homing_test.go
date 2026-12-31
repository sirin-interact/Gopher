package places

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestNearerToAVillage(t *testing.T) {
	for _, crowded := range []bool{false, true} { // many villages make it look in another way
		l := newLand(t, small(), 9)
		p := at(8, 72, 8)
		l.put(p, bed)
		none := func(at geom.BlockPos) {
			t.Helper()
			if to, ok := l.Nearer(at, 2, 7, func(int32) int32 { return 0 }); ok {
				t.Errorf("from %v it goes to %v", at, to)
			}
		}
		none(at(40, 72, 8)) // nobody has the bed
		equal(t, "takes", l.Take(p, l.all()), true)
		if crowded {
			for y := int32(0); y < 20; y++ {
				for z := int32(-9); z < 9; z++ {
					far := at(-9<<4, y<<4, z<<4)
					l.set(far, "loom")
					l.Take(far, l.all())
				}
			}
		}
		for _, c := range []struct {
			from      geom.BlockPos
			one, more int32 // sections beside it that are one closer, and up to two away that are two closer
		}{
			{at(40, 72, 8), 9, 1}, {at(40, 72, 40), 3, 1}, {at(40, 72, 24), 6, 1}, {at(56, 72, 8), 9, 9}, {at(72, 72, 40), 9, 15}, {at(72, 72, 72), 3, 5},
			{at(127, 64, 0), 9, 25}, {at(8, 72, -96), 9, 25}, {at(24, 110, 8), 6, 1}, {at(8, 184, 8), 9, 25},
		} {
			for i, ways := range []int32{c.one, c.more} {
				ahead, seen := int32(i+1), map[geom.BlockPos]bool{}
				for n := range ways {
					to, ok := l.Nearer(c.from, ahead, 7, func(most int32) int32 { equal(t, "ways", most, ways); return n })
					seen[to] = true
					equal(t, "has one", ok, true)
					equal(t, "steps from there", l.Steps(to, 7), l.Steps(c.from, 7)-ahead)
					if d := sectionOf(to).steps(sectionOf(c.from)); d != ahead {
						t.Errorf("%v is %d sections from %v", to, d, c.from)
					}
				}
				equal(t, "different ways", int32(len(seen)), ways)
			}
		}
		none(at(15, 79, 15))
		none(at(16, 72, 8))  // right beside it
		none(at(128, 72, 8)) // too far away
		none(at(8, 72, 143))
	}
}

func TestHomeInAVillage(t *testing.T) {
	first := func(int32) int32 { return 0 }
	home := func(l *land, from geom.BlockPos) geom.BlockPos {
		to, _ := l.Home(from, 2, first)
		return to
	}
	for _, c := range []struct {
		bed, from geom.BlockPos
		found     bool
	}{
		{at(8, 72, 8), at(8, 72, 8), true}, {at(8, 72, 8), at(47, 72, 8), true}, {at(8, 72, 8), at(48, 72, 8), false},
		{at(14, 68, 8), at(8, 72, 8), true}, {at(15, 68, 8), at(8, 72, 8), false}, {at(0, 72, 8), at(8, 72, 8), true}, {at(0, 72, 9), at(8, 72, 8), false},
	} {
		l := newLand(t, small(), 4)
		l.put(c.bed, bed)
		equal(t, "a free bed", home(l, c.from), geom.BlockPos{})
		l.Take(c.bed, l.all())
		if to := home(l, c.from); (to == c.bed) != c.found || !c.found && to != (geom.BlockPos{}) {
			t.Errorf("from %v it finds %v, not the bed at %v: %v", c.from, to, c.bed, c.found)
		}
	}
	l := newLand(t, small(), 4)
	l.put(at(8, 72, 8), bed)
	l.put(at(9, 72, 9), bed)
	l.put(at(0, 64, 32), "loom") // far from the middle of its section
	for _, p := range []geom.BlockPos{at(9, 72, 9), at(0, 64, 32)} {
		equal(t, "takes", l.Take(p, l.all()), true)
	}
	equal(t, "the taken one of two", home(l, at(8, 72, 8)), at(9, 72, 9))
	n := int32(0)
	_, ok := l.Home(at(8, 72, 8), 2, func(most int32) int32 { n = most; return most - 1 })
	equal(t, "sections to choose from", n, int32(2))
	equal(t, "a home in the other one", ok, false)
}

func BenchmarkNearer(b *testing.B) {
	l := newLand(b, small(), 9)
	for x := int32(-9); x < -5; x++ {
		for y := int32(0); y < 20; y++ {
			for z := int32(-9); z < 9; z++ {
				l.put(at(x<<4, y<<4, z<<4), "loom")
				l.Take(at(x<<4, y<<4, z<<4), l.all())
			}
		}
	}
	for b.Loop() {
		l.Nearer(at(20, 72, 8), 2, 7, func(int32) int32 { return 0 })
	}
}
