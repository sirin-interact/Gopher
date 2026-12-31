// Package worldgen — dimensions.go
//
// Clean-room, zero-allocation multi-dimension generators:
//   - SimplexNoise: 2D Gustavson/Perlin simplex noise for The End's outer islands.
//   - NetherGenerator: 128- or 256-high Nether with 5x5x17 trilinear density,
//     cavern-floor biome surfaces, floor/ceiling bedrock via SeedShield, lava
//     sea, and pure-air roof above MinY+127.
//   - EndGenerator: 256-high The End with central island, void ring, Simplex
//     outer islands beyond r > 1024, hoisted 2D column bounds, and SeedShield.
//
// Both generators support Minecraft 64-entry and 4096-entry (26.4.1) biomes.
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

const (
	maxDimSections      = 16 // up to 256 blocks tall for Nether / End
	netherTerrainHeight = 128
	netherYStride       = netherTerrainHeight/8 + 1 // 17 vertical corners (8-block step)

	endIslandUnit           = 8.0
	endIslandOuterR2        = 128.0 * 128.0 // 128 units == 1024 blocks
	endIslandBase           = 100.0
	endIslandSlope          = 8.0
	endIslandMin            = -100.0
	endIslandMax            = 80.0
	endSurfaceBase          = 56.0
	endSurfaceScale         = 0.35
	endIslandThicknessScale = 0.30
	endIslandMinThickness   = 8.0

	simplexF2 = 0.36602540378443864676 // 0.5 * (sqrt(3) - 1)
	simplexG2 = 0.21132486540518711775 // (3 - sqrt(3)) / 6
)

var (
	simplexGradX = [16]float64{
		1, -1, 1, -1, 1, -1, 1, -1, 0, 0, 0, 0, 1, -1, 1, -1,
	}
	simplexGradY = [16]float64{
		1, 1, -1, -1, 0, 0, 0, 0, 1, -1, 1, -1, 1, 1, -1, -1,
	}
)

// ---------------------------------------------------------------------------
// 1. SimplexNoise (2D)
// ---------------------------------------------------------------------------

// SimplexNoise is a zero-allocation 2D Gustavson/Perlin simplex noise field.
type SimplexNoise struct {
	perm [512]uint8
	xo   float64
	yo   float64
	zo   float64
}

