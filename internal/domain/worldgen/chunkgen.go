// Package worldgen — chunkgen.go
//
// Complete, parallel-safe, zero-allocation pure-Go Overworld chunk generator
// that plugs directly into Gopher's off-heap slab arena.
//
// Design notes:
//   - All heavy state (density program, compiled R-Tree, noise instances) is
//     immutable after NewOverworldGenerator, so *ChunkGenerator is safe for
//     concurrent Generate calls from arbitrary goroutines.
//   - Per-call mutable state lives in *chunkScratch, pooled through sync.Pool.
//     Steady state therefore performs 0 heap allocations (the only allocation
//     is the world.Column handed out by world.Dimension.NewColumn).
//   - Terrain is evaluated on a 5x5 x (H/8+1) corner lattice (25 EvalColumn
//     calls per chunk) and resampled with true 3D trilinear interpolation.
//   - Biomes are evaluated on a 4x4 grid once per chunk (16 R-Tree searches),
//     not 24 times per section.
//   - Section fill uses three uniform fast paths (pure air, pure water, deep
//     solid) that skip trilinear interpolation entirely, plus a whole-section
//     pure-air skip that avoids touching the 4096-entry block buffer at all.
//     Every fast path is provably bit-identical to the generic path:
//       * all 8 corners <= 0  => every trilinear sample is <= 0 (convex
//         combination of non-positive values), so the generic path takes the
//         d <= 0 branch for all 128 blocks;
//       * all 8 corners > 0   => every trilinear sample is > 0, and with all
//         16 columns already stoneDepth >= 4 every block lands on sd >= 5, so
//         the generic path resolves to Deepslate (y < 0) or Stone (y >= 8)
//         with no surface/subsurface/hash branches;
//       * a whole section with all 75 touching lattice corners <= 0 above sea
//         level and above the bedrock transition takes the air fast path in
//         every 4x8x4 sub-cell, which writes Air and zeroes both depth maps —
//         exactly what clear() reproduces.
package worldgen

