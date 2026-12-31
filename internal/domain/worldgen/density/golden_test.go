package density

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// TestLikeTheGame replays the values the real game printed for every density
// function, at the places of pts-b3.txt. Every name is relative to the folder
// GOPHER_WORLDGEN_ORACLE names.
func TestLikeTheGame(t *testing.T) {
	root := oracle.Dir(t)
	pack := Dir(filepath.Join(root, "26.4.1"))

	names, err := os.ReadDir(filepath.Join(root, "df", "op"))
	if err != nil {
		t.Fatal(err)
	}

	// A file is compared when both the function and what the game printed are there.
	var all []string
	for _, e := range names {
		name := strings.TrimSuffix(e.Name(), ".json")
		if name == e.Name() || skipped(name) {
			continue
		}
		if fileExists(filepath.Join(root, "df", "op", e.Name())) &&
			fileExists(filepath.Join(root, "out", "26.4.1", "op", name+".txt")) {
			all = append(all, name)
		}
	}
	for _, name := range []string{"nt", "nv"} {
		if fileExists(filepath.Join(root, "df", "op", name+".json")) &&
			fileExists(filepath.Join(root, "out", "26.4.1", "legacy", name+".txt")) {
			all = append(all, name)
		}
	}
	if len(all) < 60 {
		t.Fatalf("%d functions have what the game printed, at least 60 are needed", len(all))
	}

	pts := blockPoints(t)

	for _, name := range all {
		name := name
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// The two nether climates are only made in an old world.
			legacy := name == "nt" || name == "nv"
			data, err := os.ReadFile(filepath.Join(root, "df", "op", name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			out := filepath.Join("out", "26.4.1", "op", name+".txt")
			if legacy {
				out = filepath.Join("out", "26.4.1", "legacy", name+".txt")
			}
			want := oracle.Lines(t, out)

			f := NewBuilder(Config{Seed: 1234, Legacy: legacy, Files: pack})
			fn, err := f.Function(data)
			if err != nil {
				t.Fatal(err)
			}

			differ, first := 0, ""
			for i, p := range pts {
				if i >= len(want) {
					t.Fatalf("%s: the game printed %d values, we have %d points", out, len(want), len(pts))
				}
				expected := oracle.Float32(t, want[i])
				got := fn.At(p[0], p[1], p[2])
				if got == expected {
					continue
				}
				if differ == 0 {
					first = fmt.Sprintf("at %d %d %d: want %v, got %v", p[0], p[1], p[2], expected, got)
				}
				differ++
			}
			if differ > 0 {
				t.Errorf("%s: %d of %d differ, the first one %s", out, differ, len(pts), first)
			}
		})
	}
}

// skipped says whether a name is not compared here.
func skipped(name string) bool {
	for _, p := range []string{"upscale_nearest", "upscale_interpolate", "nt", "nv"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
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

// fileExists says whether a path is a file.
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
