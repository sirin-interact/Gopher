package density

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

func goldenFunction(tb testing.TB, name string) *Function {
	tb.Helper()
	raw, err := os.ReadFile(filepath.Join(oracle.Dir(tb), "df", "op", name+".json"))
	if err != nil {
		tb.Fatal(err)
	}
	f, err := NewBuilder(Config{Seed: 1234, Files: Dir(filepath.Join(oracle.Dir(tb), "26.4.1"))}).Function(raw)
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// sameAsGame fills a volume and compares it with a file, whose lines are by y, z and x.
func sameAsGame(t *testing.T, f *Function, v noise.Volume, file string) {
	t.Helper()
	out := make([]float32, v.Len())
	f.Fill(&Context{}, v, out)
	lines := oracle.Lines(t, file)
	i, bad, first := 0, 0, ""
	for y := range v.SY {
		for z := range v.SZ {
			for x := range v.SX {
				want, got := oracle.Float32(t, lines[i]), out[v.Index(x, y, z)]
				if i++; got != want {
					if bad++; bad == 1 {
						first = fmt.Sprintf("%d %d %d: want %v, got %v", x, y, z, want, got)
					}
				}
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d of %d differ, the first at %s", bad, i, first)
	}
}

func TestFillLikeTheGame(t *testing.T) {
	volumes := map[string]noise.Volume{
		"a": {X: -160, Y: 0, Z: 320, SX: 16, SY: 48, SZ: 16, DX: 1, DY: 1, DZ: 1},
		"b": {X: -157, Y: -13, Z: 325, SX: 7, SY: 21, SZ: 9, DX: 1, DY: 1, DZ: 1},
		"c": {X: -160, Y: -16, Z: 320, SX: 5, SY: 25, SZ: 5, DX: 4, DY: 2, DZ: 4},
		"d": {X: -155, Y: -37, Z: 326, SX: 1, SY: 100, SZ: 1, DX: 1, DY: 1, DZ: 1},
	}
	for _, name := range []string{"upscale", "upscale_xz", "ow_caves_noodle", "ow_chunk_surface_level"} {
		f := goldenFunction(t, name)
		for k, v := range volumes {
			t.Run(name+"-"+k, func(t *testing.T) { sameAsGame(t, f, v, "out/26.4.1/v/"+name+"-"+k+".txt") })
		}
	}
	raw, err := os.ReadFile(filepath.Join(oracle.Dir(t), "fd-chunks.json"))
	if err != nil {
		t.Fatal(err)
	}
	var chunks [][2]int32
	if err := json.Unmarshal(raw, &chunks); err != nil {
		t.Fatal(err)
	}
	for name, function := range map[string]string{"fd": "ow_final_density", "toggle": "ow_ore_vein_toggle"} {
		f := goldenFunction(t, function)
		for i, c := range chunks {
			t.Run(fmt.Sprint(name, i), func(t *testing.T) {
				t.Parallel()
				sameAsGame(t, f, chunkVolume(c[0], c[1]), fmt.Sprintf("out/26.4.1/v/%s-%d.txt", name, i))
			})
		}
	}
}

func chunkVolume(cx, cz int32) noise.Volume {
	return noise.Volume{X: cx * 16, Y: -64, Z: cz * 16, SX: 16, SY: 384, SZ: 16, DX: 1, DY: 1, DZ: 1}
}

// TestFillLikeAt takes every function of the game that has no upscale.
func TestFillLikeAt(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(oracle.Dir(t), "df", "op", "*.json"))
	c, n := &Context{}, 0
	for _, file := range files {
		name := filepath.Base(file[:len(file)-len(".json")])
		if skipped(name) {
			continue
		}
		f := goldenFunction(t, name)
		if hasUpscale(f) {
			continue
		}
		n++
		for _, v := range []noise.Volume{
			{X: -5000, Y: -61, Z: 777, SX: 5, SY: 19, SZ: 3, DX: 7, DY: 20, DZ: 9},
			{X: 12, Y: 100, Z: -12, SX: 3, SY: 1, SZ: 4, DX: 1, DY: 1, DZ: 1},
		} {
			out := make([]float32, v.Len())
			for range 2 { // the second time with values that are known already
				f.Fill(c, v, out)
				each(&v, func(i int, x, y, z int32) {
					if want := f.At(x, y, z); math.Float32bits(out[i]) != math.Float32bits(want) && (want == want || out[i] == out[i]) {
						t.Fatalf("%s at %d %d %d: got %v, want %v", name, x, y, z, out[i], want)
					}
				})
			}
			c.Reset()
		}
	}
	if n < 50 {
		t.Errorf("only %d functions", n)
	}
}

func hasUpscale(f *Function) bool {
	for n := range f.traits {
		if _, ok := n.(*upscale); ok {
			return true
		}
	}
	return false
}

func TestFillIsQuiet(t *testing.T) {
	f := goldenFunction(t, "ow_final_density")
	c, v := &Context{}, chunkVolume(3, -7)
	out := make([]float32, v.Len())
	f.Fill(c, v, out)
	if n := testing.AllocsPerRun(3, func() { c.Reset(); f.Fill(c, v, out) }); n > 32 { // a few closures, no buffers
		t.Errorf("%v allocations for a chunk", n)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			mine := make([]float32, v.Len())
			f.Fill(&Context{}, v, mine)
			for i := range mine {
				if mine[i] != out[i] {
					t.Error("another goroutine computed something else")
					return
				}
			}
		})
	}
	wg.Wait()
}

func BenchmarkFillChunk(b *testing.B) {
	f := goldenFunction(b, "ow_final_density")
	c := &Context{}
	out := make([]float32, 98304)
	i := int32(0)
	for b.Loop() {
		c.Reset()
		f.Fill(c, chunkVolume(i, -i), out)
		i++
	}
}
