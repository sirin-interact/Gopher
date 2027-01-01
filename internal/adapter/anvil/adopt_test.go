package anvil

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// putAt stores a chunk as if that had happened at another time.
func putAt(tb testing.TB, d disk, dir string, p geom.ChunkPos, at uint32, how Compression, raw []byte) {
	tb.Helper()
	r, err := openRegion(d, dir, p.X>>5, p.Z>>5, false, true)
	must(tb, err)
	i := indexOf(p)
	must(tb, r.put([]record{{i, byte(how), how.compress(make([]byte, recordHead), raw)}}))
	must(tb, r.writeTable(sector, []uint32{at}, i))
	must(tb, r.close())
}

// whoseIs returns who has written a chunk, "" when there is none, and how it is compressed.
func whoseIs(tb testing.TB, d disk, dir string, p geom.ChunkPos) (by string, how Compression) {
	tb.Helper()
	r, err := openRegion(d, dir, p.X>>5, p.Z>>5, false, false)
	if errors.Is(err, fs.ErrNotExist) {
		return "", 0
	}
	must(tb, err)
	defer r.close()
	if !r.has(indexOf(p)) {
		return "", 0
	}
	b := new(buffers)
	kind, _, err := r.read(indexOf(p), &b.stored)
	must(tb, err)
	_, raw, err := r.tree(indexOf(p), b)
	if errors.Is(err, errDamaged) {
		return "nobody", Compression(kind &^ external)
	}
	must(tb, err)
	_, c, err := nbt.Decode(raw)
	must(tb, err)
	by, _ = c.String("by")
	return by, Compression(kind &^ external)
}

func chunkOf(tb testing.TB, by string, version int32, p geom.ChunkPos, rest string) *nbt.Compound {
	tb.Helper()
	return snbt(tb, fmt.Sprintf(`{by:%q,DataVersion:%d,xPos:%d,zPos:%d,%s}`, by, version, p.X, p.Z, rest))
}

