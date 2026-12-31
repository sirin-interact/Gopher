package worldgen

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

func testRegistryData() *registry.Data {
	mkReg := func(names ...key.Key) *registry.Registry {
		r := &registry.Registry{Keys: names, ByKey: map[key.Key]registry.ID{}}
		for i, k := range names {
			r.ByKey[k] = registry.ID(i)
		}
		return r
	}
	d := &registry.Data{Fluids: []registry.FluidState{{}, {}}, BiomeSize: 64}
	for i := range 32 {
		info := registry.StateInfo{Block: registry.ID(i), Heightmaps: 0x3F}
		if i == 0 {
			info = registry.StateInfo{Flags: registry.Air}
		}
		if i == 4 { // water
			info = registry.StateInfo{Block: 4, Fluid: 1, Heightmaps: 0x3F}
		}
		d.States = append(d.States, info)
	}
	d.Reg = map[key.Key]*registry.Registry{
		"minecraft:block": mkReg(
			"minecraft:air", "minecraft:stone", "minecraft:deepslate", "minecraft:bedrock",
			"minecraft:water", "minecraft:grass_block", "minecraft:dirt", "minecraft:sand",
			"minecraft:sandstone", "minecraft:gravel", "minecraft:snow_block", "minecraft:terracotta",
		),
		"minecraft:fluid":             mkReg("minecraft:empty", "minecraft:water"),
		"minecraft:block_entity_type": mkReg("minecraft:chest"),
		"minecraft:worldgen/biome": mkReg(
			"minecraft:plains", "minecraft:forest", "minecraft:desert", "minecraft:taiga",
			"minecraft:snowy_plains", "minecraft:windswept_hills", "minecraft:ocean",
			"minecraft:deep_ocean", "minecraft:river", "minecraft:badlands",
		),
	}
	return d
}

func testOverworldConfig(seed int64) GeneratorConfig {
	return GeneratorConfig{
		Seed:     seed,
		MinY:     -64,
		Height:   384,
		SeaLevel: 63,
		Blocks: ChunkBlocks{
			Air:        0,
			Stone:      1,
			Deepslate:  2,
			Bedrock:    3,
			Water:      4,
			GrassBlock: 5,
			Dirt:       6,
			Sand:       7,
			Sandstone:  8,
			Gravel:     9,
			SnowBlock:  10,
			Terracotta: 11,
		},
		Biomes: OverworldBiomes{
			Plains:      0,
			Forest:      1,
			Desert:      2,
			Taiga:       3,
			SnowyPlains: 4,
			Mountains:   5,
			Ocean:       6,
			DeepOcean:   7,
			River:       8,
			Badlands:    9,
		},
	}
}

var testArena = sync.OnceValues(func() (*offheap.Arena[world.Class, world.Ref], error) {
	return offheap.New[world.Class, world.Ref](1<<30, nil)
})

func testOverworldDimension(tb testing.TB) (*world.Dimension, *offheap.Arena[world.Class, world.Ref]) {
	tb.Helper()
	states, err := world.NewStates(testRegistryData())
	if err != nil {
		tb.Fatal(err)
	}
	slots, err := testArena()
	if err != nil {
		tb.Fatal(err)
	}
	dim := &world.Dimension{Key: "minecraft:overworld", MinY: -64, Sections: 24, SkyLight: true}
	if err := dim.Bind(slots, states); err != nil {
		tb.Fatal(err)
	}
	return dim, slots
}

