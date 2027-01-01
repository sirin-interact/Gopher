package world

import (
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestBlockIndex(t *testing.T) {
	w, _ := testWorld(t, 2)
	d := &registry.Data{Blocks: []registry.Block{{First: stone}, {First: water}}}
	stones := NewBlockSet(d, func(b *registry.Block, _ registry.ID) bool { return b.First == stone })
	both := NewBlockSet(d, func(*registry.Block, registry.ID) bool { return true })
	var index BlockIndex
	var cells [Volume]uint16
	c := w.Dim.NewColumn(geom.ChunkPos{X: -1, Z: 2})
	check := func() {
		t.Helper()
		for _, set := range []*BlockSet{stones, both} {
			var want []uint16
			for i, v := range cells {
				if v == stone || set == both && v == water {
					want = append(want, uint16(i))
				}
			}
			for range 2 {
				if got := index.Matches(c, 1, set); !slices.Equal(got, want) {
					t.Fatalf("revision %d: got %d matches, want %d in cell order", c.Sec[1].Rev, len(got), len(want))
				}
			}
		}
	}
	// A column being read from disk can be filled again without changing Rev.
	cells[15] = stone
	must(t, c.Fill(1, &cells))
	check()
	cells[15], cells[1] = water, stone
	must(t, c.Fill(1, &cells))
	check()
	must(t, w.Add(c))
	check()
	w.Remove(c.Pos)
	// The same coordinates, palette and revision, but different positions.
	c = w.Dim.NewColumn(geom.ChunkPos{X: -1, Z: 2})
	cells[1], cells[25] = air, stone
	must(t, c.Fill(1, &cells))
	must(t, w.Add(c))
	check()
	dice := seeded(31, 7)
	for _, size := range []int{1, 4, 80, 4096, 2} {
		for i := range cells {
			cells[i] = uint16(1 + dice.IntN(size))
		}
		if _, ok := c.Replace(1, &cells); !ok {
			t.Fatal("could not replace section")
		}
		check()
		for range 20 {
			i := dice.IntN(Volume)
			cells[i] = uint16(dice.IntN(4))
			if _, ok := w.Set(c.Spot(1, i), registry.State(cells[i])); !ok {
				t.Fatal("could not change block")
			}
			check()
		}
	}
}

func TestBlockIndexDropsOldSections(t *testing.T) {
	w, _ := testWorld(t, 1)
	d := &registry.Data{Blocks: []registry.Block{{First: stone}}}
	set := NewBlockSet(d, func(*registry.Block, registry.ID) bool { return true })
	var index BlockIndex
	for i := range 2 * rememberedSections {
		c := addColumn(t, w, 0, 0)
		if _, ok := w.Set(c.Spot(1, i%Volume), stone); !ok {
			t.Fatal("could not change block")
		}
		if got := index.Matches(c, 1, set); len(got) != 1 || got[0] != uint16(i%Volume) {
			t.Fatalf("load %d: stale positions %v", i, got)
		}
		w.Remove(c.Pos)
		if n := len(index.entries); n > rememberedSections {
			t.Fatalf("kept %d sections", n)
		}
	}
}

func TestColumnsInRectangle(t *testing.T) {
	w, _ := testWorld(t, 1)
	for x := int32(-3); x <= 3; x++ {
		addColumn(t, w, x, 0)
	}
	for _, r := range []struct {
		low, high geom.ChunkPos
		want      int
	}{
		{geom.ChunkPos{X: -1}, geom.ChunkPos{X: 1}, 3},
		{geom.ChunkPos{X: 1}, geom.ChunkPos{X: -1}, 0},
		{geom.ChunkPos{Z: 1}, geom.ChunkPos{Z: 20}, 0},
		{geom.ChunkPos{X: math.MinInt32, Z: math.MinInt32}, geom.ChunkPos{X: math.MaxInt32, Z: math.MaxInt32}, 7},
	} {
		cols := w.Columns(r.low, r.high)
		if got := len(slices.Collect(cols)); got != r.want {
			t.Errorf("%v to %v: got %d, want %d", r.low, r.high, got, r.want)
		}
		for range cols {
			break
		}
	}
}