func TestBegunChunksGoIntoTheWorld(t *testing.T) {
	const (
		before, now, after = 1_000, 2_000, 3_000
		features           = `status:"minecraft:features"`
	)
	type result struct{ world, rest string } // who has written the chunk in the world, and the one that is left in the other folder
	moved, useless, stays := result{"us", ""}, result{"them", ""}, result{"them", "us"}
	noise := make([]byte, 1200<<10)
	rng := rand.New(rand.NewPCG(1, 2))
	for i := range noise {
		noise[i] = byte(rng.Uint32())
	}
	cases := map[string]struct {
		version int32  // of the chunk in the world
		world   string // nothing when there is none
		saved   uint32
		begun   string
		change  func(*nbt.Compound)
		want    result
	}{
		"new":                                   {begun: features, want: moved},
		"new and at its last step":              {begun: `status:"minecraft:spawn"`, want: moved},
		"huge":                                  {begun: features, change: func(c *nbt.Compound) { c.Put("noise", noise) }, want: moved},
		"begun before":                          {5141, `status:"minecraft:carvers"`, before, features, nil, moved},
		"begun before by an older version":      {4000, `Status:"carvers"`, before, features, nil, moved},
		"begun since":                           {5141, `status:"minecraft:light"`, after, features, nil, useless},
		"begun in the same second":              {5141, `status:"minecraft:light"`, now, features, nil, useless},
		"finished before":                       {5141, `status:"minecraft:full"`, before, features, nil, useless},
		"finished since":                        {5141, `status:"minecraft:full"`, after, features, nil, useless},
		"finished by an older version":          {4000, `Status:"full"`, before, features, nil, useless},
		"finished before 1.18":                  {2730, `Level:{Status:"full"}`, before, features, nil, stays},
		"at its last step":                      {5141, `status:"minecraft:spawn"`, before, features, nil, stays},
		"at its last step like the new one":     {5141, `status:"minecraft:spawn"`, before, `status:"minecraft:spawn"`, nil, moved},
		"at its last step and lived in":         {5141, `status:"minecraft:spawn",InhabitedTime:5L`, before, `status:"minecraft:spawn"`, nil, stays},
		"finished before the world was so deep": {5141, `status:"minecraft:noise",retrogen:{target_status:"minecraft:full"}`, before, features, nil, stays},
		"the same with its older name":          {4000, `Status:"noise",below_zero_retrogen:{target_status:"full"}`, before, features, nil, stays},
		"without a status":                      {5141, `x:1`, before, features, nil, stays},
		"damaged":                               {world: "nonsense", saved: before, begun: features, want: result{"nobody", "us"}},
		"finished in the other folder":          {begun: `status:"minecraft:full"`, want: result{"", "us"}},
		"begun by another version":              {begun: features, change: func(c *nbt.Compound) { c.Put("DataVersion", int32(5000)) }, want: result{"", "us"}},
		"of another place":                      {begun: features, change: func(c *nbt.Compound) { c.Put("xPos", int32(777)) }, want: result{"", "us"}},
	}
	dir, from := t.TempDir(), filepath.Join(t.TempDir(), regionDir)
	to := filepath.Join(dir, regionDir)
	f := fixtureOn(t, osDisk{}, 5141, func(o *Options) { o.Folder = func(key.Key) string { return dir } })
	places, want := map[string]geom.ChunkPos{}, 0
	for i, name := range slices.Sorted(maps.Keys(cases)) { // in two region files
		p, c := geom.ChunkPos{X: int32(i) - 9, Z: -70}, cases[name]
		places[name] = p
		if c.want == moved {
			want++
		}
		if c.world == "nonsense" {
			putAt(t, osDisk{}, to, p, c.saved, Deflate, []byte(c.world))
		} else if c.world != "" {
			putAt(t, osDisk{}, to, p, c.saved, Deflate, nbt.Encode(nil, "", chunkOf(t, "them", c.version, p, c.world)))
		}
		begun := chunkOf(t, "us", 5141, p, c.begun)
		if c.change != nil {
			c.change(begun)
		}
		putAt(t, osDisk{}, from, p, now, LZ4, nbt.Encode(nil, "", begun))
	}
	alone := geom.ChunkPos{X: 500, Z: 500}
	putAt(t, osDisk{}, from, alone, now, LZ4, nbt.Encode(nil, "", chunkOf(t, "us", 5141, alone, features)))

	adopt := func(want int) {
		t.Helper()
		if n, err := f.Adopt(t.Context(), f.dim.Key, from); err != nil || n != want {
			t.Errorf("%d chunks have moved instead of %d, %v", n, want, err)
		}
	}
	adopt(0) // while somebody may still save chunks
	if by, _ := whoseIs(t, osDisk{}, to, alone); by != "" {
		t.Fatal("chunks move while the store is open")
	}
	must(t, f.Close())
	adopt(want + 1)
	check := func() {
		t.Helper()
		for name, p := range places {
			by, how := whoseIs(t, osDisk{}, to, p)
			rest, _ := whoseIs(t, osDisk{}, from, p)
			if got := (result{by, rest}); got != cases[name].want {
				t.Errorf("%s: %+v, want %+v", name, got, cases[name].want)
			}
			if by != "" && how != Deflate {
				t.Errorf("%s: a chunk of the world has compression %d", name, how)
			}
		}
	}
	check()
	if _, err := os.Stat(filepath.Join(from, "r.15.15.mca")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file without chunks stays: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(from, "*.mcc")); len(left) > 0 {
		t.Errorf("%v are left", left)
	}
	adopt(0)
	check()

	// What another server finds.
	again := fixtureOn(t, osDisk{}, 5141, func(o *Options) { o.Folder = func(key.Key) string { return dir } })
	defer again.Close()
	c, _ := again.load(t, alone)
	if status, _ := c.Extra.String("status"); status != "minecraft:features" {
		t.Errorf("the chunk comes back with the status %q", status)
	}
}

