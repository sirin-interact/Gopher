package chunks_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// packs are the version packs of the oracle by their version, read once each.
var packs = sync.Map{} // string -> *registry.Data

// sealedPack returns the data of the version pack of one version, which may not be there.
func sealedPack(tb testing.TB, v string) *registry.Data {
	tb.Helper()
	if d, ok := packs.Load(v); ok {
		return d.(*registry.Data)
	}
	dir := filepath.Join(oracle.Dir(tb), "gvp")
	options := versionpack.Options{Pack: filepath.Join(dir, v+".gvp"), Bundle: filepath.Join(dir, v+".gvpd")}
	d, err := versionpack.Load(options)
	if errors.Is(err, fs.ErrNotExist) {
		tb.Skipf("there is no version pack %s in the folder of the oracle (%v)", v, err)
	}
	if err != nil {
		tb.Fatal(err)
	}
	packs.Store(v, d)
	return d
}

// sealedOptions returns the settings of the dimension and the seed of a seal, with the files of the game of that version.
func sealedOptions(tb testing.TB, v string, s oracle.Seal) chunks.Options {
	tb.Helper()
	files := layers{density.Dir(filepath.Join(oracle.Dir(tb), v))}
	o := chunks.Options{Seed: s.Seed, Data: sealedPack(tb, v), Files: files, Settings: "minecraft:" + s.Dimension, Biomes: s.Dimension, Bottom: 0, Height: 256}
	switch s.Dimension {
	case "overworld":
		o.Bottom, o.Height = -64, 384
	case "end":
		o.Biomes = "the_end"
	}
	if s.Structures {
		o.Structures = setsOfVersion(tb, v, "")
	}
	return o
}

var setsOnce sync.Map // [2]string, version and structure -> []string

// setsOfVersion returns the names of the structure sets of the files of one version of the game.
func setsOfVersion(tb testing.TB, v, only string) (sets []string) {
	tb.Helper()
	if l, ok := setsOnce.Load([2]string{v, only}); ok {
		return slices.Clone(l.([]string))
	}
	defer func() { setsOnce.Store([2]string{v, only}, slices.Clone(sets)) }()
	files, _ := filepath.Glob(filepath.Join(oracle.Dir(tb), v, "data", "minecraft", "worldgen", "structure_set", "*.json"))
	for _, f := range files {
		var raw []byte
		if only != "" {
			var err error
			if raw, err = os.ReadFile(f); err != nil {
				tb.Fatal(err)
			}
		}
		if only == "" || strings.Contains(string(raw), `"minecraft:`+only+`"`) {
			sets = append(sets, "minecraft:"+strings.TrimSuffix(filepath.Base(f), ".json"))
		}
	}
	return sets
}

// TestSealed makes the chunks of every sealed sample and compares the hash of each of them with the one the game left. The
// hashes are the game's, kept in testdata/sealed: they are not taken from chunks of ours.
func TestSealed(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("testdata", "sealed", "*.txt.gz"))
	if len(files) == 0 {
		t.Fatal("no file in testdata/sealed")
	}
	for _, file := range files {
		v := strings.TrimSuffix(filepath.Base(file), ".txt.gz")
		for _, s := range sealedFile(t, file) {
			t.Run(fmt.Sprintf("%s/%s-%d", v, s.Dimension, s.Seed), func(t *testing.T) {
				t.Parallel()
				g, err := chunks.New(sealedOptions(t, v, s))
				if errors.Is(err, feature.ErrUnsupported) && !*strict {
					t.Skip(err)
				}
				if err != nil {
					t.Fatal(err)
				}
				m, err := g.NewMaker()
				if err != nil {
					t.Fatal(err)
				}
				start := time.Now()
				n, wrong := 0, 0
				for a, one := range s.Areas {
					places := make([][2]int32, len(one))
					left := make(map[[2]int32]oracle.Sealed, len(one))
					for i, c := range one {
						places[i] = [2]int32{c.X, c.Z}
						left[places[i]] = c
					}
					w := newArea(m, places)
					for _, c := range one {
						at := [2]int32{c.X, c.Z}
						w.hold(held{at: at})
						w.use(at, nil, func(h held, got *feature.Chunk) { // a chunk is used up after the place that is being made
							n++
							if hash := oracle.Hash(got.States); hash != left[h.at].Hash {
								if wrong++; wrong < 8 {
									t.Errorf("area %d, chunk %d %d: the hash is %x, the game left %x", a, h.at[0], h.at[1], hash, left[h.at].Hash)
								}
							}
						})
					}
				}
				if wrong > 0 {
					t.Errorf("%d of %d chunks of the %s differ", wrong, n, s.Dimension)
				}
				t.Logf("%d chunks of the %s, %v for the whole sample", n, s.Dimension, time.Since(start))
			})
		}
	}
}