import (
	"context"
	"fmt"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// ---------------------------------------------------------------------------
// ID palettes
// ---------------------------------------------------------------------------

// ChunkBlocks is the version-independent block ID palette supplied by the
// caller (registry / flatten state machine lives outside worldgen).
type ChunkBlocks struct {
	Air        uint16
	Stone      uint16
	Deepslate  uint16
	Bedrock    uint16
	Water      uint16
	GrassBlock uint16
	Dirt       uint16
	Sand       uint16
	Sandstone  uint16
	Gravel     uint16
	SnowBlock  uint16
	Terracotta uint16
}

// OverworldBiomes is the version-independent biome ID palette.
type OverworldBiomes struct {
	Plains      uint16
	Forest      uint16
	Desert      uint16
	Taiga       uint16
	SnowyPlains uint16
	Mountains   uint16
	Ocean       uint16
	DeepOcean   uint16
	River       uint16
	Badlands    uint16
}

// GeneratorConfig fully describes an Overworld generator instance.
type GeneratorConfig struct {
	Seed     int64
	Shield   *SeedShield // optional; if nil, defaults to NewSeedShield(Seed, SeedShieldConfig{}) (Anti-SeedCracker ON)
	MinY     int32       // e.g. -64
	Height   int32       // e.g. 384 (must be a multiple of 16)
	SeaLevel int32       // e.g. 63

	Blocks ChunkBlocks
	Biomes OverworldBiomes
}

// ---------------------------------------------------------------------------
// Scratch (pooled) state
// ---------------------------------------------------------------------------

// chunkScratch holds every mutable buffer needed for one chunk generation.
// The DensityScratch is embedded directly (no wrapper struct) so the pool
// stores *chunkScratch and GenerateIntoBuffers stays allocation free.
//
// minY / sea mirror the generator config so the free function
// isPureAirSection can make its decision from the scratch alone.
type chunkScratch struct {
	dens *DensityScratch

	cells         [world.Volume]uint16
	secBiomes     [64]uint16
	secBiomes4096 [world.Volume]uint16

	stoneDepth  [256]int32
	waterDepth  [256]int32
	seenSurface [256]bool

	// grid holds the 5x5 x (H/8+1) density corner lattice, row major:
	// index = (cz*5+cx)*stride + cy, stride = H/8+1.
	grid []float64
	ys   []float64

	minY int32
	sea  int32

	biomeGrid [16]uint16
}

func (s *chunkScratch) reset() {
	clear(s.stoneDepth[:])
	clear(s.waterDepth[:])
	clear(s.seenSurface[:])
}

// fillColumnBiomes writes 64 quart biomes into col section secIdx, automatically
// upsampling 4x4x4 -> 16x16x16 when the Minecraft version uses BiomeSize == 4096.
func fillColumnBiomes(col *world.Column, secIdx int, quart []uint16, buf4096 *[world.Volume]uint16) error {
	if col.Dim.BiomeSize() == world.Volume {
		for ly := 0; ly < 16; ly++ {
			byOff := (ly >> 2) << 4
			yOff := ly << 8
			for lz := 0; lz < 16; lz++ {
				bzOff := byOff | ((lz >> 2) << 2)
				zOff := yOff | (lz << 4)
				for lx := 0; lx < 16; lx++ {
					buf4096[zOff|lx] = quart[bzOff|(lx>>2)]
				}
			}
		}
		return col.FillBiomes(secIdx, buf4096[:])
	}
	return col.FillBiomes(secIdx, quart[:64])
}

// ---------------------------------------------------------------------------
// Generator
// ---------------------------------------------------------------------------

// ChunkGenerator is an immutable Overworld chunk generator.
type ChunkGenerator struct {
	cfg    GeneratorConfig
	shield *SeedShield
	prog   *DensityProgram
	rtree  *BiomeRTree

	temp    *NormalNoise
	hum     *NormalNoise
	cont    *NormalNoise
	ero     *NormalNoise
	wei     *NormalNoise
	surface *NormalNoise

	stride int // H/8 + 1

	pool *sync.Pool
}

// NewOverworldGenerator validates cfg, seeds every climate/terrain noise
// deterministically, compiles the density program and builds the biome R-Tree.
func NewOverworldGenerator(cfg GeneratorConfig) (*ChunkGenerator, error) {
	if cfg.Height <= 0 || cfg.Height%16 != 0 {
		return nil, fmt.Errorf("worldgen: height %d must be > 0 and a multiple of 16", cfg.Height)
	}

	shield := cfg.Shield
	if shield == nil {
		shield = NewSeedShield(cfg.Seed, SeedShieldConfig{})
	}
	biomePos := shield.DerivePositional(DomainBiome)
	terrainPos := shield.DerivePositional(DomainTerrain)

	mkBiomeNoise := func(name string, firstOctave int, amps []float64) *NormalNoise {
		r := biomePos.FromHashOf(name)
		return NewNormalNoise(&r, firstOctave, amps)
	}
	mkTerrainNoise := func(name string, firstOctave int, amps []float64) *NormalNoise {
		r := terrainPos.FromHashOf(name)
		return NewNormalNoise(&r, firstOctave, amps)
	}

	temp := mkBiomeNoise("temperature", -10, []float64{1.5, 0, 1, 0, 0, 0})
	hum := mkBiomeNoise("humidity", -8, []float64{1, 1, 0, 0, 0, 0})
	cont := mkBiomeNoise("continentalness", -9, []float64{1, 1, 2, 2, 2, 1, 1, 1, 1})
	ero := mkBiomeNoise("erosion", -9, []float64{1, 1, 0, 1, 1})
	wei := mkBiomeNoise("weirdness", -7, []float64{1, 2, 1, 0, 0, 0})
	base3d := mkTerrainNoise("base3d", -6, []float64{1, 1, 1, 1})
	cave := mkTerrainNoise("cave", -7, []float64{0.5, 1, 2, 1, 2, 1})
	surface := mkTerrainNoise("surface", -6, []float64{1, 1, 1})

	noises := map[string]*NormalNoise{
		"temperature":      temp,
		"humidity":         hum,
		"continentalness":  cont,
		"erosion":          ero,
		"weirdness":        wei,
		"base3d":           base3d,
		"cave":             cave,
		"surface":          surface,
	}

	// --- 2D cached climate fields (hoisted into Ops2D: 25 evals per chunk) ---
	cont2 := DCache2D(DNoise("continentalness", 0.28, 1.0))
	ero2 := DCache2D(DNoise("erosion", 0.35, 1.0))
	wei2 := DCache2D(DNoise("weirdness", 0.40, 1.0))

	// --- Cubic Hermite terrain spline over continentalness ---
	// deep ocean -> ocean floor -> coast -> inland plains -> high mountains
	spline := &SplineNode{
		Coordinate: cont2,
		Points: []SplinePoint{
			{Location: -1.10, Derivative: 0.00, Value: &SplineNode{IsConst: true, ConstVal: -1.25}},
			{Location: -0.65, Derivative: 0.55, Value: &SplineNode{IsConst: true, ConstVal: -0.40}},
			{Location: -0.35, Derivative: 0.90, Value: &SplineNode{IsConst: true, ConstVal: 0.05}},
			{Location: 0.10, Derivative: 0.40, Value: &SplineNode{IsConst: true, ConstVal: 0.35}},
			{Location: 0.60, Derivative: 0.55, Value: &SplineNode{IsConst: true, ConstVal: 0.95}},
		},
	}

	terrain := DSpline(spline)
	// Erosion flattens / softens the relief.
	terrain = DMul(terrain, DAdd(DConst(1.0), DMul(ero2, DConst(0.45))))
	// Weirdness adds regional distortion.
	terrain = DAdd(terrain, DMul(wei2, DConst(0.20)))
	terrain = DAdd(terrain, DMul(DWeirdScaled(wei2, "weirdness", 2), DConst(0.12)))
	// Coastal shelf: nudge mid-continentalness values upward to widen beaches.
	terrain = DRangeChoice(terrain, -0.45, 0.45, DAdd(terrain, DConst(0.06)), terrain)

	// --- Vertical Y gradient + 3D overhang noise + surface roughness ---
	grad := DYClampedGradient(float64(cfg.MinY), float64(cfg.MinY+cfg.Height), 1.5, -1.5)
	overhang := DMul(DNoise("base3d", 0.75, 1.25), DConst(0.35))
	rough := DMul(DNoise("surface", 0.55, 2.0), DConst(0.18))

	solid := DAdd(DAdd(grad, terrain), overhang)
	solid = DAdd(solid, rough)

	// --- Cave carving: strongest deep underground, fading toward the surface ---
	caveMask := DYClampedGradient(float64(cfg.MinY), float64(cfg.MinY+cfg.Height), 1.0, 0.0)
	caveAmt := DMul(DMul(DNoise("cave", 1.15, 1.7), DConst(1.10)), caveMask)
	carved := DAdd(solid, DMul(caveAmt, DConst(-1.0)))

	root := DMin(solid, carved)

	prog, err := CompileDensity(root, noises)
	if err != nil {
		return nil, fmt.Errorf("worldgen: compile density: %w", err)
	}

	stride := int(cfg.Height/8) + 1

	g := &ChunkGenerator{
		cfg:     cfg,
		prog:    prog,
		rtree:   BuildBiomeRTree(overworldBiomeEntries(cfg.Biomes)),
		temp:    temp,
		hum:     hum,
		cont:    cont,
		ero:     ero,
		wei:     wei,
		surface: surface,
		shield:  shield,
		stride:  stride,
	}

	g.pool = &sync.Pool{New: func() any {
		return &chunkScratch{
			dens:  NewDensityScratch(prog, stride),
			grid:  make([]float64, 25*stride),
			ys:    make([]float64, stride),
			minY:  cfg.MinY,
			sea:   cfg.SeaLevel,
		}
	}}

	return g, nil
}

// overworldBiomeEntries partitions the 6D climate space across the 10
// Overworld biomes. More specific regions are listed first so the R-Tree
// search resolves them before the broad generic bands.
func overworldBiomeEntries(b OverworldBiomes) []BiomeEntry {
	all := Interval(-1.0, 1.0)
	return []BiomeEntry{
		{Param: ClimateParam{
			Temperature:     all,
			Humidity:        all,
			Continentalness: Interval(-1.10, -0.72),
			Erosion:         all,
			Depth:           Interval(-1.00, -0.55),
			Weirdness:       all,
		}, BiomeID: b.DeepOcean},

		{Param: ClimateParam{
			Temperature:     all,
			Humidity:        all,
			Continentalness: Interval(-0.72, -0.45),
			Erosion:         all,
			Depth:           Interval(-0.55, -0.30),
			Weirdness:       all,
		}, BiomeID: b.Ocean},

		{Param: ClimateParam{
			Temperature:     all,
			Humidity:        all,
			Continentalness: Interval(-0.45, -0.34),
			Erosion:         all,
			Depth:           Interval(-0.30, -0.14),
			Weirdness:       all,
		}, BiomeID: b.River},

		{Param: ClimateParam{
			Temperature:     Interval(0.55, 1.10),
			Humidity:        Interval(-1.00, -0.20),
			Continentalness: Interval(-0.34, 0.30),
			Erosion:         all,
			Depth:           Interval(-0.14, 0.14),
			Weirdness:       all,
		}, BiomeID: b.Desert},

		{Param: ClimateParam{
			Temperature:     Interval(0.40, 1.10),
			Humidity:        Interval(-0.60, -0.25),
			Continentalness: Interval(-0.34, 0.30),
			Erosion:         all,
			Depth:           Interval(0.00, 0.35),
			Weirdness:       all,
		}, BiomeID: b.Badlands},

		{Param: ClimateParam{
			Temperature:     all,
			Humidity:        all,
			Continentalness: Interval(0.30, 1.00),
			Erosion:         all,
			Depth:           Interval(0.20, 1.00),
			Weirdness:       all,
		}, BiomeID: b.Mountains},

		{Param: ClimateParam{
			Temperature:     Interval(-1.00, -0.10),
			Humidity:        Interval(-1.00, 0.40),
			Continentalness: Interval(-0.34, 0.30),
			Erosion:         all,
			Depth:           Interval(-0.14, 0.20),
			Weirdness:       all,
		}, BiomeID: b.SnowyPlains},

		{Param: ClimateParam{
			Temperature:     Interval(-0.40, 0.35),
			Humidity:        Interval(-0.20, 0.50),
			Continentalness: Interval(-0.34, 0.30),
			Erosion:         all,
			Depth:           Interval(-0.14, 0.20),
			Weirdness:       all,
		}, BiomeID: b.Taiga},

		{Param: ClimateParam{
			Temperature:     Interval(-0.20, 0.90),
			Humidity:        Interval(0.10, 0.70),
			Continentalness: Interval(-0.34, 0.30),
			Erosion:         all,
			Depth:           Interval(-0.14, 0.20),
			Weirdness:       all,
		}, BiomeID: b.Forest},

		{Param: ClimateParam{
			Temperature:     Interval(-0.20, 0.90),
			Humidity:        Interval(-0.40, 0.40),
			Continentalness: Interval(-0.34, 0.30),
			Erosion:         all,
			Depth:           Interval(-0.14, 0.20),
			Weirdness:       all,
		}, BiomeID: b.Plains},
	}
}

// Stats reports compiled program and R-Tree statistics.
func (g *ChunkGenerator) Stats() (ops2D, ops3D, regs, rtreeNodes int) {
	return g.prog.NumOps2D(), g.prog.NumOps3D(), g.prog.NumRegs(), g.rtree.NodeCount()
}

// ---------------------------------------------------------------------------
// Shared compute stages
// ---------------------------------------------------------------------------

// computeGrid evaluates the final density on the 5x5 x (H/8+1) corner lattice.
// Exactly 25 EvalColumn calls per chunk.
func (g *ChunkGenerator) computeGrid(p geom.ChunkPos, sc *chunkScratch) {
	stride := g.stride
	ys := sc.ys
	minY := float64(g.cfg.MinY)
	for i := range ys {
		ys[i] = minY + float64(i)*8.0
	}

	baseX := float64(p.X) * 16.0
	baseZ := float64(p.Z) * 16.0

	grid := sc.grid
	for cz := 0; cz < 5; cz++ {
		z := baseZ + float64(cz)*4.0
		rowBase := cz * 5 * stride
		for cx := 0; cx < 5; cx++ {
			x := baseX + float64(cx)*4.0
			out := grid[rowBase+cx*stride : rowBase+cx*stride+stride]
			sc.dens.EvalColumn(g.prog, x, z, ys, out)
		}
	}
}

// computeBiomes evaluates the 4x4 quart biome grid once per chunk using the
// 2D climate noises and the R-Tree with spatial hint reuse.
//
// Every Sample call is a single-point (y = 0 for the climate fields, y = 64
// for the surface field) evaluation: no column buffers, no closures, no
// interface dispatch, so the whole stage is allocation free and deterministic.
func (g *ChunkGenerator) computeBiomes(p geom.ChunkPos, sc *chunkScratch) {
	baseX := float64(p.X) * 16.0
	baseZ := float64(p.Z) * 16.0

	hint := int32(-1)
	for bz := 0; bz < 4; bz++ {
		z := baseZ + float64(bz)*4.0 + 2.0
		for bx := 0; bx < 4; bx++ {
			x := baseX + float64(bx)*4.0 + 2.0

			// Sample at exact density-graph xzScale/yScale so biomes align with terrain relief.
			t := g.temp.Sample(x*0.25, 0, z*0.25)
			h := g.hum.Sample(x*0.25, 0, z*0.25)
			c := g.cont.Sample(x*0.28, 0, z*0.28)
			e := g.ero.Sample(x*0.35, 0, z*0.35)
			w := g.wei.Sample(x*0.40, 0, z*0.40)
			s := g.surface.Sample(x*0.55, 64.0*2.0, z*0.55)

			depth := c*0.85 + s*0.15
			if depth > 1.0 {
				depth = 1.0
			} else if depth < -1.0 {
				depth = -1.0
			}

			tgt := NewClimateTarget(t, h, c, e, depth, w)

			id, nh := g.rtree.SearchWithHint(tgt, hint)
			hint = nh
			sc.biomeGrid[bz*4+bx] = id
		}
	}

	for by := 0; by < 4; by++ {
		row := by << 4
		for bz := 0; bz < 4; bz++ {
			src := bz * 4
			dst := row | (bz << 2)
			for bx := 0; bx < 4; bx++ {
				sc.secBiomes[dst|bx] = sc.biomeGrid[src+bx]
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Whole-section pure-air test
// ---------------------------------------------------------------------------

// isPureAirSection reports whether every 4x8x4 sub-cell of the section is
// guaranteed to take the pure-air fast path in fillSection.
//
// It is true exactly when the section sits entirely above sea level and above
// the bedrock transition rows (yBase > sea && yBase > minY+4, which also
// covers the upper 8-block sub-cell) and all 75 lattice corners touching the
// section — the 5x5 column lattice across the three Y layers
// cy = baseCell..baseCell+2 — are <= 0. Since every trilinear sample inside
// the section is then a convex combination of non-positive corners, the
// generic path would resolve d <= 0 for all 4096 blocks and write Air while
// zeroing both depth maps, which is exactly what the caller reproduces with
// clear() on the depth arrays.
func isPureAirSection(sc *chunkScratch, secIdx int32) bool {
	stride := len(sc.grid) / 25
	yBase := sc.minY + (secIdx-1)*16
	if yBase <= sc.sea || yBase <= sc.minY+4 {
		return false
	}

	grid := sc.grid
	baseCell := int(secIdx-1) * 2

	for lz := 0; lz < 5; lz++ {
		rowBase := lz * 5 * stride
		for lx := 0; lx < 5; lx++ {
			base := rowBase + lx*stride + baseCell
			if !(grid[base] <= 0) || !(grid[base+1] <= 0) || !(grid[base+2] <= 0) {
				return false
			}
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Section fill (true 3D trilinear resampling + surface pipeline)
// ---------------------------------------------------------------------------

// fillSection fills one 16x16x16 section into dst (len == world.Volume) using
// 4x8x4 trilinear density interpolation. Sections must be visited top-down so
// stoneDepth / waterDepth track the surface continuously.
func (g *ChunkGenerator) fillSection(p geom.ChunkPos, sc *chunkScratch, secIdx int32, dst []uint16) {
	cfg := &g.cfg
	blocks := &cfg.Blocks
	biomes := &cfg.Biomes

	minY := cfg.MinY
	sea := cfg.SeaLevel
	stride := g.stride
	baseCell := int(secIdx-1) * 2
	yBase := minY + (secIdx-1)*16
	bedrockLimit := minY + 4

	grid := sc.grid
	stoneDepth := sc.stoneDepth[:]
	waterDepth := sc.waterDepth[:]
	seenSurface := sc.seenSurface[:]
	biomeGrid := sc.biomeGrid[:]

	baseWX := p.X << 4
	baseWZ := p.Z << 4
	_ = dst[world.Volume-1]

	// Iterate the two 8-block vertical sub-cells top-down so stoneDepth tracks continuously.
	for subY := 1; subY >= 0; subY-- {
		cy := baseCell + subY
		subYBase := subY << 3
		for cz := 0; cz < 4; cz++ {
			z0Base := cz * 5 * stride
			z1Base := (cz + 1) * 5 * stride
			lzBase := cz << 2
			for cx := 0; cx < 4; cx++ {
				r00 := z0Base + cx*stride + cy
				r10 := z0Base + (cx+1)*stride + cy
				r01 := z1Base + cx*stride + cy
				r11 := z1Base + (cx+1)*stride + cy

				c000 := grid[r00]
				c100 := grid[r10]
				c010 := grid[r01]
				c110 := grid[r11]
				c001 := grid[r00+1]
				c101 := grid[r10+1]
				c011 := grid[r01+1]
				c111 := grid[r11+1]

				lxBase := cx << 2
				bio := biomeGrid[cz*4+cx]
				ySub := yBase + int32(subYBase)

				// Fast path A: all 8 corners <= 0 and the whole sub-cell is above
				// sea level & the bedrock rows -> pure air, no interpolation.
				if ySub > sea && ySub > bedrockLimit &&
					c000 <= 0 && c100 <= 0 && c010 <= 0 && c110 <= 0 &&
					c001 <= 0 && c101 <= 0 && c011 <= 0 && c111 <= 0 {
					for dy := 7; dy >= 0; dy-- {
						rowOff := (subYBase + dy) << 8
						for oz := 0; oz < 4; oz++ {
							zOff := rowOff | ((lzBase + oz) << 4) | lxBase
							dst[zOff] = blocks.Air
							dst[zOff+1] = blocks.Air
							dst[zOff+2] = blocks.Air
							dst[zOff+3] = blocks.Air
						}
					}
					for oz := 0; oz < 4; oz++ {
						cOff := ((lzBase + oz) << 4) | lxBase
						stoneDepth[cOff], stoneDepth[cOff+1], stoneDepth[cOff+2], stoneDepth[cOff+3] = 0, 0, 0, 0
						waterDepth[cOff], waterDepth[cOff+1], waterDepth[cOff+2], waterDepth[cOff+3] = 0, 0, 0, 0
					}
					continue
				}

				// Fast path B: all 8 corners <= 0 below sea level (above bedrock):
				// - all 16 columns sky-open (!seenSurface) -> pure Ocean Water
				// - all 16 columns already underground (seenSurface) -> pure Cave Air
				if ySub+7 <= sea && ySub > bedrockLimit &&
					c000 <= 0 && c100 <= 0 && c010 <= 0 && c110 <= 0 &&
					c001 <= 0 && c101 <= 0 && c011 <= 0 && c111 <= 0 {
					allOpen, allUnder := true, true
					for oz := 0; oz < 4; oz++ {
						cOff := ((lzBase + oz) << 4) | lxBase
						for ox := 0; ox < 4; ox++ {
							if seenSurface[cOff+ox] {
								allOpen = false
							} else {
								allUnder = false
							}
						}
					}
					if allOpen || allUnder {
						fill := blocks.Air
						if allOpen {
							fill = blocks.Water
						}
						for dy := 0; dy < 8; dy++ {
							rowOff := (subYBase + dy) << 8
							for oz := 0; oz < 4; oz++ {
								zOff := rowOff | ((lzBase + oz) << 4) | lxBase
								dst[zOff] = fill
								dst[zOff+1] = fill
								dst[zOff+2] = fill
								dst[zOff+3] = fill
							}
						}
						for oz := 0; oz < 4; oz++ {
							cOff := ((lzBase + oz) << 4) | lxBase
							stoneDepth[cOff], stoneDepth[cOff+1], stoneDepth[cOff+2], stoneDepth[cOff+3] = 0, 0, 0, 0
							if allOpen {
								waterDepth[cOff] += 8
								waterDepth[cOff+1] += 8
								waterDepth[cOff+2] += 8
								waterDepth[cOff+3] += 8
							} else {
								waterDepth[cOff], waterDepth[cOff+1], waterDepth[cOff+2], waterDepth[cOff+3] = 0, 0, 0, 0
							}
						}
						continue
					}
				}

				// Fast path C: all 8 corners > 0 (every interpolated sample is
				// therefore > 0), the sub-cell lies wholly inside one uniform
				// lithology band (y < 0 deepslate / y >= 8 stone, never touching
				// the bedrock rows or the y in [0,8) transition), and all 16
				// columns are already >= 4 blocks below the surface so every
				// block resolves to sd >= 5 -> no surface pipeline, no hashing.
				if ySub > bedrockLimit &&
					c000 > 0 && c100 > 0 && c010 > 0 && c110 > 0 &&
					c001 > 0 && c101 > 0 && c011 > 0 && c111 > 0 &&
					(ySub+7 < 0 || ySub >= 8) {
					deep := true
					for oz := 0; oz < 4; oz++ {
						cOff := ((lzBase + oz) << 4) | lxBase
						if stoneDepth[cOff] < 4 || stoneDepth[cOff+1] < 4 ||
							stoneDepth[cOff+2] < 4 || stoneDepth[cOff+3] < 4 {
							deep = false
							break
						}
					}
					if deep {
						fill := blocks.Deepslate
						if ySub >= 8 {
							fill = blocks.Stone
						}
						for dy := 0; dy < 8; dy++ {
							rowOff := (subYBase + dy) << 8
							for oz := 0; oz < 4; oz++ {
								zOff := rowOff | ((lzBase + oz) << 4) | lxBase
								dst[zOff] = fill
								dst[zOff+1] = fill
								dst[zOff+2] = fill
								dst[zOff+3] = fill
							}
						}
						for oz := 0; oz < 4; oz++ {
							cOff := ((lzBase + oz) << 4) | lxBase
							stoneDepth[cOff] += 8
							stoneDepth[cOff+1] += 8
							stoneDepth[cOff+2] += 8
							stoneDepth[cOff+3] += 8
						}
						continue
					}
				}

				for dy := 7; dy >= 0; dy-- {
					ly := subYBase + dy
					worldY := yBase + int32(ly)
					rowOff := ly << 8
					fy := float64(dy) * 0.125

					// Linearly interpolate the 4 vertical edges to this Y slice.
					e00 := c000 + (c001-c000)*fy
					e10 := c100 + (c101-c100)*fy
					e01 := c010 + (c011-c010)*fy
					e11 := c110 + (c111-c110)*fy

					d0Step := (e01 - e00) * 0.25
					d1Step := (e11 - e10) * 0.25
					v0 := e00
					v1 := e10

					for oz := 0; oz < 4; oz++ {
						lz := lzBase + oz
						worldZ := baseWZ + int32(lz)
						zCol := lz << 4
						xStep := (v1 - v0) * 0.25
						d := v0

						for ox := 0; ox < 4; ox++ {
							lx := lxBase + ox
							colIdx := zCol | lx
							idx := rowOff | colIdx

							if worldY == minY {
								dst[idx] = blocks.Bedrock
								stoneDepth[colIdx]++
								d += xStep
								continue
							}
							if worldY <= minY+4 {
								if g.shield.BedrockHash(baseWX+int32(lx), worldY, worldZ)&3 == 0 {
									dst[idx] = blocks.Bedrock
									stoneDepth[colIdx]++
									d += xStep
									continue
								}
							}

							if d <= 0 {
								stoneDepth[colIdx] = 0
								if !seenSurface[colIdx] && worldY <= sea {
									dst[idx] = blocks.Water
									waterDepth[colIdx]++
								} else {
									dst[idx] = blocks.Air
									waterDepth[colIdx] = 0
								}
								d += xStep
								continue
							}

							firstSolid := !seenSurface[colIdx]
							seenSurface[colIdx] = true
							if !firstSolid && stoneDepth[colIdx] == 0 {
								// Re-entering solid rock beneath an underground cave ceiling:
								// skip surface grass/dirt and place stone/deepslate directly.
								stoneDepth[colIdx] = 5
							} else {
								stoneDepth[colIdx]++
							}
							sd := stoneDepth[colIdx]
							wd := waterDepth[colIdx]
							waterDepth[colIdx] = 0

							switch {
							case sd == 1:
								if wd > 2 {
									dst[idx] = blocks.Gravel
								} else {
									dst[idx] = surfaceBlock(bio, worldY, blocks, biomes)
								}
							case sd <= 4:
								dst[idx] = subSurfaceBlock(bio, blocks, biomes)
							case worldY < 0:
								dst[idx] = blocks.Deepslate
							case worldY < 8 && g.shield.BedrockHash(baseWX+int32(lx), worldY, worldZ)&7 < uint64(8-worldY):
								dst[idx] = blocks.Deepslate
							default:
								dst[idx] = blocks.Stone
							}
							d += xStep
						}
						v0 += d0Step
						v1 += d1Step
					}
				}
			}
		}
	}
}

func surfaceBlock(bio uint16, worldY int32, b *ChunkBlocks, bm *OverworldBiomes) uint16 {
	switch bio {
	case bm.Desert:
		return b.Sand
	case bm.Badlands:
		return b.Terracotta
	case bm.SnowyPlains:
		return b.SnowBlock
	case bm.Ocean, bm.DeepOcean, bm.River:
		return b.Sand
	case bm.Mountains:
		if worldY >= 96 {
			return b.Stone
		}
		return b.GrassBlock
	default:
		return b.GrassBlock
	}
}

func subSurfaceBlock(bio uint16, b *ChunkBlocks, bm *OverworldBiomes) uint16 {
	switch bio {
	case bm.Desert:
		return b.Sandstone
	case bm.Badlands:
		return b.Terracotta
	case bm.Ocean, bm.DeepOcean, bm.River:
		return b.Sand
	default:
		return b.Dirt
	}
}

// ---------------------------------------------------------------------------
// Public entry points
// ---------------------------------------------------------------------------

// Generate runs the full terrain + biome + surface pipeline into a fresh
// world.Column owned by d. Safe for concurrent use.
func (g *ChunkGenerator) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if d == nil {
		return nil, nil, fmt.Errorf("worldgen: nil dimension")
	}
	if d.MinY != g.cfg.MinY || d.Height() != g.cfg.Height {
		return nil, nil, fmt.Errorf("worldgen: dimension y[%d,%d) does not match generator y[%d,%d)",
			d.MinY, d.MinY+d.Height(), g.cfg.MinY, g.cfg.MinY+g.cfg.Height)
	}

	sc := g.pool.Get().(*chunkScratch)

	col := d.NewColumn(p)
	if col == nil {
		g.pool.Put(sc)
		return nil, nil, fmt.Errorf("worldgen: nil column for chunk %d,%d", p.X, p.Z)
	}

	sc.reset()
	g.computeGrid(p, sc)
	g.computeBiomes(p, sc)

	// world.Dimension.NewColumn pre-initialises every section to the uniform
	// state 0, so when Air == 0 a provably pure-air section needs neither the
	// 4096-entry fill nor the palette-scanning col.Fill: only the depth maps
	// have to be reset (which the per-sub-cell air fast path would do anyway).
	airIsZero := g.cfg.Blocks.Air == 0

	sections := d.Sections
	for secIdx := sections; secIdx >= 1; secIdx-- {
		if airIsZero && isPureAirSection(sc, secIdx) {
			clear(sc.stoneDepth[:])
			clear(sc.waterDepth[:])
		} else {
			g.fillSection(p, sc, secIdx, sc.cells[:])

			if err := col.Fill(int(secIdx), &sc.cells); err != nil {
				col.Release()
				g.pool.Put(sc)
				return nil, nil, err
			}
		}

		if err := fillColumnBiomes(col, int(secIdx), sc.secBiomes[:64], &sc.secBiomes4096); err != nil {
			col.Release()
			g.pool.Put(sc)
			return nil, nil, err
		}
	}

	col.BuildHeights()
	g.pool.Put(sc)
	return col, nil, nil
}

// GenerateIntoBuffers is the pure computational fast path: it writes every
// block state and biome ID into caller-provided slices with zero heap
// allocations. blocks is section-major (sections*4096, YZX within a section),
// biomes is sections*64 with index (by<<4)|(bz<<2)|bx.
func (g *ChunkGenerator) GenerateIntoBuffers(p geom.ChunkPos, blocks []uint16, biomes []uint16) {
	sections := int(g.cfg.Height / 16)
	if sections <= 0 {
		return
	}
	if len(blocks) < sections*world.Volume || len(biomes) < sections*64 {
		return
	}

	sc := g.pool.Get().(*chunkScratch)

	sc.reset()
	g.computeGrid(p, sc)
	g.computeBiomes(p, sc)

	airID := g.cfg.Blocks.Air

	for secIdx := int32(sections); secIdx >= 1; secIdx-- {
		off := int(secIdx-1) * world.Volume
		dst := blocks[off : off+world.Volume]

		if isPureAirSection(sc, secIdx) {
			if airID == 0 {
				clear(dst) // SIMD memclr
			} else {
				for i := range dst {
					dst[i] = airID
				}
			}
			clear(sc.stoneDepth[:])
			clear(sc.waterDepth[:])
		} else {
			g.fillSection(p, sc, secIdx, dst)
		}

		boff := int(secIdx-1) * 64
		copy(biomes[boff:boff+64], sc.secBiomes[:64])
	}

	g.pool.Put(sc)
}

// BiomeAt returns the Overworld biome ID at block coordinates (x, z) using the
// 6D climate R-Tree. Safe for concurrent use and allocation free.
func (g *ChunkGenerator) BiomeAt(x, z int32) uint16 {
	id, _ := g.BiomeAtWithHint(x, z, -1)
	return id
}

// BiomeAtWithHint returns the Overworld biome ID at (x, z) reusing the prior
// R-Tree leaf hint for spatial coherence (ideal for spiral /locate biome).
func (g *ChunkGenerator) BiomeAtWithHint(x, z int32, hint int32) (uint16, int32) {
	fx, fz := float64(x), float64(z)
	t := g.temp.Sample(fx*0.25, 0, fz*0.25)
	h := g.hum.Sample(fx*0.25, 0, fz*0.25)
	c := g.cont.Sample(fx*0.28, 0, fz*0.28)
	e := g.ero.Sample(fx*0.35, 0, fz*0.35)
	w := g.wei.Sample(fx*0.40, 0, fz*0.40)
	s := g.surface.Sample(fx*0.55, 64.0*2.0, fz*0.55)
	depth := c*0.85 + s*0.15
	if depth > 1.0 {
		depth = 1.0
	} else if depth < -1.0 {
		depth = -1.0
	}
	return g.rtree.SearchWithHint(NewClimateTarget(t, h, c, e, depth, w), hint)
}
