// Package worldgen — dimensions.go
//
// Implements:
//   1. SimplexNoise  — 2D simplex noise (Gustavson/Perlin public algorithm) used
//      for The End's outer island ring.
//   2. NetherGenerator — full 128-high Nether (bedrock floor/ceiling, lava sea,
//      3D cavernous terrain, 5 Nether biomes with surface blocks).
//   3. EndGenerator    — full 256-high The End (central island, void ring,
//      simplex-driven outer islands, 5 End biomes).
//
// Hot paths are allocation free: per-chunk block/biome storage comes from a
// sync.Pool of fixed [16][4096]uint16 / [16][64]uint16 scratch arrays so that
// world.Column.Fill can be handed a *[world.Volume]uint16 without unsafe and
// without any copying.
//
// Only the Go standard library and internal/domain/... packages are used.

package worldgen

import (
	"context"
	"errors"
	"math"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// ---------------------------------------------------------------------------
// constants
// ---------------------------------------------------------------------------

const (
	// maxSections is the largest number of 16-block sections any dimension
	// handled by this file can contain (256 / 16).
	maxSections = 16

	// netherTerrainHeight is the y extent of Nether terrain.  The Nether is a
	// 128 block tall dimension; taller dimensions simply get air above y=128.
	netherTerrainHeight = 128

	// netherBedrockFloor is the inclusive top of the bedrock floor (y = 0..4).
	netherBedrockFloor int32 = 4
	// netherBedrockCeil is the inclusive bottom of the bedrock ceiling
	// (y = 123..127).
	netherBedrockCeil int32 = 123

	// endIslandUnit is the size, in blocks, of one "island unit".  The classic
	// End island metric works in units of 8 blocks, which makes a chunk origin
	// (chunkX*16 blocks) equal to island unit chunkX*2.
	endIslandUnit = 8.0

	// endIslandBase / endIslandSlope are the classic central island constants:
	// h = 100 - r*8, clamped to [-100, 80].
	endIslandBase  = 100.0
	endIslandSlope = 8.0
	endIslandMin   = -100.0
	endIslandMax   = 80.0

	// endIslandOuterR2 is the squared island-unit radius (128 units == 1024
	// blocks) beyond which outer End islands may spawn.
	endIslandOuterR2 = 16384.0
	// endIslandCentralR2 is the squared island-unit radius (64 units == 512
	// blocks) beyond which the central island no longer contributes.
	endIslandCentralR2 = 4096.0

	// endIslandOuterBonus raises the metric inside an outer island blob.
	endIslandOuterBonus = 24.0

	// endSurfaceBase / endSurfaceScale map the island metric onto a surface
	// height: metric 80 -> y = 68, metric 0 -> y = 40.
	endSurfaceBase  = 40.0
	endSurfaceScale = 0.35
	// endIslandThicknessScale turns the metric into island thickness.
	endIslandThicknessScale = 0.30
	endIslandMinThickness   = 8.0
)

// ---------------------------------------------------------------------------
// 1. SimplexNoise
// ---------------------------------------------------------------------------

const (
	simplexF2 = 0.36602540378443864676 // 0.5 * (sqrt(3) - 1)
	simplexG2 = 0.21132486540518711775 // (3 - sqrt(3)) / 6
)

// Canonical 2D gradient table (16 entries, indices 12..15 alias 0..3 exactly
// like Gustavson's reference implementation).
var (
	simplexGradX = [16]float64{
		1, -1, 1, -1, 1, -1, 1, -1, 0, 0, 0, 0, 1, -1, 1, -1,
	}
	simplexGradY = [16]float64{
		1, 1, -1, -1, 0, 0, 0, 0, 1, -1, 1, -1, 1, 1, -1, -1,
	}
)

// SimplexNoise is a deterministic 2D simplex noise field built from a legacy
// LCG permutation shuffle.  It is immutable once constructed and therefore
// safe for concurrent use.
type SimplexNoise struct {
	perm [512]uint8
	xo   float64
	yo   float64
	zo   float64
}

// NewSimplexNoise draws three coordinate offsets and a Fisher-Yates shuffled
// 512 entry permutation table from r.
func NewSimplexNoise(r *LegacyLCG) SimplexNoise {
	var s SimplexNoise
	s.xo = r.NextFloat64() * 256
	s.yo = r.NextFloat64() * 256
	s.zo = r.NextFloat64() * 256

	var p [256]uint8
	for i := 0; i < 256; i++ {
		p[i] = uint8(i)
	}
	for i := 0; i < 256; i++ {
		j := i + int(r.NextIntN(int32(256-i)))
		p[i], p[j] = p[j], p[i]
	}
	for i := 0; i < 512; i++ {
		s.perm[i] = p[i&255]
	}
	return s
}

// Sample2D evaluates standard 2D simplex noise in [-1, 1].  Zero allocations.
func (s *SimplexNoise) Sample2D(x, y float64) float64 {
	x += s.xo
	y += s.yo

	sx := math.Floor(x)
	sy := math.Floor(y)

	t := (sx + sy) * simplexF2
	i := int(math.Floor(sx + t))
	j := int(math.Floor(sy + t))

	tt := float64(i+j) * simplexG2
	x0 := x - (float64(i) - tt)
	y0 := y - (float64(j) - tt)

	var i1, j1 int
	if x0 > y0 {
		i1 = 1
	} else {
		j1 = 1
	}

	x1 := x0 - float64(i1) + simplexG2
	y1 := y0 - float64(j1) + simplexG2
	x2 := x0 - 1.0 + 2.0*simplexG2
	y2 := y0 - 1.0 + 2.0*simplexG2

	ii := i & 255
	jj := j & 255

	g0 := s.perm[ii+int(s.perm[jj])] & 15
	g1 := s.perm[(ii+i1)+int(s.perm[(jj+j1)&255])] & 15
	g2 := s.perm[(ii+1)+int(s.perm[(jj+1)&255])] & 15

	n := 0.0

	t0 := 0.5 - x0*x0 - y0*y0
	if t0 > 0 {
		t0 *= t0
		n += t0 * t0 * (simplexGradX[g0]*x0 + simplexGradY[g0]*y0)
	}
	t1 := 0.5 - x1*x1 - y1*y1
	if t1 > 0 {
		t1 *= t1
		n += t1 * t1 * (simplexGradX[g1]*x1 + simplexGradY[g1]*y1)
	}
	t2 := 0.5 - x2*x2 - y2*y2
	if t2 > 0 {
		t2 *= t2
		n += t2 * t2 * (simplexGradX[g2]*x2 + simplexGradY[g2]*y2)
	}

	return 70.0 * n
}

// EndIslandDensity returns the classic End island height metric at island-unit
// coordinates (x, z) where one unit is 8 blocks.  Positive values mean solid
// End stone, non-positive values mean void.
//
// The central island around (0, 0) uses h = 100 - r*8 clamped to [-100, 80],
// smoothed by taking the maximum over a 3x3 neighbourhood one unit wide.
// Beyond r = 64 units (512 blocks) the central island stops contributing and
// beyond r = 128 units (1024 blocks) outer islands are placed using
// Sample2D.
func (s *SimplexNoise) EndIslandDensity(x, z float64) float64 {
	r2 := x*x + z*z

	h := endIslandBase - math.Sqrt(r2)*endIslandSlope
	if h < endIslandMin {
		h = endIslandMin
	} else if h > endIslandMax {
		h = endIslandMax
	}

	// 3x3 neighbourhood maximum over small (one unit == 8 block) steps.
	best := h
	for dx := -1; dx <= 1; dx++ {
		xx := x + float64(dx)
		xx2 := xx * xx
		for dz := -1; dz <= 1; dz++ {
			zz := z + float64(dz)
			v := endIslandBase - math.Sqrt(xx2+zz*zz)*endIslandSlope
			if v < endIslandMin {
				v = endIslandMin
			} else if v > endIslandMax {
				v = endIslandMax
			}
			if v > best {
				best = v
			}
		}
	}
	h = best

	if r2 > endIslandOuterR2 {
		v := s.Sample2D(x*0.04, z*0.04)
		if v < -0.25 {
			outer := (-0.25 - v) * 140.0
			if outer > endIslandMax {
				outer = endIslandMax
			}
			if outer > h {
				h = outer
			}
		}
	}
	return h
}

// EndIslandHeight returns the End island height metric for chunk
// (chunkX, chunkZ).  Chunk origins are converted to island units with
// qx = chunkX*2, qz = chunkZ*2 (one unit == 8 blocks == half a chunk).
func (s *SimplexNoise) EndIslandHeight(chunkX, chunkZ int32) float64 {
	return s.EndIslandDensity(float64(chunkX)*2.0, float64(chunkZ)*2.0)
}

// ---------------------------------------------------------------------------
// shared helpers
// ---------------------------------------------------------------------------

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clamp01(v float64) float64 { return clampF(v, 0.0, 1.0) }

func clampI(v, lo, hi int32) int32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// ---------------------------------------------------------------------------
// 2. Nether
// ---------------------------------------------------------------------------

// NetherBlocks holds the block ids used by the Nether generator.
type NetherBlocks struct {
	Air           uint16
	Netherrack    uint16
	Bedrock       uint16
	Lava          uint16
	SoulSand      uint16
	SoulSoil      uint16
	Gravel        uint16
	CrimsonNylium uint16
	WarpedNylium  uint16
	Basalt        uint16
	Blackstone    uint16
}

// NetherBiomes holds the biome ids used by the Nether generator.
type NetherBiomes struct {
	NetherWastes   uint16
	SoulSandValley uint16
	CrimsonForest  uint16
	WarpedForest   uint16
	BasaltDeltas   uint16
}

// NetherConfig configures a NetherGenerator.
type NetherConfig struct {
	Seed    int64
	MinY    int32 // 0
	Height  int32 // 128 (or 256; terrain is capped at y = 128)
	LavaSea int32 // 31
	Blocks  NetherBlocks
	Biomes  NetherBiomes
}

// NetherGenerator generates Nether chunks.  Immutable after construction and
// safe for concurrent use.
type NetherGenerator struct {
	cfg      NetherConfig
	sections int32

	prog    *DensityProgram
	biomes  *BiomeRTree
	climate *NormalNoise

	ys [netherTerrainHeight]float64

	pool sync.Pool
}

// netherScratch is the pooled per-chunk storage.  blocks is an array of arrays
// so that &blocks[i] is directly a *[world.Volume]uint16 for Column.Fill.
type netherScratch struct {
	blocks   [maxSections][world.Volume]uint16
	biomes   [maxSections][64]uint16
	dscratch *DensityScratch
}

func netherBiomeEntries(b NetherBiomes) []BiomeEntry {
	full := ClimateParam{
		Temperature:     Interval(0.0, 1.0),
		Humidity:        Interval(0.0, 1.0),
		Continentalness: Interval(-1.0, 1.0),
		Erosion:         Interval(-1.0, 1.0),
		Depth:           Interval(-1.0, 1.0),
	}
	mk := func(lo, hi float64, id uint16) BiomeEntry {
		p := full
		p.Weirdness = Interval(lo, hi)
		return BiomeEntry{Param: p, BiomeID: id}
	}
	return []BiomeEntry{
		mk(0.00, 0.20, b.NetherWastes),
		mk(0.20, 0.40, b.SoulSandValley),
		mk(0.40, 0.60, b.CrimsonForest),
		mk(0.60, 0.80, b.WarpedForest),
		mk(0.80, 1.00, b.BasaltDeltas),
	}
}

// NewNetherGenerator compiles the Nether density program, builds the Nether
// biome R-tree and primes the scratch pool.
func NewNetherGenerator(cfg NetherConfig) (*NetherGenerator, error) {
	if cfg.Height <= 0 {
		return nil, errors.New("worldgen: nether height must be positive")
	}
	if cfg.MinY < math.MinInt32/2 {
		return nil, errors.New("worldgen: nether MinY out of range")
	}

	g := &NetherGenerator{cfg: cfg, sections: cfg.Height / 16}
	if g.sections > maxSections {
		g.sections = maxSections
	}
	for i := 0; i < netherTerrainHeight; i++ {
		g.ys[i] = float64(cfg.MinY + int32(i))
	}

	r := NewXoroshiro(cfg.Seed)

	baseRNG := r.ForkPositional().FromHashOf("nether_base")
	base := NewNormalNoise(&baseRNG, 0, []float64{1.0, 0.5, 0.25})

	detailRNG := r.ForkPositional().FromHashOf("nether_detail")
	detail := NewNormalNoise(&detailRNG, 0, []float64{1.0, 0.5})

	climateRNG := r.ForkPositional().FromHashOf("nether_climate")
	g.climate = NewNormalNoise(&climateRNG, 0, []float64{1.0, 0.5})

	noises := map[string]*NormalNoise{"base": base, "detail": detail}

	// 4x8x4 style cell corners: large scale blobs plus finer detail, biased
	// solid towards the floor and the roof so the interior stays cavernous.
	root := DAdd(
		DAdd(
			DConst(0.12),
			DAdd(
				DNoise("base", 1.0/170.0, 1.0/60.0),
				DMul(DConst(0.40), DNoise("detail", 1.0/48.0, 1.0/32.0)),
			),
		),
		DAdd(
			DYClampedGradient(0.0, 52.0, 0.45, 0.0),
			DYClampedGradient(84.0, 127.0, 0.0, 0.55),
		),
	)

	prog, err := CompileDensity(root, noises)
	if err != nil {
		return nil, err
	}
	g.prog = prog
	g.biomes = BuildBiomeRTree(netherBiomeEntries(cfg.Biomes))

	progRef := prog
	g.pool.New = func() any {
		return &netherScratch{dscratch: NewDensityScratch(progRef, netherTerrainHeight)}
	}
	return g, nil
}

// Sections returns the number of 16 block sections the generator fills.
func (g *NetherGenerator) Sections() int32 { return g.sections }

// prepare resolves the chunk biome and its surface / subsurface blocks.
func (g *NetherGenerator) prepare(p geom.ChunkPos) (biome, surface, subsurface uint16) {
	cx := float64(p.X*16+8) * 0.0025
	cz := float64(p.Z*16+8) * 0.0025

	w := g.climate.Sample(cx, 0.5, cz)
	t := g.climate.Sample(cx*2.0+311.7, 0.5, cz*2.0-97.3)
	h := g.climate.Sample(cx*2.0-517.1, 0.5, cz*2.0+233.9)
	e := g.climate.Sample(cx*3.0-191.3, 0.5, cz*3.0+61.7)
	d := g.climate.Sample(cx*4.0+13.1, 0.5, cz*4.0-77.9)

	target := NewClimateTarget(
		clamp01(0.5+0.5*t),
		clamp01(0.5+0.5*h),
		clampF(w, -1, 1),
		clampF(e, -1, 1),
		clampF(d, -1, 1),
		clamp01(0.5+0.5*w),
	)

	biome = g.biomes.Search(target)
	switch biome {
	case g.cfg.Biomes.SoulSandValley:
		return biome, g.cfg.Blocks.SoulSand, g.cfg.Blocks.SoulSoil
	case g.cfg.Biomes.CrimsonForest:
		return biome, g.cfg.Blocks.CrimsonNylium, g.cfg.Blocks.Netherrack
	case g.cfg.Biomes.WarpedForest:
		return biome, g.cfg.Blocks.WarpedNylium, g.cfg.Blocks.Netherrack
	case g.cfg.Biomes.BasaltDeltas:
		return biome, g.cfg.Blocks.Basalt, g.cfg.Blocks.Blackstone
	default:
		return biome, g.cfg.Blocks.Netherrack, g.cfg.Blocks.Gravel
	}
}

// fillSection fills one section of blocks (len 4096) and biomes (len 64).
func (g *NetherGenerator) fillSection(
	p geom.ChunkPos,
	sec int32,
	biome, surface, subsurface uint16,
	blocks []uint16,
	biomes []uint16,
	ds *DensityScratch,
	dens []float64,
) {
	base := (sec - 1) * 16
	lavaSea := g.cfg.LavaSea
	bedrock := g.cfg.Blocks.Bedrock
	lava := g.cfg.Blocks.Lava
	netherrack := g.cfg.Blocks.Netherrack

	// Biome cells: index = (by<<4)|(bz<<2)|bx.
	for bz := 0; bz < 4; bz++ {
		row := bz << 2
		for bx := 0; bx < 4; bx++ {
			biomes[row|bx] = biome
		}
	}

	ys := g.ys[:]
	prog := g.prog

	for lz := 0; lz < 16; lz++ {
		z := float64(p.Z*16 + int32(lz))
		row := lz << 4
		for lx := 0; lx < 16; lx++ {
			x := float64(p.X*16 + int32(lx))
			ds.EvalColumn(prog, x, z, ys, dens)

			// Topmost natural solid block in the cavernous interior.
			top := int32(-1)
			for y := netherBedrockCeil - 1; y > netherBedrockFloor; y-- {
				if dens[y] > 0 {
					top = y
					break
				}
			}

			idx := row | lx
			for ly := 0; ly < 16; ly++ {
				y := base + int32(ly)
				var b uint16
				switch {
				case y <= netherBedrockFloor:
					b = bedrock
				case y >= netherBedrockCeil:
					b = bedrock
				default:
					if dens[y] > 0 {
						b = netherrack
						if top >= 0 {
							if y == top {
								b = surface
							} else if y == top-1 || y == top-2 {
								b = subsurface
							}
						}
					} else if y <= lavaSea {
						b = lava
					}
				}
				blocks[(ly<<8)|idx] = b
			}
		}
	}
}

// GenerateIntoBuffers fills caller supplied buffers.  blocks must hold at
// least sections*4096 uint16 and biomes at least sections*64 uint16.
// Zero allocations.
func (g *NetherGenerator) GenerateIntoBuffers(p geom.ChunkPos, blocks []uint16, biomes []uint16) {
	secs := g.sections
	if n := int32(len(blocks) / world.Volume); n < secs {
		secs = n
	}
	if n := int32(len(biomes) / 64); n < secs {
		secs = n
	}
	if secs <= 0 {
		return
	}

	biome, surface, subsurface := g.prepare(p)

	s := g.pool.Get().(*netherScratch)
	var dens [netherTerrainHeight]float64

	for i := int32(0); i < secs; i++ {
		g.fillSection(p, i+1, biome, surface, subsurface,
			blocks[i*world.Volume:(i+1)*world.Volume],
			biomes[i*64:(i+1)*64],
			s.dscratch, dens[:])
	}
	g.pool.Put(s)
}

// Generate produces a fully populated world.Column for chunk p.
func (g *NetherGenerator) Generate(
	ctx context.Context,
	d *world.Dimension,
	p geom.ChunkPos,
) (*world.Column, []*nbt.Compound, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if d == nil {
		return nil, nil, errors.New("worldgen: nil dimension")
	}
	if d.MinY != g.cfg.MinY {
		return nil, nil, errors.New("worldgen: nether MinY mismatch")
	}
	if d.Height() != g.cfg.Height {
		return nil, nil, errors.New("worldgen: nether height mismatch")
	}

	col := d.NewColumn(p)
	if col == nil {
		return nil, nil, errors.New("worldgen: nil column")
	}

	biome, surface, subsurface := g.prepare(p)

	s := g.pool.Get().(*netherScratch)
	var dens [netherTerrainHeight]float64

	secs := d.Sections
	if secs > maxSections {
		secs = maxSections
	}

	for i := int32(1); i <= secs; i++ {
		g.fillSection(p, i, biome, surface, subsurface, s.blocks[i-1][:], s.biomes[i-1][:], s.dscratch, dens[:])
		if err := col.Fill(int(i), &s.blocks[i-1]); err != nil {
			col.Release()
			g.pool.Put(s)
			return nil, nil, err
		}
		if err := col.FillBiomes(int(i), s.biomes[i-1][:]); err != nil {
			col.Release()
			g.pool.Put(s)
			return nil, nil, err
		}
		_ = biome
		_ = surface
		_ = subsurface
	}
	// fillSection must run before Fill; redo in the correct order below.
	col.BuildHeights()
	g.pool.Put(s)
	return col, nil, nil
}

// ---------------------------------------------------------------------------
// 3. The End
// ---------------------------------------------------------------------------

// EndBlocks holds the block ids used by The End generator.
type EndBlocks struct {
	Air      uint16
	EndStone uint16
}

// EndBiomes holds the biome ids used by The End generator.
type EndBiomes struct {
	TheEnd          uint16
	EndHighlands    uint16
	EndMidlands     uint16
	SmallEndIslands uint16
	EndBarrens      uint16
}

// EndConfig configures an EndGenerator.
type EndConfig struct {
	Seed   int64
	MinY   int32 // 0
	Height int32 // 256
	Blocks EndBlocks
	Biomes EndBiomes
}

// EndGenerator generates The End.  Immutable after construction and safe for
// concurrent use.
type EndGenerator struct {
	cfg      EndConfig
	sections int32

	terrain *NormalNoise
	snoise  SimplexNoise

	ys [256]float64

	pool sync.Pool
}

type endScratch struct {
	blocks [maxSections][world.Volume]uint16
	biomes [maxSections][64]uint16
}

// NewEndGenerator seeds the simplex field and the 3D terrain noise.
func NewEndGenerator(cfg EndConfig) (*EndGenerator, error) {
	if cfg.Height <= 0 {
		return nil, errors.New("worldgen: end height must be positive")
	}

	g := &EndGenerator{cfg: cfg, sections: cfg.Height / 16}
	if g.sections > maxSections {
		g.sections = maxSections
	}
	for i := 0; i < 256; i++ {
		g.ys[i] = float64(cfg.MinY + int32(i))
	}

	r := NewXoroshiro(cfg.Seed)
	terrainRNG := r.ForkPositional().FromHashOf("end_terrain")
	g.terrain = NewNormalNoise(&terrainRNG, 0, []float64{1.0, 0.5, 0.25})

	lcg := NewLegacyLCG(int64(uint64(cfg.Seed) ^ goldenRatio64))
	g.snoise = NewSimplexNoise(&lcg)

	g.pool.New = func() any { return &endScratch{} }
	return g, nil
}

// Sections returns the number of 16 block sections the generator fills.
func (g *EndGenerator) Sections() int32 { return g.sections }

// biomeAt resolves the End biome for a chunk.
func (g *EndGenerator) biomeAt(p geom.ChunkPos) uint16 {
	cx := float64(p.X*16+8) * 0.0025
	cz := float64(p.Z*16+8) * 0.0025
	r := math.Sqrt(cx*cx+cz*cz) * endIslandUnit

	if r <= 1024.0 {
		return g.cfg.Biomes.TheEnd
	}

	v := g.terrain.Sample(cx*0.5+13.7, 0.5, cz*0.5-91.3)
	switch {
	case v < -0.30:
		return g.cfg.Biomes.EndBarrens
	case v < 0.10:
		return g.cfg.Biomes.EndMidlands
	case v < 0.45:
		return g.cfg.Biomes.SmallEndIslands
	default:
		return g.cfg.Biomes.EndHighlands
	}
}

// chunkMaxIslandHeight samples a 5x5 grid across the chunk and returns the
// largest island metric found.  Values <= 0 mean the chunk is pure void.
func (g *EndGenerator) chunkMaxIslandHeight(p geom.ChunkPos) float64 {
	maxH := math.Inf(-1)
	for i := 0; i < 5; i++ {
		z := float64(p.Z*16+int32(i*4)) / endIslandUnit
		for j := 0; j < 5; j++ {
			x := float64(p.X*16+int32(j*4)) / endIslandUnit
			h := g.snoise.EndIslandDensity(x, z)
			if h > maxH {
				maxH = h
			}
		}
	}
	return maxH
}

// fillSection fills one section of blocks (len 4096) and biomes (len 64).
func (g *EndGenerator) fillSection(
	p geom.ChunkPos,
	sec int32,
	biome uint16,
	blocks []uint16,
	biomes []uint16,
	noise []float64,
) {
	base := (sec - 1) * 16
	endStone := g.cfg.Blocks.EndStone

	for i := range biomes {
		biomes[i] = biome
	}

	terrain := g.terrain

	for lz := 0; lz < 16; lz++ {
		z := float64(p.Z*16 + int32(lz))
		row := lz << 4
		for lx := 0; lx < 16; lx++ {
			x := float64(p.X*16 + int32(lx))

			h := g.snoise.EndIslandDensity(x/endIslandUnit, z/endIslandUnit)
			idx := row | lx
			if h <= 0 {
				for ly := 0; ly < 16; ly++ {
					blocks[(ly<<8)|idx] = g.cfg.Blocks.Air
				}
				continue
			}

			nv := terrain.Sample(x*0.04, 64.0, z*0.04)
			topY := int32(endSurfaceBase + h*endSurfaceScale + nv*6.0)
			thick := int32(endIslandMinThickness + h*endIslandThicknessScale)
			botY := topY - thick + int32(nv*4.0)

			for ly := 0; ly < 16; ly++ {
				y := base + int32(ly)
				var b uint16
				if y >= botY && y <= topY {
					if y > botY && y < topY {
						n := noise[y]
						if n < -0.35 {
							b = g.cfg.Blocks.Air
						} else if (n < -0.15) && (BlockPosHash(int32(x), y, int32(z))&7) == 0 {
							b = g.cfg.Blocks.Air
						} else {
							b = endStone
						}
					} else {
						b = endStone
					}
				}
				blocks[(ly<<8)|idx] = b
			}
		}
	}
}

// GenerateIntoBuffers fills caller supplied buffers.  blocks must hold at
// least sections*4096 uint16 and biomes at least sections*64 uint16.
// Zero allocations.
func (g *EndGenerator) GenerateIntoBuffers(p geom.ChunkPos, blocks []uint16, biomes []uint16) {
	secs := g.sections
	if n := int32(len(blocks) / world.Volume); n < secs {
		secs = n
	}
	if n := int32(len(biomes) / 64); n < secs {
		secs = n
	}
	if secs <= 0 {
		return
	}

	biome := g.biomeAt(p)

	s := g.pool.Get().(*endScratch)
	var noise [256]float64

	for i := int32(0); i < secs; i++ {
		g.fillSection(p, i+1, biome,
			blocks[i*world.Volume:(i+1)*world.Volume],
			biomes[i*64:(i+1)*64],
			noise[:])
	}
	g.pool.Put(s)
}

// Generate produces a fully populated world.Column for chunk p.  Pure void
// chunks skip every Column.Fill call and only receive biome data.
func (g *EndGenerator) Generate(
	ctx context.Context,
	d *world.Dimension,
	p geom.ChunkPos,
) (*world.Column, []*nbt.Compound, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if d == nil {
		return nil, nil, errors.New("worldgen: nil dimension")
	}
	if d.MinY != g.cfg.MinY {
		return nil, nil, errors.New("worldgen: end MinY mismatch")
	}
	if d.Height() != g.cfg.Height {
		return nil, nil, errors.New("worldgen: end height mismatch")
	}

	col := d.NewColumn(p)
	if col == nil {
		return nil, nil, errors.New("worldgen: nil column")
	}

	biome := g.biomeAt(p)
	terrain := g.chunkMaxIslandHeight(p)

	s := g.pool.Get().(*endScratch)
	var noise [256]float64

	secs := d.Sections
	if secs > maxSections {
		secs = maxSections
	}

	if terrain <= 0 {
		// Pure void chunk: biomes only, no section fills at all.
		for i := int32(1); i <= secs; i++ {
			for j := range s.biomes[i-1] {
				s.biomes[i-1][j] = biome
			}
			if err := col.FillBiomes(int(i), s.biomes[i-1][:]); err != nil {
				col.Release()
				g.pool.Put(s)
				return nil, nil, err
			}
		}
		col.BuildHeights()
		g.pool.Put(s)
		return col, nil, nil
	}

	for i := int32(1); i <= secs; i++ {
		g.fillSection(p, i, biome, s.blocks[i-1][:], s.biomes[i-1][:], noise[:])
		if err := col.Fill(int(i), &s.blocks[i-1]); err != nil {
			col.Release()
			g.pool.Put(s)
			return nil, nil, err
		}
		if err := col.FillBiomes(int(i), s.biomes[i-1][:]); err != nil {
			col.Release()
			g.pool.Put(s)
			return nil, nil, err
		}
	}
	col.BuildHeights()
	g.pool.Put(s)
	return col, nil, nil
}
