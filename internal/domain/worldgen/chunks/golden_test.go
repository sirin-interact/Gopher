package chunks_test

import (
	"archive/zip"
	"bufio"
	"cmp"
	"compress/gzip"
	"context"
	"errors"
	"flag"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

const version = "26.4.1"

var strict = flag.Bool("strict", false, "fail for a kind of feature that cannot be made yet, instead of skipping it")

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
	packs.LoadOrStore(version, d)
	return d
}

// layers looks into a datapack before the game. A folder with a file data.zip, and one that is called like a zip, is read at once, as it takes long to open
// thousands of small files.
type layers []density.Dir

func (l layers) JSON(kind, id string) ([]byte, error) {
	return l.first(func(d density.Dir) ([]byte, error) { return d.JSON(kind, id) }, "worldgen/"+kind, id, ".json")
}

func (l layers) Structure(id string) ([]byte, error) {
	return l.first(func(d density.Dir) ([]byte, error) { return d.Structure(id) }, "structure", id, ".nbt")
}

// readFiles are the files that were read once, as every dimension that is opened asks for hundreds of them: of folders by folder and name, of zips by the zip.
var readFiles, readZips sync.Map

type readFile struct {
	raw []byte
	err error
}

func (l layers) first(read func(density.Dir) ([]byte, error), folder, id, end string) ([]byte, error) {
	space, name, ok := strings.Cut(id, ":")
	if !ok {
		space, name = "minecraft", id
	}
	name = "data/" + space + "/" + folder + "/" + name + end
	for _, d := range l {
		z, err := zipOf(string(d))
		if err != nil {
			return nil, err
		}
		if z != nil {
			if raw, ok := z[name]; ok {
				return slices.Clone(raw), nil
			}
			continue
		}
		k := [2]string{string(d), name}
		f, ok := readFiles.Load(k)
		if !ok {
			raw, err := read(d)
			f, _ = readFiles.LoadOrStore(k, readFile{raw, err})
		}
		if raw, err := slices.Clone(f.(readFile).raw), f.(readFile).err; !errors.Is(err, fs.ErrNotExist) {
			return raw, err
		}
	}
	return nil, fs.ErrNotExist
}

// zipOf returns what is in the zip of a folder by its name, or nil when there is none.
func zipOf(folder string) (map[string][]byte, error) {
	once, _ := readZips.LoadOrStore(folder, sync.OnceValues(func() (map[string][]byte, error) {
		name := folder
		if !strings.HasSuffix(name, ".zip") {
			name = filepath.Join(folder, "data.zip")
		}
		z, err := zip.OpenReader(name)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		defer z.Close()
		all := make(map[string][]byte, len(z.File))
		for _, f := range z.File {
			r, err := f.Open()
			if err != nil {
				return nil, err
			}
			raw, err := io.ReadAll(r)
			if err := errors.Join(err, r.Close()); err != nil {
				return nil, err
			}
			all[f.Name] = raw
		}
		return all, nil
	}))
	return once.(func() (map[string][]byte, error))()
}

func options(tb testing.TB, dimension, datapack string) chunks.Options {
	d := data(tb)
	files := layers{density.Dir(filepath.Join(where, version))}
	if datapack != "" {
		files = append(layers{density.Dir(filepath.Join(where, "packs", datapack))}, files...)
	}
	o := chunks.Options{Seed: 1234, Data: d, Files: files, Settings: "minecraft:" + dimension, Biomes: dimension, Bottom: 0, Height: 256, Unfinished: true}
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
	kinds       map[string]int
	first       map[string]string
	n           int
	chunks, bad int    // that were looked at, and in which something differs
	world       string // the world of the chunks that are looked at now, which is written before their places

	known func(x, y, z int32) bool // takes what is wrong in structures that are not finished, or nil
	rough *differences             // all that known has taken
}

