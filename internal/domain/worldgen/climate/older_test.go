package climate

import (
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/older"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// olderPoints reads the biomes of a dimension of an older version.
func olderPoints(tb testing.TB, v, dimension string, seed int64) *Points {
	tb.Helper()
	root := oracle.Dir(tb)
	files, err := older.Open(density.Dir(filepath.Join(root, v)), "minecraft:"+dimension)
	if err != nil {
		tb.Fatal(err)
	}
	raw, err := files.JSON("noise_settings", "minecraft:"+dimension)
	if err != nil {
		tb.Fatal(err)
	}
	var s struct {
		Legacy bool                       `json:"legacy_random_source"`
		Router map[string]json.RawMessage `json:"noise_router"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		tb.Fatal(err)
	}
	d, err := versionpack.Load(versionpack.Options{Pack: filepath.Join(root, "gvp", v+".gvp"), Bundle: filepath.Join(root, "gvp", v+".gvpd")})
	if err != nil {
		tb.Skip(err)
	}
	var points []Point
	var biomes []uint16
	for _, c := range d.Climates[dimension] {
		var p Point
		for k := range c.Min {
			p.Min[k], p.Max[k] = int64(c.Min[k]), int64(c.Max[k])
		}
		p.Min[6], p.Max[6] = int64(c.Offset), int64(c.Offset)
		points, biomes = append(points, p), append(biomes, uint16(c.Biome))
	}
	b := density.NewBuilder(density.Config{Seed: seed, Legacy: s.Legacy, Files: files})
	var functions [6]*density.Function
	var precise [6]density.Precise
	for i, name := range [6]string{"temperature", "vegetation", "continents", "erosion", "depth", "ridges"} {
		if functions[i], err = b.Function(s.Router[name]); err != nil {
			tb.Fatal(err)
		}
		if d, ok := files.(interface{ Doubles() bool }); !ok || !d.Doubles() {
			continue
		}
		if precise[i], err = b.Precise(s.Router[name]); err != nil {
			tb.Fatal(err)
		}
	}
	if !older.Is(files) {
		return NewPoints(functions, points, biomes)
	}
	return NewOlderPoints(functions, precise, points, biomes)
}

// TestOlderClimate compares the whole numbers that the search for a biome sees with those of the doubles that the game gave. Without doubles some of them are one off.
func TestOlderClimate(t *testing.T) {
	root := oracle.Dir(t)
	pts := oracle.Lines(t, "pts-b3.txt")
	for _, dimension := range []string{"nether", "overworld"} {
		p := olderPoints(t, "26.2", dimension, 1234)
		for part, name := range []string{"temperature", "vegetation", "continents", "erosion", "depth", "ridges"} {
			file := filepath.Join("out", "26.2", "router", dimension+"-"+name+".txt")
			if _, err := os.Stat(filepath.Join(root, file)); err != nil {
				continue // the nether has two
			}
			wrong, without, far := 0, 0, 0.0
			for i, line := range oracle.Lines(t, file) {
				bits, err := strconv.ParseUint(line, 16, 64)
				if err != nil {
					t.Fatal(err)
				}
				exact := math.Float64frombits(bits)
				want := int64(float32(exact) * 10000)
				v := noise.Volume{SX: 1, SY: 1, SZ: 1}
				if _, err := fmt.Sscan(pts[i], &v.X, &v.Y, &v.Z); err != nil {
					t.Fatal(err)
				}
				one := [1]float32{p.Functions[part].At(v.X, v.Y, v.Z)}
				far = max(far, math.Abs(float64(one[0])-exact)*10000/rounds(float64(one[0])))
				if int64(one[0]*10000) != want {
					without++
				}
				if p.settle(part, &v, one[:]); int64(one[0]*10000) != want {
					wrong++
				}
			}
			t.Logf("%s: %d of %d numbers differ, and %d without doubles, which are off by at most %.2f of what is looked at again", dimension+" "+name, wrong, len(pts), without, far)
			if wrong > 0 || far > 0.5 && part != depth {
				t.Errorf("%s: %d numbers differ, rounding takes up to %.2f", dimension+" "+name, wrong, far)
			}
		}
	}
}

// TestSettledColumns compares whole columns with the doubles themselves, which agree with those of the game.
func TestSettledColumns(t *testing.T) {
	p := olderPoints(t, "26.2", "overworld", 1234)
	v := noise.Volume{Y: -64, SX: 2, SY: 96, SZ: 3, DX: 4, DY: 4, DZ: 4}
	r := random.NewXoroshiro(4)
	wrong, without, n := 0, 0, 0
	for range 400 {
		v.X, v.Z = (r.IntN(20000)-10000)*4, (r.IntN(20000)-10000)*4
		for _, part := range []int{depth, 3} {
			var c density.Context
			c.Reset()
			values := make([]float32, v.Len())
			p.Functions[part].Fill(&c, v, values)
			before := slices.Clone(values)
			p.settle(part, &v, values)
			for i, one := range values {
				column, y := int32(i)/v.SY, int32(i)%v.SY
				want := int64(float32(p.Precise[part](v.X+column/v.SZ*v.DX, v.Y+y*v.DY, v.Z+column%v.SZ*v.DZ)) * 10000)
				if int64(one*10000) != want {
					wrong++
				}
				if int64(before[i]*10000) != want {
					without++
				}
				n++
			}
		}
	}
	t.Logf("%d of %d numbers differ, and %d before", wrong, n, without)
	if wrong > 0 || without == 0 {
		t.Errorf("%d of %d numbers differ, and %d before", wrong, n, without)
	}
}

// TestOlderBiomes compares biomes that the game looked up one after the other: 2.25 million of the nether and 900,000 of the overworld of 26.2, and 1.2 million of the overworld of
// 26.3. Some hang on the last digits of the climate, and some on the shape of the tree, which decides between equally near ones.
func TestOlderBiomes(t *testing.T) {
	for _, s := range []struct {
		version, dimension string
		box                noise.Volume // in cubes of four blocks
		slices             int32        // that are compared
		byHeight           bool         // the file goes by y, z and x and not by x, z and y, and has seven numbers in front
	}{
		{"26.2", "nether", noise.Volume{X: -3000, Y: 0, Z: -3000, SX: 1500, SY: 1, SZ: 1500, DX: 4, DY: 4, DZ: 4}, 1500, false},
		{"26.2", "overworld", noise.Volume{X: -3000, Y: -8, Z: -3000, SX: 1000, SY: 6, SZ: 1000, DX: 6, DY: 6, DZ: 6}, 150, false},
		{"26.3", "overworld", noise.Volume{X: -3000, Y: -8, Z: -3000, SX: 1000, SY: 6, SZ: 200, DX: 6, DY: 6, DZ: 6}, 1000, true},
	} {
		t.Run(s.version+"/"+s.dimension, func(t *testing.T) {
			t.Parallel()
			f, err := os.Open(filepath.Join(oracle.Dir(t), "out", s.version, "biome-"+s.dimension+".bin"))
			if err != nil {
				t.Skip(err)
			}
			defer f.Close()
			z, err := gzip.NewReader(f)
			if err != nil {
				t.Fatal(err)
			}
			if s.byHeight {
				if _, err := io.CopyN(io.Discard, z, 7*4); err != nil {
					t.Fatal(err)
				}
			}
			want := make([]uint16, s.slices*s.box.SY*s.box.SZ)
			if err := binary.Read(z, binary.BigEndian, want); err != nil {
				t.Fatal(err)
			}
			p := olderPoints(t, s.version, s.dimension, 1234)
			v := noise.Volume{X: s.box.X << 2, Y: s.box.Y << 2, Z: s.box.Z << 2, SX: 1, SY: s.box.SY, SZ: s.box.SZ, DX: s.box.DX << 2, DY: s.box.DY << 2, DZ: s.box.DZ << 2}
			values, target := make([]float32, v.Len()), make([][6]int64, len(want))
			var c density.Context
			for x := range s.slices {
				v.X = (s.box.X + x*s.box.DX) << 2
				for part, f := range p.Functions {
					c.Reset()
					f.Fill(&c, v, values)
					p.settle(part, &v, values)
					for i, one := range values {
						at := int(x)*len(values) + i
						if s.byHeight {
							at = (i%int(v.SY)*int(v.SZ)+i/int(v.SY))*int(s.slices) + int(x)
						}
						target[at][part] = int64(one * 10000)
					}
				}
			}
			wrong, alone, last := 0, 0, -1 // the search begins with what it found before
			for i, want := range want {
				if last = p.Tree.Find(&target[i], last); p.Biomes[last] != want {
					wrong++
				}
				if p.Biomes[p.Tree.Find(&target[i], -1)] != want {
					alone++
				}
			}
			t.Logf("%d of %d biomes differ, and %d when each is looked up alone", wrong, len(want), alone)
			if wrong > 0 {
				t.Errorf("%d of %d biomes differ", wrong, len(want))
			}
		})
	}
}

// TestParting compares chunks that were chosen because the order in which the cells are looked up decides about their biomes. The lists come from a search over 36,000 chunks.
func TestParting(t *testing.T) {
	for _, version := range []string{"26.3", "26.2", "26.1.2", "1.21.11"} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			folder := filepath.Join("out", version, "e", "part")
			files, _ := filepath.Glob(filepath.Join(oracle.Dir(t), folder, "*.bin"))
			if len(files) == 0 {
				t.Skip("no samples")
			}
			source := olderPoints(t, version, "overworld", 1234)
			var c density.Context
			wrong, n := 0, 0
			for _, f := range files {
				oracle.Each(t, filepath.ToSlash(filepath.Join(folder, filepath.Base(f))), func(w *oracle.Chunk) {
					c.Reset()
					tall := int32(len(w.Biomes) / 16)
					got := source.chunk(&c, new(chunkCells), w.X, w.Z, w.Bottom, tall)
					for i, b := range w.Biomes {
						if n++; got[int32(i&3<<2|i>>2&3)*tall+int32(i>>4)] != b {
							wrong++
						}
					}
				})
			}
			t.Logf("%d of %d cells in %d chunks differ", wrong, n, len(files))
			if wrong > 0 {
				t.Errorf("%d of %d cells differ", wrong, n)
			}
		})
	}
}

// TestPartingBlocks does the same for 26.4.1, whose chunks keep the biome of each block. Some of them have it from a cell of a neighbour, which has looked it up in its own order.
func TestPartingBlocks(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join(oracle.Dir(t), "out", "26.4.1", "e", "part", "*.bin"))
	if len(files) == 0 {
		t.Skip("no samples")
	}
	p, zoom := olderPoints(t, "26.4.1", "overworld", 1234), NewZoomer(1234)
	var c density.Context
	cells := make([]uint16, Size(384))
	got, want := make([]uint16, 384<<8), make([]uint16, 384<<8)
	wrong := 0
	for _, name := range files {
		f, err := os.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		var at [4]int32 // x, z, the lowest block and the height
		z, err := gzip.NewReader(f)
		if err == nil {
			err = errors.Join(binary.Read(z, binary.BigEndian, &at), binary.Read(z, binary.BigEndian, want))
		}
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		c.Reset()
		p.Cells(&c, at[0], at[1], -64, 384, cells)
		zoom.Spread(at[0], at[1], -64, 384, cells, got)
		for i := range got {
			if got[i] != want[i] {
				wrong++
			}
		}
	}
	t.Logf("%d of %d blocks in %d chunks differ", wrong, len(files)*len(want), len(files))
	if wrong > 0 {
		t.Errorf("%d blocks differ", wrong)
	}
}

// TestSquare compares squares of cells with a search that looks up one cell after the other and begins with the find before.
func TestSquare(t *testing.T) {
	for _, version := range []string{"26.4.1", "26.3", "26.2"} {
		for _, dimension := range []string{"overworld", "nether"} {
			p := olderPoints(t, version, dimension, 1234)
			const wide = 57
			var c density.Context
			out := make([]uint16, wide*wide)
			alone := 0
			for _, at := range [][2]int32{{0, 0}, {-3724, 3316}, {14896, -13280}, {100001, 7}, {-4096, -6108}, {500, -999}} {
				c.Reset()
				Square(p, &c, at[0], at[1], wide, out)
				last := -1
				for i, got := range out {
					x, z := at[0]+int32(i%wide), at[1]+int32(i/wide)
					target := p.climate(x, 0, z)
					if last = p.Tree.Find(&target, last); got != p.Biomes[last] {
						t.Fatalf("%s %s: the biome %d at %d %d, want %d", version, dimension, got, x, z, p.Biomes[last])
					}
					if p.At(x, 0, z) != got {
						alone++
					}
				}
			}
			t.Logf("%s %s: %d cells have another biome when each is looked up alone", version, dimension, alone)
		}
	}
}
