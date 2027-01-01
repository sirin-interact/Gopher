package density

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/older"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// preciseVersions are those that compute density with doubles.
var preciseVersions = [...]string{"26.2", "26.1.2", "1.21.11"}

// withoutCells has the values of a function at each block instead of a mix of those at the corners of cells, as the game gives them when it is asked for one block.
var withoutCells = regexp.MustCompile(`"type":"minecraft:upscale"`)

// TestPreciseLikeTheGame compares parts of the noise router with the doubles that the game gave, which are in out/VERSION/router/DIMENSION-PART.txt.
func TestPreciseLikeTheGame(t *testing.T) {
	root := oracle.Dir(t)
	pts := blockPoints(t)
	for _, v := range preciseVersions {
		for _, dimension := range []string{"end", "nether"} {
			for part, field := range map[string]string{"finalDensity": "final_density", "erosion": "erosion", "temperature": "temperature", "vegetation": "vegetation"} {
				name := filepath.Join("out", v, "router", dimension+"-"+part+".txt")
				if !fileExists(filepath.Join(root, name)) {
					continue
				}
				t.Run(v+"/"+dimension+"/"+part, func(t *testing.T) {
					b, router := olderRouter(t, v, dimension)
					one := withoutCells.ReplaceAllString(string(router[field]), `"type":"minecraft:cache"`)
					p, err := b.Precise(json.RawMessage(one))
					if err != nil {
						t.Fatal(err)
					}
					same, worst, first := 0, 0.0, ""
					want := oracle.Lines(t, name)
					for i, at := range pts {
						bits, err := strconv.ParseUint(want[i], 16, 64)
						if err != nil {
							t.Fatal(err)
						}
						w, got := math.Float64frombits(bits), p(at[0], at[1], at[2])
						if w == got {
							same++
						} else if d := math.Abs(w - got); d > worst {
							worst, first = d, fmt.Sprintf("at %v: want %v, got %v", at, w, got)
						}
					}
					t.Logf("%d of %d are the same to the last bit, the largest difference is %g %s", same, len(pts), worst, first)
					if worst > 1e-12 {
						t.Error("that is too much")
					}
				})
			}
		}
	}
}

// olderRouter returns the noise router of a dimension of an older version in the form of today.
func olderRouter(tb testing.TB, v, dimension string) (*Builder, map[string]json.RawMessage) {
	tb.Helper()
	files, err := older.Open(Dir(filepath.Join(oracle.Dir(tb), v)), "minecraft:"+dimension)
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
	return NewBuilder(Config{Seed: 1234, Legacy: s.Legacy, Files: files}), s.Router
}

// TestRoundingIsSmall measures how far the usual density of the ground is from that with doubles where it is close to 0. The terrain takes the doubles below 2e-5.
func TestRoundingIsSmall(t *testing.T) {
	for dimension, high := range map[string]int32{"end": 90, "nether": 128} {
		b, router := olderRouter(t, "26.2", dimension)
		f, err := b.Function(router["final_density"])
		if err != nil {
			t.Fatal(err)
		}
		p, err := b.Precise(router["final_density"])
		if err != nil {
			t.Fatal(err)
		}
		r, n, worst := random.NewXoroshiro(9), 0, 0.0
		for range 60000 {
			x, y, z := r.IntN(6000)-3000, r.IntN(high), r.IntN(6000)-3000
			if v := f.At(x, y, z); v > -0.01 && v < 0.01 {
				n++
				worst = max(worst, math.Abs(float64(v)-p(x, y, z)))
			}
		}
		t.Logf("%s: %d values between -0.01 and 0.01, the largest difference is %g", dimension, n, worst)
		if n < 100 || worst > 2e-6 {
			t.Errorf("%s: %d values, the largest difference is %g", dimension, n, worst)
		}
	}
}
