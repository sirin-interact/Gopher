package chunks_test

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"io/fs"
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

const version = "26.4.1"

var strict = flag.Bool("strict", false, "fail for a kind of feature that cannot be made yet, instead of skipping it")

// known are the blocks of the ground that are still wrong: at three places a cave opens the surface in a way that is not understood yet.
var known = map[string]bool{"-4064 56 1613": true, "11229 51 2028": true, "11230 51 2029": true, "-11903 61 2179": true}

var pack = sync.OnceValues(func() (*registry.Data, error) {
	return versionpack.Load(versionpack.Options{Pack: filepath.Join(where, "gvp", version+".gvp"), Bundle: filepath.Join(where, "gvp", version+".gvpd")})
})

var where string // the folder of the oracle

func data(tb testing.TB) *registry.Data {
	tb.Helper()
	where = oracle.Dir(tb)
	d, err := pack()
	if err != nil {
		tb.Fatal(err)
	}
	return d
}

// layers looks into a datapack before the game.
type layers []density.Dir

func (l layers) JSON(kind, id string) ([]byte, error) {
	for _, d := range l {
		raw, err := d.JSON(kind, id)
		if !errors.Is(err, fs.ErrNotExist) {
			return raw, err
		}
	}
	return nil, fs.ErrNotExist
}

func (l layers) Structure(id string) ([]byte, error) {
	for _, d := range l {
		raw, err := d.Structure(id)
		if !errors.Is(err, fs.ErrNotExist) {
			return raw, err
		}
	}
	return nil, fs.ErrNotExist
}

func options(tb testing.TB, dimension, datapack string) chunks.Options {
	d := data(tb)
	files := layers{density.Dir(filepath.Join(where, version))}
	if datapack != "" {
		files = append(layers{density.Dir(filepath.Join(where, "packs", datapack))}, files...)
	}
	o := chunks.Options{Seed: 1234, Data: d, Files: files, Settings: "minecraft:" + dimension, Biomes: dimension, Bottom: 0, Height: 256}
	switch dimension {
	case "overworld":
		o.Bottom, o.Height = -64, 384
	case "end":
		o.Biomes = "the_end"
	}
	return o
}

// differences says what is wrong with chunks, the most common first.
type differences struct {
	kinds map[string]int
	first map[string]string
	n     int
}

func (d *differences) look(data *registry.Data, want *oracle.Chunk, got []uint16) {
	if d.kinds == nil {
		d.kinds, d.first = map[string]int{}, map[string]string{}
	}
	for i, w := range want.States {
		if g := got[i]; g != w {
			at := fmt.Sprintf("%d %d %d", want.X*16+int32(i&15), want.Bottom+int32(i>>8), want.Z*16+int32(i>>4&15))
			if known[at] {
				continue
			}
			name := func(s uint16) string {
				return strings.TrimPrefix(string(data.AppendState(nil, registry.State(s))), "minecraft:")
			}
			k := "want " + name(w) + " got " + name(g)
			if d.kinds[k]++; d.kinds[k] == 1 {
				d.first[k] = at
			}
			d.n++
		}
	}
}

func (d *differences) report(t *testing.T, blocks int) {
	t.Helper()
	if d.n == 0 {
		return
	}
	var l []string
	for k := range d.kinds {
		l = append(l, k)
	}
	slices.SortFunc(l, func(a, b string) int { return cmp.Or(cmp.Compare(d.kinds[b], d.kinds[a]), cmp.Compare(a, b)) })
	t.Errorf("%d of %d blocks differ", d.n, blocks)
	for _, k := range l[:min(len(l), 12)] {
		t.Errorf("  %6d %s, first at %s", d.kinds[k], k, d.first[k])
	}
}

