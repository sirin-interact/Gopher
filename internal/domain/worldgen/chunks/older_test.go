package chunks_test

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// olderVersions are those whose files have another form than the ones of the version that the other tests are for.
var olderVersions = [...]string{"26.3", "26.2", "26.1.2", "1.21.11"}

// olderGround and olderLand are the dimensions whose ground, and whose ground with everything that grows, are the same as in the game. The others are only compared
// with the flag strict, until they are.
var (
	olderGround = map[string]bool{"26.3/end": true, "26.2/end": true, "26.1.2/end": true, "1.21.11/end": true,
		"26.3/overworld": true, "26.2/overworld": true, "26.1.2/overworld": true, "1.21.11/overworld": true,
		"26.3/nether": true, "26.2/nether": true, "26.1.2/nether": true, "1.21.11/nether": true}
	olderLand = map[string]bool{"26.3/nether": true, "26.2/nether": true, "26.1.2/nether": true, "1.21.11/nether": true,
		"26.3/end": true, "26.2/end": true, "26.1.2/end": true, "1.21.11/end": true}
)

// optionsOf returns the settings of a dimension of any version, with the files of the game.
func optionsOf(tb testing.TB, v, dimension string) chunks.Options {
	tb.Helper()
	where = oracle.Dir(tb)
	o := chunks.Options{Seed: 1234, Data: sealedPack(tb, v), Files: layers{density.Dir(filepath.Join(where, v))}, Settings: "minecraft:" + dimension, Biomes: dimension, Height: 256, Unfinished: true}
	switch dimension {
	case "overworld":
		o.Bottom, o.Height = -64, 384
	case "end":
		o.Biomes = "the_end"
	}
	return o
}

// olderMaker returns a maker for a dimension of an older version. What it cannot make yet is told and the test ends. With bare it makes the ground alone, if need be.
func olderMaker(t *testing.T, s olderSample, bare bool) *chunks.Maker {
	t.Helper()
	o := optionsOf(t, s.version, s.dimension)
	o.Seed = s.seed
	g, err := chunks.New(o)
	if err != nil && bare {
		t.Logf("without features, as there is %v", err)
		o.Files = append(layers{density.Dir(filepath.Join(where, "packs", "bare"))}, o.Files.(layers)...)
		g, err = chunks.New(o)
	}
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
	return m
}

// olderSample is what one version made of one dimension and seed.
type olderSample struct {
	version, dimension string
	seed               int64
	files              []string
}

var seedOf = regexp.MustCompile(`_s(\d+)-\d+\.bin$`) // such as end-all_s21-03.bin. A name without it has the seed 1234

// olderSamples calls do for every version, dimension and seed that has files of the game in a folder, whose names begin with that of the dimension and a word.
func olderSamples(t *testing.T, done map[string]bool, folder, word string, do func(t *testing.T, s olderSample)) {
	where = oracle.Dir(t)
	for _, v := range olderVersions {
		for _, dimension := range []string{"overworld", "nether", "end"} {
			if !done[v+"/"+dimension] && !*strict {
				continue
			}
			files, _ := filepath.Glob(filepath.Join(where, "out", v, folder, dimension+"-"+word+"*.bin"))
			if dimension == "overworld" && word == "" {
				files, _ = filepath.Glob(filepath.Join(where, "out", v, "t", "w-*.bin")) // whose ground has names of its own
			}
			seeds := map[int64][]string{} // empty where nobody has asked this version yet
			for _, f := range files {
				if strings.Contains(f, "-lab_") {
					continue // it has settings of its own, see TestOlderLabs
				}
				seed := int64(1234)
				if n := seedOf.FindStringSubmatch(f); n != nil {
					seed, _ = strconv.ParseInt(n[1], 10, 64)
				}
				seeds[seed] = append(seeds[seed], "out/"+v+"/"+filepath.Base(filepath.Dir(f))+"/"+filepath.Base(f))
			}
			for seed, files := range seeds {
				t.Run(fmt.Sprintf("%s/%s-%d", v, dimension, seed), func(t *testing.T) { do(t, olderSample{v, dimension, seed, files}) })
			}
		}
	}
}

