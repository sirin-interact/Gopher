package chunks_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/building"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// olderBuilt are the dimensions in which the structures of older versions are the same as in the game. The others are only compared with the flag strict, until they are.
var olderBuilt = map[string]bool{
	"26.3/nether": true, "26.2/nether": true, "26.1.2/nether": true, "1.21.11/nether": true,
	"26.3/end": true, "26.2/end": true, "26.1.2/end": true, "1.21.11/end": true,
}

// unsteady are starts for which the game has two answers. Two biomes are equally near to the climate there, and these versions take the one that the same thread found last: the fossils of seed
// 21 are there when the whole row of chunks is asked for, and not when the chunk is asked for alone or with its neighbours. The one of seed 77 is there in two of the versions.
var unsteady = map[string]bool{"nether 21 -52 -150 minecraft:nether_fossil": true, "nether 77 32 -36 minecraft:nether_fossil": true}

// olderBuilders are the generators that builder has made, as opening one takes longer than a structure.
var olderBuilders sync.Map // world -> func() (*chunks.Generator, error)

type world struct {
	version, dimension, pack string
	seed                     int64
}

// builder returns a maker for a dimension of an older version with all its structures, and nothing that grows.
func builder(t *testing.T, v, dimension string, seed int64) *chunks.Maker {
	t.Helper()
	return builderWith(t, v, dimension, "bare", seed)
}