func TestOverworldChunkGenerationAndDeterminism(t *testing.T) {
	cfg := testOverworldConfig(123456789)
	gen, err := NewOverworldGenerator(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ops2D, ops3D, regs, nodes := gen.Stats()
	t.Logf("Compiled Overworld: ops2D=%d, ops3D=%d, regs=%d, rtreeNodes=%d", ops2D, ops3D, regs, nodes)
	if ops2D == 0 || ops3D == 0 || nodes == 0 {
		t.Fatalf("unexpected stats: ops2D=%d ops3D=%d nodes=%d", ops2D, ops3D, nodes)
	}

	dim, slots := testOverworldDimension(t)
	defer slots.Reclaim()

	pos := geom.ChunkPos{X: 3, Z: -5}
	col1, _, err := gen.Generate(context.Background(), dim, pos)
	if err != nil {
		t.Fatal(err)
	}
	defer col1.Release()

	col2, _, err := gen.Generate(context.Background(), dim, pos)
	if err != nil {
		t.Fatal(err)
	}
	defer col2.Release()

	// Verify exact determinism across every block in the 16x384x16 chunk
	counts := make(map[uint16]int)
	for y := int32(-64); y < 320; y++ {
		for z := range int32(16) {
			for x := range int32(16) {
				s1 := uint16(col1.Get(x, y, z))
				s2 := uint16(col2.Get(x, y, z))
				if s1 != s2 {
					t.Fatalf("non-deterministic block at (%d,%d,%d): %d vs %d", x, y, z, s1, s2)
				}
				counts[s1]++
				if y == -64 && s1 != cfg.Blocks.Bedrock {
					t.Fatalf("expected bedrock at y=-64 (%d,%d), got %d", x, z, s1)
				}
				if y == 319 && s1 != cfg.Blocks.Air {
					t.Fatalf("expected air at y=319 (%d,%d), got %d", x, z, s1)
				}
			}
		}
	}
	t.Logf("Chunk (3,-5) block distribution: air=%d stone=%d deepslate=%d bedrock=%d water=%d grass=%d dirt=%d sand=%d",
		counts[0], counts[1], counts[2], counts[3], counts[4], counts[5], counts[6], counts[7])

	if counts[cfg.Blocks.Bedrock] < 256 {
		t.Fatalf("too few bedrock blocks: %d", counts[cfg.Blocks.Bedrock])
	}
	if counts[cfg.Blocks.Stone]+counts[cfg.Blocks.Deepslate] < 10000 {
		t.Fatalf("expected substantial stone/deepslate terrain, got %d+%d", counts[cfg.Blocks.Stone], counts[cfg.Blocks.Deepslate])
	}
	if counts[cfg.Blocks.Air] < 10000 {
		t.Fatalf("expected substantial sky/cave air, got %d", counts[cfg.Blocks.Air])
	}
}

func TestOverworldGenerateIntoBuffersZeroAllocs(t *testing.T) {
	cfg := testOverworldConfig(42)
	gen, err := NewOverworldGenerator(cfg)
	if err != nil {
		t.Fatal(err)
	}
	blocks := make([]uint16, 24*world.Volume)
	biomes := make([]uint16, 24*64)

	// Warm up sync.Pool
	gen.GenerateIntoBuffers(geom.ChunkPos{X: 0, Z: 0}, blocks, biomes)

	allocs := testing.AllocsPerRun(50, func() {
		gen.GenerateIntoBuffers(geom.ChunkPos{X: 1, Z: 2}, blocks, biomes)
	})
	if allocs != 0 {
		t.Fatalf("GenerateIntoBuffers allocated %.1f allocs/run, want 0", allocs)
	}
}

func BenchmarkChunkGenRawSingleCore(b *testing.B) {
	gen, err := NewOverworldGenerator(testOverworldConfig(42))
	if err != nil {
		b.Fatal(err)
	}
	blocks := make([]uint16, 24*world.Volume)
	biomes := make([]uint16, 24*64)
	gen.GenerateIntoBuffers(geom.ChunkPos{}, blocks, biomes)

	b.ReportAllocs()
	b.ResetTimer()
	i := int32(0)
	for b.Loop() {
		gen.GenerateIntoBuffers(geom.ChunkPos{X: i & 63, Z: i >> 6}, blocks, biomes)
		i++
	}
	b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "chunks/s")
}

