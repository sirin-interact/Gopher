package anvil

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// fort begins in chunk 0,0 and goes on to chunk 5,0.
const fort = `{starts:{"minecraft:fortress":{id:"minecraft:fortress",Children:[{BB:[I;0,50,0,9,60,9]},{BB:[I;80,50,0,89,60,9]}]}},References:{"minecraft:fortress":[L;0L]}}`

// forts returns how many structures a world of a single chunk knows at a place in the far piece.
func (f *fixture) forts(tb testing.TB, p geom.ChunkPos) int {
	tb.Helper()
	c, _ := f.load(tb, p)
	w := world.New(f.dim)
	must(tb, w.Add(c))
	defer w.Remove(p)
	return len(world.RuinsAt(w, geom.BlockPos{X: 85, Y: 55, Z: 5}, nil))
}

func (f *fixture) saveReferring(tb testing.TB, p geom.ChunkPos) {
	tb.Helper()
	c := f.dim.NewColumn(p)
	c.Extra = snbt(tb, `{structures:{starts:{},References:{"minecraft:fortress":[L;0L],"minecraft:mineshaft":[L;0L,77L]}}}`)
	f.save(tb, c)
}

func TestChunksKnowStructuresThatBeginElsewhere(t *testing.T) {
	far := geom.ChunkPos{X: 5}
	for name, x := range map[string]struct {
		change func(root *nbt.Compound)
		want   int
	}{
		"finished":     {func(*nbt.Compound) {}, 1},
		"unfinished":   {func(root *nbt.Compound) { root.Put("status", "minecraft:structure_starts") }, 1},
		"older":        {func(root *nbt.Compound) { root.Put("DataVersion", int32(4000)) }, 1},
		"without any":  {func(root *nbt.Compound) { root.Delete("structures") }, 0},
		"odd":          {func(root *nbt.Compound) { root.Put("structures", "many") }, 0},
		"without name": {func(root *nbt.Compound) { root.Put("structures", snbt(t, `{starts:{}}`)) }, 0},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, 5141, nil)
			edited(t, f, func(root, _ *nbt.Compound) { x.change(root.Put("structures", snbt(t, fort))) })
			f.saveReferring(t, far)
			if n := f.forts(t, far); n != x.want {
				t.Errorf("%d structures, not %d", n, x.want)
			}
		})
	}
	f := newFixture(t, 5141, nil)
	f.saveReferring(t, far)
	if n := f.forts(t, far); n != 0 {
		t.Errorf("%d structures begin in a chunk that does not exist", n)
	}
	f.writeRaw(t, regionDir, geom.ChunkPos{}, 77, make([]byte, 100))
	if n := f.forts(t, far); n != 0 {
		t.Errorf("%d structures begin in a chunk that nobody can read", n)
	}
	c := f.dim.NewColumn(geom.ChunkPos{})
	c.Extra = nbt.NewCompound().Put("structures", snbt(t, fort))
	im := f.Freeze(c, nil)
	if n := f.forts(t, far); n != 1 {
		t.Errorf("%d structures begin in a chunk that is still to be written", n)
	}
	must(t, f.Save(background, []*world.Image{im}))

	// All who refer to it need one look at the file, until a world of the same name may have another one.
	f.writeRaw(t, regionDir, geom.ChunkPos{}, 77, make([]byte, 100))
	if n := f.forts(t, far); n != 1 {
		t.Error("the file was read again")
	}
	must(t, f.Sync(background, f.dim))
	if n := f.forts(t, far); n != 0 {
		t.Error("another world has the structures of the last one")
	}
}

// TestChunksKnowStructuresThatAreKeptAside: with save-off new chunks are not in the files of the world.
func TestChunksKnowStructuresThatAreKeptAside(t *testing.T) {
	f := newFixture(t, 5141, keepAside)
	f.Hold(f.dim, true)
	c := f.dim.NewColumn(geom.ChunkPos{})
	c.Extra = nbt.NewCompound().Put("structures", snbt(t, fort))
	f.save(t, c)
	f.saveReferring(t, geom.ChunkPos{X: 5})
	if f.tree(t, regionDir, geom.ChunkPos{}) != nil {
		t.Fatal("the chunk of the start is not aside")
	}
	if n := f.forts(t, geom.ChunkPos{X: 5}); n != 1 {
		t.Errorf("%d structures begin in a chunk that is kept aside", n)
	}
}
