package terrain

import (
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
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

// TestTopsAreSettled has both ways of looking at a column ask for doubles where the density is close to zero, as versions before 26.4 do. Made up doubles that
// turn about half of these blocks around show that neither of them forgets to ask.
func TestTopsAreSettled(t *testing.T) {
	d, _ := dimension(t, "overworld")
	plain, err := d.NewHeights()
	if err != nil {
		t.Fatal(err)
	}
	w := *d.World
	other := *d
	other.World = &w
	w.near = density.Surely * 0.9
	w.precise = func(x, y, z int32) float64 {
		if (x*31+y*17+z*7)&4 == 0 {
			return 0.25
		}
		return -0.25
	}
	h, err := other.NewHeights()
	if err != nil {
		t.Fatal(err)
	}
	r := rand.New(rand.NewPCG(5, 6))
	turned := 0
	for range 1500 {
		x, z := r.Int32N(40000)-20000, r.Int32N(40000)-20000
		floor := d.Bottom
		for y := d.Top - 1; y >= d.Bottom; y-- {
			if h.State(x, y, z) == Solid {
				floor = y + 1
				break
			}
		}
		if got := h.Free(x, z, true); got != floor {
			t.Fatalf("%d %d: %d from above, %d in the whole column", x, z, got, floor)
		}
		if plain.Free(x, z, true) != floor {
			turned++
		}
	}
	if turned < 10 {
		t.Errorf("the doubles change only %d of 1500 columns, so this says little", turned)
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
