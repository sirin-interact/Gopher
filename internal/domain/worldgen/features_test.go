package worldgen

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func testFeatureConfig(seed int64) FeatureConfig {
	return FeatureConfig{
		Seed:   seed,
		MinY:   -64,
		Height: 384,
		Blocks: FeatureBlocks{
			Air:               0,
			Stone:             1,
			Deepslate:         2,
			GrassBlock:        5,
			Dirt:              6,
			Sand:              7,
			SnowBlock:         10,
			Water:             4,
			CoalOre:           20,
			DeepslateCoal:     21,
			IronOre:           22,
			DeepslateIron:     23,
			CopperOre:         24,
			DeepslateCopper:   25,
			GoldOre:           26,
			DeepslateGold:     27,
			RedstoneOre:       28,
			DeepslateRedstone: 29,
			DiamondOre:        30,
			DeepslateDiamond:  31,
			LapisOre:          32,
			DeepslateLapis:    33,
			OakLog:            34,
			OakLeaves:         35,
			BirchLog:          36,
			BirchLeaves:       37,
			SpruceLog:         38,
			SpruceLeaves:      39,
			Cactus:            40,
			ShortGrass:        41,
			Poppy:             42,
			Dandelion:         43,
			DeadBush:          44,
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

func fillForestTerrainChunk(blocks []uint16, biomes []uint16, biomeID uint16) {
	for i := range biomes {
		biomes[i] = biomeID
	}
	for s := range 24 {
		baseY := int32(-64 + s*16)
		off := s * world.Volume
		for ly := int32(0); ly < 16; ly++ {
			wy := baseY + ly
			var id uint16
			switch {
			case wy < 0:
				id = 2 // deepslate
			case wy < 66:
				id = 1 // stone
			case wy < 69:
				id = 6 // dirt
			case wy == 69:
				id = 5 // grass_block
			default:
				id = 0 // air
			}
			row := off + int(ly<<8)
			for i := range 256 {
				blocks[row+i] = id
			}
		}
	}
}

func TestFeaturePlacerOresTreesFloraAndZeroAllocs(t *testing.T) {
	cfg := testFeatureConfig(77777)
	fp := NewFeaturePlacer(cfg)

	b1 := make([]uint16, 24*world.Volume)
	b2 := make([]uint16, 24*world.Volume)
	biomes := make([]uint16, 24*64)

	fillForestTerrainChunk(b1, biomes, cfg.Biomes.Forest)
	fillForestTerrainChunk(b2, biomes, cfg.Biomes.Forest)

	o1, t1, f1 := fp.DecorateBuffers(geom.ChunkPos{X: 4, Z: -2}, b1, biomes)
	o2, t2, f2 := fp.DecorateBuffers(geom.ChunkPos{X: 4, Z: -2}, b2, biomes)
	if o1 != o2 || t1 != t2 || f1 != f2 {
		t.Fatalf("non-deterministic feature counts: (%d,%d,%d) vs (%d,%d,%d)", o1, t1, f1, o2, t2, f2)
	}
	for i := range b1 {
		if b1[i] != b2[i] {
			t.Fatalf("non-deterministic block at %d: %d vs %d", i, b1[i], b2[i])
		}
	}
	t.Logf("Forest chunk (4,-2): ores=%d trees=%d flora=%d", o1, t1, f1)
	if o1 < 100 {
		t.Fatalf("expected >= 100 ore blocks placed, got %d", o1)
	}
	if t1 < 3 {
		t.Fatalf("expected >= 3 trees in forest chunk, got %d", t1)
	}
	if f1 < 5 {
		t.Fatalf("expected >= 5 flora blocks in forest chunk, got %d", f1)
	}

	// Verify diamond ore only placed in valid Y range (-64..16)
	for s := range 24 {
		baseY := int32(-64 + s*16)
		off := s * world.Volume
		for ly := int32(0); ly < 16; ly++ {
			wy := baseY + ly
			row := off + int(ly<<8)
			for i := range 256 {
				v := b1[row+i]
				if (v == cfg.Blocks.DiamondOre || v == cfg.Blocks.DeepslateDiamond) && wy > 25 {
					t.Fatalf("diamond ore placed too high at y=%d", wy)
				}
			}
		}
	}

	allocs := testing.AllocsPerRun(50, func() {
		fillForestTerrainChunk(b1, biomes, cfg.Biomes.Forest)
		_, _, _ = fp.DecorateBuffers(geom.ChunkPos{X: 4, Z: -2}, b1, biomes)
	})
	if allocs != 0 {
		t.Fatalf("DecorateBuffers allocated %.1f allocs/run, want 0", allocs)
	}
}

func BenchmarkFeatureDecorateForestChunk(b *testing.B) {
	cfg := testFeatureConfig(77777)
	fp := NewFeaturePlacer(cfg)
	blocks := make([]uint16, 24*world.Volume)
	biomes := make([]uint16, 24*64)
	b.ReportAllocs()
	b.ResetTimer()
	i := int32(0)
	for b.Loop() {
		fillForestTerrainChunk(blocks, biomes, cfg.Biomes.Forest)
		fp.DecorateBuffers(geom.ChunkPos{X: i & 31, Z: i >> 5}, blocks, biomes)
		i++
	}
	b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "chunks/s")
}

func TestFeaturePlacerDesertCactusAndSurfaceBiomeLookup(t *testing.T) {
	cfg := testFeatureConfig(555)
	// Use high, non-zero real-world registry biome IDs!
	cfg.Biomes = OverworldBiomes{
		Plains: 41, Forest: 42, Desert: 43, Taiga: 44, SnowyPlains: 45,
		Mountains: 46, Ocean: 47, DeepOcean: 48, River: 49, Badlands: 50,
	}
	fp := NewFeaturePlacer(cfg)

	// 1. Flat desert: cacti MUST place ABOVE sand without overwriting ground sand!
	blocks := make([]uint16, 24*world.Volume)
	biomes := make([]uint16, 24*64)
	for i := range biomes {
		biomes[i] = cfg.Biomes.Desert
	}
	for s := range 24 {
		baseY := int32(-64 + s*16)
		off := s * world.Volume
		for ly := int32(0); ly < 16; ly++ {
			wy := baseY + ly
			var id uint16
			switch {
			case wy < 66:
				id = cfg.Blocks.Stone
			case wy <= 69:
				id = cfg.Blocks.Sand
			default:
				id = cfg.Blocks.Air
			}
			for i := range 256 {
				blocks[off+int(ly<<8)+i] = id
			}
		}
	}
	cactiPlaced := 0
	for cx := int32(0); cx < 10; cx++ {
		_, tr, fl := fp.DecorateBuffers(geom.ChunkPos{X: cx, Z: 0}, blocks, biomes)
		if fl != 0 {
			t.Fatalf("desert chunk got %d grass/flower flora, want 0", fl)
		}
		cactiPlaced += tr
		// Ground sand at y=69 (section 8, ly=5) MUST NOT be overwritten with cactus!
		sec8 := 8 * world.Volume
		for i := range 256 {
			if blocks[sec8+(5<<8)+i] == cfg.Blocks.Cactus {
				t.Fatal("placeCactus overwrote ground sand block at y=69")
			}
		}
	}
	if cactiPlaced == 0 {
		t.Fatal("expected cacti/dead bushes placed on flat desert sand")
	}

	// 2. 3D biome separation: section 0 (underground) is Ocean, surface section (y=69 -> sec 8) is Forest!
	fillForestTerrainChunk(blocks, biomes, cfg.Biomes.Forest)
	for i := range 64 {
		biomes[i] = cfg.Biomes.Ocean // underground cave biome at y=-64..-48
	}
	_, trees, flora := fp.DecorateBuffers(geom.ChunkPos{X: 2, Z: 3}, blocks, biomes)
	if trees == 0 || flora == 0 {
		t.Fatalf("surface Forest chunk with underground Ocean biome got trees=%d flora=%d, want >0", trees, flora)
	}
}
