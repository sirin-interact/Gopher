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
	if air != 0 || v.NumField() < 30 {
		t.Errorf("%d of %d fields are 0", air, v.NumField())
	}
}

// portalStates returns states of the blocks that an old portal turns, one of each kind.
func portalStates(f *feature.Facts, names ...string) []uint16 {
	l := make([]uint16, len(names))
	for i, n := range names {
		s, err := f.Parse("minecraft:" + n)
		if err != nil {
			panic(err)
		}
		l[i] = uint16(s)
	}
	return l
}

// BenchmarkPortalStates runs the processors of a portal over the blocks of an area that is made once.
func BenchmarkPortalStates(b *testing.B) {
	f := realFacts(b)
	p := drawnPlanner(b)
	a := flatArea(f, 200)
	j := &job{p: p, a: a, r: random.NewXoroshiro(3), box: Box{0, -63, 0, 15, 319, 15}}
	ag, black, sunken := newAging(j, 0.3), blacken{to: p.blackOf}, sunken{j: j}
	states := portalStates(f, "stone_bricks", "stone_brick_stairs", "stone_brick_slab", "stone_brick_wall", "obsidian", "cobblestone", "mossy_cobblestone", "netherrack")
	blocks := make([]tileBlock, len(states))
	for i, s := range states {
		blocks[i] = tileBlock{at: geom.BlockPos{X: int32(i), Y: 100, Z: 3}, state: s}
	}
	b.ReportAllocs()
	for b.Loop() {
		for i := range blocks {
			blocks[i].state = states[i]
			ag.process(j, geom.BlockPos{}, &blocks[i])
			black.process(j, geom.BlockPos{}, &blocks[i])
			sunken.process(j, geom.BlockPos{}, &blocks[i])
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

// TestProcessorsWithoutAllocs holds what BenchmarkPortalStates and BenchmarkMineCorridor measure. The two processors
// that draw nothing make nothing of their own; the one that draws leaves a generator of the random package on the heap,
// and a corridor of a mineshaft makes what the entities of it hold.
func TestProcessorsWithoutAllocs(t *testing.T) {
	p := drawnPlanner(t)
	a := flatArea(p.book.Facts, 200)
	j := &job{p: p, a: a, r: random.NewXoroshiro(3), box: Box{0, -63, 0, 15, 319, 15}}
	ag, black, sunken := newAging(j, 0.3), blacken{to: p.blackOf}, sunken{j: j}
	states := portalStates(p.book.Facts, "stone_bricks", "stone_brick_stairs", "obsidian", "cobblestone")
	blocks := make([]tileBlock, len(states))
	for i, s := range states {
		blocks[i] = tileBlock{at: geom.BlockPos{X: int32(i), Y: 100, Z: 3}, state: s}
	}
	run := func(with *aging) {
		for i := range blocks {
			blocks[i].state = states[i]
			if with != nil {
				with.process(j, geom.BlockPos{}, &blocks[i])
			}
			black.process(j, geom.BlockPos{}, &blocks[i])
			sunken.process(j, geom.BlockPos{}, &blocks[i])
		}
	}
	if n := testing.AllocsPerRun(20, func() { run(nil) }); n != 0 {
		t.Errorf("blackening and sinking make %v allocations per run", n)
	}
	t.Logf("the three processors make %v allocations per run", testing.AllocsPerRun(20, func() { run(ag) }))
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
