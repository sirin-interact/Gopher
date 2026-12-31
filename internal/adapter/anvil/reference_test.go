package anvil

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

var references = []string{"1.21.11", "26.1.2", "26.2", "26.3", "26.4.1"}

type reference struct {
	version string
	data    *registry.Data
	folder  string // of the overworld
}

// eachReference uses worlds saved by Mojang's own classes: packs/<version>.gvp, .gvpd and world/<version>/universe/world.
func eachReference(t *testing.T, f func(t *testing.T, r reference)) {
	root := os.Getenv("GOPHER_REFERENCE")
	if root == "" {
		t.Skip("GOPHER_REFERENCE is not set")
	}
	for _, v := range references {
		t.Run(v, func(t *testing.T) { f(t, openReference(t, root, v)) })
	}
}

func openReference(tb testing.TB, root, version string) reference {
	tb.Helper()
	pack := filepath.Join(root, "packs", version)
	data, err := versionpack.Load(versionpack.Options{Pack: pack + ".gvp", Bundle: pack + ".gvpd"})
	if err != nil {
		tb.Fatal(err)
	}
	folder := filepath.Join(root, "world", version, "universe", "world")
	if version != "1.21.11" {
		folder = filepath.Join(folder, "dimensions", "minecraft", "overworld")
	}
	return reference{version, data, folder}
}

func (r reference) store(tb testing.TB, folder string, durable bool) *Store {
	tb.Helper()
	s, err := New(Options{Data: r.data, Folder: func(key.Key) string { return folder }, Durable: durable})
	if err != nil {
		tb.Fatal(err)
	}
	return s
}

// savedChunk is a chunk of one region folder as it is on disk.
type savedChunk struct {
	pos geom.ChunkPos
	raw []byte
}

func readFolder(tb testing.TB, dir string) (out []savedChunk) {
	tb.Helper()
	names, err := filepath.Glob(filepath.Join(dir, "r.*.mca"))
	if err != nil {
		tb.Fatal(err)
	}
	for _, name := range names {
		x, z := regionOf(tb, name)
		r, err := openRegion(osDisk{}, dir, x, z, false, false)
		if err != nil {
			tb.Fatal(err)
		}
		for i := range perRegion {
			var stored, raw []byte
			kind, payload, err := r.read(i, &stored)
			if err != nil {
				tb.Fatalf("%s, chunk %d: %v", name, i, err)
			}
			if payload == nil {
				continue
			}
			content, err := unpackChunk(kind, payload, &raw)
			if err != nil {
				tb.Fatalf("%s, chunk %d: %v", name, i, err)
			}
			out = append(out, savedChunk{geom.ChunkPos{X: x*32 + int32(i&31), Z: z*32 + int32(i>>5)}, content})
		}
		if err := r.close(); err != nil {
			tb.Fatal(err)
		}
	}
	return out
}

func regionOf(tb testing.TB, name string) (x, z int32) {
	tb.Helper()
	p := strings.Split(filepath.Base(name), ".")
	return number(tb, p[1]), number(tb, p[2])
}

// sortLists orders the lists whose order in the file means nothing.
func sortLists(c *nbt.Compound) {
	for _, name := range []string{"block_entities"} {
		if l, ok := c.List(name); ok {
			slices.SortFunc(l.Items, func(a, b any) int {
				return bytes.Compare(placeOf(a.(*nbt.Compound)), placeOf(b.(*nbt.Compound)))
			})
		}
	}
}

func placeOf(c *nbt.Compound) (b []byte) {
	for _, k := range []string{"x", "y", "z"} {
		v, _ := c.Int32(k)
		b = nbt.AppendInt(b, v)
	}
	return b
}

