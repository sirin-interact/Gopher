package terrain

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// raw fills a chunk with stone, fluids and air.
func raw(tb testing.TB, w *World, f *fluids, stone uint16, cx, cz int32) []uint16 {
	tb.Helper()
	v := noise.Volume{X: cx << 4, Y: w.Bottom, Z: cz << 4, SX: 16, SY: w.Top - w.Bottom, SZ: 16, DX: 1, DY: 1, DZ: 1}
	d := make([]float32, v.Len())
	w.Ground.Fill(&density.Context{}, v, d)
	out := make([]uint16, len(d))
	f.begin(cx, cz)
	for x := range int32(16) {
		for z := range int32(16) {
			for y := range v.SY {
				s, ground := f.at(v.X+x, v.Y+y, v.Z+z, d[v.Index(x, y, z)])
				if ground {
					s = stone
				}
				out[y<<8|z<<4|x] = s
			}
		}
	}
	return out
}

func TestFluidsLikeTheGame(t *testing.T) {
	w, palette := open(t, "overworld")
	stone, _ := palette.State("minecraft:stone", nil)
	for _, area := range []string{"a", "b", "c", "d"} {
		for _, c := range oracle.Chunks(t, "out/"+version+"/t/t1-"+area+".bin") {
			t.Run("", func(t *testing.T) {
				t.Parallel()
				f, err := w.newFluids(&density.Context{})
				if err != nil {
					t.Fatal(err)
				}
				bad := 0
				for i, got := range raw(t, w, f, stone, c.X, c.Z) {
					if want := c.States[i]; got != want {
						if bad++; bad == 1 {
							t.Errorf("%d %d %d: got %s, want %s", c.X<<4+int32(i&15), c.Bottom+int32(i>>8), c.Z<<4+int32(i>>4&15), palette.Names[got], palette.Names[want])
						}
					}
				}
				if bad > 0 {
					t.Errorf("%d blocks differ", bad)
				}
			})
		}
	}
}
