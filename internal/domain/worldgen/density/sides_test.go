package density

import (
	"math"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// TestSides makes chunks next to each other in several orders and heights, and by many at once, and compares them with chunks that are made alone.
func TestSides(t *testing.T) {
	for _, name := range []string{"ow_final_density", "ow_caves_noodle", "ow_ore_vein_toggle"} {
		f := goldenFunction(t, name)
		f.Blocks()
		if f.sides == nil {
			t.Fatalf("%s keeps no sides", name)
		}
		want := map[[2]int32][]float32{}
		for x := range int32(4) {
			for z := range int32(4) {
				c, v := &Context{}, chunkVolume(x-2, z+62)
				out := make([]float32, v.Len())
				f.Fill(c, v, out)
				want[[2]int32{x, z}] = out
			}
		}
		check := func(b *Blocks, c *Context, x, z, layers int32) {
			v := chunkVolume(x-2, z+62)
			c.Reset()
			b.BeginBelow(c, v, layers)
			for cx := range b.SX {
				for cz := range b.SZ {
					for cy := range layers {
						b.Go(cx, cy, cz)
						for i, got := range b.Values() {
							w := want[[2]int32{x, z}][v.Index(cx*b.X+int32(i)/(b.Z*b.Y), cy*b.Y+int32(i)%b.Y, cz*b.Z+int32(i)/b.Y%b.Z)]
							if math.Float32bits(got+0) != math.Float32bits(w+0) {
								t.Errorf("%s: %v in chunk %d %d, want %v", name, got, x, z, w)
								return
							}
						}
					}
				}
			}
		}
		var g sync.WaitGroup
		for w := range int32(4) {
			g.Go(func() {
				b, c := f.Blocks(), &Context{}
				for n := range int32(32) {
					at := (n*(2*w+1) + w*5) % 16 // each goes its own way
					check(b, c, at/4, at%4, 12+(n*7+w)%5*9)
				}
			})
		}
		g.Wait()
	}
}

// BenchmarkBegin computes the corners of chunks in rows.
func BenchmarkBegin(b *testing.B) {
	f := goldenFunction(b, "ow_final_density")
	blocks, c := f.Blocks(), &Context{}
	n := int32(0)
	for b.Loop() {
		c.Reset()
		blocks.Begin(c, noise.Volume{X: n % 32 << 4, Y: -64, Z: n / 32 << 4, SX: 16, SY: 384, SZ: 16, DX: 1, DY: 1, DZ: 1})
		n++
	}
}