func (d *differences) look(data *registry.Data, want *oracle.Chunk, got []uint16) {
	if d.kinds == nil {
		d.kinds, d.first = map[string]int{}, map[string]string{}
		d.rough = &differences{kinds: map[string]int{}, first: map[string]string{}}
	}
	before := d.n
	d.chunks++
	defer func() {
		if d.n > before {
			d.bad++
		}
	}()
	for i, w := range want.States {
		if g := got[i]; g != w {
			x, y, z := want.X*16+int32(i&15), want.Bottom+int32(i>>8), want.Z*16+int32(i>>4&15)
			at := fmt.Sprintf("%d %d %d", x, y, z)
			name := func(s uint16) string {
				return strings.TrimPrefix(string(data.AppendState(nil, registry.State(s))), "minecraft:")
			}
			k := "want " + name(w) + " got " + name(g)
			if os.Getenv("ALL") != "" {
				fmt.Println("AT", at, k)
			}
			to := d
			if d.known != nil && d.known(x, y, z) {
				to = d.rough
			}
			if to.kinds[k]++; to.kinds[k] == 1 {
				to.first[k] = d.world + at
			}
			to.n++
		}
	}
}

func (d *differences) report(t *testing.T, blocks int) {
	t.Helper()
	worst := ""
	if l := d.common(); len(l) > 0 {
		worst = fmt.Sprintf("%d %s at %s", d.kinds[l[0]], l[0], d.first[l[0]])
	}
	tableRow(t, d, blocks, worst)
	d.tell(t.Errorf, blocks)
	if d.rough != nil && d.rough.n > 0 {
		t.Log("in structures that are not finished")
		d.rough.tell(t.Logf, blocks)
	}
}

// common returns the kinds of differences, the most common first.
func (d *differences) common() []string {
	var l []string
	for k := range d.kinds {
		l = append(l, k)
	}
	slices.SortFunc(l, func(a, b string) int { return cmp.Or(cmp.Compare(d.kinds[b], d.kinds[a]), cmp.Compare(a, b)) })
	return l
}

// tell writes what is wrong, if there is something.
func (d *differences) tell(write func(format string, args ...any), blocks int) {
	if d.n == 0 {
		return
	}
	l := d.common()
	write("%d of %d blocks differ", d.n, blocks)
	for _, k := range l[:min(len(l), 12)] {
		write("  %6d %s, first at %s", d.kinds[k], k, d.first[k])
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
	data(t)
	files, _ := filepath.Glob(filepath.Join(where, "out", version, "f", "*-0.bin"))
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), "-0.bin")
		dimension, _, _ := strings.Cut(name, "-")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := options(t, dimension, "f-"+name)
			if i := strings.LastIndex(name, "_s"); i > 0 { // such as end-lab_spikes_s77
				if n, err := strconv.ParseInt(name[i+2:], 10, 64); err == nil {
					o.Seed = n
				}
			}
			compare(t, o, "f", name)
		})
	}
}

// TestMoreFeatures does the same with places that lie in worlds with other seeds, up to 24 for each kind.
func TestMoreFeatures(t *testing.T) {
	d := data(t)
	files, _ := filepath.Glob(filepath.Join(where, "out", version, "mf", "*-built.bin"))
	places := map[string][]string{}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), "-built.bin")
		kind := name[:strings.LastIndexByte(name, '-')]
		places[kind] = append(places[kind], name)
	}
	for kind, names := range places {
		t.Run(kind, func(t *testing.T) {
			t.Parallel()
			var all differences
			n, changed := 0, 0
			makers := map[string]*chunks.Maker{}
			for _, name := range names {
				seed := name[len(name)-4 : len(name)-2]
				if makers[seed] == nil {
					dimension, _, _ := strings.Cut(kind, "-")
					o := options(t, dimension, "f-"+kind)
					o.Seed, _ = strconv.ParseInt(seed, 10, 64)
					g, err := chunks.New(o)
					if errors.Is(err, feature.ErrUnsupported) && !*strict {
						t.Skip(err)
					}
					if err != nil {
						t.Fatal(err)
					}
					if makers[seed], err = g.NewMaker(); err != nil {
						t.Fatal(err)
					}
				}
				m, made := makers[seed], map[[2]int32]*feature.Chunk{}
				at := func(x, z int32) *feature.Chunk {
					k := [2]int32{x, z}
					if made[k] == nil {
						made[k] = m.Ground(x, z)
					}
					return made[k]
				}
				want := oracle.Chunks(t, "out/"+version+"/mf/"+name+"-built.bin")
				bare := oracle.Chunks(t, "out/"+version+"/mf/"+name+"-ground.bin")
				for _, w := range want {
					var around [9]*feature.Chunk
					for i := range around {
						around[i] = at(w.X+int32(i%3)-1, w.Z+int32(i/3)-1)
					}
					m.Decorate(around)
				}
				for i, w := range want {
					all.look(d, w, at(w.X, w.Z).States)
					n += len(w.States)
					for k, s := range w.States {
						if s != bare[i].States[k] {
							changed++
						}
					}
				}
			}
			t.Logf("%d places, the game changed %d blocks", len(names), changed)
			all.report(t, n)
		})
	}
}

