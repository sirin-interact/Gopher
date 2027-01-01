package climate

import (
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
)

// TestSpread compares whole chunks with single blocks, where every cell has another biome and where many have the same.
func TestSpread(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	const bottom, height = -64, 384
	for _, kinds := range []int{1, 2, 60000} { // of 1 only the cells that no block can reach are others
		for _, at := range [][2]int32{{0, 0}, {-7, 12}, {187000, -3}} {
			cells, out := make([]uint16, Size(height)), make([]uint16, height<<8)
			for i := range cells {
				if r.IntN(3) == 0 || kinds > 2 {
					cells[i] = uint16(r.IntN(kinds))
				}
			}
			if kinds == 1 {
				for x := int32(0); x < wide; x++ {
					cells[Index(x, 5, 0, height)], cells[Index(x, 7, wide-1, height)], cells[Index(0, 9, x, height)], cells[Index(wide-1, 11, x, height)] = 3, 4, 5, 6
				}
			}
			o := NewZoomer(99)
			o.Spread(at[0], at[1], bottom, height, cells, out)
			if b, one := Plain(height, cells); one != (kinds == 1) || one && b != 0 {
				t.Errorf("%d kinds: one biome is %v", kinds, one)
			}
			for i, got := range out {
				x, y, z := int32(i&15), int32(i>>8), int32(i>>4&15)
				a, b, c := Zoom(o.scrambled, at[0]*16+x, bottom+y, at[1]*16+z)
				b = min(max(b-bottom>>2, 0), height>>2-1)
				if want := cells[Index(a-at[0]*4+Around, b, c-at[1]*4+Around, height)]; got != want {
					t.Fatalf("block %d %d %d of chunk %v: got %d, want %d", x, y, z, at, got, want)
				}
			}
			if n := testing.AllocsPerRun(2, func() { o.Spread(at[0], at[1], bottom, height, cells, out) }); n > 0 {
				t.Errorf("%v allocations", n)
			}
		}
	}
}

// TestEndCells compares the cells of chunks of the end with single ones, near the middle and far away.
func TestEndCells(t *testing.T) {
	b := density.NewBuilder(density.Config{Seed: 1234, Legacy: true})
	for _, f := range []string{`{"type":"minecraft:end_outer_islands"}`, `{"type":"minecraft:add","left":{"type":"minecraft:gradient","axis":"y","from_coordinate":0,"to_coordinate":256,"from_value":-0.5,"to_value":0.5},"right":0.0}`} {
		erosion, err := b.Function([]byte(f))
		if err != nil {
			t.Fatal(err)
		}
		e := &End{Erosion: erosion, Middle: 1, Highlands: 2, Midlands: 3, Small: 4, Barrens: 5}
		out, seen := make([]uint16, Size(256)), map[uint16]bool{}
		for _, at := range [][2]int32{{0, 0}, {-3, 2}, {64, 0}, {45, 45}, {-64, 1}, {300, -511}, {-1000, 77}, {2000, 2000}} {
			e.Cells(nil, at[0], at[1], 0, 256, out)
			for x := range int32(wide) {
				for z := range int32(wide) {
					for y := range int32(64) {
						got := out[Index(x, y, z, 256)]
						if want := e.At(at[0]*4-Around+x, y, at[1]*4-Around+z); got != want {
							t.Fatalf("%d at %d %d %d of chunk %v, want %d", got, x, y, z, at, want)
						}
						seen[got] = true
					}
				}
			}
		}
		if len(seen) < 4 {
			t.Errorf("only the biomes %v", seen)
		}
	}
}
