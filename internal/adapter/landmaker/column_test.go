package landmaker

import (
	"math/rand/v2"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

func testRegistry(biomeSize int) *registry.Data {
	blocks := []key.Key{"minecraft:air", "minecraft:stone", "minecraft:sand", "minecraft:water"}
	biomes := []key.Key{"minecraft:plains", "minecraft:forest", "minecraft:desert"}
	mkReg := func(keys []key.Key) *registry.Registry {
		r := &registry.Registry{Keys: keys, ByKey: make(map[key.Key]registry.ID, len(keys))}
		for i, k := range keys {
			r.ByKey[k] = registry.ID(i)
		}
		return r
	}
	d := &registry.Data{
		BiomeSize: biomeSize,
		Blocks:    make([]registry.Block, len(blocks)),
		States:    make([]registry.StateInfo, len(blocks)),
		Reg: map[key.Key]*registry.Registry{
			"minecraft:block":             mkReg(blocks),
			"minecraft:fluid":             mkReg([]key.Key{"minecraft:empty", "minecraft:water"}),
			"minecraft:block_entity_type": mkReg([]key.Key{"minecraft:chest"}),
			"minecraft:worldgen/biome":    mkReg(biomes),
		},
	}
	for i := range blocks {
		d.Blocks[i] = registry.Block{Default: registry.State(i)}
		if i == 0 {
			d.States[i] = registry.StateInfo{Flags: registry.Air}
		} else {
			d.States[i] = registry.StateInfo{Block: registry.ID(i), Heightmaps: 0x3F}
		}
	}
	return d
}

var testArena = sync.OnceValues(func() (*offheap.Arena[world.Class, world.Ref], error) {
	return offheap.New[world.Class, world.Ref](1<<30, nil)
})

func testDim(tb testing.TB, data *registry.Data, minY, sections int32) *world.Dimension {
	tb.Helper()
	states, err := world.NewStates(data)
	if err != nil {
		tb.Fatal(err)
	}
	slots, err := testArena()
	if err != nil {
		tb.Fatal(err)
	}
	dim := &world.Dimension{Key: "minecraft:overworld", MinY: minY, Sections: sections}
	if err := dim.Bind(slots, states); err != nil {
		tb.Fatal(err)
	}
	return dim
}

func testChunk(sections int, r *rand.Rand) *feature.Chunk {
	c := &feature.Chunk{X: -3, Z: 5, States: make([]feature.State, sections<<12), Biomes: make([]uint16, sections<<12)}
	for i := range c.States {
		c.States[i] = 1 // whole sections of stone at the bottom
		if i >= 2<<12 {
			c.States[i] = uint16(r.IntN(4))
		}
		c.Biomes[i] = uint16(i>>10&3+i>>6&3+i>>2&3) % 3 // the same in each cube of four
		if i&0x333 == 0 {                               // the lowest corner of a cube
			c.Cubes = append(c.Cubes, c.Biomes[i])
		}
	}
	return c
}

func TestColumnHasTheChunk(t *testing.T) {
	for _, size := range []int{64, world.Volume} {
		r := rand.New(rand.NewPCG(1, 2))
		data := testRegistry(size)
		d := testDim(t, data, -32, 6)
		c := testChunk(6, r)
		c.Tiles = []feature.Tile{
			{X: -47, Y: 3, Z: 81, Data: nbt.NewCompound().Put("id", "minecraft:chest").Put("x", int32(-47)).Put("LootTableSeed", int64(9))},
			{X: 0, Y: 3, Z: 81, Data: nbt.NewCompound().Put("id", "minecraft:chest")}, // of another chunk
		}
		c.Ticks = []feature.Tick{{X: -47, Y: 4, Z: 82, Fluid: true, Kind: 1, Delay: 5}, {X: -46, Y: 4, Z: 82, Kind: 2}, {X: -46, Y: 5, Z: 82, Kind: 99}}
		c.Beings = []*nbt.Compound{nbt.NewCompound().Put("id", "minecraft:witch")}
		for range 2 { // the chunk stays as it is, so it can be made again
			col, beings, err := column(d, data, c)
			if err != nil {
				t.Fatal(err)
			}
			for range 3000 {
				i := r.IntN(len(c.States))
				x, y, z := int32(i&15), int32(i>>8)-32, int32(i>>4&15)
				if got := col.Get(x, y, z); uint16(got) != c.States[i] {
					t.Fatalf("at %d %d %d is %d, not %d", x, y, z, got, c.States[i])
				}
				if got := col.Biome(x, y, z); uint16(got) != c.Biomes[i] {
					t.Fatalf("biomes of %d: at %d %d %d is %d, not %d", size, x, y, z, got, c.Biomes[i])
				}
			}
			e := col.Entity(geom.BlockPos{X: -47, Y: 3, Z: 81})
			if len(col.Entities) != 1 || e == nil || e.Type != 0 {
				t.Fatalf("the chest became %v", col.Entities)
			}
			if _, left := e.Extra.String("id"); left || e.Extra.Len() != 1 {
				t.Errorf("the chest holds %v", e.Extra)
			}
			if len(col.FluidTicks) != 1 || col.FluidTicks[0].At != 5 || len(col.BlockTicks) != 1 || col.BlockTicks[0].Target != 2 || col.BlockTicks[0].Seq != 1 {
				t.Errorf("ticks %v and %v", col.FluidTicks, col.BlockTicks)
			}
			if len(beings) != 1 || col.Extra == nil {
				t.Error("the witch or the room for other things is missing")
			}
			col.Release()
		}
	}
}

// TestColumnWithoutCubes makes a column of a version that keeps the biomes of cubes from a chunk that has none.
func TestColumnWithoutCubes(t *testing.T) {
	data := testRegistry(64)
	c := testChunk(6, rand.New(rand.NewPCG(1, 2)))
	c.Cubes = nil
	if _, _, err := column(testDim(t, data, -32, 6), data, c); err == nil {
		t.Error("a chunk without the biomes of cubes became a column")
	}
}

func TestColumnOfAnotherHeight(t *testing.T) {
	data := testRegistry(64)
	if _, _, err := column(testDim(t, data, -32, 6), data, testChunk(5, rand.New(rand.NewPCG(1, 2)))); err == nil {
		t.Fatal("no error")
	}
}

func BenchmarkColumn(b *testing.B) {
	data := testRegistry(world.Volume)
	d := testDim(b, data, -64, 24)
	c := testChunk(24, rand.New(rand.NewPCG(1, 2)))
	b.ReportAllocs()
	for b.Loop() {
		col, _, err := column(d, data, c)
		if err != nil {
			b.Fatal(err)
		}
		col.Release()
	}
}