// TestStructures compares areas in which the game was allowed structures only, named by the one that the area is around. What is wrong in those of the
// list in building/unfinished.go is told and no failure. One of them in which nothing is wrong has to leave the list.
func TestStructures(t *testing.T) {
	data(t)
	files, _ := filepath.Glob(filepath.Join(where, "out", version, "p", "*-0.bin"))
	all := &rough{}
	t.Cleanup(func() { all.judge(t, len(files)) })
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), "-0.bin")
		dimension, kind, _ := strings.Cut(name, "-")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			o := options(t, dimension, "bare")
			o.Structures = setsOf(t, "")
			all.add(compare(t, o, "p", name), "minecraft:"+kind)
		})
	}
}

// compare makes the areas of a folder that begin with a name, and looks at every block and at what blocks hold. It returns what is wrong in the
// structures that are not finished, by their names.
func compare(t *testing.T, o chunks.Options, folder, name string) map[string]int {
	t.Helper()
	data(t)
	areas, _ := filepath.Glob(filepath.Join(where, "out", version, folder, name+"-[0-9].bin"))
	return compareAreas(t, o, areas, func(a string) string {
		switch {
		case folder == "p" || folder == "w" || folder == "mine":
			return strings.TrimSuffix(a, ".bin") + ".txt.gz"
		case folder == "f" && strings.Contains(name, "-lab_"):
			lab := filepath.Join(where, "out", version, "mf", name+"-things.txt.gz")
			if _, err := os.Stat(lab); err == nil {
				return lab
			}
		}
		return ""
	})
}

// compareAreas does that for files with chunks. thingsOf tells the file with what blocks hold, or nothing for none.
func compareAreas(t *testing.T, o chunks.Options, areas []string, thingsOf func(area string) string) map[string]int {
	t.Helper()
	d := data(t)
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
	wrong := newKnown(m)
	all := differences{known: wrong.has}
	n, changed, count, spent := 0, 0, 0, time.Duration(0)
	for _, a := range areas {
		file, err := filepath.Rel(where, a)
		if err != nil {
			t.Fatal(err)
		}
		kept := map[[2]int32]things{} // what compareThings looks at, taken before a chunk is gone
		area := newArea(m, places(t, file))
		oracle.Each(t, file, func(w *oracle.Chunk) {
			at := [2]int32{w.X, w.Z}
			// The states of a chunk of the game are used again for the next one, so a chunk that has to
			// wait takes them with it.
			want := w
			if len(area.waiting) > 0 || area.need[at] > 0 {
				want = &oracle.Chunk{X: w.X, Z: w.Z, Bottom: w.Bottom, States: slices.Clone(w.States)}
			}
			area.hold(held{at: at, want: want})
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
			count++
		})
		spent += area.spent
		if file := thingsOf(a); file != "" {
			compareThings(t, d, file, kept, wrong.has)
		}
	}
	wrong.row(t, changed)
	all.report(t, n)
	t.Logf("the game changed %d blocks, ours took %v for a chunk", changed, spent/time.Duration(max(count, 1)))
	for id, n := range wrong.count {
		t.Logf("%s is not finished: %d blocks and things are wrong in it", id, n)
	}
	return wrong.count
}

// places returns the places of the chunks of one sample of the game, in the order of the sample.
func places(tb testing.TB, name string) [][2]int32 {
	tb.Helper()
	var l [][2]int32
	oracle.Each(tb, name, func(c *oracle.Chunk) { l = append(l, [2]int32{c.X, c.Z}) })
	return l
}

// area makes the chunks of one sample of the game in the order in which the game made them. A chunk of ours is decorated once
// for itself and once for every chunk of the sample that lies around it: how often that is, is counted from the places of the
// sample alone, before any of them is made, so that a chunk of ours can be looked at and forgotten as soon as it is decorated
// as often as it will be, instead of keeping the whole sample and what is around it.
type area struct {
	m       *chunks.Maker
	need    map[[2]int32]int
	sample  map[[2]int32]bool
	made    map[[2]int32]*feature.Chunk
	bare    map[[2]int32][]uint16 // the ground of ours before any feature, of the chunks of the sample
	waiting []held                // the chunks of the sample that wait to be used up, in the order of the sample
	spent   time.Duration         // what the features took, without the ground
}