// TestWorldsThatAreGoneStayGone has begun chunks of a world that somebody has deleted, and none at all.
func TestWorldsThatAreGoneStayGone(t *testing.T) {
	dir, from := filepath.Join(t.TempDir(), "gone"), t.TempDir()
	p := geom.ChunkPos{X: 3}
	putAt(t, osDisk{}, from, p, 1, LZ4, nbt.Encode(nil, "", chunkOf(t, "us", 5141, p, `status:"minecraft:features"`)))
	f := fixtureOn(t, osDisk{}, 5141, func(o *Options) { o.Folder = func(key.Key) string { return dir } })
	must(t, f.Close())
	for _, folder := range []string{from, filepath.Join(from, "none")} {
		if n, err := f.Adopt(t.Context(), f.dim.Key, folder); n != 0 || err != nil {
			t.Errorf("%d chunks, %v", n, err)
		}
	}
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the world is there again: %v", err)
	}
	if by, _ := whoseIs(t, osDisk{}, from, p); by != "us" {
		t.Error("the begun chunk is lost")
	}
}

// TestWorldIsNotItsOwnSource would empty the world otherwise.
func TestWorldIsNotItsOwnSource(t *testing.T) {
	dir := t.TempDir()
	to, p := filepath.Join(dir, regionDir), geom.ChunkPos{X: 3}
	putAt(t, osDisk{}, to, p, 1, Deflate, nbt.Encode(nil, "", chunkOf(t, "them", 5141, p, `status:"minecraft:full"`)))
	f := fixtureOn(t, osDisk{}, 5141, func(o *Options) { o.Folder = func(key.Key) string { return dir } })
	must(t, f.Close())
	if _, err := f.Adopt(t.Context(), f.dim.Key, to); err == nil {
		t.Error("nobody complains")
	}
	if by, _ := whoseIs(t, osDisk{}, to, p); by != "them" {
		t.Error("the chunk of the world is lost")
	}
}

// adoption has two finished chunks, one begun before and one that is missing in the world, and newer begun ones for all four places.
func adoption(t *testing.T, durable bool) (f *fixture, places []geom.ChunkPos) {
	t.Helper()
	d := newLogDisk()
	f = fixtureOn(t, d, 5141, func(o *Options) { o.Durable = durable })
	to := f.region(f.dim.Key, regionDir, geom.ChunkPos{}).dir
	for i, status := range []string{"full", "full", "carvers", ""} {
		p := geom.ChunkPos{X: int32(i), Z: 7}
		places = append(places, p)
		if status != "" {
			putAt(t, d, to, p, 1_000, Deflate, nbt.Encode(nil, "", chunkOf(t, "them", 5141, p, `status:"minecraft:`+status+`"`)))
		}
		f.write(t, poiDir, p, snbt(t, `{DataVersion:5141,Sections:{"0":{Valid:1b,Records:[]}}}`))
		begun := chunkOf(t, "us", 5141, p, `status:"minecraft:features"`)
		begun.Put("noise", bytes.Repeat([]byte{1, byte(i)}, 9_000))
		putAt(t, d, "begun", p, 2_000, None, nbt.Encode(nil, "", begun))
	}
	return f, places
}

