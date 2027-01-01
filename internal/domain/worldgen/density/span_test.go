package density

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// TestOpen compares the ground of whole chunks with what Open and BeginBelow say about it.
func TestOpen(t *testing.T) {
	f := goldenFunction(t, "ow_final_density")
	b, c, far := f.Blocks(), &Context{}, 0
	for _, v := range []noise.Volume{chunkVolume(3, -7), chunkVolume(-1000, 5), chunkVolume(64, 64), chunkVolume(-800, 2100), chunkVolume(931, -830)} {
		c.Reset()
		want := make([]float32, v.Len())
		f.Fill(c, v, want)
		top := -1 // the highest layer of cells with something of the ground
		for i, w := range want {
			if w > 0 {
				top = max(top, i%int(v.SY)/int(b.Y))
			}
		}
		c.Reset()
		open := b.Open(c, v)
		if int(open) <= top {
			t.Errorf("nothing from layer %d on, but there is ground in layer %d", open, top)
		}
		far = max(far, int(open)-top)
		b.BeginBelow(c, v, open)
		for x := range b.SX {
			for z := range b.SZ {
				for y := range b.SY {
					b.Go(x, y, z)
					low, high := b.Bounds()
					for i, got := range b.Values() {
						w := want[v.Index(x*b.X+int32(i)/(b.Z*b.Y), y*b.Y+int32(i)%b.Y, z*b.Z+int32(i)/b.Y%b.Z)]
						if y < open && math.Float32bits(got+0) != math.Float32bits(w+0) {
							t.Fatalf("got %v, want %v", got, w)
						}
						if got < low || got > high || y >= open && (got >= 0 || w >= 0) {
							t.Fatalf("%v for %v between %v and %v", got, w, low, high)
						}
					}
				}
			}
		}
	}
	if far > 14 {
		t.Errorf("there are up to %d layers of air that Open does not see", far)
	}
	t.Logf("at most %d layers of air are not seen", far)

	// Ground that may be anywhere, and a beard.
	all := chunkVolume(3, -7)
	c.Beard = everywhere{}
	if open := b.Open(c, all); open != all.SY/b.Y {
		t.Errorf("nothing from layer %d on, where a structure may have put ground", open)
	}
}

// everywhere is a beard that changes all there is.
type everywhere struct{}

func (everywhere) Near(*noise.Volume) bool { return true }
func (everywhere) Fill(_ *noise.Volume, out []float32) {
	for i := range out {
		out[i] = 1
	}
}