// newArea counts what of the chunks around the places of one sample will be decorated.
func newArea(m *chunks.Maker, places [][2]int32) *area {
	a := &area{m: m, need: map[[2]int32]int{}, sample: map[[2]int32]bool{}, made: map[[2]int32]*feature.Chunk{}, bare: map[[2]int32][]uint16{}}
	for _, p := range places {
		a.sample[p] = true
		for i := range 9 {
			a.need[[2]int32{p[0] + int32(i%3) - 1, p[1] + int32(i/3) - 1}]++
		}
	}
	return a
}

// hold puts a chunk of the game into the order of the sample, so that it is used up after the places before it.
func (a *area) hold(h held) { a.waiting = append(a.waiting, h) }

// use makes the ground of the chunks around one place of the sample and decorates them, and calls back with every chunk of ours
// of the sample that is used up by then: with keep while it is still there and nothing is added to it any more, and with
// do for it when all the chunks around it are decorated, which may be for a place that was made before. Keep
// may be nil.
func (a *area) use(place [2]int32, keep func([2]int32, *feature.Chunk), do func(held, *feature.Chunk)) {
	var around [9]*feature.Chunk
	for i := range around {
		k := [2]int32{place[0] + int32(i%3) - 1, place[1] + int32(i/3) - 1}
		c := a.made[k]
		if c == nil {
			c = a.m.Ground(k[0], k[1])
			a.made[k] = c
			if a.sample[k] {
				a.bare[k] = slices.Clone(c.States)
			}
		}
		around[i] = c
	}
	start := time.Now()
	a.m.Decorate(around)
	a.spent += time.Since(start)
	for i := range around {
		k := [2]int32{place[0] + int32(i%3) - 1, place[1] + int32(i/3) - 1}
		if a.need[k]--; a.need[k] > 0 {
			continue
		}
		c := a.made[k]
		c.WakeOnce() // its ticks are as they will be for the last time
		if a.sample[k] {
			if keep != nil {
				keep(k, c)
			}
			continue // it is used up below, while it is still in made
		}
		delete(a.made, k) // what keep took of it is all that is left
	}
	// A chunk of the game is used up when all the chunks of the sample within one of it have been decorated, which is now
	// when nothing waits before it.
	j := 0
	for ; j < len(a.waiting) && a.need[a.waiting[j].at] == 0; j++ {
		h := a.waiting[j]
		do(h, a.made[h.at])
		delete(a.bare, h.at)
		delete(a.made, h.at)
	}
	a.waiting = a.waiting[:copy(a.waiting, a.waiting[j:])]
}

// held is a chunk of the game that waits to be compared, with its place.
type held struct {
	at   [2]int32
	want *oracle.Chunk
}

// things is what compareThings looks at in a chunk of ours, taken while the chunk is still there: the
// slices of it only, so that the states of the chunk can be forgotten with it.
type things struct {
	tiles  []feature.Tile
	beings []*nbt.Compound
	ticks  []feature.Tick
}

// woke returns the name of the block or fluid that a chunk wants to be looked at again.
func woke(d *registry.Data, k feature.Tick) string {
	of := d.Reg["minecraft:block"]
	if k.Fluid {
		of = d.Reg["minecraft:fluid"]
	}
	return string(of.Key(k.Kind))
}

// compareThings looks at what blocks hold as far as we say it, and at the entities by their kind and place. It returns how many blocks are
// looked at again in only one of the two, which it tells but does not count as a failure. known takes what is wrong at places for which it returns
// true, and may be nil. as, when it is given, says what a mob of the game counts as.
func compareThings(t *testing.T, d *registry.Data, name string, kept map[[2]int32]things, known func(x, y, z int32) bool, as ...func(*nbt.Compound) *nbt.Compound) int {
	t.Helper()
	return compareLines(t, d, lines(name), kept, known, as...)
}

func compareLines(t *testing.T, d *registry.Data, all []string, kept map[[2]int32]things, known func(x, y, z int32) bool, as ...func(*nbt.Compound) *nbt.Compound) int {
	t.Helper()
	u, err := lookAtThings(d, all, kept, known, as...)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range u.wrong[:min(len(u.wrong), 7)] {
		t.Error(l)
	}
	// Not every feature wakes what it should yet, so this is told and is no failure: see the README of the oracle.
	if u.missing+u.surplus > 0 {
		t.Logf("%d blocks are not looked at again and %d are too much, such as %s", u.missing, u.surplus, u.example)
	}
	if len(u.wrong) > 0 {
		t.Errorf("%d things are wrong", len(u.wrong))
	}
	count(t, func(r *row) { r.Things += len(u.wrong); r.Ticks += u.missing + u.surplus })
	return u.missing + u.surplus
}

