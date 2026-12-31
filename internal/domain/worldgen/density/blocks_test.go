package density

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// TestBlocksLikeFill computes whole chunks both ways, and asks whether the bounds of each cell hold.
func TestBlocksLikeFill(t *testing.T) {
	for _, name := range []string{"ow_final_density", "ow_ore_vein_toggle", "ow_caves_noodle", "upscale_xz", "ow_sloped_cheese"} {
		f := goldenFunction(t, name)
		b := f.Blocks()
		c, decided, cells := &Context{}, 0, 0
		for _, v := range []noise.Volume{chunkVolume(3, -7), chunkVolume(-1000, 5), chunkVolume(64, 64)} {
			if name == "ow_sloped_cheese" {
				v.SY = 32 // it has nothing but costly noise for each block
			}
			c.Reset()
			want := make([]float32, v.Len())
			f.Fill(c, v, want)
			b.Begin(c, v)
			for x := range b.SX {
				for z := range b.SZ {
					for y := range b.SY {
						b.Go(x, y, z)
						low, high := b.Bounds()
						if cells++; low > 0 || high <= 0 {
							decided++
						}
						for i, got := range b.Values() {
							bx, by, bz := x*b.X+int32(i)/(b.Z*b.Y), y*b.Y+int32(i)%b.Y, z*b.Z+int32(i)/b.Y%b.Z
							w := want[v.Index(bx, by, bz)]
							if math.Float32bits(got+0) != math.Float32bits(w+0) {
								t.Fatalf("%s at %d %d %d: got %v, want %v", name, bx, by, bz, got, w)
							}
							if w < low || w > high {
								t.Fatalf("%s at %d %d %d: %v is not between %v and %v", name, bx, by, bz, w, low, high)
							}
						}
					}
				}
			}
		}
		if name == "ow_final_density" && decided < cells*6/10 {
			t.Errorf("only %d of %d cells are decided by their corners", decided, cells)
		}
	}
}
