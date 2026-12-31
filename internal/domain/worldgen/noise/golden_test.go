package noise

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// TestLikeTheGame replays the values the real game printed for every noise, at
// the places of pts-d3.txt or of pts-b3.txt. Every name is relative to the
// folder GOPHER_WORLDGEN_ORACLE names.
func TestLikeTheGame(t *testing.T) {
	dir := oracle.Dir(t)

	// cases says how the game drew a noise.
	type cases struct {
		name, pts, file string
		// at draws the noise and says what it returns at a place.
		at func(t *testing.T) func(x, y, z float64) float32
	}
	var all []cases

	all = append(all, cases{name: "perlin", pts: "pts-d3.txt", file: "perlin-0.txt",
		at: func(*testing.T) func(float64, float64, float64) float32 {
			return NewPerlin(random.NewXoroshiro(1234)).Get
		}})
	for _, s := range []struct {
		smear float64
		file  string
	}{
		{8.0, "smeared-8.0.txt"}, {1.5, "smeared-1.5.txt"}, {0.3, "smeared-0.3.txt"}, {0.05, "smeared-0.05.txt"}, {0.013, "smeared-0.013.txt"},
	} {
		s := s
		all = append(all, cases{name: "smeared-" + strconv.FormatFloat(s.smear, 'g', -1, 64), pts: "pts-d3.txt", file: s.file,
			at: func(*testing.T) func(float64, float64, float64) float32 {
				return NewSmeared(random.NewXoroshiro(1234), s.smear).Get
			}})
	}
	for _, name := range []string{"temperature", "cave_cheese", "jagged", "aquifer_lava", "surface"} {
		name := name
		all = append(all, cases{name: name, pts: "pts-d3.txt", file: "noise-" + name + ".txt",
			at: func(t *testing.T) func(float64, float64, float64) float32 {
				r := random.NewXoroshiro(1234).ForkPositional().FromHashOf("minecraft:" + name)
				return NewNormal(r, goldenParams(t, dir, name+".json")).Get
			}})
	}
	for _, name := range []string{"soul_sand_layer", "patch", "netherrack", "nether_wart", "gravel_layer"} {
		name := name
		all = append(all, cases{name: "legacy-" + name, pts: "pts-d3.txt", file: filepath.Join("legacy", name+".txt"),
			at: func(t *testing.T) func(float64, float64, float64) float32 {
				r := random.NewLegacy(1234).ForkPositional().FromHashOf("minecraft:" + name)
				return NewNormal(r, goldenParams(t, dir, name+".json")).Get
			}})
	}
	for _, b := range []struct {
		name string
		p    BlendedParams
		kind string
		hash bool
	}{
		{"df-overworld_base_3d_noise", BlendedParams{0.25, 0.125, 80, 160, 8}, "xoroshiro", true},
		{"df-nether_base_3d_noise", BlendedParams{0.25, 0.375, 80, 60, 8}, "legacy", false},
		{"df-end_base_3d_noise", BlendedParams{0.25, 0.25, 80, 160, 4}, "legacy", false},
	} {
		b := b
		all = append(all, cases{name: b.name, pts: "pts-b3.txt", file: b.name + ".txt",
			at: func(*testing.T) func(float64, float64, float64) float32 {
				var r random.Source = random.NewXoroshiro(1234)
				if b.kind == "legacy" {
					r = random.NewLegacy(1234)
				}
				if b.hash {
					r = r.ForkPositional().FromHashOf("minecraft:terrain")
				}
				return NewBlended(r, b.p).Get
			}})
	}
	for _, c := range []struct {
		name         string
		file, params string
		seed         int64
	}{
		{name: "nt", file: "nt.txt", params: "temperature.json", seed: 1234},
		{name: "nv", file: "nv.txt", params: "vegetation.json", seed: 1235},
	} {
		c := c
		all = append(all, cases{name: "nether-" + c.name, pts: "pts-b3.txt", file: filepath.Join("legacy", c.file),
			at: func(*testing.T) func(float64, float64, float64) float32 {
				n := NewNetherClimate(random.NewLegacy(c.seed), goldenParams(t, dir, "nether/"+c.params))
				return func(x, y, z float64) float32 { return n.Get(x*0.25, 0, z*0.25) }
			}})
	}

	for _, c := range all {
		c := c
		t.Run(c.name, func(t *testing.T) {
			// What the game drew is read first, so that a missing file does not
			// fail from another subtest that already ran.
			pts, want, get := goldenPoints(t, c.pts), oracle.Lines(t, filepath.Join("out", "26.4.1", c.file)), c.at(t)

			t.Parallel()

			if len(want) != len(pts) {
				t.Fatalf("%s: the game printed %d values, we have %d points", c.file, len(want), len(pts))
			}

			differ, first := 0, ""
			for i, p := range pts {
				expected := oracle.Float32(t, want[i])
				got := get(p.x, p.y, p.z)
				if got == expected {
					continue
				}
				if differ == 0 {
					first = fmt.Sprintf("%s: want %v, got %v", p, expected, got)
				}
				differ++
			}
			if differ > 0 {
				t.Errorf("%s: %d of %d differ, the first one at %s", c.file, differ, len(pts), first)
			}
		})
	}
}

// point is a place the real game took a noise at.
type point struct{ x, y, z float64 }

func (p point) String() string {
	return strconv.FormatFloat(p.x, 'g', -1, 64) + " " + strconv.FormatFloat(p.y, 'g', -1, 64) + " " + strconv.FormatFloat(p.z, 'g', -1, 64)
}

// goldenPoints reads the places of a file of points, "x y z" per line.
func goldenPoints(t *testing.T, name string) []point {
	t.Helper()

	var pts []point
	for _, line := range oracle.Lines(t, name) {
		var p point
		if _, err := fmt.Sscanf(line, "%g %g %g", &p.x, &p.y, &p.z); err != nil {
			t.Fatalf("%s: point %q: %v", name, line, err)
		}
		pts = append(pts, p)
	}
	if len(pts) == 0 {
		t.Fatalf("%s: no points", name)
	}
	return pts
}

// goldenParams reads the params of a noise from the file name of the data pack,
// under worldgen/noise.
func goldenParams(t *testing.T, dir, name string) Params {
	t.Helper()

	file := filepath.Join(dir, "26.4.1", "data", "minecraft", "worldgen", "noise", filepath.FromSlash(name))
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	p, err := ParseParams(data)
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	return p
}