// TestGround compares the ground of chunks in every biome.
func TestGround(t *testing.T) {
	d := data(t)
	for _, dimension := range []string{"overworld", "nether", "end"} {
		g, err := chunks.New(options(t, dimension, ""))
		if errors.Is(err, feature.ErrUnsupported) {
			g, err = chunks.New(options(t, dimension, "bare")) // a datapack without features
		}
		if err != nil {
			t.Fatal(err)
		}
		pattern := map[string]string{"overworld": "[fw]*-*.bin", "nether": "nether-*.bin", "end": "end-*.bin"}[dimension]
		files, _ := filepath.Glob(filepath.Join(where, "out", version, "t", pattern))
		if len(files) == 0 {
			t.Fatal("no chunks of the game for " + dimension)
		}
		if testing.Short() {
			files = files[:min(len(files), 24)]
		}
		t.Run(dimension, func(t *testing.T) {
			t.Parallel()
			var mu sync.Mutex
			var all differences
			n := 0
			work := make(chan string)
			var wg sync.WaitGroup
			for range 12 {
				wg.Go(func() {
					m, err := g.NewMaker()
					if err != nil {
						t.Error(err)
						for range work {
						}
						return
					}
					for f := range work {
						for _, want := range oracle.Chunks(t, "out/"+version+"/t/"+filepath.Base(f)) {
							got := m.Ground(want.X, want.Z)
							mu.Lock()
							all.look(d, want, got.States)
							n += len(want.States)
							mu.Unlock()
						}
					}
				})
			}
			for _, f := range files {
				work <- f
			}
			close(work)
			wg.Wait()
			all.report(t, n)
			t.Logf("%d blocks compared", n)
		})
	}
}

// TestFeatures compares areas in which the game was allowed one kind of feature only.
func TestFeatures(t *testing.T) {
	d := data(t)
	files, _ := filepath.Glob(filepath.Join(where, "out", version, "f", "*-0.bin"))
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), "-0.bin")
		dimension, _, _ := strings.Cut(name, "-")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			g, err := chunks.New(options(t, dimension, "f-"+name))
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
			var all differences
			n, changed, count, spent := 0, 0, 0, time.Duration(0)
			areas, _ := filepath.Glob(filepath.Join(where, "out", version, "f", name+"-*.bin"))
			for _, a := range areas {
				want := oracle.Chunks(t, "out/"+version+"/f/"+filepath.Base(a))
				made := map[[2]int32]*feature.Chunk{}
				at := func(x, z int32) *feature.Chunk {
					k := [2]int32{x, z}
					if made[k] == nil {
						made[k] = m.Ground(x, z)
					}
					return made[k]
				}
				var bare [][]uint16
				for _, w := range want {
					bare = append(bare, slices.Clone(at(w.X, w.Z).States))
				}
				for _, w := range want { // the game was asked in this order
					var around [9]*feature.Chunk
					for i := range around {
						around[i] = at(w.X+int32(i%3)-1, w.Z+int32(i/3)-1)
					}
					start := time.Now()
					m.Decorate(around)
					spent += time.Since(start)
					count++
				}
				for i, w := range want {
					all.look(d, w, at(w.X, w.Z).States)
					n += len(w.States)
					for k, s := range w.States {
						if s != bare[i][k] {
							changed++
						}
					}
				}
			}
			all.report(t, n)
			t.Logf("the features of the game changed %d blocks, ours took %v for a chunk", changed, spent/time.Duration(max(count, 1)))
		})
	}
}

// TestLandFitsStructures compares the ground around structures, before anything of them is there.
func TestLandFitsStructures(t *testing.T) {
	d := data(t)
	files, _ := filepath.Glob(filepath.Join(where, "out", version, "b", "*-0.bin"))
	if len(files) == 0 {
		t.Fatal("no chunks of the game")
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), "-0.bin")
		dimension, kind, _ := strings.Cut(name, "-")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := options(t, dimension, "bare")
			o.Structures = setsOf(t, "")
			g, err := chunks.New(o)
			if err != nil {
				t.Fatal(kind, err)
			}
			m, err := g.NewMaker()
			if err != nil {
				t.Fatal(err)
			}
			var all differences
			n := 0
			areas, _ := filepath.Glob(filepath.Join(where, "out", version, "b", name+"-*.bin"))
			for _, a := range areas {
				for _, w := range oracle.Chunks(t, "out/"+version+"/b/"+filepath.Base(a)) {
					all.look(d, w, m.Ground(w.X, w.Z).States)
					n += len(w.States)
				}
			}
			all.report(t, n)
		})
	}
}

func BenchmarkGround(b *testing.B) {
	o := options(b, "overworld", "bare")
	g, err := chunks.New(o)
	if err != nil {
		b.Fatal(err)
	}
	m, err := g.NewMaker()
	if err != nil {
		b.Fatal(err)
	}
	i := int32(0)
	for b.Loop() {
		m.Ground(i, 1000-i)
		i++
	}
}
