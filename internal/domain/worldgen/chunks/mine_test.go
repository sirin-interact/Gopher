package chunks_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMines compares mineshafts in worlds that were made to measure them: with a wide gap in the stone, with many of them on top of each
// other, with single blocks of water, and with a hundred kinds of blocks among the stone. The packs are named mine-t and the name.
func TestMines(t *testing.T) {
	data(t)
	files, _ := filepath.Glob(filepath.Join(where, "out", version, "mine", "*-0.bin"))
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), "-0.bin")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := options(t, "overworld", "mine-t"+name)
			o.Structures = setsOf(t, "mineshaft")
			compare(t, o, "mine", name)
		})
	}
}

// TestCollected compares places that were collected to measure structures. Their names begin with the kind and the seed, as in
// mineshaft_mesa-s201-x271-z-311. There are thousands, so COLLECTED has to say with which words the names of those begin that are wanted.
func TestCollected(t *testing.T) {
	data(t)
	wanted := os.Getenv("COLLECTED")
	if wanted == "" {
		t.Skip("COLLECTED names nothing")
	}
	folder := filepath.Join(where, "out", version, "c", "structures")
	for _, begin := range strings.Split(wanted, ",") {
		files, _ := filepath.Glob(filepath.Join(folder, begin+"*-built.bin"))
		for _, f := range files {
			name := strings.TrimSuffix(filepath.Base(f), "-built.bin")
			if strings.HasSuffix(name, "-full") {
				continue
			}
			t.Run(name, func(t *testing.T) {
				o := options(t, "overworld", "bare")
				_, rest, _ := strings.Cut(name, "-s")
				if _, err := fmt.Sscan(rest[:3], &o.Seed); err != nil {
					t.Fatal(err)
				}
				o.Structures = setsOf(t, "")
				compareAreas(t, o, []string{f}, func(a string) string { return strings.TrimSuffix(a, "-built.bin") + "-things.txt.gz" })
			})
		}
	}
}
