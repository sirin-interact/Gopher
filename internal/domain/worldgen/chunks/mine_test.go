package chunks_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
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

// readStarts reads the structures of one kind from a file with a line for each.
func readStarts(tb testing.TB, name, id string) (l []begun) {
	tb.Helper()
	for _, line := range lines(name) {
		f := strings.SplitN(line, " ", 4)
		if len(f) < 4 || f[2] != "minecraft:"+id {
			continue
		}
		b := begun{id: f[2]}
		if _, err := fmt.Sscan(f[0], &b.x); err != nil {
			tb.Fatal(err)
		}
		if _, err := fmt.Sscan(f[1], &b.z); err != nil {
			tb.Fatal(err)
		}
		tag, err := nbt.Parse(f[3])
		if err != nil {
			tb.Fatal(err)
		}
		b.tag = tag.(*nbt.Compound)
		l = append(l, b)
	}
	return l
}

// TestManyStarts compares strongholds and fortresses of worlds that have one every two chunks.
func TestManyStarts(t *testing.T) {
	data(t)
	for _, k := range [][3]string{{"hold", "overworld", "stronghold"}, {"fort", "nether", "fortress"}} {
		name := filepath.Join(where, "out", version, "mine", k[0]+".starts.txt.gz")
		if _, err := os.Stat(name); err != nil {
			continue
		}
		t.Run(k[2], func(t *testing.T) {
			t.Parallel()
			o := options(t, k[1], "mine-"+k[0])
			o.Seed = 101
			o.Structures = setsOf(t, k[2])
			all := readStarts(t, name, k[2])
			t.Logf("%d of the game", len(all))
			compareStarts(t, o, all)
		})
	}
}

// TestCollectedStarts compares the structures that begin in the collected worlds. COLLECTED names them as for TestCollected, such as
// stronghold-s201.
func TestCollectedStarts(t *testing.T) {
	data(t)
	wanted := os.Getenv("COLLECTED")
	if wanted == "" {
		t.Skip("COLLECTED names nothing")
	}
	for _, name := range strings.Split(wanted, ",") {
		kind, seed, _ := strings.Cut(name, "-s")
		t.Run(name, func(t *testing.T) {
			dimension := "overworld"
			if kind == "fortress" {
				dimension = "nether"
			}
			o := options(t, dimension, "bare")
			if _, err := fmt.Sscan(seed, &o.Seed); err != nil {
				t.Fatal(err)
			}
			o.Structures = setsOf(t, kind)
			files, _ := filepath.Glob(filepath.Join(where, "out", version, "c", "starts", dimension+"-s"+seed+"-base-*.txt.gz"))
			var all []begun
			for _, f := range files {
				all = append(all, readStarts(t, f, kind)...)
			}
			t.Logf("%d of the game", len(all))
			compareStarts(t, o, all)
		})
	}
}

// BenchmarkStarts lays out structures of one kind, without their land. Each one is another.
func BenchmarkStarts(b *testing.B) {
	for _, k := range [][3]string{{"hold", "overworld", "stronghold"}, {"fort", "nether", "fortress"}, {"dense", "overworld", "mineshaft"}} {
		b.Run(k[2], func(b *testing.B) {
			data(b)
			o := options(b, k[1], "mine-"+k[0])
			o.Structures = setsOf(b, k[2])
			g, err := chunks.New(o)
			if err != nil {
				b.Fatal(err)
			}
			m, err := g.NewMaker()
			if err != nil {
				b.Fatal(err)
			}
			n := int32(0)
			b.ReportAllocs()
			for b.Loop() {
				for found := 0; found < 1; n++ {
					found = len(m.Starts(n%2000, n/2000*2))
				}
			}
		})
	}
}