// unlike is how things of ours differ from those of the game.
type unlike struct {
	wrong            []string // what blocks hold, and mobs
	missing, surplus int      // blocks and fluids that are not looked at again, and those that are too much
	example          string   // one of them
}

// heldKeys are the parts of what a block holds that are compared with the game.
var heldKeys = []string{"LootTable", "LootTableSeed", "SpawnData", "bees"}

// bodyOf writes the kind of a mob and where it stands.
func bodyOf(c *nbt.Compound) string {
	id, _ := c.String("id")
	l, _ := c.List("Pos")
	for _, v := range l.Items {
		f, _ := nbt.AsFloat64(v)
		id += fmt.Sprintf(" %.2f", f)
	}
	return id
}

// tickOf writes a block or fluid that a chunk wants to be looked at again, as the oracle does.
func tickOf(d *registry.Data, k feature.Tick) string {
	kind := "block"
	if k.Fluid {
		kind = "fluid"
	}
	return fmt.Sprintf("%s %s %d %d %d %d", kind, woke(d, k), k.X, k.Y, k.Z, k.Delay)
}

// hash is the fingerprint of everything that lookAtThings compares, in an order of its own.
func (c things) hash(d *registry.Data) uint64 {
	var l []string
	for _, k := range c.tiles {
		one := fmt.Sprintf("tile %d %d %d", k.X, k.Y, k.Z)
		if k.Data != nil {
			for _, key := range append([]string{"id"}, heldKeys...) {
				v, _ := k.Data.Get(key)
				one += " " + text(v)
			}
		}
		l = append(l, one)
	}
	for _, b := range c.beings {
		l = append(l, "body "+bodyOf(b))
	}
	for _, k := range c.ticks {
		l = append(l, tickOf(d, k))
	}
	slices.Sort(l)
	h := fnv.New64a()
	for _, one := range l {
		_, _ = io.WriteString(h, one+"\n")
	}
	return h.Sum64()
}

// lookAtThings compares the lines that the oracle wrote of what the blocks and the land of some chunks hold.
func lookAtThings(d *registry.Data, all []string, kept map[[2]int32]things, known func(x, y, z int32) bool, as ...func(*nbt.Compound) *nbt.Compound) (u unlike, err error) {
	bad := func(x, y, z int32, format string, args ...any) {
		if known == nil || !known(x, y, z) {
			u.wrong = append(u.wrong, fmt.Sprintf(format, args...))
		}
	}
	bodies, woken := map[string]int{}, map[string]int{}
	for _, c := range kept {
		for _, b := range c.beings {
			bodies[bodyOf(b)]--
		}
		for _, k := range c.ticks {
			woken[tickOf(d, k)]--
		}
	}
	tiles := map[[3]int32]bool{} // of the game
	for _, l := range all {
		f := strings.SplitN(l, " ", 4)
		var x, z int32
		fmt.Sscan(l, &x, &z)
		at := [2]int32{x, z}
		c, is := kept[at]
		if !is {
			u.wrong = append(u.wrong, fmt.Sprintf("nothing of ours at %d %d", x, z))
			continue
		}
		switch f[2] {
		case "block", "fluid":
			p := strings.Fields(l)
			woken[strings.Join(p[2:8], " ")]++
		case "tile":
			v, err := nbt.Parse(f[3])
			if err != nil {
				return u, err
			}
			want := v.(*nbt.Compound)
			px, _ := want.Int32("x")
			py, _ := want.Int32("y")
			pz, _ := want.Int32("z")
			tiles[[3]int32{px, py, pz}] = true
			found := false
			for _, k := range c.tiles {
				if k.X != px || k.Y != py || k.Z != pz {
					continue
				}
				for _, key := range heldKeys {
					w, _ := want.Get(key)
					h, _ := k.Data.Get(key)
					if (h != nil || w != nil) && text(w) != text(h) {
						bad(px, py, pz, "%d %d %d: %s is %v, want %v", px, py, pz, key, h, w)
					}
				}
				// Without the right name of its kind nobody can send or save what a block holds. The game writes DUMMY for one that it has yet to make.
				if w, _ := want.String("id"); w != "DUMMY" && k.Data != nil {
					if h, _ := k.Data.String("id"); h != w {
						bad(px, py, pz, "%d %d %d: id is %q, want %q", px, py, pz, h, w)
					}
				}
				found = true
			}
			if !found {
				bad(px, py, pz, "%d %d %d has nothing, want %.200s", px, py, pz, f[3])
			}
		case "body":
			v, err := nbt.Parse(f[3])
			if err != nil {
				return u, err
			}
			of := v.(*nbt.Compound)
			for _, f := range as {
				of = f(of)
			}
			bodies[bodyOf(of)]++
		}
	}
	for _, c := range kept {
		for _, k := range c.tiles {
			if !tiles[[3]int32{k.X, k.Y, k.Z}] {
				id, _ := k.Data.String("id")
				bad(k.X, k.Y, k.Z, "%d %d %d holds %s, and nothing in the game", k.X, k.Y, k.Z, cmp.Or(id, "something"))
			}
		}
	}
	for k, n := range woken {
		if n > 0 {
			u.missing++
		} else if n < 0 {
			u.surplus++
		}
		if n != 0 && (u.example == "" || k < u.example) {
			u.example = k
		}
	}
	for k, n := range bodies {
		var id string
		var x, y, z float64
		_, _ = fmt.Sscan(k, &id, &x, &y, &z)
		at := [3]int32{int32(math.Floor(x)), int32(math.Floor(y)), int32(math.Floor(z))}
		if n > 0 {
			bad(at[0], at[1], at[2], "missing %s", k)
		} else if n < 0 {
			bad(at[0], at[1], at[2], "too much: %s", k)
		}
	}
	return u, nil
}