func TestReferenceChunksKeepTheirContent(t *testing.T) {
	eachReference(t, func(t *testing.T, r reference) {
		d := boundDimension(t, r.data)
		from, dir := r.store(t, r.folder, false), t.TempDir()
		to := r.store(t, dir, true)
		finished := map[geom.ChunkPos]*nbt.Compound{}
		unfinished := 0
		var images []*world.Image
		for _, c := range readFolder(t, filepath.Join(r.folder, regionDir)) {
			_, want, err := nbt.Decode(c.raw)
			must(t, err)
			col, entities, err := from.Load(context.Background(), d, c.pos)
			must(t, err)
			status, _ := want.String(from.dialect.status)
			if (status == statusFull) != (col.Status == world.Full) {
				t.Fatalf("chunk %v with status %s loads as %v", c.pos, status, col.Status)
			}
			if col.Status != world.Full {
				unfinished++
				continue
			}
			finished[c.pos] = want
			images = append(images, to.Freeze(col, entities))
			col.Release()
		}
		if len(finished) == 0 || unfinished == 0 {
			t.Fatalf("%d finished and %d unfinished chunks", len(finished), unfinished)
		}
		must(t, to.Save(context.Background(), images))
		must(t, to.Close())
		must(t, from.Close())
		for _, c := range readFolder(t, filepath.Join(dir, regionDir)) {
			_, got, err := nbt.Decode(c.raw)
			must(t, err)
			got.Delete(keyCounted) // all that is added
			sortLists(got)
			sortLists(finished[c.pos])
			compareTrees(t, c.pos, finished[c.pos], got)
			delete(finished, c.pos)
		}
		if len(finished) > 0 {
			t.Errorf("%d chunks are missing", len(finished))
		}
		want := entityChunks(t, r.folder)
		for pos, got := range entityChunks(t, dir) {
			compareTrees(t, pos, want[pos], got)
			delete(want, pos)
		}
		if len(want) > 0 {
			t.Errorf("entities of %d chunks are missing", len(want))
		}
	})
}

func entityChunks(t *testing.T, folder string) map[geom.ChunkPos]*nbt.Compound {
	out := map[geom.ChunkPos]*nbt.Compound{}
	for _, c := range readFolder(t, filepath.Join(folder, entityDir)) {
		_, tree, err := nbt.Decode(c.raw)
		must(t, err)
		out[c.pos] = tree
	}
	return out
}

// TestReferenceFilesKeepTheirBytes moves every record of every kind of file, unfinished chunks included.
func TestReferenceFilesKeepTheirBytes(t *testing.T) {
	eachReference(t, func(t *testing.T, r reference) {
		for _, kind := range []string{regionDir, entityDir, poiDir} {
			dir := t.TempDir()
			chunks := readFolder(t, filepath.Join(r.folder, kind))
			if len(chunks) == 0 {
				t.Fatalf("no chunks in %s", kind)
			}
			files := map[string]*region{}
			for i, c := range chunks {
				f := &region{dir: dir, x: c.pos.X >> 5, z: c.pos.Z >> 5}
				if files[f.name()] == nil {
					opened, err := openRegion(osDisk{}, dir, f.x, f.z, false, true)
					must(t, err)
					files[f.name()] = opened
				}
				how := Compression(i%3) + Deflate
				data := how.compress(make([]byte, recordHead), c.raw)
				must(t, files[f.name()].put([]record{{indexOf(c.pos), byte(how), data}}))
			}
			for _, f := range files {
				must(t, f.close())
			}
			again := map[geom.ChunkPos][]byte{}
			for _, c := range readFolder(t, dir) {
				again[c.pos] = c.raw
			}
			for _, c := range chunks {
				if !bytes.Equal(again[c.pos], c.raw) {
					t.Errorf("%s of chunk %v changed", kind, c.pos)
				}
			}
			if len(again) != len(chunks) {
				t.Errorf("%d chunks instead of %d", len(again), len(chunks))
			}
		}
	})
}

func compareTrees(t *testing.T, at any, want, got any) {
	t.Helper()
	differences := 0
	walk(at, want, got, func(path any, want, got any) {
		if differences++; differences <= 5 {
			t.Errorf("%v is\n%.300v, want\n%.300v", path, show(got), show(want))
		}
	})
}

func copyTree(tb testing.TB, from, to string) {
	tb.Helper()
	must(tb, filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), b, 0o644)
	}))
}
