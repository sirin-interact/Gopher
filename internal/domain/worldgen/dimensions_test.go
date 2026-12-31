package worldgen

import (
	"context"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func TestSimplexNoiseBoundsAndZeroAllocs(t *testing.T) {
	r := NewLegacyLCG(42)
	s := NewSimplexNoise(&r)

	minV, maxV := 1e9, -1e9
	for x := -30; x <= 30; x++ {
		for z := -30; z <= 30; z++ {
			v := s.Sample2D(float64(x)*0.17, float64(z)*0.23)
			if math.IsNaN(v) || math.IsInf(v, 0) || v < -1.1 || v > 1.1 {
				t.Fatalf("Simplex2D out of range at (%d,%d): %v", x, z, v)
			}
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
	}
	if maxV-minV < 0.8 {
		t.Fatalf("Simplex2D range too narrow: [%v, %v]", minV, maxV)
	}
	if a := testing.AllocsPerRun(500, func() { _ = s.Sample2D(12.34, -56.78) }); a != 0 {
		t.Fatalf("Simplex2D allocated %.1f allocs/run", a)
	}
}

func testNetherConfig(seed int64) NetherConfig {
	return NetherConfig{
		Seed:    seed,
		MinY:    0,
		Height:  128,
		LavaSea: 31,
		Blocks: NetherBlocks{
			Air:           0,
			Netherrack:    1,
			Bedrock:       2,
			Lava:          3,
			SoulSand:      4,
			SoulSoil:      5,
			Gravel:        6,
			CrimsonNylium: 7,
			WarpedNylium:  8,
			Basalt:        9,
			Blackstone:    10,
		},
		Biomes: NetherBiomes{
			NetherWastes:   0,
			SoulSandValley: 1,
			CrimsonForest:  2,
			WarpedForest:   3,
			BasaltDeltas:   4,
		},
	}
}

func testEndConfig(seed int64) EndConfig {
	return EndConfig{
		Seed:   seed,
		MinY:   0,
		Height: 256,
		Blocks: EndBlocks{Air: 0, EndStone: 1},
		Biomes: EndBiomes{
			TheEnd:          0,
			EndHighlands:    1,
			EndMidlands:     2,
			SmallEndIslands: 3,
			EndBarrens:      4,
		},
	}
}

func testDimWithBounds(tb testing.TB, minY, sections int32) (*world.Dimension, func()) {
	tb.Helper()
	states, err := world.NewStates(testRegistryData())
	if err != nil {
		tb.Fatal(err)
	}
	slots, err := testArena()
	if err != nil {
		tb.Fatal(err)
	}
	dim := &world.Dimension{Key: "minecraft:test", MinY: minY, Sections: sections}
	if err := dim.Bind(slots, states); err != nil {
		tb.Fatal(err)
	}
	return dim, slots.Reclaim
}

func TestNetherGeneratorStructureAndZeroAllocs(t *testing.T) {
	cfg := testNetherConfig(999)
	gen, err := NewNetherGenerator(cfg)
	if err != nil {
		t.Fatal(err)
	}
	dim, reclaim := testDimWithBounds(t, 0, 8)
	defer reclaim()

	col, _, err := gen.Generate(context.Background(), dim, geom.ChunkPos{X: 2, Z: -3})
	if err != nil {
		t.Fatal(err)
	}
	defer col.Release()

	var netherrack, lava, air int
	for y := int32(0); y < 128; y++ {
		for z := range int32(16) {
			for x := range int32(16) {
				b := uint16(col.Get(x, y, z))
				if (y == 0 || y == 127) && b != cfg.Blocks.Bedrock {
					t.Fatalf("expected bedrock at y=%d (%d,%d), got %d", y, x, z, b)
				}
				switch b {
				case cfg.Blocks.Air:
					air++
				case cfg.Blocks.Lava:
					lava++
				case cfg.Blocks.Netherrack:
					netherrack++
				}
			}
		}
	}
	t.Logf("Nether chunk (2,-3): air=%d netherrack=%d lava=%d", air, netherrack, lava)
	if netherrack < 1000 {
		t.Fatalf("expected substantial netherrack, got %d", netherrack)
	}

	blocks := make([]uint16, 8*world.Volume)
	biomes := make([]uint16, 8*64)
	gen.GenerateIntoBuffers(geom.ChunkPos{}, blocks, biomes)
	if a := testing.AllocsPerRun(50, func() { gen.GenerateIntoBuffers(geom.ChunkPos{X: 1, Z: 1}, blocks, biomes) }); a != 0 {
		t.Fatalf("Nether GenerateIntoBuffers allocated %.1f allocs/run", a)
	}
}

func TestEndGeneratorMainIslandVoidAndOuterIslands(t *testing.T) {
	cfg := testEndConfig(12345)
	gen, err := NewEndGenerator(cfg)
	if err != nil {
		t.Fatal(err)
	}
	dim, reclaim := testDimWithBounds(t, 0, 16)
	defer reclaim()

	// Origin chunk (0,0) MUST contain main island End Stone
	origin, _, err := gen.Generate(context.Background(), dim, geom.ChunkPos{X: 0, Z: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer origin.Release()

	endStoneOrigin := 0
	for y := int32(0); y < 256; y++ {
		for z := range int32(16) {
			for x := range int32(16) {
				if uint16(origin.Get(x, y, z)) == cfg.Blocks.EndStone {
					endStoneOrigin++
				}
			}
		}
	}
	if endStoneOrigin < 1000 {
		t.Fatalf("expected main End island stone at (0,0), got %d", endStoneOrigin)
	}

	// Void ring chunk (30,0) at x=480 MUST be completely empty void
	voidCol, _, err := gen.Generate(context.Background(), dim, geom.ChunkPos{X: 30, Z: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer voidCol.Release()
	for y := int32(0); y < 256; y++ {
		for z := range int32(16) {
			for x := range int32(16) {
				if uint16(voidCol.Get(x, y, z)) != cfg.Blocks.Air {
					t.Fatalf("expected void air at (30,0) (%d,%d,%d), got %d", x, y, z, voidCol.Get(x, y, z))
				}
			}
		}
	}

	// Outer islands beyond r=1024 (chunk 80..120) must contain at least some End Stone
	outerStone := 0
	blocks := make([]uint16, 16*world.Volume)
	biomes := make([]uint16, 16*64)
	for cx := int32(70); cx < 110 && outerStone == 0; cx++ {
		for cz := int32(-10); cz < 10 && outerStone == 0; cz++ {
			gen.GenerateIntoBuffers(geom.ChunkPos{X: cx, Z: cz}, blocks, biomes)
			for _, b := range blocks {
				if b == cfg.Blocks.EndStone {
					outerStone++
				}
			}
		}
	}
	if outerStone == 0 {
		t.Fatal("expected outer End islands beyond r=1024, found none")
	}

	if a := testing.AllocsPerRun(50, func() { gen.GenerateIntoBuffers(geom.ChunkPos{X: 0, Z: 0}, blocks, biomes) }); a != 0 {
		t.Fatalf("End GenerateIntoBuffers allocated %.1f allocs/run", a)
	}
}

func BenchmarkNetherChunkGenRaw(b *testing.B) {
	gen, err := NewNetherGenerator(testNetherConfig(42))
	if err != nil {
		b.Fatal(err)
	}
	blocks := make([]uint16, 8*world.Volume)
	biomes := make([]uint16, 8*64)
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

func BenchmarkEndChunkGenMainIsland(b *testing.B) {
	gen, err := NewEndGenerator(testEndConfig(42))
	if err != nil {
		b.Fatal(err)
	}
	blocks := make([]uint16, 16*world.Volume)
	biomes := make([]uint16, 16*64)
	gen.GenerateIntoBuffers(geom.ChunkPos{}, blocks, biomes)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		gen.GenerateIntoBuffers(geom.ChunkPos{X: 0, Z: 0}, blocks, biomes)
	}
	b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "chunks/s")
}

func TestDimensionsAuditRegressions(t *testing.T) {
	// 1. SimplexNoise continuity across integer boundaries (skew-before-floor regression)
	lcg := NewLegacyLCG(77)
	sn := NewSimplexNoise(&lcg)
	for _, pt := range [][2]float64{{1.0, 0.9}, {2.0, 1.5}, {-1.0, -0.8}, {0.0, 0.5}} {
		a := sn.Sample2D(pt[0]-1e-4, pt[1])
		b := sn.Sample2D(pt[0]+1e-4, pt[1])
		if math.Abs(a-b) > 1e-2 {
			t.Fatalf("SimplexNoise discontinuity at %v: %v vs %v", pt, a, b)
		}
	}

	// 2. Real 256-high Nether: y=128..255 MUST be Air, all 64 biome entries populated, SeedShield protects bedrock!
	cfg256 := testNetherConfig(4242)
	cfg256.Height = 256
	nOn, err := NewNetherGenerator(cfg256)
	if err != nil {
		t.Fatal(err)
	}
	cfgOff := cfg256
	cfgOff.Shield = NewSeedShield(4242, SeedShieldConfig{Disable: true})
	nOff, err := NewNetherGenerator(cfgOff)
	if err != nil {
		t.Fatal(err)
	}

	dim256, reclaim := testDimWithBounds(t, 0, 16)
	defer reclaim()
	col, _, err := nOn.Generate(context.Background(), dim256, geom.ChunkPos{X: 1, Z: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer col.Release()
	colOff, _, err := nOff.Generate(context.Background(), dim256, geom.ChunkPos{X: 1, Z: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer colOff.Release()

	for y := int32(128); y < 256; y++ {
		for z := range int32(16) {
			for x := range int32(16) {
				if uint16(col.Get(x, y, z)) != cfg256.Blocks.Air {
					t.Fatalf("expected Air above Nether roof at y=%d, got %d", y, col.Get(x, y, z))
				}
			}
		}
	}
	// Verify bedrock shield differs on y=1..4
	diffs := 0
	for y := int32(1); y <= 4; y++ {
		for z := range int32(16) {
			for x := range int32(16) {
				if col.Get(x, y, z) != colOff.Get(x, y, z) {
					diffs++
				}
			}
		}
	}
	if diffs == 0 {
		t.Fatal("expected Nether SeedShield ON vs OFF to produce different bedrock patterns")
	}

	// Verify all 64 biome cells populated (not just by==0!)
	var bbuf [64]uint16
	col.Biomes(1).Unpack(bbuf[:])
	for i := 1; i < 64; i++ {
		if bbuf[i] != bbuf[0] {
			t.Fatalf("Nether biome cell %d=%d != cell 0 (%d)", i, bbuf[i], bbuf[0])
		}
	}

	// 3. EndGenerator outer biome at r=1200 MUST NOT be TheEnd!
	endGen, err := NewEndGenerator(testEndConfig(42))
	if err != nil {
		t.Fatal(err)
	}
	if b := endGen.BiomeAt(0, 0); b != 0 {
		t.Fatalf("expected TheEnd (0) at origin, got %d", b)
	}
	if b := endGen.BiomeAt(1200, 0); b == 0 {
		t.Fatalf("expected outer End biome at r=1200, got TheEnd (0)")
	}
}
