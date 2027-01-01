package density

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/older"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// preciseVersions are those that compute density with doubles.
var preciseVersions = [...]string{"26.2", "26.1.2", "1.21.11"}

// singles are files without cells: functions have the value of each block instead of a mix of those at the corners of cells, as the game gives them when it is asked for one block.
type singles struct{ Files }

func (f singles) JSON(kind, id string) ([]byte, error) {
	raw, err := f.Files.JSON(kind, id)
	return withoutCells(raw), err
}

func withoutCells(raw []byte) []byte {
	return regexp.MustCompile(`"type":"minecraft:upscale"`).ReplaceAllLiteral(raw, []byte(`"type":"minecraft:cache"`))
}

// TestPreciseLikeTheGame compares parts of the noise router with the doubles that the game gave, which are in out/VERSION/router/DIMENSION-PART.txt.
func TestPreciseLikeTheGame(t *testing.T) {
	root := oracle.Dir(t)
	pts := blockPoints(t)
	for _, v := range preciseVersions {
		for _, dimension := range []string{"end", "nether", "overworld"} {
			for part, field := range map[string]string{"finalDensity": "final_density", "erosion": "erosion", "temperature": "temperature", "vegetation": "vegetation",
				"continents": "continents", "depth": "depth", "ridges": "ridges"} {
				name := filepath.Join("out", v, "router", dimension+"-"+part+".txt")
				if !fileExists(filepath.Join(root, name)) {
					continue
				}
				t.Run(v+"/"+dimension+"/"+part, func(t *testing.T) {
					b, router := olderRouter(t, v, dimension)
					b.files = singles{b.files}
					p, err := b.Precise(withoutCells(router[field]))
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

// TestPrecisePartsLikeTheGame does the same for functions of the overworld, which a pack put in the place of parts of the router: out/26.2/parts.
func TestPrecisePartsLikeTheGame(t *testing.T) {
	root, pts := oracle.Dir(t), blockPoints(t)
	files, _ := filepath.Glob(filepath.Join(root, "out", "26.2", "parts", "*.txt"))
	b, _ := olderRouter(t, "26.2", "overworld")
	b.files = singles{b.files}
	for _, f := range files {
		name := strings.ReplaceAll(strings.TrimSuffix(filepath.Base(f), ".txt"), "-", "/")
		t.Run(name, func(t *testing.T) {
			p, err := b.Precise(json.RawMessage(`"minecraft:overworld/` + name + `"`))
			if err != nil {
				t.Fatal(err)
			}
			worst, far, first := 0.0, 0, ""
			for i, line := range oracle.Lines(t, filepath.Join("out", "26.2", "parts", filepath.Base(f))) {
				bits, err := strconv.ParseUint(line, 16, 64)
				if err != nil {
					t.Fatal(err)
				}
				w, got := math.Float64frombits(bits), p(pts[i][0], pts[i][1], pts[i][2])
				if d := math.Abs(w-got) / max(1, math.Abs(w)); d > 1e-12 {
					far++
					if d > worst {
						worst, first = d, fmt.Sprintf("at %v: want %v, got %v", pts[i], w, got)
					}
				}
			}
			if far > 0 {
				t.Errorf("%d of %d differ, most %s", far, len(pts), first)
			}
		})
	}
}