// TestOlderGround compares the ground of older versions with the game, and the biomes that they keep for cubes of four blocks.
func TestOlderGround(t *testing.T) {
	olderSamples(t, olderGround, "[tg]", "", func(t *testing.T, s olderSample) {
		d, m := sealedPack(t, s.version), olderMaker(t, s, true)
		var all differences
		n := 0
		for _, f := range s.files {
			oracle.Each(t, f, func(w *oracle.Chunk) {
				c := m.Ground(w.X, w.Z)
				all.look(d, w, c.States)
				n += len(w.States)
				if !slices.Equal(c.Cubes, w.Biomes) {
					t.Errorf("the biomes of the chunk %d %d differ", w.X, w.Z)
					count(t, func(r *row) { r.Biomes++ })
				}
			})
		}
		all.report(t, n)
		t.Logf("%d blocks compared", n)
	})
}

// BenchmarkOlderGround makes the same chunks as BenchmarkGround, in versions that compute some of it again with doubles.
func BenchmarkOlderGround(b *testing.B) {
	for _, v := range olderVersions {
		b.Run(v, func(b *testing.B) {
			where = oracle.Dir(b)
			o := optionsOf(b, v, "overworld")
			o.Files = append(layers{density.Dir(filepath.Join(where, "packs", "bare"))}, o.Files.(layers)...)
			g, err := chunks.New(o)
			if err != nil {
				b.Fatal(err)
			}
			m, err := g.NewMaker()
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			i := int32(0)
			for b.Loop() {
				m.Ground(i, 1000-i)
				i++
			}
		})
	}
}

// TestWetCaves compares chunks of 26.2 whose caves take grass away and leave water. In the datapack of this lab the surface is gold below one block of water and diamond below more, as the
// rules of the game itself make dirt of both.
func TestWetCaves(t *testing.T) {
	where = oracle.Dir(t)
	folder := filepath.Join("out", "26.2", "e", "wet")
	files, _ := filepath.Glob(filepath.Join(where, folder, "*.bin"))
	if len(files) == 0 {
		t.Skip("no samples")
	}
	o := optionsOf(t, "26.2", "overworld")
	o.Files = append(layers{density.Dir(filepath.Join(where, "packs", "e-wet-26.2")), density.Dir(filepath.Join(where, "packs", "bare"))}, o.Files.(layers)...)
	g, err := chunks.New(o)
	if err != nil {
		t.Fatal(err)
	}
	m, err := g.NewMaker()
	if err != nil {
		t.Fatal(err)
	}
	var all differences
	n := 0
	for _, f := range files {
		oracle.Each(t, filepath.ToSlash(filepath.Join(folder, filepath.Base(f))), func(w *oracle.Chunk) {
			all.look(o.Data, w, m.Ground(w.X, w.Z).States)
			n += len(w.States)
		})
	}
	all.report(t, n)
	t.Logf("%d blocks compared", n)
}

// TestOlderIcebergs compares nine frozen chunks of each older version in which it counts that an iceberg does not see the caves below it: 50 blocks are wrong in each when it does, as in
// 26.4.1. They come from a search over 2,100 chunks of frozen oceans, as the other samples have no iceberg.
func TestOlderIcebergs(t *testing.T) {
	where = oracle.Dir(t)
	for _, v := range olderVersions {
		t.Run(v, func(t *testing.T) {
			files, _ := filepath.Glob(filepath.Join(where, "out", v, "e", "ice", "*.bin"))
			if len(files) == 0 {
				t.Skip("no samples")
			}
			d, m := sealedPack(t, v), olderMaker(t, olderSample{version: v, dimension: "overworld", seed: 1234}, true)
			var all differences
			n := 0
			for _, f := range files {
				oracle.Each(t, "out/"+v+"/e/ice/"+filepath.Base(f), func(w *oracle.Chunk) {
					all.look(d, w, m.Ground(w.X, w.Z).States)
					n += len(w.States)
				})
			}
			all.report(t, n)
			t.Logf("%d blocks compared", n)
		})
	}
}

// TestOlderFeatures compares areas of older versions with everything that grows in them but no structure, and what blocks and the land hold.
func TestOlderFeatures(t *testing.T) {
	olderSamples(t, olderLand, "f", "all", func(t *testing.T, s olderSample) {
		compareOlder(t, s, olderMaker(t, s, false))
	})
}

