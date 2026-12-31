package climate

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// TestNoise replays the values the real game printed for the three noises, at
// the places of pts-d2.txt. Every name is relative to the folder
// GOPHER_WORLDGEN_ORACLE names.
func TestNoise(t *testing.T) {
	pts := noisePoints(t)

	for _, tc := range []struct {
		file string
		fn   func(x, y float64) float32
	}{
		{"noise-T.txt", func(x, y float64) float32 { return float32(heat().Get(x, y)) }},
		{"noise-B.txt", Info},
		{"noise-F.txt", frozenAt},
	} {
		tc := tc
		t.Run(tc.file, func(t *testing.T) {
			t.Parallel()

			want := oracle.Lines(t, filepath.Join("out", "26.4.1", tc.file))
			if len(want) != len(pts) {
				t.Fatalf("%s: the game printed %d values, we have %d points", tc.file, len(want), len(pts))
			}

			differ, first := 0, ""
			for i, p := range pts {
				expected := oracle.Float32(t, want[i])
				got := tc.fn(p[0], p[1])
				if got == expected {
					continue
				}
				if differ == 0 {
					first = fmt.Sprintf("at %v %v: want %v, got %v", p[0], p[1], expected, got)
				}
				differ++
			}
			if differ > 0 {
				t.Errorf("%s: %d of %d differ, the first one %s", tc.file, differ, len(pts), first)
			}
		})
	}
}

// TestWarmth replays the temperatures the real game printed for every frozen
// and plain biome, at the places of pts-b3.txt, with the sea level at 63.
func TestWarmth(t *testing.T) {
	const sea = 63

	pts := blockPoints(t)

	for _, tc := range []struct {
		biome   string
		base    float32
		freezes bool
	}{
		{"frozen_ocean", 0, true},
		{"deep_frozen_ocean", 0.5, true},
		{"plains", 0.8, false},
		{"snowy_slopes", -0.3, false},
	} {
		tc := tc
		t.Run(tc.biome, func(t *testing.T) {
			t.Parallel()

			want := oracle.Lines(t, filepath.Join("out", "26.4.1", "warmth-"+tc.biome+".txt"))
			if len(want) != len(pts) {
				t.Fatalf("%s: the game printed %d values, we have %d points", tc.biome, len(want), len(pts))
			}

			differ, first := 0, ""
			for i, p := range pts {
				w := strings.Fields(want[i])
				if len(w) != 3 {
					t.Fatalf("%s: line %q has %d fields", tc.biome, want[i], len(w))
				}
				expected := oracle.Float32(t, w[0])
				snows, err := strconv.ParseBool(w[1])
				if err != nil {
					t.Fatalf("%s: line %q: snows %q: %v", tc.biome, want[i], w[1], err)
				}
				melts, err := strconv.ParseBool(w[2])
				if err != nil {
					t.Fatalf("%s: line %q: melts %q: %v", tc.biome, want[i], w[2], err)
				}

				got := Warmth(tc.base, tc.freezes, p[0], p[1], p[2], sea)
				if got == expected && Snows(got) == snows && Melts(got) == melts {
					continue
				}
				if differ == 0 {
					first = fmt.Sprintf("at %d %d %d: want %v %v %v, got %v %v %v",
						p[0], p[1], p[2], expected, snows, melts, got, Snows(got), Melts(got))
				}
				differ++
			}
			if differ > 0 {
				t.Errorf("%s: %d of %d differ, the first one %s", tc.biome, differ, len(pts), first)
			}
		})
	}
}

// noisePoints reads the places the real game took a noise at, out of
// pts-d2.txt.
func noisePoints(tb testing.TB) [][2]float64 {
	tb.Helper()

	lines := oracle.Lines(tb, "pts-d2.txt")
	pts := make([][2]float64, 0, len(lines))
	for _, line := range lines {
		var p [2]float64
		if _, err := fmt.Sscanf(line, "%f %f", &p[0], &p[1]); err != nil {
			tb.Fatalf("pts-d2.txt: point %q: %v", line, err)
		}
		pts = append(pts, p)
	}
	if len(pts) == 0 {
		tb.Fatal("pts-d2.txt: no points")
	}
	return pts
}

// blockPoints reads the places the real game took a function at, out of
// pts-b3.txt.
func blockPoints(tb testing.TB) [][3]int32 {
	tb.Helper()

	lines := oracle.Lines(tb, "pts-b3.txt")
	pts := make([][3]int32, 0, len(lines))
	for _, line := range lines {
		var p [3]int32
		if _, err := fmt.Sscanf(line, "%d %d %d", &p[0], &p[1], &p[2]); err != nil {
			tb.Fatalf("pts-b3.txt: point %q: %v", line, err)
		}
		pts = append(pts, p)
	}
	if len(pts) == 0 {
		tb.Fatal("pts-b3.txt: no points")
	}
	return pts
}
