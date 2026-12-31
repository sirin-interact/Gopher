package anvil

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// terrain returns finished vanilla chunks, or made up ones when there is no reference world.
func terrain(b *testing.B) (*Store, *world.Dimension, []*world.Column, [][]*nbt.Compound) {
	b.Helper()
	root := os.Getenv("GOPHER_REFERENCE")
	if root == "" {
		f := newFixture(b, 5141, nil)
		c := sampleColumn(b, f, geom.ChunkPos{})
		f.save(b, c)
		return f.Store, f.dim, []*world.Column{c}, [][]*nbt.Compound{nil}
	}
	r := openReference(b, root, references[len(references)-1])
	s, d := r.store(b, r.folder, false), boundDimension(b, r.data)
	var columns []*world.Column
	var entities [][]*nbt.Compound
	for _, c := range readFolder(b, filepath.Join(r.folder, regionDir)) {
		col, e, err := s.Load(background, d, c.pos)
		must(b, err)
		if col.Status == world.Full && len(c.raw) < 1<<20 {
			columns, entities = append(columns, col), append(entities, e)
		}
	}
	return s, d, columns, entities
}

func BenchmarkFreeze(b *testing.B) {
	s, _, columns, entities := terrain(b)
	b.ReportAllocs()
	n := 0
	for b.Loop() {
		s.Freeze(columns[n%len(columns)], entities[n%len(columns)])
		n++
	}
}

func BenchmarkLoad(b *testing.B) {
	s, d, columns, _ := terrain(b)
	arena, err := sharedArena()
	must(b, err)
	b.ReportAllocs()
	n := 0
	for b.Loop() {
		c, _, err := s.Load(background, d, columns[n%len(columns)].Pos)
		must(b, err)
		c.Release()
		if n++; n%256 == 0 {
			arena.Reclaim()
		}
	}
}

// BenchmarkSaveVillage saves a chunk again whose taken places are the same, as with every autosave.
func BenchmarkSaveVillage(b *testing.B) {
	f := newFixture(b, 5141, nil)
	c := f.dim.NewColumn(village)
	c.Extra = nbt.NewCompound().Put(world.InterestKey, taken(b, true, bedTaken+","+bellTaken+","+loomTaken+","+bedFree))
	f.save(b, c)
	b.ReportAllocs()
	for b.Loop() {
		f.save(b, c)
		f.disk.log = f.disk.log[:0]
	}
}

func BenchmarkPack(b *testing.B) {
	s, _, columns, entities := terrain(b)
	var images []*world.Image
	for i, c := range columns {
		images = append(images, s.Freeze(c, entities[i]))
	}
	buf := new(buffers)
	b.ReportAllocs()
	n, size := 0, 0
	for b.Loop() {
		size += len(s.pack(images[n%len(images)], buf).chunk)
		n++
	}
	b.ReportMetric(float64(size)/float64(n), "disk-B/chunk")
}

func BenchmarkSave(b *testing.B) {
	source, _, columns, entities := terrain(b)
	dir := b.TempDir()
	s, err := New(Options{Data: source.dialect.data, Folder: func(key.Key) string { return dir }})
	must(b, err)
	b.ReportAllocs()
	for b.Loop() {
		var images []*world.Image
		for i, c := range columns {
			images = append(images, s.Freeze(c, entities[i]))
		}
		must(b, s.Save(background, images))
	}
	b.StopTimer()
	must(b, s.Close())
	b.ReportMetric(float64(b.Elapsed().Microseconds())/float64(b.N*len(columns)), "us/chunk")
}

// TestFreezeBudget holds because freezing happens on the tick goroutine. It needs a quiet machine and real terrain.
func TestFreezeBudget(t *testing.T) {
	if os.Getenv("GOPHER_PERF") == "" || os.Getenv("GOPHER_REFERENCE") == "" {
		t.Skip("GOPHER_PERF or GOPHER_REFERENCE is not set")
	}
	defer debug.SetGCPercent(debug.SetGCPercent(400)) // that of the server
	if took := time.Duration(testing.Benchmark(BenchmarkFreeze).NsPerOp()); took > 10*time.Microsecond {
		t.Errorf("freezing a chunk takes %v", took)
	}
}