// builderWith returns a maker for a world with a data pack of the oracle.
func builderWith(t *testing.T, v, dimension, pack string, seed int64) *chunks.Maker {
	t.Helper()
	once, _ := olderBuilders.LoadOrStore(world{v, dimension, pack, seed}, sync.OnceValues(func() (*chunks.Generator, error) {
		o := optionsOf(t, v, dimension)
		o.Seed, o.Structures = seed, setsOfVersion(t, v, "")
		o.Files = append(layers{density.Dir(filepath.Join(where, "packs", pack))}, o.Files.(layers)...)
		return chunks.New(o)
	}))
	g, err := once.(func() (*chunks.Generator, error))()
	if errors.Is(err, building.ErrUnsupported) && !*strict {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	m, err := g.Fresh().NewMaker()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func number(t *testing.T, s string) int64 {
	t.Helper()
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// olderNames calls do for each sample in a folder whose name fits, sorted by version and dimension.
func olderNames(t *testing.T, folder, pattern string, do func(t *testing.T, v, dimension, kind, file string, seed int64)) {
	where = oracle.Dir(t)
	name := regexp.MustCompile(pattern)
	for _, v := range olderVersions {
		files, _ := filepath.Glob(filepath.Join(where, "out", v, folder, "*_s*-*"))
		for _, f := range files {
			n := name.FindStringSubmatch(filepath.Base(f)) // dimension, kind, seed
			if n == nil || !olderBuilt[v+"/"+n[1]] && !*strict {
				continue
			}
			seed := number(t, n[3])
			if testing.Short() && seed != 1234 {
				continue
			}
			t.Run(v+"/"+strings.SplitN(filepath.Base(f), ".", 2)[0], func(t *testing.T) { do(t, v, n[1], n[2], f, seed) })
		}
	}
}

// TestOlderStarts compares the starts of whole squares of chunks piece by piece. None of ours may be too much.
func TestOlderStarts(t *testing.T) {
	far := map[string]int32{"overworld": 100, "nether": 150, "end": 100} // of the squares that the game was asked for, or less
	olderNames(t, "s", `^(\w+)-(old)_s(\d+)-0\.txt\.gz$`, func(t *testing.T, v, dimension, _, file string, seed int64) {
		t.Parallel()
		compareOlderStarts(t, builder(t, v, dimension, seed), file, far[dimension], func(at string) bool { return unsteady[fmt.Sprint(dimension, " ", seed, " ", at)] })
	})
}

// compareOlderStarts looks at every start in a square of chunks around the middle. loose says for which the game has two answers.
func compareOlderStarts(t *testing.T, m *chunks.Maker, file string, r int32, loose func(at string) bool) {
	t.Helper()
	want := map[string]string{}
	for _, line := range lines(file) {
		f := strings.SplitN(line, " ", 4)
		if x, z := number(t, f[0]), number(t, f[1]); max(x, -x, z, -z) > int64(r) {
			continue
		}
		tag, err := nbt.Parse(f[3])
		if err != nil {
			t.Fatal(err)
		}
		pieces, _ := tag.(*nbt.Compound).List("Children")
		var l []string
		for _, p := range pieces.Items {
			l = append(l, text(p))
		}
		want[strings.Join(f[:3], " ")] = strings.Join(l, "\n")
	}
	all, wrong := map[string]int{}, map[string]int{}
	bad := func(kind, format string, args ...any) {
		if wrong[kind]++; wrong[kind] < 4 {
			t.Errorf(format, args...)
		}
	}
	for z := -r; z <= r; z++ {
		for x := -r; x <= r; x++ {
			for _, s := range m.Starts(x, z) {
				at := fmt.Sprint(x, " ", z, " ", s.ID)
				all[s.ID]++
				w, ok := want[at]
				if !ok {
					bad(s.ID, "%s begins only here", at)
					continue
				}
				delete(want, at)
				var l []string
				for _, p := range s.Pieces {
					l = append(l, text(p.Save()))
				}
				if h := strings.Join(l, "\n"); h != w {
					i := 0
					for i < min(len(h), len(w)) && h[i] == w[i] {
						i++
					}
					i = max(0, i-150)
					bad(s.ID, "%s:\nwant %.400s\n got %.400s", at, w[i:], h[i:])
				}
			}
		}
	}
	for at := range want {
		if loose(at) {
			t.Logf("%s is there or not in the game, depending on what was asked before", at)
			continue
		}
		kind := strings.Fields(at)[2]
		all[kind]++
		bad(kind, "%s does not begin here", at)
	}
	for kind, n := range all {
		t.Logf("%s: %d of %d are wrong", kind, wrong[kind], n)
	}
}

// TestOlderStructures compares structures of older versions on bare land: every block and what blocks and the land hold.
func TestOlderStructures(t *testing.T) {
	olderNames(t, "p", `^(\w+)-(\w+)_s(\d+)-\d+\.bin$`, func(t *testing.T, v, dimension, _, file string, seed int64) {
		t.Parallel()
		if n := compareOlder(t, olderSample{v, dimension, seed, []string{"out/" + v + "/p/" + filepath.Base(file)}}, builder(t, v, dimension, seed)); n > 0 {
			t.Errorf("%d blocks are looked at again in one of the two only", n)
		}
	})
}

// TestOlderWhole compares land of older versions with everything in it.
func TestOlderWhole(t *testing.T) {
	olderNames(t, "w", `^(\w+)-(old)_s(\d+)-\d+\.bin$`, func(t *testing.T, v, dimension, _, file string, seed int64) {
		t.Parallel()
		o := optionsOf(t, v, dimension)
		o.Seed, o.Structures = seed, setsOfVersion(t, v, "")
		g, err := chunks.New(o)
		if err != nil {
			t.Fatal(err)
		}
		m, err := g.NewMaker()
		if err != nil {
			t.Fatal(err)
		}
		if n := compareOlder(t, olderSample{v, dimension, seed, []string{"out/" + v + "/w/" + filepath.Base(file)}}, m); n > 0 {
			t.Errorf("%d blocks are looked at again in one of the two only", n)
		}
	})
}

// TestOlderDense compares worlds of older versions that are full of one structure each (src/measure/ost_dense.py of the oracle): starts, blocks, what they hold, and what is looked at again.
func TestOlderDense(t *testing.T) {
	where = oracle.Dir(t)
	folder := "out/*/dense"
	if d := os.Getenv("DENSE"); d != "" { // for new ones
		folder = d
	}
	files, _ := filepath.Glob(filepath.Join(where, folder, "*.bin"))
	for _, f := range files {
		rel, _ := filepath.Rel(where, f)
		name := strings.TrimSuffix(filepath.Base(f), ".bin")
		v, kind, _ := strings.Cut(name, "-")
		t.Run(v+"/"+kind, func(t *testing.T) {
			t.Parallel()
			pack := filepath.Join("ost-dense", v, kind)
			m := builderWith(t, v, "overworld", pack, 31)
			defer olderBuilders.Delete(world{v, "overworld", pack, 31}) // no other test needs it
			starts := strings.TrimSuffix(f, ".bin") + "-starts.txt.gz"
			r := int32(0)
			for _, at := range places(t, filepath.ToSlash(rel)) {
				r = max(r, at[0], at[1])
			}
			compareOlderStarts(t, m, starts, r, func(string) bool { return false })
			if n := compareOlder(t, olderSample{v, "overworld", 31, []string{filepath.ToSlash(rel)}}, m); n > 0 {
				t.Errorf("%d blocks are looked at again in one of the two only", n)
			}
		})
	}
}
