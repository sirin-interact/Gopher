package climate

import (
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/older"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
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
			p.Min[k], p.Max[k] = int64(c.Min[k]), int64(c.Max[k])+1 // before 26.4 the end of a span belongs to it: without that 295 of the biomes below differ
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
		if precise[i], err = b.Precise(s.Router[name]); err != nil {
			tb.Fatal(err)
		}
	}
	p := NewPoints(functions, points, biomes)
	p.Precise = precise
	return p
}

// TestOlderClimate compares the whole numbers that the search for a biome sees with those of the doubles that the game gave. Without doubles some of them are one off.
func TestOlderClimate(t *testing.T) {
	root := oracle.Dir(t)
	p := olderPoints(t, "26.2", "nether", 1234)
	pts := oracle.Lines(t, "pts-b3.txt")
	for part, name := range []string{"temperature", "vegetation"} {
		file := filepath.Join("out", "26.2", "router", "nether-"+name+".txt")
		if _, err := os.Stat(filepath.Join(root, file)); err != nil {
			t.Skip(err)
		}
		wrong, without := 0, 0
		for i, line := range oracle.Lines(t, file) {
			bits, err := strconv.ParseUint(line, 16, 64)
			if err != nil {
				t.Fatal(err)
			}
			want := int64(float32(math.Float64frombits(bits)) * 10000)
			v := noise.Volume{SX: 1, SY: 1, SZ: 1}
			if _, err := fmt.Sscan(pts[i], &v.X, &v.Y, &v.Z); err != nil {
				t.Fatal(err)
			}
			one := [1]float32{p.Functions[part].At(v.X, v.Y, v.Z)}
			if int64(one[0]*10000) != want {
				without++
			}
			if p.settle(part, &v, one[:]); int64(one[0]*10000) != want {
				wrong++
			}
		}
		t.Logf("%s: %d of %d numbers differ, and %d without doubles", name, wrong, len(pts), without)
		if wrong > 0 {
			t.Errorf("%s: %d numbers differ", name, wrong)
		}
	}
}

// TestOlderBiomes compares 2.25 million biomes of the nether of 26.2, one in every fourth cube of four blocks.
func TestOlderBiomes(t *testing.T) {
	const first, step, wide = -3000, 4, 1500
	f, err := os.Open(filepath.Join(oracle.Dir(t), "out", "26.2", "biome-nether.bin"))
	if err != nil {
		t.Skip(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	in := bufio.NewReader(z)
	p := olderPoints(t, "26.2", "nether", 1234)
	q := NewPoints(p.Functions, nil, nil)
	q.Tree, q.Biomes = p.Tree, p.Biomes
	wrong, without, alone := 0, 0, 0
	last, other := -1, -1 // the search begins with what it found before, which decides between equally near biomes
	find := func(p *Points, x, z int32, last int) int {
		v := noise.Volume{X: x << 2, Z: z << 2, SX: 1, SY: 1, SZ: 1}
		var t [6]int64
		for i, f := range p.Functions {
			one := [1]float32{f.At(v.X, 0, v.Z)}
			p.settle(i, &v, one[:])
			t[i] = int64(one[0] * 10000)
		}
		return p.Tree.Find(&t, last)
	}
	for x := range int32(wide) {
		for z := range int32(wide) {
			var b [2]byte
			if _, err := in.Read(b[:1]); err != nil {
				t.Fatal(err)
			}
			if _, err := in.Read(b[1:]); err != nil {
				t.Fatal(err)
			}
			want := binary.BigEndian.Uint16(b[:])
			if last = find(p, first+x*step, first+z*step, last); p.Biomes[last] != want {
				wrong++
			}
			if other = find(q, first+x*step, first+z*step, other); p.Biomes[other] != want {
				without++
			}
			if p.At(first+x*step, 0, first+z*step) != want {
				alone++
			}
		}
	}
	t.Logf("%d of %d biomes differ, %d without the doubles and %d when each is looked up alone", wrong, wide*wide, without, alone)
	if wrong > 0 {
		t.Errorf("%d of %d biomes differ", wrong, wide*wide)
	}
}
