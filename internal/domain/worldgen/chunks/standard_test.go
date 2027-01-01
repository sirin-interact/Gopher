package chunks_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/older"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// standardRight are the names of the standard samples in which nothing differs, such as 26.3/kinds/overworld-iceberg. The others are only compared with the flag strict,
// until they are. verify.sh of the oracle tells which ones those are, and writes this file with RIGHT=1.
var standardRight = sync.OnceValues(func() (map[string]bool, error) {
	raw, err := os.ReadFile(filepath.Join("testdata", "standard.txt"))
	right := map[string]bool{}
	for _, l := range strings.Fields(string(raw)) {
		right[l] = true
	}
	return right, err
})

// standard is a part of the samples that samples.sh of the oracle makes, the same for every version: the ground, all features, everything together, every structure and
// every kind of feature alone.
type standard struct {
	Group, Name, Dimension string
	Seed                   int64
	Structures             bool
	Pack                   string // the datapack of these worlds below the folder of the oracle, or nothing
	Files                  []string
}

// alone reports whether the sample has one kind of feature only: in large squares in a few biomes, or, where that shows little of it, in every biome that has it.
func (s standard) alone() bool { return s.Group == "kinds" || s.Group == "wide" }

// standards reads the list of them, by the names of their tests.
func standards(tb testing.TB, v string) map[string][]standard {
	tb.Helper()
	raw, err := os.ReadFile(filepath.Join(oracle.Dir(tb), "out", v, "std", "index.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		tb.Fatal(err)
	}
	var l []standard
	if err := json.Unmarshal(raw, &l); err != nil {
		tb.Fatal(err)
	}
	named := map[string][]standard{}
	for _, s := range l {
		name := s.Group + "/" + s.Dimension
		if s.Name != s.Dimension {
			name += "-" + s.Name
		}
		named[name] = append(named[name], s)
	}
	return named
}

// TestStandard compares the standard samples of all versions: those that are right, with one seed of three, or all of them with the flag strict.
func TestStandard(t *testing.T) {
	right, err := standardRight()
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range append([]string{version}, olderVersions[:]...) {
		for name, l := range standards(t, v) {
			if !*strict {
				if !right[v+"/"+name] {
					continue
				}
				first := l[0].Seed
				l = slices.DeleteFunc(l, func(s standard) bool { return s.Seed != first })
			}
			t.Run(v+"/"+name, func(t *testing.T) {
				t.Parallel()
				compareStandard(t, v, l)
			})
		}
	}
}

func compareStandard(t *testing.T, v string, l []standard) {
	d := sealedPack(t, v)
	var all differences
	n := 0
	for _, s := range l {
		g, without := standardWorld(t, v, s)
		count(t, func(r *row) { r.add(without) })
		m, err := g.NewMaker()
		if err != nil {
			t.Fatal(err)
		}
		all.world = fmt.Sprintf("s%d ", s.Seed)
		for _, f := range s.Files {
			if s.Group == "starts" {
				standardStarts(t, m, lines(filepath.Join(where, f)), &all)
				continue
			}
			if s.Group == "ground" {
				oracle.Each(t, f, func(w *oracle.Chunk) {
					c := m.Ground(w.X, w.Z)
					all.look(d, w, c.States)
					n += len(w.States)
					if !slices.Equal(cubesOf(c), w.Biomes) {
						count(t, func(r *row) { r.Biomes++ })
						t.Errorf("the biomes of the chunk %d %d differ", w.X, w.Z)
					}
				})
				continue
			}
			kept := map[[2]int32]things{}
			area := newArea(m, places(t, f))
			oracle.Each(t, f, func(w *oracle.Chunk) {
				at := [2]int32{w.X, w.Z}
				area.hold(held{at: at, want: &oracle.Chunk{X: w.X, Z: w.Z, Bottom: w.Bottom, States: slices.Clone(w.States)}})
				area.use(at,
					func(k [2]int32, c *feature.Chunk) { kept[k] = things{tiles: c.Tiles, beings: c.Beings, ticks: c.Ticks} },
					func(h held, c *feature.Chunk) {
						all.look(d, h.want, c.States)
						n += len(h.want.States)
						changed := 0
						for i, s := range h.want.States {
							if s != area.bare[h.at][i] {
								changed++
							}
						}
						count(t, func(r *row) { r.Changed += changed })
					})
			})
			compareThings(t, d, filepath.Join(where, strings.TrimSuffix(f, ".bin")+"-things.txt.gz"), kept, nil)
		}
	}
	all.report(t, n)
}

// standardStarts looks at every structure that begins in a square of 64 by 64 chunks, piece by piece. Wrong ones count as things.
func standardStarts(t *testing.T, m *chunks.Maker, game []string, all *differences) {
	t.Helper()
	type place struct {
		x, z int32
		id   string
	}
	want := map[place]string{}
	for _, l := range game {
		var p place
		if _, err := fmt.Sscan(l, &p.x, &p.z, &p.id); err != nil {
			t.Fatal(err)
		}
		v, err := nbt.Parse(strings.SplitN(l, " ", 4)[3])
		if err != nil {
			t.Fatal(err)
		}
		pieces, _ := v.(*nbt.Compound).List("Children")
		var b strings.Builder
		for _, one := range pieces.Items {
			b.WriteString(text(one) + "\n")
		}
		want[p] = b.String()
	}
	wrong := map[string]int{} // by what is wrong
	first := map[string]string{}
	bad := func(p place, format string) {
		k := fmt.Sprintf(format, strings.TrimPrefix(p.id, "minecraft:"))
		if wrong[k]++; wrong[k] == 1 {
			first[k] = fmt.Sprintf("%schunk %d %d", all.world, p.x, p.z)
		}
		count(t, func(r *row) { r.Things++ })
	}
	for z := int32(-32); z < 32; z++ {
		for x := int32(-32); x < 32; x++ {
			all.chunks++
			for _, s := range m.Starts(x, z) {
				p := place{x, z, s.ID}
				var b strings.Builder
				for _, one := range s.Pieces {
					b.WriteString(text(one.Save()) + "\n")
				}
				if w, is := want[p]; !is {
					bad(p, "%s begins with us only")
				} else if w != b.String() {
					bad(p, "%s has other pieces")
				}
				delete(want, p)
			}
		}
	}
	for p := range want {
		bad(p, "%s begins in the game only")
	}
	for k, n := range wrong {
		t.Errorf("%d times %s, first at %s", n, k, first[k])
		count(t, func(r *row) { r.Note = append(r.Note, fmt.Sprintf("%d %s at %s", n, k, first[k])) })
	}
}

// barePack returns the datapack of a version in which nothing grows.
func barePack(v string) string {
	name := "packs/std/" + v + "/bare"
	if _, err := os.Stat(filepath.Join(where, name+".zip")); err == nil {
		return name + ".zip"
	}
	return name
}

// cubesOf returns the biomes of cubes of four blocks. Versions since 26.4 keep one for each block, of which a sample has the first 4 x 4 x 4 of each section.
func cubesOf(c *feature.Chunk) []uint16 {
	if c.Cubes != nil {
		return c.Cubes
	}
	l := make([]uint16, len(c.Biomes)>>6)
	for i := range l {
		l[i] = c.Biomes[(i>>6<<4+i>>4&3)<<8|(i>>2&3)<<4|i&3]
	}
	return l
}

func (r *row) add(without map[string]string) {
	if r.Without == nil {
		r.Without = map[string]string{}
	}
	maps.Copy(r.Without, without)
}

// standardWorlds are the generators of the standard samples, as many samples lie in the same world and it takes long to read all structures of a version.
var standardWorlds sync.Map // standard without its name and files -> func() (*openWorld, error)

type openWorld struct {
	g       *chunks.Generator
	without map[string]string // the features and structures of this world that we cannot make, and why
}

type worldOf struct {
	version, group, name, dimension string
	seed                            int64
}

func standardWorld(t *testing.T, v string, s standard) (*chunks.Generator, map[string]string) {
	t.Helper()
	k := worldOf{v, s.Group, "", s.Dimension, s.Seed}
	if s.alone() {
		k.name = s.Name
	}
	once, _ := standardWorlds.LoadOrStore(k, sync.OnceValues(func() (*openWorld, error) { return openStandard(t, v, s) }))
	w, err := once.(func() (*openWorld, error))()
	if err != nil {
		t.Fatal(err)
	}
	if s.alone() {
		standardWorlds.Delete(k) // nobody else needs it
	}
	return w.g.Fresh(), w.without
}

func openStandard(t *testing.T, v string, s standard) (w *openWorld, err error) {
	w = &openWorld{without: map[string]string{}}
	o := optionsOf(t, v, s.Dimension)
	o.Seed = s.Seed
	files := o.Files.(layers)
	if s.Group == "ground" || s.Group == "sets" || s.Group == "starts" {
		s.Pack = barePack(v) // the ground is asked for before anything grows, so it does not matter what we cannot grow
	}
	if s.Pack != "" {
		files = append(layers{density.Dir(filepath.Join(where, s.Pack))}, files...)
	}
	left := lacking{of: files, v: v}
	if s.Group != "ground" {
		cannot, err := unmade(t, v)
		if err != nil {
			return nil, err
		}
		for _, f := range cannot.placed {
			left.names = append(left.names, f.id)
			if f.dimension[s.Dimension] && (s.Group == "all" || s.Group == "whole" || s.alone() && s.Name == f.kind) {
				w.without[f.id] = f.why
			}
		}
		if s.Structures {
			o.Structures = slices.DeleteFunc(setsOfVersion(t, v, ""), func(id string) bool { return cannot.sets[id] != "" })
			maps.Copy(w.without, cannot.sets)
		}
	}
	o.Files = left
	w.g, err = chunks.New(o)
	return w, err
}

// lacking are the files of a version in which placed features that we cannot make grow nowhere, so that everything else can be compared.
type lacking struct {
	of    layers
	v     string
	names []string
}

func (l lacking) JSON(kind, id string) ([]byte, error) {
	if kind == "placed_feature" && slices.Contains(l.names, strings.TrimPrefix(id, "minecraft:")) {
		if l.v >= "26.3" {
			return []byte(`{"feature":{"type":"minecraft:no_op"},"placement":[]}`), nil
		}
		return []byte(`{"feature":{"type":"minecraft:no_op","config":{}},"placement":[]}`), nil
	}
	return l.of.JSON(kind, id)
}

func (l lacking) Structure(id string) ([]byte, error) { return l.of.Structure(id) }

// unmadeThings are what the files of a version have and we cannot make.
type unmadeThings struct {
	placed []unmadePlaced
	sets   map[string]string // name -> why
}

type unmadePlaced struct {
	id, kind, why string
	dimension     map[string]bool
}

var unmadeOf sync.Map // string -> func() unmadeThings

// unmade finds them, once for each version.
func unmade(t *testing.T, v string) (unmadeThings, error) {
	once, _ := unmadeOf.LoadOrStore(v, sync.OnceValues(func() (unmadeThings, error) { return findUnmade(t, v) }))
	return once.(func() (unmadeThings, error))()
}

// findUnmade tries to read everything. Any error counts: a file in a form that nobody has looked at yet may lack a field that we need.
func findUnmade(t *testing.T, v string) (l unmadeThings, err error) {
	l.sets = map[string]string{}
	facts, err := feature.NewFacts(sealedPack(t, v))
	if err != nil {
		return l, err
	}
	at := map[string]int{}
	for _, dimension := range []string{"overworld", "nether", "end"} {
		o := optionsOf(t, v, dimension)
		_, used, err := chunks.Biomes(o)
		if err != nil {
			return l, err
		}
		files, err := older.Open(o.Files, o.Settings)
		if err != nil {
			return l, err
		}
		book := feature.NewBook(facts, files)
		for _, id := range used {
			raw, err := files.JSON("biome", string(o.Data.Reg["minecraft:worldgen/biome"].Key(registry.ID(id))))
			if err != nil {
				return l, err
			}
			var b struct{ Features []json.RawMessage }
			if err := json.Unmarshal(raw, &b); err != nil {
				return l, err
			}
			for _, step := range b.Features {
				names, err := chunks.Names(step)
				if err != nil {
					return l, err
				}
				for _, n := range names {
					n = strings.TrimPrefix(n, "minecraft:")
					if i, ok := at[n]; ok {
						if i >= 0 {
							l.placed[i].dimension[dimension] = true
						}
						continue
					}
					at[n] = -1
					if _, err := book.Placed(json.RawMessage(strconv.Quote("minecraft:" + n))); err != nil {
						at[n] = len(l.placed)
						l.placed = append(l.placed, unmadePlaced{n, kindOfPlaced(o.Files, n), err.Error(), map[string]bool{dimension: true}})
					}
				}
			}
		}
	}
	o := optionsOf(t, v, "overworld")
	o.Files = append(layers{density.Dir(filepath.Join(where, barePack(v)))}, o.Files.(layers)...)
	sets := setsOfVersion(t, v, "")
	if o.Structures = nil; len(sets) > 0 {
		if _, err := chunks.New(o); err != nil {
			return l, err // the land itself
		}
	}
	if o.Structures = sets; len(sets) > 0 {
		if _, err := chunks.New(o); err != nil {
			for _, s := range sets {
				o.Structures = []string{s}
				if _, err := chunks.New(o); err != nil {
					l.sets[s] = err.Error()
				}
			}
		}
	}
	return l, nil
}

// kindOfPlaced returns the type of what a placed feature places.
func kindOfPlaced(files chunks.Files, id string) string {
	raw, err := files.JSON("placed_feature", "minecraft:"+id)
	if err != nil {
		return ""
	}
	var p struct{ Feature json.RawMessage }
	if json.Unmarshal(raw, &p) != nil {
		return ""
	}
	var name string
	if json.Unmarshal(p.Feature, &name) == nil {
		if p.Feature, err = files.JSON("feature", name); err != nil {
			if p.Feature, err = files.JSON("configured_feature", name); err != nil {
				return ""
			}
		}
	}
	var f struct{ Type string }
	if json.Unmarshal(p.Feature, &f) != nil {
		return ""
	}
	return strings.TrimPrefix(f.Type, "minecraft:")
}