// NewSimplexNoise seeds a 2D simplex field from r using a Fisher-Yates shuffle.
func NewSimplexNoise(r *LegacyLCG) SimplexNoise {
	var s SimplexNoise
	s.xo = r.NextFloat64() * 256.0
	s.yo = r.NextFloat64() * 256.0
	s.zo = r.NextFloat64() * 256.0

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

// Sample2D evaluates standard 2D simplex noise in [-1, 1]. Zero allocations.
func (s *SimplexNoise) Sample2D(x, y float64) float64 {
	x += s.xo
	y += s.yo

	// Skew unfloored input space onto the simplex grid.
	t := (x + y) * simplexF2
	i := int(math.Floor(x + t))
	j := int(math.Floor(y + t))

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

// EndIslandDensity returns the End island height metric at island-unit
// coordinates (x, z) where one unit is 8 blocks. Positive values are solid
// End Stone; non-positive values are void.
func (s *SimplexNoise) EndIslandDensity(x, z float64) float64 {
	r2 := x*x + z*z
	best := endIslandMin

	// Central island (3x3 smoothed cone around origin).
	if r2 <= 400.0 { // central cone vanishes well before r = 20 units (160 blocks)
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
	}

	// Outer End islands beyond r = 1024 blocks (128 units).
	if r2 > endIslandOuterR2 {
		v := s.Sample2D(x*0.04, z*0.04)
		if v < -0.25 {
			outer := (-0.25 - v) * 140.0
			if outer > endIslandMax {
				outer = endIslandMax
			}
			if outer > best {
				best = outer
			}
		}
	}
	return best
}

// EndIslandHeight evaluates EndIslandDensity at chunk coordinates.
func (s *SimplexNoise) EndIslandHeight(chunkX, chunkZ int32) float64 {
	return s.EndIslandDensity(float64(chunkX)*2.0, float64(chunkZ)*2.0)
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// ---------------------------------------------------------------------------
// 2. Nether
// ---------------------------------------------------------------------------

// NetherBlocks holds the block IDs used by the Nether generator.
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

// NetherBiomes holds the biome IDs used by the Nether generator.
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
	Shield  *SeedShield // optional; defaults to NewSeedShield(Seed, SeedShieldConfig{})
	MinY    int32       // 0
	Height  int32       // 128 or 256 (terrain capped at MinY+128; above is Air)
	LavaSea int32       // 31
	Blocks  NetherBlocks
	Biomes  NetherBiomes
}

// NetherGenerator generates Nether chunks using a 5x5x17 trilinear density
// grid (25 EvalColumn calls per chunk). Immutable and concurrency-safe.
type NetherGenerator struct {
	cfg      NetherConfig
	shield   *SeedShield
	sections int32

	prog    *DensityProgram
	biomes  *BiomeRTree
	climate *NormalNoise

	ys   [netherYStride]float64
	pool sync.Pool
}

type netherScratch struct {
	cells         [world.Volume]uint16
	secBiomes     [64]uint16
	secBiomes4096 [world.Volume]uint16
	grid          [25 * netherYStride]float64
	prevAir       [256]bool
	floorDepth    [256]int32
	dscratch      *DensityScratch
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

// NewNetherGenerator builds a Nether chunk generator.
func NewNetherGenerator(cfg NetherConfig) (*NetherGenerator, error) {
	if cfg.Height <= 0 || cfg.Height%16 != 0 || cfg.Height > maxDimSections*16 {
		return nil, errors.New("worldgen: nether height must be in (0, 256] and a multiple of 16")
	}

	shield := cfg.Shield
	if shield == nil {
		shield = NewSeedShield(cfg.Seed, SeedShieldConfig{})
	}
	pos := shield.DerivePositional(DomainNether)

	baseRNG := pos.FromHashOf("nether_base")
	baseNoise := NewNormalNoise(&baseRNG, -6, []float64{1.0, 1.0, 0.75, 0.5})

	cavRNG := pos.FromHashOf("nether_cavern")
	cavNoise := NewNormalNoise(&cavRNG, -5, []float64{1.0, 0.6, 0.3})

	climRNG := pos.FromHashOf("nether_climate")
	climateNoise := NewNormalNoise(&climRNG, -8, []float64{1.0, 1.0, 0.5})

	minYF := float64(cfg.MinY)
	floorGrad := DYClampedGradient(minYF, minYF+48.0, 0.95, 0.0)
	ceilGrad := DYClampedGradient(minYF+84.0, minYF+127.0, 0.0, 0.95)
	cavernBias := DConst(-0.18)

	baseTerm := DMul(DNoise("nether_base", 0.04, 0.08), DConst(0.75))
	cavTerm := DMul(DNoise("nether_cavern", 0.06, 0.12), DConst(0.45))

	root := DAdd(
		DAdd(DAdd(floorGrad, ceilGrad), cavernBias),
		DAdd(baseTerm, cavTerm),
	)

	prog, err := CompileDensity(root, map[string]*NormalNoise{
		"nether_base":   baseNoise,
		"nether_cavern": cavNoise,
	})
	if err != nil {
		return nil, err
	}

	g := &NetherGenerator{
		cfg:      cfg,
		shield:   shield,
		sections: cfg.Height / 16,
		prog:     prog,
		biomes:   BuildBiomeRTree(netherBiomeEntries(cfg.Biomes)),
		climate:  climateNoise,
	}
	for i := 0; i < netherYStride; i++ {
		g.ys[i] = minYF + float64(i)*8.0
	}
	g.pool.New = func() any {
		return &netherScratch{dscratch: NewDensityScratch(prog, netherYStride)}
	}
	return g, nil
}

// Sections returns the number of 16-block sections this generator fills.
func (g *NetherGenerator) Sections() int32 { return g.sections }

// BiomeAt returns the Nether biome ID at block coordinates (x, z).
func (g *NetherGenerator) BiomeAt(x, z int32) uint16 {
	w := clamp01(g.climate.Sample(float64(x)*0.25, 0, float64(z)*0.25)*0.5 + 0.5)
	return g.biomes.Search(NewClimateTarget(0.5, 0.5, 0, 0, 0, w))
}

func (g *NetherGenerator) surfaceBlocksFor(biome uint16) (surface, subsurface uint16) {
	b := g.cfg.Blocks
	switch biome {
	case g.cfg.Biomes.SoulSandValley:
		return b.SoulSand, b.SoulSoil
	case g.cfg.Biomes.CrimsonForest:
		return b.CrimsonNylium, b.Netherrack
	case g.cfg.Biomes.WarpedForest:
		return b.WarpedNylium, b.Netherrack
	case g.cfg.Biomes.BasaltDeltas:
		return b.Basalt, b.Blackstone
	default:
		return b.Netherrack, b.Gravel
	}
}

func (g *NetherGenerator) computeGrid(p geom.ChunkPos, s *netherScratch) {
	baseX := float64(p.X) * 16.0
	baseZ := float64(p.Z) * 16.0
	ys := g.ys[:]
	for cz := 0; cz < 5; cz++ {
		z := baseZ + float64(cz)*4.0
		row := cz * 5 * netherYStride
		for cx := 0; cx < 5; cx++ {
			x := baseX + float64(cx)*4.0
			s.dscratch.EvalColumn(g.prog, x, z, ys, s.grid[row+cx*netherYStride:row+(cx+1)*netherYStride])
		}
	}
}

// fillSection fills one Nether section top-down (secIdx in 1..sections).
func (g *NetherGenerator) fillSection(
	p geom.ChunkPos,
	secIdx int32,
	surface, subsurface uint16,
	s *netherScratch,
	dst []uint16,
) {
	b := &g.cfg.Blocks
	minY := g.cfg.MinY
	terrainTop := minY + netherTerrainHeight - 1 // e.g. 127
	yBase := minY + (secIdx-1)*16

	// Above the 128-block Nether roof (in 256-high Nether dimensions): pure Air.
	if yBase > terrainTop {
		if b.Air == 0 {
			clear(dst[:world.Volume])
		} else {
			for i := 0; i < world.Volume; i++ {
				dst[i] = b.Air
			}
		}
		return
	}

	baseCell := int(secIdx-1) * 2
	baseWX := p.X << 4
	baseWZ := p.Z << 4
	lavaSea := g.cfg.LavaSea
	grid := s.grid[:]
	prevAir := s.prevAir[:]
	floorDepth := s.floorDepth[:]
	_ = dst[world.Volume-1]

	for subY := 1; subY >= 0; subY-- {
		cy := baseCell + subY
		subYBase := subY << 3
		for cz := 0; cz < 4; cz++ {
			z0Base := cz * 5 * netherYStride
			z1Base := (cz + 1) * 5 * netherYStride
			lzBase := cz << 2
			for cx := 0; cx < 4; cx++ {
				r00 := z0Base + cx*netherYStride + cy
				r10 := z0Base + (cx+1)*netherYStride + cy
				r01 := z1Base + cx*netherYStride + cy
				r11 := z1Base + (cx+1)*netherYStride + cy

				c000, c100 := grid[r00], grid[r10]
				c010, c110 := grid[r01], grid[r11]
				c001, c101 := grid[r00+1], grid[r10+1]
				c011, c111 := grid[r01+1], grid[r11+1]
				lxBase := cx << 2

				for dy := 7; dy >= 0; dy-- {
					ly := subYBase + dy
					worldY := yBase + int32(ly)
					rowOff := ly << 8
					fy := float64(dy) * 0.125

					e00 := c000 + (c001-c000)*fy
					e10 := c100 + (c101-c100)*fy
					e01 := c010 + (c011-c010)*fy
					e11 := c110 + (c111-c110)*fy

					d0Step := (e01 - e00) * 0.25
					d1Step := (e11 - e10) * 0.25
					v0, v1 := e00, e10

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

							if worldY == minY || worldY == terrainTop {
								dst[idx] = b.Bedrock
								prevAir[colIdx] = false
								floorDepth[colIdx] = 0
								d += xStep
								continue
							}
							if worldY <= minY+4 && g.shield.BedrockHash(baseWX+int32(lx), worldY, worldZ)&3 == 0 {
								dst[idx] = b.Bedrock
								prevAir[colIdx] = false
								floorDepth[colIdx] = 0
								d += xStep
								continue
							}
							if worldY >= terrainTop-4 && g.shield.BedrockHash(baseWX+int32(lx), worldY, worldZ)&3 == 0 {
								dst[idx] = b.Bedrock
								prevAir[colIdx] = false
								floorDepth[colIdx] = 0
								d += xStep
								continue
							}

							if d <= 0 {
								if worldY <= lavaSea {
									dst[idx] = b.Lava
									prevAir[colIdx] = false
								} else {
									dst[idx] = b.Air
									prevAir[colIdx] = true
								}
								floorDepth[colIdx] = 0
								d += xStep
								continue
							}

							// Solid Nether rock: decorate walkable cavern floors (where Air was directly above!).
							if prevAir[colIdx] {
								floorDepth[colIdx] = 1
								prevAir[colIdx] = false
							} else if floorDepth[colIdx] > 0 && floorDepth[colIdx] < 4 {
								floorDepth[colIdx]++
							}

							switch floorDepth[colIdx] {
							case 1:
								dst[idx] = surface
							case 2, 3:
								dst[idx] = subsurface
							default:
								dst[idx] = b.Netherrack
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

// GenerateIntoBuffers fills caller-provided buffers with zero heap allocations.
func (g *NetherGenerator) GenerateIntoBuffers(p geom.ChunkPos, blocks []uint16, biomes []uint16) {
	secs := int(g.sections)
	if len(blocks) < secs*world.Volume || len(biomes) < secs*64 {
		return
	}

	biome := g.BiomeAt(p.X*16+8, p.Z*16+8)
	surface, subsurface := g.surfaceBlocksFor(biome)

	s := g.pool.Get().(*netherScratch)
	clear(s.prevAir[:])
	clear(s.floorDepth[:])
	g.computeGrid(p, s)

	for secIdx := int32(secs); secIdx >= 1; secIdx-- {
		off := int(secIdx-1) * world.Volume
		g.fillSection(p, secIdx, surface, subsurface, s, blocks[off:off+world.Volume])
		boff := int(secIdx-1) * 64
		for i := 0; i < 64; i++ {
			biomes[boff+i] = biome
		}
	}
	g.pool.Put(s)
}

// Generate produces a fully populated Nether world.Column.
func (g *NetherGenerator) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if d == nil {
		return nil, nil, errors.New("worldgen: nil dimension")
	}
	if d.MinY != g.cfg.MinY || d.Height() != g.cfg.Height {
		return nil, nil, errors.New("worldgen: nether dimension bounds mismatch")
	}

	col := d.NewColumn(p)
	if col == nil {
		return nil, nil, errors.New("worldgen: nil column")
	}

	biome := g.BiomeAt(p.X*16+8, p.Z*16+8)
	surface, subsurface := g.surfaceBlocksFor(biome)

	s := g.pool.Get().(*netherScratch)
	clear(s.prevAir[:])
	clear(s.floorDepth[:])
	g.computeGrid(p, s)
	for i := range s.secBiomes {
		s.secBiomes[i] = biome
	}

	airIsZero := g.cfg.Blocks.Air == 0
	terrainTop := g.cfg.MinY + netherTerrainHeight - 1

	for secIdx := d.Sections; secIdx >= 1; secIdx-- {
		yBase := g.cfg.MinY + (secIdx-1)*16
		if !(airIsZero && yBase > terrainTop) {
			g.fillSection(p, secIdx, surface, subsurface, s, s.cells[:])
			if err := col.Fill(int(secIdx), &s.cells); err != nil {
				col.Release()
				g.pool.Put(s)
				return nil, nil, err
			}
		}
		if err := fillColumnBiomes(col, int(secIdx), s.secBiomes[:], &s.secBiomes4096); err != nil {
			col.Release()
			g.pool.Put(s)
			return nil, nil, err
		}
	}

	col.BuildHeights()
	g.pool.Put(s)
	return col, nil, nil
}

// ---------------------------------------------------------------------------
// 3. The End
// ---------------------------------------------------------------------------

// EndBlocks holds the block IDs used by the End generator.
type EndBlocks struct {
	Air      uint16
	EndStone uint16
}

// EndBiomes holds the biome IDs used by the End generator.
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
	Shield *SeedShield // optional; defaults to NewSeedShield(Seed, SeedShieldConfig{})
	MinY   int32       // 0
	Height int32       // 256
	Blocks EndBlocks
	Biomes EndBiomes
}

// EndGenerator generates The End chunks with hoisted 2D island bounds and
// fast-path pure-void skipping. Immutable and concurrency-safe.
type EndGenerator struct {
	cfg      EndConfig
	shield   *SeedShield
	sections int32

	snoise  SimplexNoise
	terrain *NormalNoise

	pool sync.Pool
}

type endScratch struct {
	cells         [world.Volume]uint16
	secBiomes     [64]uint16
	secBiomes4096 [world.Volume]uint16
	colTop        [256]int32
	colBot        [256]int32
}

// NewEndGenerator builds an End chunk generator.
func NewEndGenerator(cfg EndConfig) (*EndGenerator, error) {
	if cfg.Height <= 0 || cfg.Height%16 != 0 || cfg.Height > maxDimSections*16 {
		return nil, errors.New("worldgen: end height must be in (0, 256] and a multiple of 16")
	}

	shield := cfg.Shield
	if shield == nil {
		shield = NewSeedShield(cfg.Seed, SeedShieldConfig{})
	}
	pos := shield.DerivePositional(DomainEnd)
	terrainRNG := pos.FromHashOf("end_terrain")
	lcg := NewLegacyLCG(int64(uint64(shield.DeriveSeed64(DomainEnd)) ^ goldenRatio64))

	g := &EndGenerator{
		cfg:      cfg,
		shield:   shield,
		sections: cfg.Height / 16,
		terrain:  NewNormalNoise(&terrainRNG, 0, []float64{1.0, 0.5, 0.25}),
		snoise:   NewSimplexNoise(&lcg),
	}
	g.pool.New = func() any { return &endScratch{} }
	return g, nil
}

// Sections returns the number of 16-block sections the generator fills.
func (g *EndGenerator) Sections() int32 { return g.sections }

// BiomeAt returns the End biome ID at block coordinates (x, z).
func (g *EndGenerator) BiomeAt(x, z int32) uint16 {
	fx, fz := float64(x), float64(z)
	if fx*fx+fz*fz <= 1024.0*1024.0 {
		return g.cfg.Biomes.TheEnd
	}
	v := g.terrain.Sample(fx*0.00125+13.7, 0.5, fz*0.00125-91.3)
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

// computeColumns hoists the 2D island density and top/bottom Y bounds once per
// chunk (256 columns) and reports whether any solid End Stone exists in the chunk.
func (g *EndGenerator) computeColumns(p geom.ChunkPos, s *endScratch) (minSolidY, maxSolidY int32, hasStone bool) {
	baseX := p.X << 4
	baseZ := p.Z << 4
	minSolidY = math.MaxInt32
	maxSolidY = math.MinInt32

	for lz := 0; lz < 16; lz++ {
		fz := float64(baseZ + int32(lz))
		uz := fz / endIslandUnit
		row := lz << 4
		for lx := 0; lx < 16; lx++ {
			fx := float64(baseX + int32(lx))
			ux := fx / endIslandUnit
			idx := row | lx

			h := g.snoise.EndIslandDensity(ux, uz)
			if h <= 0 {
				s.colBot[idx] = 1
				s.colTop[idx] = 0
				continue
			}

			nv := g.terrain.Sample(fx*0.04, 64.0, fz*0.04)
			topY := g.cfg.MinY + int32(endSurfaceBase+h*endSurfaceScale+nv*6.0)
			thick := int32(endIslandMinThickness + h*endIslandThicknessScale)
			botY := topY - thick + int32(nv*4.0)
			if botY > topY {
				s.colBot[idx] = 1
				s.colTop[idx] = 0
				continue
			}

			s.colBot[idx] = botY
			s.colTop[idx] = topY
			if botY < minSolidY {
				minSolidY = botY
			}
			if topY > maxSolidY {
				maxSolidY = topY
			}
			hasStone = true
		}
	}
	return minSolidY, maxSolidY, hasStone
}

func (g *EndGenerator) fillSection(secIdx int32, s *endScratch, dst []uint16) {
	yBase := g.cfg.MinY + (secIdx-1)*16
	air := g.cfg.Blocks.Air
	stone := g.cfg.Blocks.EndStone
	_ = dst[world.Volume-1]

	for ly := 0; ly < 16; ly++ {
		wy := yBase + int32(ly)
		rowOff := ly << 8
		for colIdx := 0; colIdx < 256; colIdx++ {
			if wy >= s.colBot[colIdx] && wy <= s.colTop[colIdx] {
				dst[rowOff|colIdx] = stone
			} else {
				dst[rowOff|colIdx] = air
			}
		}
	}
}

// GenerateIntoBuffers fills caller-provided buffers with zero heap allocations.
func (g *EndGenerator) GenerateIntoBuffers(p geom.ChunkPos, blocks []uint16, biomes []uint16) {
	secs := int(g.sections)
	if len(blocks) < secs*world.Volume || len(biomes) < secs*64 {
		return
	}

	biome := g.BiomeAt(p.X*16+8, p.Z*16+8)
	s := g.pool.Get().(*endScratch)
	minY, maxY, hasStone := g.computeColumns(p, s)
	air := g.cfg.Blocks.Air

	for secIdx := int32(1); secIdx <= int32(secs); secIdx++ {
		off := int(secIdx-1) * world.Volume
		seg := blocks[off : off+world.Volume]
		yBase := g.cfg.MinY + (secIdx-1)*16
		if !hasStone || yBase+15 < minY || yBase > maxY {
			if air == 0 {
				clear(seg)
			} else {
				for i := range seg {
					seg[i] = air
				}
			}
		} else {
			g.fillSection(secIdx, s, seg)
		}

		boff := int(secIdx-1) * 64
		for i := 0; i < 64; i++ {
			biomes[boff+i] = biome
		}
	}
	g.pool.Put(s)
}

// Generate produces a fully populated End world.Column.
func (g *EndGenerator) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if d == nil {
		return nil, nil, errors.New("worldgen: nil dimension")
	}
	if d.MinY != g.cfg.MinY || d.Height() != g.cfg.Height {
		return nil, nil, errors.New("worldgen: end dimension bounds mismatch")
	}

	col := d.NewColumn(p)
	if col == nil {
		return nil, nil, errors.New("worldgen: nil column")
	}

	biome := g.BiomeAt(p.X*16+8, p.Z*16+8)
	s := g.pool.Get().(*endScratch)
	minY, maxY, hasStone := g.computeColumns(p, s)
	for i := range s.secBiomes {
		s.secBiomes[i] = biome
	}

	airIsZero := g.cfg.Blocks.Air == 0
	for secIdx := int32(1); secIdx <= d.Sections; secIdx++ {
		yBase := g.cfg.MinY + (secIdx-1)*16
		emptySec := !hasStone || yBase+15 < minY || yBase > maxY
		if !(airIsZero && emptySec) {
			if emptySec {
				for i := range s.cells {
					s.cells[i] = g.cfg.Blocks.Air
				}
			} else {
				g.fillSection(secIdx, s, s.cells[:])
			}
			if err := col.Fill(int(secIdx), &s.cells); err != nil {
				col.Release()
				g.pool.Put(s)
				return nil, nil, err
			}
		}
		if err := fillColumnBiomes(col, int(secIdx), s.secBiomes[:], &s.secBiomes4096); err != nil {
			col.Release()
			g.pool.Put(s)
			return nil, nil, err
		}
	}

	col.BuildHeights()
	g.pool.Put(s)
	return col, nil, nil
}
