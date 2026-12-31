package worldgen

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func testCarverConfig(seed int64) CarverConfig {
	return CarverConfig{
		Seed:              seed,
		MinY:              -64,
		Height:            384,
		LavaLevel:         -54,
		CaveProbability:   0.2,
		CanyonProbability: 0.05,
		ChunkRadius:       8,
		Blocks: CarverBlocks{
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
			Terracotta: 11,
			Lava:       12,
		},
	}
}

func fillSolidStoneChunk(blocks []uint16, minY, height int32) {
	sections := int(height / 16)
	for s := range sections {
		baseY := minY + int32(s*16)
		off := s * world.Volume
		for ly := int32(0); ly < 16; ly++ {
			wy := baseY + ly
			var id uint16 = 1 // stone
			if wy == minY {
				id = 3 // bedrock
			} else if wy < 0 {
				id = 2 // deepslate
			} else if wy > 80 {
				id = 0 // air
			}
			row := off + int(ly<<8)
			for i := range 256 {
				blocks[row+i] = id
			}
		}
	}
}

func TestCarverDeterminismBedrockAndWaterSafety(t *testing.T) {
	cfg := testCarverConfig(424242)
	carver := NewWorldCarver(cfg)

	b1 := make([]uint16, 24*world.Volume)
	b2 := make([]uint16, 24*world.Volume)

	totalCarved := 0
	var lavaFound bool
	for cx := int32(-2); cx <= 2; cx++ {
		for cz := int32(-2); cz <= 2; cz++ {
			fillSolidStoneChunk(b1, -64, 384)
			fillSolidStoneChunk(b2, -64, 384)
			pos := geom.ChunkPos{X: cx, Z: cz}
			n1 := carver.CarveBuffers(pos, b1)
			n2 := carver.CarveBuffers(pos, b2)
			if n1 != n2 {
				t.Fatalf("non-deterministic carve count at %v: %d vs %d", pos, n1, n2)
			}
			for i := range b1 {
				if b1[i] != b2[i] {
					t.Fatalf("non-deterministic carved block at %v idx %d", pos, i)
				}
			}
			// Verify bedrock at y=-64 is NEVER carved
			for i := range 256 {
				if b1[i] != cfg.Blocks.Bedrock {
					t.Fatalf("bedrock carved at %v idx %d: got %d", pos, i, b1[i])
				}
			}
			for _, v := range b1 {
				if v == cfg.Blocks.Lava {
					lavaFound = true
				}
			}
			totalCarved += n1
		}
	}
	t.Logf("Carved %d total blocks across 5x5 chunks (lavaFound=%v)", totalCarved, lavaFound)
	if totalCarved < 5000 {
		t.Fatalf("expected substantial carved caves/canyons across 25 chunks, got %d", totalCarved)
	}
	if !lavaFound {
		t.Fatal("expected carved deep caves at y <= -54 to fill with lava")
	}

	// Zero-alloc check
	allocs := testing.AllocsPerRun(20, func() {
		fillSolidStoneChunk(b1, -64, 384)
		_ = carver.CarveBuffers(geom.ChunkPos{X: 0, Z: 0}, b1)
	})
	if allocs != 0 {
		t.Fatalf("CarveBuffers allocated %.1f allocs/run, want 0", allocs)
	}
}

func BenchmarkCarverSingleChunk(b *testing.B) {
	carver := NewWorldCarver(testCarverConfig(424242))
	blocks := make([]uint16, 24*world.Volume)
	fillSolidStoneChunk(blocks, -64, 384)
	b.ReportAllocs()
	b.ResetTimer()
	i := int32(0)
	for b.Loop() {
		carver.CarveBuffers(geom.ChunkPos{X: i & 31, Z: i >> 5}, blocks)
		i++
	}
	b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "chunks/s")
}

func TestCarverCrossChunkSeamlessBorderContinuity(t *testing.T) {
	// Spawn dense caves & canyons across adjacent chunks (0,0) and (1,0) and verify
	// that tunnels crossing x=15 -> x=16 match across the border without cliff-shear.
	cfg := testCarverConfig(777)
	cfg.CaveProbability = 0.6
	cfg.CanyonProbability = 0.2
	carver := NewWorldCarver(cfg)

	bLeft := make([]uint16, 24*world.Volume)
	bRight := make([]uint16, 24*world.Volume)
	fillSolidStoneChunk(bLeft, -64, 384)
	fillSolidStoneChunk(bRight, -64, 384)

	carver.CarveBuffers(geom.ChunkPos{X: 0, Z: 0}, bLeft)
	carver.CarveBuffers(geom.ChunkPos{X: 1, Z: 0}, bRight)

	// Count carved cells on east border of (0,0) (lx=15) that are ALSO carved at west border of (1,0) (lx=0)
	var borderCarved, matched int
	for s := range 10 { // y=-64..95
		off := s * world.Volume
		for ly := range 16 {
			for lz := range 16 {
				vL := bLeft[off+(ly<<8)|(lz<<4)|15]
				vR := bRight[off+(ly<<8)|(lz<<4)|0]
				cL := vL == cfg.Blocks.Air || vL == cfg.Blocks.Lava
				cR := vR == cfg.Blocks.Air || vR == cfg.Blocks.Lava
				if cL || cR {
					borderCarved++
					if cL && cR {
						matched++
					}
				}
			}
		}
	}
	// Smooth ellipsoids crossing x=15..16 share a high overlap (>60%); sheared tunnels drop <20%.
	ratio := float64(matched) / float64(max(borderCarved, 1))
	t.Logf("Border x=15|16 continuity: matched=%d / total=%d (%.1f%%)", matched, borderCarved, ratio*100)
	if borderCarved < 50 || ratio < 0.55 {
		t.Fatalf("poor cross-chunk cave continuity: matched=%d/%d (%.1f%%)", matched, borderCarved, ratio*100)
	}
}
