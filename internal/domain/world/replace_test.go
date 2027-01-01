package world

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Replace has to leave exactly what the same changes one by one leave.
func TestReplaceIsLikeManySets(t *testing.T) {
	w, slots := testWorld(t, 4)
	a, b := addColumn(t, w, 0, 0), addColumn(t, w, 1, 0)
	r := seeded(9, 9)
	writes := 0
	w.Watch(func(x, _, _ int32) {
		if x == 1 {
			writes++
		}
	})
	for round := range 200 {
		section := 1 + r.IntN(4)
		var cells [Volume]uint16
		b.Blocks(section).Unpack(cells[:])
		share := []int{1, 40, 500, Volume}[r.IntN(4)]
		for range share {
			i := r.IntN(Volume)
			v := uint16(r.IntN(named))
			if r.IntN(2) == 0 {
				v = uint16(air)
			}
			if share == Volume && round%3 == 0 {
				v = uint16(round % named)
			}
			cells[i] = v
		}
		want := 0
		for i, v := range cells {
			if p := (geom.BlockPos{X: int32(i & 15), Y: w.Dim.MinY + int32(section-1)<<4 + int32(i>>8), Z: int32(i >> 4 & 15)}); true {
				if old, ok := w.Set(p, registry.State(v)); !ok {
					t.Fatal("no memory")
				} else if uint16(old) != v {
					want++
				}
			}
		}
		before := writes
		n, ok := b.Replace(section, &cells)
		if !ok || n != want || writes-before != min(n, 1) {
			t.Fatalf("replaced %d of %d with %d writes, %v", n, want, writes-before, ok)
		}
		for i, v := range cells {
			if got := b.StateAt(section, i); got != registry.State(v) {
				t.Fatalf("cell %d is %d, want %d", i, got, v)
			}
		}
		if a.Heights != b.Heights {
			t.Fatal("the height maps differ")
		}
		if a.ChangedSections() != b.ChangedSections() || a.RelightSections() != b.RelightSections() {
			t.Fatal("other sections are marked")
		}
		changed, unlit := a.ChangedSections(), a.RelightSections()
		for s := range len(a.Sec) {
			if changed.Has(s) && *a.ChangedCells(s) != *b.ChangedCells(s) {
				t.Fatal("other cells are marked as changed")
			}
			if unlit.Has(s) && *a.RelightCells(s) != *b.RelightCells(s) {
				t.Fatal("other cells wait for light")
			}
		}
		checkColumn(t, b)
		if round%7 == 0 {
			w.ClearChanges()
			slots.Reclaim()
		}
	}
	if _, ok := b.Replace(1, &[Volume]uint16{5: 60000}); ok {
		t.Error("an unknown state was accepted")
	}
	if _, ok := b.Replace(0, &[Volume]uint16{}); ok {
		t.Error("the section below the world has blocks")
	}
}

// A copy that somebody made of blocks which were taken back is no longer right, although nothing has changed in the end.
func TestReplaceWithoutMemory(t *testing.T) {
	w, slots := testWorld(t, 4)
	c := addColumn(t, w, 0, 0)
	for i := range int32(16) { // as many as the smallest palette holds
		if _, ok := w.Set(geom.BlockPos{X: i, Y: w.Dim.MinY}, registry.State(i)); !ok {
			t.Fatal("no memory at the start")
		}
	}
	slots.Reclaim()
	slots.free = [Classes][]Ref{}
	slots.mem = slots.mem[:slots.next*8]
	var before, cells [Volume]uint16
	c.Blocks(1).Unpack(before[:])
	cells = before
	cells[100], cells[200] = 3, 16
	w.ClearChanges()
	seen := 0
	w.Watch(func(_, _, _ int32) {
		if seen++; c.StateAt(1, 100) != registry.State(before[100]) {
			t.Error("somebody heard of it before the blocks were back")
		}
	})
	if _, ok := c.Replace(1, &cells); ok {
		t.Fatal("replaced without memory")
	}
	c.Blocks(1).Unpack(cells[:])
	if cells != before || seen != 1 || c.ChangedSections() != (Sections{}) {
		t.Fatalf("heard of %d changes, %v are left", seen, c.ChangedSections())
	}
	checkColumn(t, c)
}