// sealedFile reads the seals of one file of testdata.
func sealedFile(tb testing.TB, name string) []oracle.Seal {
	tb.Helper()
	f, err := os.Open(name)
	if err != nil {
		tb.Fatal(err)
	}
	defer f.Close()
	l, err := oracle.ReadSeals(f) // ReadSeals takes the file of the game, gzipped
	if err != nil {
		tb.Fatal(name, err)
	}
	return l
}

// TestWriteSeals writes the file of hashes again from the chunks of the game. It runs only with the environment variable SEAL,
// so that the file in the repository is the one that was written once and not one that every run takes again.
func TestWriteSeals(t *testing.T) {
	if os.Getenv("SEAL") == "" {
		t.Skip("SEAL is not set")
	}
	data(t)
	var l []oracle.Seal
	for _, dimension := range []string{"end", "nether"} {
		files, _ := filepath.Glob(filepath.Join(where, "out", version, "w", dimension+"-[0-9].bin"))
		if len(files) == 0 {
			t.Fatal("no chunks of the game for " + dimension)
		}
		s := oracle.Seal{Dimension: dimension, Seed: 1234, Structures: true}
		for _, file := range files {
			var area []oracle.Sealed
			oracle.Each(t, "out/"+version+"/w/"+filepath.Base(file), func(c *oracle.Chunk) {
				area = append(area, oracle.Sealed{X: c.X, Z: c.Z, Hash: oracle.Hash(c.States)})
			})
			s.Areas = append(s.Areas, area)
		}
		l = append(l, s)
	}
	name := filepath.Join("testdata", "sealed", version+".txt.gz")
	err := func() error { // the file is closed before it is read back, so that everything of it is there
		f, err := os.Create(name)
		if err != nil {
			return err
		}
		defer f.Close()
		return oracle.WriteSeals(f, l)
	}()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, s := range sealedFile(t, name) {
		for _, area := range s.Areas {
			n += len(area)
		}
	}
	if n == 0 {
		t.Errorf("%s holds no chunk", name)
	} else {
		t.Logf("%s holds the hashes of %d chunks", name, n)
	}
	if info, err := os.Stat(name); err != nil {
		t.Fatal(err)
	} else if info.Size() > 100<<10 {
		t.Errorf("%s takes %d bytes, want less than %d", name, info.Size(), 100<<10)
	} else {
		t.Logf("%s takes %d bytes", name, info.Size())
	}
}

// TestPacksLikeFolders compares the files of the version packs with those of the folders, which tests read either way. Packs have JSON without spaces.
func TestPacksLikeFolders(t *testing.T) {
	root := oracle.Dir(t)
	for _, v := range append([]string{version}, olderVersions[:]...) {
		d, n := sealedPack(t, v), 0
		for _, folder := range []string{"data/minecraft/worldgen/", "data/minecraft/structure/"} {
			if folder == "data/minecraft/structure/" && !*strict {
				continue // there are more than a thousand, and they come from the same file of the game
			}
			for _, path := range d.Dir(folder) {
				want, _ := d.Files(path)
				got, err := os.ReadFile(filepath.Join(root, v, filepath.FromSlash(path)))
				if strings.HasSuffix(path, ".json") {
					var a, b bytes.Buffer
					err = errors.Join(err, json.Compact(&a, got), json.Compact(&b, want))
					got, want = a.Bytes(), b.Bytes()
				}
				if err != nil || !bytes.Equal(got, want) {
					t.Fatalf("%s: %s is another one: %v", v, path, err)
				}
				n++
			}
		}
		t.Logf("%s: %d files", v, n)
	}
}