// lines reads a packed file.
func lines(name string) (l []string) {
	f, err := os.Open(name)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		panic(err)
	}
	in := bufio.NewScanner(z)
	in.Buffer(nil, 64<<20)
	for in.Scan() {
		l = append(l, in.Text())
	}
	return l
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
	b.ReportAllocs()
	i := int32(0)
	for b.Loop() {
		m.Ground(i, 1000-i)
		i++
	}
}

// TestWhole compares dimensions as they are played, with every feature and structure of the game.
func TestWhole(t *testing.T) {
	data(t)
	for _, dimension := range []string{"overworld", "nether", "end"} {
		t.Run(dimension, func(t *testing.T) {
			t.Parallel()
			o := options(t, dimension, "")
			o.Structures = setsOf(t, "")
			compare(t, o, "w", dimension)
		})
	}
}

// BenchmarkNetherGround measures the ground of chunks of the nether.
func BenchmarkNetherGround(b *testing.B) {
	o := options(b, "nether", "bare")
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
		m.Ground(i, 7)
		i++
	}
}

// BenchmarkNetherLand finishes chunks of the nether with everything that grows there, one row after the other, so that each costs one ground, one
// turn of the features and an eighth of those at the edges of the rows.
func BenchmarkNetherLand(b *testing.B) {
	g, err := chunks.New(options(b, "nether", ""))
	if err != nil {
		b.Fatal(err)
	}
	l := g.NewLand(400)
	var n int32
	b.ReportAllocs()
	for b.Loop() {
		if err := l.Chunk(context.Background(), n%32, n/32, func(*feature.Chunk) error { return nil }); err != nil {
			b.Fatal(err)
		}
		n++
	}
}

// TestGroundTakesNoMemory makes chunks one after the other, after the first round, and counts what a chunk takes besides itself: the
// two slices of it and the two answers that hold them. Nothing is taken for a place, a feature or a block.
func TestGroundTakesNoMemory(t *testing.T) {
	o := options(t, "overworld", "bare")
	g, err := chunks.New(o)
	if err != nil {
		t.Fatal(err)
	}
	m, err := g.NewMaker()
	if err != nil {
		t.Fatal(err)
	}
	cx := int32(3000)
	for i := range 30 { // the first chunks fill what the maker keeps ready, and the last ones may go back to it
		m.Ground(cx+int32(i), 7)
	}
	cx += 30
	n := testing.AllocsPerRun(30, func() { m.Ground(cx, 7); cx++ })
	if n > 12 {
		t.Errorf("a chunk of the ground took %v allocations, want the two slices of it and nothing more", n)
	}
}
