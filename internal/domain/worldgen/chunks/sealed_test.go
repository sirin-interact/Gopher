package chunks_test

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/landmaker"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// sealedOptions returns the settings of the dimension and the seed of a seal, with the files of the version pack, as the server reads them.
func sealedOptions(tb testing.TB, v string, s oracle.Seal) chunks.Options {
	tb.Helper()
	d := sealedPack(tb, v)
	o := chunks.Options{Seed: s.Seed, Data: d, Files: landmaker.Files(d), Settings: "minecraft:" + s.Dimension, Biomes: s.Dimension, Bottom: 0, Height: 256, Unfinished: true}
	switch s.Dimension {
	case "overworld":
		o.Bottom, o.Height = -64, 384
	case "end":
		o.Biomes = "the_end"
	}
	if s.Bare {
		o.Files = bareFiles{o.Files}
	}
	if s.Structures {
		for _, k := range d.Reg["minecraft:worldgen/structure_set"].Keys {
			o.Structures = append(o.Structures, string(k))
		}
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

// sealedFiles returns the files with the hashes of chunks of the game by their version.
func sealedFiles(tb testing.TB) map[string][]oracle.Seal {
	tb.Helper()
	files, _ := filepath.Glob(filepath.Join("testdata", "sealed", "*.txt.gz"))
	all := map[string][]oracle.Seal{}
	for _, name := range files {
		f, err := os.Open(name)
		if err != nil {
			tb.Fatal(err)
		}
		l, err := oracle.ReadSeals(f)
		if err := errors.Join(err, f.Close()); err != nil {
			tb.Fatal(name, err)
		}
		all[strings.TrimSuffix(filepath.Base(name), ".txt.gz")] = l
	}
	return all
}

// TestSealed makes the chunks of every sealed sample and compares the hash of each of them with the one the game left, and where the seal says it, also the
// biomes of the sample, what blocks hold, the mobs and what is looked at again. The hashes were only written down for samples that were the same as those of
// the game, see TestWriteSeals. So this test needs nothing of the game but the version packs, and it tells when the land changes.
func TestSealed(t *testing.T) {
	all := sealedFiles(t)
	if len(all) == 0 {
		t.Fatal("no file in testdata/sealed")
	}
	for v, l := range all {
		for _, s := range l {
			name := fmt.Sprintf("%s/%s-%d", v, s.Dimension, s.Seed)
			if s.Bare {
				name += "-bare"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				g := sealedGenerator(t, v, s)
				start := time.Now()
				n, wrong := 0, 0
				bad := func(format string, args ...any) {
					if wrong++; wrong < 8 {
						t.Errorf(format, args...)
					}
				}
				for i, want := range s.Areas {
					places := make([][2]int32, len(want.Chunks))
					for i, c := range want.Chunks {
						places[i] = [2]int32{c.X, c.Z}
					}
					got := sealArea(t, sealedPack(t, v), g, places, map[[2]int32]things{})
					n += len(got.Chunks)
					name := cmp.Or(want.Name, fmt.Sprintf("area %d", i))
					for i, c := range got.Chunks {
						if c != want.Chunks[i] {
							bad("%s, chunk %d %d: the hash is %x, the game left %x", name, c.X, c.Z, c.Hash, want.Chunks[i].Hash)
						}
					}
					if want.Biomes != 0 && got.Biomes != want.Biomes {
						bad("%s: the biomes are others", name)
					}
					if want.Things != 0 && got.Things != want.Things {
						bad("%s: what blocks hold, the mobs or what is looked at again is something else", name)
					}
				}
				tableRow(t, &differences{chunks: n, bad: wrong}, 0, "")
				if wrong > 0 {
					t.Errorf("%d of %d chunks and areas of the %s differ", wrong, n, s.Dimension)
				}
				t.Logf("%d chunks of the %s, %v for the whole sample", n, s.Dimension, time.Since(start))
			})
		}
	}
}

// sealedGenerator fails when there is something in the files that we cannot make: what was sealed could be made then.
func sealedGenerator(t *testing.T, v string, s oracle.Seal) *chunks.Generator {
	t.Helper()
	g, err := chunks.New(sealedOptions(t, v, s))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// sealArea makes the chunks of an area, as if they were the first ones of the world, and returns what a seal says of them. What they hold is left in kept.
func sealArea(t *testing.T, d *registry.Data, g *chunks.Generator, places [][2]int32, kept map[[2]int32]things) (a oracle.Area) {
	t.Helper()
	m, err := g.Fresh().NewMaker()
	if err != nil {
		t.Fatal(err)
	}
	w := newArea(m, places)
	for _, at := range places {
		w.hold(held{at: at})
		w.use(at, func(k [2]int32, c *feature.Chunk) {
			kept[k] = things{tiles: c.Tiles, beings: c.Beings, ticks: c.Ticks}
		}, func(h held, c *feature.Chunk) { // a chunk is used up after the place that is being made
			a.Chunks = append(a.Chunks, oracle.Sealed{X: h.at[0], Z: h.at[1], Hash: oracle.Hash(c.States)})
			a.Biomes = oracle.Mix(a.Biomes, oracle.Hash(cubesOf(c)))
			a.Things = oracle.Mix(a.Things, kept[h.at].hash(d))
		})
	}
	return a
}

// sampleName takes the name of a file with a sample apart: the kind of place, its seed, and its name. What is behind it says where it is.
var sampleName = regexp.MustCompile(`^(.*)_s(-?\d+)-(.+?)-(-?\d+)\.(-?\d+)\.bin$`)

// TestWriteSeals adds samples of the game to the files of TestSealed, when they are the same in every block: for every biome of a version one with
// everything in it, or one without structures, and every structure on bare land. Biomes, and what blocks and the land hold, are sealed where they are the
// same, too. What is sealed already stays. This runs only with the environment variable SEAL, which names versions or says all.
func TestWriteSeals(t *testing.T) {
	wanted := os.Getenv("SEAL")
	if wanted == "" {
		t.Skip("SEAL is not set")
	}
	where = oracle.Dir(t)
	files := sealedFiles(t)
	for _, v := range append([]string{version}, olderVersions[:]...) {
		if wanted != "all" && !slices.Contains(strings.Split(wanted, ","), v) {
			continue
		}
		t.Run(v, func(t *testing.T) {
			writeSeals(t, v, files[v])
		})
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

func writeSeals(t *testing.T, v string, l []oracle.Seal) {
	all := standards(t, v)
	if len(all) == 0 {
		t.Skip("no samples: samples.sh of the oracle makes them")
	}
	sealed := map[string]string{} // the place of a name, the same for all seeds -> the group of its sample
	for _, s := range l {
		for _, a := range s.Areas {
			if group, place := shownBy(a.Name); group != "" {
				sealed[place] = group
			}
		}
	}
	d := sealedPack(t, v)
	worlds := map[string]*chunks.Generator{}
	added, open := 0, map[string]string{} // places without a seal, and why
	for _, group := range []string{"whole", "all", "sets"} {
		for _, name := range slices.Sorted(maps.Keys(all)) {
			if !strings.HasPrefix(name, group+"/") {
				continue
			}
			for _, s := range all[name] { // in the order of the seeds
				world := oracle.Seal{Dimension: s.Dimension, Seed: s.Seed, Structures: s.Structures, Bare: group == "sets"}
				for _, f := range s.Files {
					area := group + "/" + strings.TrimSuffix(filepath.Base(f), ".bin")
					_, place := shownBy(area)
					if sealed[place] == "whole" || sealed[place] == group {
						continue // or without structures, which is less
					}
					g := worlds[fmt.Sprint(world)]
					if g == nil {
						var err error
						if g, err = chunks.New(sealedOptions(t, v, world)); err != nil {
							t.Logf("%s, seed %d: %v", name, s.Seed, err)
							open[place] = "cannot be made"
							break
						}
						worlds[fmt.Sprint(world)] = g
					}
					a, why := rightArea(t, d, g, f)
					if why != "" {
						open[place] = why
						continue
					}
					a.Name = area
					if sealed[place] == "all" {
						l = withoutPlace(l, place)
					}
					l = withArea(l, world, a)
					sealed[place] = group
					added++
				}
			}
		}
	}
	for _, place := range slices.Sorted(maps.Keys(open)) {
		if sealed[place] == "" {
			t.Logf("open: %s: %s", place, open[place])
		}
	}
	t.Logf("%d samples more, %d places have one", added, len(sealed))
	if added == 0 {
		return
	}
	name := filepath.Join("testdata", "sealed", v+".txt.gz")
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(oracle.WriteSeals(f, l), f.Close()); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s takes %d bytes", name, info.Size())
	if info.Size() > 100<<10 {
		t.Errorf("want less than %d", 100<<10)
	}
}

// shownBy returns the group of an area and what it shows, such as a biome or a structure of a dimension, which is the same for all seeds and for samples with
// and without structures. Areas without a name show nothing that somebody would look for.
func shownBy(area string) (group, place string) {
	group, file, _ := strings.Cut(area, "/")
	f := sampleName.FindStringSubmatch(file + ".bin")
	if f == nil {
		return "", ""
	}
	if place = f[1] + "-" + f[3]; group == "sets" {
		return group, "structure " + place
	}
	return group, "biome " + place
}

// withoutPlace takes the areas of a place out of some seals.
func withoutPlace(l []oracle.Seal, place string) []oracle.Seal {
	for i := range l {
		l[i].Areas = slices.DeleteFunc(l[i].Areas, func(a oracle.Area) bool { _, p := shownBy(a.Name); return p == place })
	}
	return slices.DeleteFunc(l, func(s oracle.Seal) bool { return len(s.Areas) == 0 })
}

// withArea adds an area to the seal of its world.
func withArea(l []oracle.Seal, world oracle.Seal, a oracle.Area) []oracle.Seal {
	for i, s := range l {
		if s.Dimension == world.Dimension && s.Seed == world.Seed && s.Structures == world.Structures && s.Bare == world.Bare && s.Areas[0].Name != "" {
			l[i].Areas = append(s.Areas, a)
			return l
		}
	}
	world.Areas = []oracle.Area{a}
	return append(l, world)
}

// rightArea makes a sample of the game and compares it. It returns its seal, or why it has none.
func rightArea(t *testing.T, d *registry.Data, g *chunks.Generator, file string) (a oracle.Area, why string) {
	t.Helper()
	at := places(t, file)
	kept := map[[2]int32]things{}
	a = sealArea(t, d, g, at, kept)
	i, wrong, biomes := 0, 0, uint64(0)
	oracle.Each(t, file, func(w *oracle.Chunk) {
		if oracle.Hash(w.States) != a.Chunks[i].Hash {
			wrong++
		}
		biomes = oracle.Mix(biomes, oracle.Hash(w.Biomes))
		i++
	})
	if wrong > 0 {
		return a, fmt.Sprintf("%d of %d chunks differ in %s", wrong, i, filepath.Base(file))
	}
	if biomes != a.Biomes {
		return a, "the biomes differ in " + filepath.Base(file)
	}
	u, err := lookAtThings(d, lines(filepath.Join(where, strings.TrimSuffix(file, ".bin")+"-things.txt.gz")), kept, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(u.wrong) > 0 || u.missing+u.surplus > 0 {
		a.Things = 0 // not compared, until they are right
		t.Logf("%s: %d things and %d ticks differ, so only blocks and biomes are sealed", filepath.Base(file), len(u.wrong), u.missing+u.surplus)
	}
	return a, ""
}