// TestCrashWhileBegunChunksMove ends the process after every write, and in the middle of it.
func TestCrashWhileBegunChunksMove(t *testing.T) {
	for _, durable := range []bool{false, true} {
		f, places := adoption(t, durable)
		to, files, start := f.region(f.dim.Key, regionDir, geom.ChunkPos{}).dir, maps.Clone(f.disk.files), len(f.disk.log)
		if n, err := f.adopt(t.Context(), f.dim.Key, "begun", 0, 0); err != nil || n != 2 {
			t.Fatalf("%d chunks have moved, %v", n, err)
		}
		check := func(files map[string][]byte, when string, done bool) {
			t.Helper()
			d := &logDisk{files: files}
			for i, p := range places {
				world, _ := whoseIs(t, d, to, p)
				rest, _ := whoseIs(t, d, "begun", p)
				switch {
				case i < 2 && world != "them":
					t.Fatalf("%s: the finished chunk %v is of %q", when, p, world)
				case i >= 2 && world != "us" && (done || rest != "us"):
					t.Fatalf("%s: the begun chunk %v is of %q in the world and of %q elsewhere", when, p, world, rest)
				case done && rest != "":
					t.Fatalf("%s: chunk %v is kept twice", when, p)
				}
				if i < 2 || world != "us" {
					continue
				}
				poi, _ := fixtureOn(t, d, 5141, nil).tree(t, poiDir, p).Compound("Sections")
				section, _ := poi.Compound("0")
				if valid, _ := section.Bool("Valid"); valid {
					t.Fatalf("%s: the blocks of chunk %v are new and its points of interest count as good", when, p)
				}
			}
		}
		for n, c := range f.disk.log[start:] {
			when := fmt.Sprintf("durable %v, write %d", durable, n)
			if len(c.data) > 0 && !c.replace {
				for _, cut := range []int{4, len(c.data) / 2 &^ 3} {
					torn, part := maps.Clone(files), c
					part.data = c.data[:min(cut, len(c.data))]
					part.apply(torn)
					check(torn, when+" torn", false)
				}
			}
			c.apply(files)
			check(files, when, false)

			next := fixtureOn(t, &logDisk{files: maps.Clone(files)}, 5141, nil)
			if _, err := next.adopt(t.Context(), next.dim.Key, "begun", 0, 0); err != nil && !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("%s: the next try: %v", when, err)
			}
			check(next.disk.files, when+" and the next try", true)
		}
		check(files, "at the end", true)
		if _, kept := files[filepath.Join("begun", "r.0.0.mca")]; kept {
			t.Error("the file without chunks is still there")
		}
	}
}

// TestBegunChunksAreOnTheDeviceFirst: a power loss must not take them out of the world when they are gone elsewhere.
func TestBegunChunksAreOnTheDeviceFirst(t *testing.T) {
	f, _ := adoption(t, false)
	start := len(f.disk.log)
	_, err := f.adopt(t.Context(), f.dim.Key, "begun", 0, 0)
	must(t, err)
	to, open := f.region(f.dim.Key, regionDir, geom.ChunkPos{}).dir, 0
	for i, c := range f.disk.log[start:] {
		switch {
		case strings.HasPrefix(c.name, to) && c.sync:
			open = 0
		case strings.HasPrefix(c.name, to):
			open++
		case strings.HasPrefix(c.name, "begun") && open > 0:
			t.Fatalf("change %d of the other file comes before %d writes to the world are on the device", i, open)
		}
	}
}

// TestFullDiskKeepsBegunChunks lets every write fail once, and everything after it.
func TestFullDiskKeepsBegunChunks(t *testing.T) {
	for fail := 1; ; fail++ {
		f, places := adoption(t, false)
		to := f.region(f.dim.Key, regionDir, geom.ChunkPos{}).dir
		f.disk.fail = fail
		_, err := f.adopt(t.Context(), f.dim.Key, "begun", 0, 0)
		f.disk.fail = 0
		for i, p := range places {
			world, _ := whoseIs(t, f.disk, to, p)
			rest, _ := whoseIs(t, f.disk, "begun", p)
			if i < 2 && world != "them" || i >= 2 && world != "us" && rest != "us" {
				t.Fatalf("failure %d: chunk %v is of %q in the world and of %q elsewhere", fail, p, world, rest)
			}
		}
		if err == nil {
			if fail < 5 {
				t.Errorf("only %d writes", fail)
			}
			return
		}
	}
}
