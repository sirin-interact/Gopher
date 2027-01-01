package terrain

import (
	"math/rand/v2"
	"testing"
)

// TestTopsOfColumns compares the heights, which are looked for from above, with whole columns: on land, over oceans, above aquifers in
// mountains, in the nether and at the edge of the islands of the end.
func TestTopsOfColumns(t *testing.T) {
	for _, name := range []string{"overworld", "nether", "end"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d, _ := dimension(t, name)
			h, err := d.NewHeights()
			if err != nil {
				t.Fatal(err)
			}
			whole, err := d.NewHeights()
			if err != nil {
				t.Fatal(err)
			}
			r := rand.New(rand.NewPCG(1, 2))
			wet, empty, n := 0, 0, 0
			for range 150 {
				far := int32(3000)
				if name != "end" {
					far = 200000
				}
				x, z := r.Int32N(2*far)-far, r.Int32N(2*far)-far
				for range 8 { // some of them in the same chunk, and some of those in the same cell
					x, z := x+r.Int32N(20), z+r.Int32N(20)
					all, floor := d.Bottom, d.Bottom
					for y := d.Top - 1; y >= d.Bottom && floor == d.Bottom; y-- {
						s := whole.State(x, y, z)
						if s != d.Air && all == d.Bottom {
							all = y + 1
						}
						if s == Solid {
							floor = y + 1
						}
					}
					first := r.Int32N(2) == 0
					for _, below := range [3]bool{first, !first, first} {
						want := all
						if below {
							want = floor
						}
						if got := h.Free(x, z, below); got != want {
							t.Fatalf("%d %d, floor %v: %d, want %d", x, z, below, got, want)
						}
					}
					n++
					if all != floor {
						wet++
					}
					if all == d.Bottom {
						empty++
					}
				}
			}
			t.Logf("%d columns, %d with a fluid on top, %d empty", n, wet, empty)
		})
	}
}

func BenchmarkTop(b *testing.B) {
	d, _ := dimension(b, "overworld")
	h, err := d.NewHeights()
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := int32(0); b.Loop(); i++ {
		clear(h.tops)
		h.Free(i*9%4096, i*9/4096*9, false)
	}
}