// TestOlderLabs compares worlds for experiments in which older versions were allowed a few features only, as TestFeatures does for the version of the other tests.
func TestOlderLabs(t *testing.T) {
	where = oracle.Dir(t)
	for _, v := range olderVersions {
		files, _ := filepath.Glob(filepath.Join(where, "out", v, "f", "*-lab_*-0.bin"))
		for _, f := range files {
			name := strings.TrimSuffix(filepath.Base(f), "-0.bin")
			dimension, _, _ := strings.Cut(name, "-")
			if !olderLand[v+"/"+dimension] && !*strict {
				continue
			}
			t.Run(v+"/"+name, func(t *testing.T) {
				o := optionsOf(t, v, dimension)
				o.Files = append(layers{density.Dir(filepath.Join(where, "packs", v, "f-"+name))}, o.Files.(layers)...)
				if n := seedOf.FindStringSubmatch(f); n != nil {
					o.Seed, _ = strconv.ParseInt(n[1], 10, 64)
				}
				g, err := chunks.New(o)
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
				compareOlder(t, olderSample{v, dimension, o.Seed, []string{"out/" + v + "/f/" + filepath.Base(f)}}, m)
			})
		}
	}
}

// compareOlder makes the areas of a sample and looks at every block and at what blocks and the land hold. It returns how many blocks are looked at again in only one of the two.
func compareOlder(t *testing.T, s olderSample, m *chunks.Maker) (ticks int) {
	t.Helper()
	d := sealedPack(t, s.version)
	var all differences
	n, changed := 0, 0
	for _, f := range s.files {
		kept := map[[2]int32]things{}
		area := newArea(m, places(t, f))
		oracle.Each(t, f, func(w *oracle.Chunk) {
			at := [2]int32{w.X, w.Z}
			area.hold(held{at: at, want: w.Clone()})
			area.use(at,
				func(k [2]int32, c *feature.Chunk) { kept[k] = things{tiles: c.Tiles, beings: c.Beings, ticks: c.Ticks} },
				func(h held, c *feature.Chunk) {
					all.look(d, h.want, c.States)
					n += len(h.want.States)
					for i, s := range h.want.States {
						if s != area.bare[h.at][i] {
							changed++
						}
					}
				})
		})
		beside := strings.TrimSuffix(f, ".bin") + "-things.txt.gz"
		for _, file := range []string{beside, "out/" + s.version + "/mf/" + filepath.Base(beside)} {
			if file = filepath.Join(where, file); exists(file) {
				ticks += compareThings(t, d, file, kept, nil)
				break
			}
		}
	}
	all.report(t, n)
	t.Logf("%d blocks compared, the game changed %d", n, changed)
	return ticks
}

func exists(name string) bool {
	_, err := os.Stat(name)
	return err == nil
}

// TestWriteOlderSeals writes the hashes of the chunks that older versions made with everything that grows, for TestSealed. Like TestWriteSeals it runs only with the
// environment variable SEAL.
func TestWriteOlderSeals(t *testing.T) {
	if os.Getenv("SEAL") == "" {
		t.Skip("SEAL is not set")
	}
	seals := map[string][]oracle.Seal{}
	olderSamples(t, olderLand, "f", "all", func(t *testing.T, s olderSample) {
		one := oracle.Seal{Dimension: s.dimension, Seed: s.seed}
		for _, f := range s.files {
			var area []oracle.Sealed
			oracle.Each(t, f, func(c *oracle.Chunk) {
				area = append(area, oracle.Sealed{X: c.X, Z: c.Z, Hash: oracle.Hash(c.States)})
			})
			one.Areas = append(one.Areas, area)
		}
		seals[s.version] = append(seals[s.version], one)
	})
	for v, l := range seals {
		slices.SortFunc(l, func(a, b oracle.Seal) int {
			return cmp.Or(strings.Compare(a.Dimension, b.Dimension), cmp.Compare(a.Seed, b.Seed))
		})
		f, err := os.Create(filepath.Join("testdata", "sealed", v+".txt.gz"))
		if err != nil {
			t.Fatal(err)
		}
		if err := errors.Join(oracle.WriteSeals(f, l), f.Close()); err != nil {
			t.Fatal(err)
		}
	}
}
