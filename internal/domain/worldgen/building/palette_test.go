package building

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// TestPalette reads every block of the palette of the version of the oracle. None of them may be left out, and a state of
// 0 is only right where the block is air.
func TestPalette(t *testing.T) {
	oracle.Dir(t)
	f, err := loadFacts()
	if err != nil {
		t.Fatal(err)
	}
	files := dataFiles{filepath.Join(oracle.Dir(t), version, "data", "minecraft", "worldgen")}
	p, err := newPalette(feature.NewBook(f, files))
	if err != nil {
		t.Fatal(err)
	}
	v := reflect.ValueOf(p)
	air := 0
	for i := range v.NumField() {
		name, n := v.Type().Field(i).Name, v.Field(i).Uint()
		if n >= uint64(len(f.Data.States)) {
			t.Errorf("%s: %d is no state of this version", name, n)
			continue
		}
		if n == 0 {
			if !f.IsAir(feature.State(n)) {
				t.Errorf("%s is 0 and not air", name)
			}
			air++
		}
	}
	if air != 0 || v.NumField() < 20 {
		t.Errorf("%d of %d fields are 0", air, v.NumField())
	}
}

// oldGate returns a portal without what its chest holds, in the middle of a flat area, and the job that puts it there.
func oldGate(tb testing.TB) (*gatePiece, *job) {
	tb.Helper()
	p := drawnPlanner(tb)
	p.templates = map[string]*template{}
	p.Files = packFiles{p}
	p.Book = p.book
	g, err := readGates(p, []byte(`{"setups": [{"placement": "on_land_surface", "mossiness": 0.5, "overgrown": true, "vines": true, "replace_with_blackstone": true, "weight": 1}]}`))
	if err != nil {
		tb.Fatal(err)
	}
	of := g.(*gates)
	k := &gatePiece{of: of, setup: &of.setups[0], file: of.small[2], at: geom.BlockPos{X: 4, Y: 120, Z: 4}}
	for i := range k.file.bare.cells {
		k.file.bare.cells[i].data = nil
	}
	size := k.file.bare.t.Size
	k.how.pivot = geom.BlockPos{X: size.X / 2, Z: size.Z / 2}
	k.box = k.how.box(size, k.at)
	return k, &job{p: p, a: flatArea(p.book.Facts, 200), r: random.NewXoroshiro(3), box: Box{0, -63, 0, 15, 319, 15}}
}

// BenchmarkOldGate puts a ruined portal with all that is around it into an area that is made once.
func BenchmarkOldGate(b *testing.B) {
	k, j := oldGate(b)
	b.ReportAllocs()
	for b.Loop() {
		k.place(j)
		for _, c := range j.a.Chunks {
			c.Ticks = c.Ticks[:0]
		}
	}
}

// BenchmarkMineCorridor puts a corridor of a mineshaft into an area that is made once.
func BenchmarkMineCorridor(b *testing.B) {
	p := drawnPlanner(b)
	a := flatArea(p.book.Facts, 200)
	j := &job{p: p, a: a, r: random.NewXoroshiro(3), box: Box{0, -63, 0, 15, 319, 15}}
	h := &minePiece{hall: &hall{
		kind: mineCorridor, box: Box{1, 120, 1, 3, 125, 15}, facing: geom.South,
		more: []field{{name: "Num", value: int32(4)}, {name: "hr", value: int8(1)}, {name: "sc", value: int8(1)}},
	}}
	b.ReportAllocs()
	for b.Loop() {
		h.place(j)
		a.Chunks[4].Loose, a.Chunks[4].Ticks = a.Chunks[4].Loose[:0], a.Chunks[4].Ticks[:0]
	}
}

// TestPiecesWithoutAllocs puts a ruined portal down again and again, for which nothing is made after the first time, and a corridor of a
// mineshaft, which makes what its entities hold.
func TestPiecesWithoutAllocs(t *testing.T) {
	k, g := oldGate(t)
	gate := func() {
		k.place(g)
		for _, c := range g.a.Chunks {
			c.Ticks = c.Ticks[:0]
		}
	}
	for range 30 {
		gate()
	}
	if n := testing.AllocsPerRun(50, gate); n != 0 {
		t.Errorf("a ruined portal makes %v allocations", n)
	}
	p := drawnPlanner(t)
	a := flatArea(p.book.Facts, 200)
	j := &job{p: p, a: a, r: random.NewXoroshiro(3), box: Box{0, -63, 0, 15, 319, 15}}
	corridor := func() {
		h := &minePiece{hall: &hall{
			kind: mineCorridor, box: Box{1, 120, 1, 3, 125, 15}, facing: geom.South,
			more: []field{{name: "Num", value: int32(4)}, {name: "hr", value: int8(1)}, {name: "sc", value: int8(1)}},
		}}
		h.place(j)
		a.Chunks[4].Loose, a.Chunks[4].Ticks = a.Chunks[4].Loose[:0], a.Chunks[4].Ticks[:0]
	}
	corridor()
	t.Logf("a corridor of a mineshaft makes %v allocations", testing.AllocsPerRun(20, corridor))
}

// TestPaletteWithoutABlock reports a name that the version does not have.
func TestPaletteWithoutABlock(t *testing.T) {
	oracle.Dir(t)
	f, err := loadFacts()
	if err != nil {
		t.Fatal(err)
	}
	files := dataFiles{filepath.Join(oracle.Dir(t), version, "data", "minecraft", "worldgen")}
	b := feature.NewBook(f, files)
	var p palette
	if err := p.read(b, &p.cobblestone, "cobblestone"); err != nil {
		t.Fatal(err)
	}
	if p.cobblestone == 0 {
		t.Errorf("cobblestone is 0")
	}
	if err := p.read(b, &p.caveAir, "no_such_block"); err == nil {
		t.Errorf("no_such_block: %d", p.caveAir)
	}
}