func BenchmarkChunkGenRawParallel(b *testing.B) {
	gen, err := NewOverworldGenerator(testOverworldConfig(42))
	if err != nil {
		b.Fatal(err)
	}
	var seq atomic.Int32
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		blocks := make([]uint16, 24*world.Volume)
		biomes := make([]uint16, 24*64)
		for pb.Next() {
			n := seq.Add(1)
			gen.GenerateIntoBuffers(geom.ChunkPos{X: n & 63, Z: n >> 6}, blocks, biomes)
		}
	})
	b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "chunks/s")
}

func BenchmarkChunkGenOffheapColumnSingleCore(b *testing.B) {
	gen, err := NewOverworldGenerator(testOverworldConfig(42))
	if err != nil {
		b.Fatal(err)
	}
	dim, slots := testOverworldDimension(b)
	ctx := context.Background()
	c0, _, err := gen.Generate(ctx, dim, geom.ChunkPos{})
	if err != nil {
		b.Fatal(err)
	}
	c0.Release()
	slots.Reclaim()

	b.ReportAllocs()
	b.ResetTimer()
	i := int32(0)
	for b.Loop() {
		c, _, err := gen.Generate(ctx, dim, geom.ChunkPos{X: i & 63, Z: i >> 6})
		if err != nil {
			b.Fatal(err)
		}
		c.Release()
		if i&63 == 63 {
			slots.Reclaim()
		}
		i++
	}
	slots.Reclaim()
	b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "chunks/s")
}

func BenchmarkChunkGenOffheapColumnParallel(b *testing.B) {
	gen, err := NewOverworldGenerator(testOverworldConfig(42))
	if err != nil {
		b.Fatal(err)
	}
	dim, slots := testOverworldDimension(b)
	ctx := context.Background()
	var seq atomic.Int32

	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			n := seq.Add(1)
			c, _, err := gen.Generate(ctx, dim, geom.ChunkPos{X: n & 63, Z: n >> 6})
			if err != nil {
				b.Error(err)
				return
			}
			c.Release()
		}
	})
	slots.Reclaim()
	b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "chunks/s")
}

func TestOverworldAuditRegressions(t *testing.T) {
	cfg := testOverworldConfig(123456789)
	gen, err := NewOverworldGenerator(cfg)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Nil dimension must return error, never panic
	if _, _, err := gen.Generate(context.Background(), nil, geom.ChunkPos{}); err == nil {
		t.Fatal("expected error for nil dimension")
	}

	// 2. Underground caves below y=0 must NEVER spawn GrassBlock!
	blocks := make([]uint16, 24*world.Volume)
	biomes := make([]uint16, 24*64)
	for cx := int32(-2); cx <= 2; cx++ {
		gen.GenerateIntoBuffers(geom.ChunkPos{X: cx, Z: 0}, blocks, biomes)
		for s := range 4 { // sections 0..3 => y=-64..-1
			off := s * world.Volume
			for i := range world.Volume {
				if blocks[off+i] == cfg.Blocks.GrassBlock {
					t.Fatalf("GrassBlock spawned underground at chunk (%d,0) sec %d", cx, s)
				}
			}
		}
	}

	// 3. Minecraft 26.4.1 BiomeSize == 4096 compatibility
	d4096 := testRegistryData()
	d4096.BiomeSize = 4096
	states4096, err := world.NewStates(d4096)
	if err != nil {
		t.Fatal(err)
	}
	slots, err := testArena()
	if err != nil {
		t.Fatal(err)
	}
	dim4096 := &world.Dimension{Key: "minecraft:overworld", MinY: -64, Sections: 24, SkyLight: true}
	if err := dim4096.Bind(slots, states4096); err != nil {
		t.Fatal(err)
	}
	col, _, err := gen.Generate(context.Background(), dim4096, geom.ChunkPos{X: 0, Z: 0})
	if err != nil {
		t.Fatalf("Generate failed on BiomeSize=4096 (MC 26.4.1): %v", err)
	}
	col.Release()
	slots.Reclaim()
}
