package worldgen

import (
	"errors"
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// ---------------------------------------------------------------------------
// Block palette used by the feature placer.
// ---------------------------------------------------------------------------

// FeatureBlocks is the flat block palette the feature placer writes into.
// A zero id means "unknown / not placeable" and is skipped everywhere.
type FeatureBlocks struct {
	Air               uint16
	Stone             uint16
	Deepslate         uint16
	GrassBlock        uint16
	Dirt              uint16
	Sand              uint16
	SnowBlock         uint16
	Water             uint16
	CoalOre           uint16
	DeepslateCoal     uint16
	IronOre           uint16
	DeepslateIron     uint16
	CopperOre         uint16
	DeepslateCopper   uint16
	GoldOre           uint16
	DeepslateGold     uint16
	RedstoneOre       uint16
	DeepslateRedstone uint16
	DiamondOre        uint16
	DeepslateDiamond  uint16
	LapisOre          uint16
	DeepslateLapis    uint16
	OakLog            uint16
	OakLeaves         uint16
	BirchLog          uint16
	BirchLeaves       uint16
	SpruceLog         uint16
	SpruceLeaves      uint16
	Cactus            uint16
	ShortGrass        uint16
	Poppy             uint16
	Dandelion         uint16
	DeadBush          uint16
}

// ---------------------------------------------------------------------------
// Ore rules
// ---------------------------------------------------------------------------

// OreRule describes one underground vein generator.
type OreRule struct {
	Ore           uint16
	DeepslateOre  uint16
	VeinSize      int32 // e.g. 9 for iron, 8 for diamond, 17 for coal
	VeinsPerChunk int32
	MinY          int32
	MaxY          int32
	Triangular    bool // if true, triangular distribution peaking at midpoint (MinY+MaxY)/2
}

// DefaultOverworldOreRules returns the Minecraft 1.18+ overworld ore
// distribution. Ores whose both ids are zero are skipped.
func DefaultOverworldOreRules(b FeatureBlocks) []OreRule {
	rules := make([]OreRule, 0, 16)
	add := func(ore, deep uint16, size, count, minY, maxY int32, tri bool) {
		if ore == 0 && deep == 0 {
			return
		}
		rules = append(rules, OreRule{
			Ore:           ore,
			DeepslateOre:  deep,
			VeinSize:      size,
			VeinsPerChunk: count,
			MinY:          minY,
			MaxY:          maxY,
			Triangular:    tri,
		})
	}
	// Coal: upper
	add(b.CoalOre, b.DeepslateCoal, 17, 20, 0, 192, true)
	// Iron: middle + upper
	add(b.IronOre, b.DeepslateIron, 9, 10, -24, 56, true)
	add(b.IronOre, b.DeepslateIron, 9, 10, 80, 256, true)
	// Copper
	add(b.CopperOre, b.DeepslateCopper, 10, 12, -16, 112, true)
	// Gold
	add(b.GoldOre, b.DeepslateGold, 9, 4, -64, 32, true)
	// Redstone: uniform
	add(b.RedstoneOre, b.DeepslateRedstone, 8, 8, -64, 15, false)
	// Lapis
	add(b.LapisOre, b.DeepslateLapis, 7, 2, -32, 32, true)
	// Diamond
	add(b.DiamondOre, b.DeepslateDiamond, 8, 7, -64, 16, true)
	return rules
}

const (
	featTreeOak = iota
	featTreeBirch
	featTreeSpruce
)

// featMargin keeps every 5x5 canopy fully inside the chunk.
const featMargin = 2

// ---------------------------------------------------------------------------
// PRNG shims (single point of contact with Xoroshiro)
// ---------------------------------------------------------------------------

func rngU64(r *Xoroshiro) uint64 { return r.NextUint64() }

func rngFloat(r *Xoroshiro) float64 {
	return float64(rngU64(r)>>11) * (1.0 / 9007199254740992.0)
}

func rngInt(r *Xoroshiro, n int) int {
	if n <= 1 {
		return 0
	}
	return int(rngU64(r) % uint64(n))
}

func featAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// featIdx is the section-major cell index: (ly<<8)|(lz<<4)|lx.
func featIdx(lx, ly, lz int) int { return (ly << 8) | (lz << 4) | lx }

// ---------------------------------------------------------------------------
// FeaturePlacer
// ---------------------------------------------------------------------------

// FeatureConfig configures a FeaturePlacer.
type FeatureConfig struct {
	Seed     int64
	Shield   *SeedShield // optional; if nil, defaults to NewSeedShield(Seed, SeedShieldConfig{})
	MinY     int32
	Height   int32
	Blocks   FeatureBlocks
	Biomes   OverworldBiomes
	OreRules []OreRule // if empty, DefaultOverworldOreRules(cfg.Blocks) is used
}

// FeaturePlacer is immutable and safe for concurrent use.
type FeaturePlacer struct {
	seed   int64
	shield *SeedShield
	blk    FeatureBlocks
	rules  []OreRule
	minY   int32
	height int32
	biomes OverworldBiomes
}

// NewFeaturePlacer builds an immutable placer.
func NewFeaturePlacer(cfg FeatureConfig) *FeaturePlacer {
	f := &FeaturePlacer{
		seed:   cfg.Seed,
		blk:    cfg.Blocks,
		minY:   cfg.MinY,
		height: cfg.Height,
		biomes: cfg.Biomes,
	}
	if cfg.Shield != nil {
		f.shield = cfg.Shield
	} else {
		f.shield = NewSeedShield(cfg.Seed, SeedShieldConfig{})
	}
	if len(cfg.OreRules) > 0 {
		f.rules = append(make([]OreRule, 0, len(cfg.OreRules)), cfg.OreRules...)
	} else {
		f.rules = DefaultOverworldOreRules(cfg.Blocks)
	}
	if f.height <= 0 {
		f.height = 384
	}
	return f
}

// featScratch is a stack-resident, per-call working set. It never escapes.
type featScratch struct {
	buf      []uint16
	blk      FeatureBlocks
	sections int
	height   int32
	baseY    int32
	surf     [256]int32
	surfOK   [256]bool
}

func (s *featScratch) get(lx, ly, lz int) uint16 {
	if lx < 0 || lx > 15 || lz < 0 || lz > 15 || ly < 0 || ly >= int(s.height) {
		return 0
	}
	i := (ly>>4)*world.Volume + featIdx(lx, ly&15, lz)
	if i < 0 || i >= len(s.buf) {
		return 0
	}
	return s.buf[i]
}

func (s *featScratch) set(lx, ly, lz int, id uint16) {
	if lx < 0 || lx > 15 || lz < 0 || lz > 15 || ly < 0 || ly >= int(s.height) {
		return
	}
	i := (ly>>4)*world.Volume + featIdx(lx, ly&15, lz)
	if i < 0 || i >= len(s.buf) {
		return
	}
	s.buf[i] = id
}

func (s *featScratch) isAir(lx, ly, lz int) bool { return s.get(lx, ly, lz) == s.blk.Air }

// computeSurface records the topmost solid block per (lx,lz) column.
func (s *featScratch) computeSurface() {
	b := &s.blk
	h := int(s.height)
	for lz := 0; lz < 16; lz++ {
		for lx := 0; lx < 16; lx++ {
			k := lz*16 + lx
			found := int32(-1)
			for ly := h - 1; ly >= 0; ly-- {
				v := s.get(lx, ly, lz)
				if v == b.Air {
					continue
				}
				if v == b.Water || v == b.ShortGrass || v == b.Poppy || v == b.Dandelion || v == b.DeadBush {
					continue
				}
				found = int32(ly)
				break
			}
			if found >= 0 {
				s.surf[k] = found
				s.surfOK[k] = true
			} else {
				s.surf[k] = 0
				s.surfOK[k] = false
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Phase 1 — ore veins
// ---------------------------------------------------------------------------

func featPickY(r *Xoroshiro, minY, maxY int32, tri bool) int32 {
	if maxY < minY {
		minY, maxY = maxY, minY
	}
	span := maxY - minY
	if span <= 0 {
		return minY
	}
	if tri {
		// Sum of two uniforms scaled to [0,1] -> triangular peaked at 0.5.
		t := (rngFloat(r) + rngFloat(r)) * 0.5
		if t > 1.0 {
			t = 1.0
		}
		v := minY + int32(t*float64(span))
		if v < minY {
			v = minY
		}
		if v > maxY {
			v = maxY
		}
		return v
	}
	v := minY + int32(rngFloat(r)*float64(span+1))
	if v < minY {
		v = minY
	}
	if v > maxY {
		v = maxY
	}
	return v
}

func (s *featScratch) carveSphere(px, py, pz, r float64, ore, deep uint16) int {
	if ore == 0 && deep == 0 {
		return 0
	}
	ri := int(math.Ceil(r))
	cx := int(math.Floor(px))
	cy := int(math.Floor(py))
	cz := int(math.Floor(pz))
	r2 := r * r
	h := int(s.height)
	placed := 0
	for dz := -ri; dz <= ri; dz++ {
		lz := cz + dz
		if lz < 0 || lz > 15 {
			continue
		}
		fz := pz - (float64(lz) + 0.5)
		fz2 := fz * fz
		for dx := -ri; dx <= ri; dx++ {
			lx := cx + dx
			if lx < 0 || lx > 15 {
				continue
			}
			fx := px - (float64(lx) + 0.5)
			fx2 := fx * fx
			for dy := -ri; dy <= ri; dy++ {
				ly := cy + dy
				if ly < 0 || ly >= h {
					continue
				}
				fy := py - (float64(ly) + 0.5)
				if fx2+fy*fy+fz2 > r2 {
					continue
				}
				cur := s.get(lx, ly, lz)
				if cur == s.blk.Stone && ore != 0 {
					s.set(lx, ly, lz, ore)
					placed++
				} else if cur == s.blk.Deepslate && deep != 0 {
					s.set(lx, ly, lz, deep)
					placed++
				}
			}
		}
	}
	return placed
}

func (s *featScratch) placeOres(f *FeaturePlacer, r *Xoroshiro) int {
	placed := 0
	h := int(s.height)
	worldMaxY := s.baseY + s.height - 1
	for ri := range f.rules {
		rule := &f.rules[ri]
		if rule.MaxY < s.baseY || rule.MinY > worldMaxY {
			continue
		}
		size := rule.VeinSize
		if size < 1 {
			size = 1
		}
		segLen := float64(size) / 8.0
		stepLen := segLen / float64(size)
		rad := float64(size) / 10.0
		for v := int32(0); v < rule.VeinsPerChunk; v++ {
			cx := int(rngU64(r) & 15)
			cz := int((rngU64(r) >> 8) & 15)
			cy := int(featPickY(r, rule.MinY, rule.MaxY, rule.Triangular) - s.baseY)
			if cy < 0 || cy >= h {
				continue
			}
			ang := rngFloat(r) * (2.0 * math.Pi)
			ca := math.Cos(ang) * stepLen
			sa := math.Sin(ang) * stepLen
			px := float64(cx) + 0.5
			pz := float64(cz) + 0.5
			py := float64(cy) + 0.5
			inv := math.Pi / float64(size)
			for i := 0; i < int(size); i++ {
				rr := (math.Sin(float64(i)*inv)+1.0)*rad*0.5 + 0.5
				placed += s.carveSphere(px, py, pz, rr, rule.Ore, rule.DeepslateOre)
				px += ca
				pz += sa
				py += (rngFloat(r)*2.0 - 1.0) * stepLen * 0.5
			}
		}
	}
	return placed
}

// ---------------------------------------------------------------------------
// Phase 2 — trees / cacti
// ---------------------------------------------------------------------------

func featTreeCount(biomes *OverworldBiomes, biome uint16, r *Xoroshiro) (trees, cacti int) {
	switch biome {
	case biomes.Forest:
		return 6 + rngInt(r, 4), 0
	case biomes.Taiga:
		return 5 + rngInt(r, 4), 0
	case biomes.Plains:
		return rngInt(r, 2), 0
	case biomes.Desert:
		return 0, rngInt(r, 4)
	case biomes.Mountains:
		return 1 + rngInt(r, 3), 0
	}
	return 0, 0
}

func featTreeKind(biomes *OverworldBiomes, biome uint16, r *Xoroshiro) int {
	switch biome {
	case biomes.Forest:
		if rngInt(r, 10) < 7 {
			return featTreeOak
		}
		return featTreeBirch
	case biomes.Taiga, biomes.Mountains:
		return featTreeSpruce
	}
	return featTreeOak
}

func (s *featScratch) placeTree(kind, lx, lz int, base int32, r *Xoroshiro) bool {
	b := &s.blk
	if base < 0 || base+18 >= s.height {
		return false
	}
	soil := s.get(lx, int(base), lz)
	if soil != b.GrassBlock && soil != b.Dirt {
		return false
	}

	var h int32
	switch kind {
	case featTreeOak:
		h = 4 + int32(rngInt(r, 3))
	case featTreeBirch:
		h = 5 + int32(rngInt(r, 3))
	default:
		h = 6 + int32(rngInt(r, 4))
	}
	top := base + h

	var lo, hi int32
	if kind == featTreeSpruce {
		lo = top - (h/2 + 1)
		hi = top
	} else {
		lo = top - 2
		hi = top + 1
	}
	if lo < 0 {
		return false
	}

	// Verify trunk column has clear headroom (Air or leaves may be replaced by trunk/canopy).
	for ly := base + 1; ly <= top; ly++ {
		cur := s.get(lx, int(ly), lz)
		if cur != b.Air && cur != b.OakLeaves && cur != b.BirchLeaves && cur != b.SpruceLeaves {
			return false
		}
	}
	_ = lo
	_ = hi

	var logID, leafID uint16
	switch kind {
	case featTreeOak:
		logID, leafID = b.OakLog, b.OakLeaves
	case featTreeBirch:
		logID, leafID = b.BirchLog, b.BirchLeaves
	default:
		logID, leafID = b.SpruceLog, b.SpruceLeaves
	}
	if logID == 0 || leafID == 0 {
		return false
	}

	if kind == featTreeSpruce {
		maxK := int(h)/2 + 1
		for k := 0; k <= maxK; k++ {
			ly := top - int32(k)
			rr := 1 + k/3
			if rr > 2 {
				rr = 2
			}
			for dz := -rr; dz <= rr; dz++ {
				for dx := -rr; dx <= rr; dx++ {
					if dx == 0 && dz == 0 && k > 0 {
						continue
					}
					if rr >= 2 && featAbs(dx) == 2 && featAbs(dz) == 2 {
						continue
					}
					if s.isAir(lx+dx, int(ly), lz+dz) {
						s.set(lx+dx, int(ly), lz+dz, leafID)
					}
				}
			}
		}
		if s.isAir(lx, int(top+1), lz) {
			s.set(lx, int(top+1), lz, leafID)
		}
	} else {
		for dy := int32(-2); dy <= 1; dy++ {
			ly := top + dy
			rr := 2
			if dy >= 0 {
				rr = 1
			}
			for dz := -rr; dz <= rr; dz++ {
				for dx := -rr; dx <= rr; dx++ {
					if dx == 0 && dz == 0 && dy < 0 {
						continue
					}
					if rr == 2 && featAbs(dx) == 2 && featAbs(dz) == 2 {
						continue
					}
					if s.isAir(lx+dx, int(ly), lz+dz) {
						s.set(lx+dx, int(ly), lz+dz, leafID)
					}
				}
			}
		}
	}

	for ly := base + 1; ly <= top; ly++ {
		s.set(lx, int(ly), lz, logID)
	}
	if b.Dirt != 0 {
		s.set(lx, int(base), lz, b.Dirt)
	}
	return true
}

func (s *featScratch) placeCactus(lx, lz int, base int32, r *Xoroshiro) bool {
	b := &s.blk
	if b.Cactus == 0 {
		return false
	}
	if s.get(lx, int(base), lz) != b.Sand {
		return false
	}
	h := 1 + int32(rngInt(r, 3))
	if base+h >= s.height {
		return false
	}
	for k := int32(1); k <= h; k++ {
		ly := int(base + k)
		if !s.isAir(lx, ly, lz) ||
			!s.isAir(lx+1, ly, lz) || !s.isAir(lx-1, ly, lz) ||
			!s.isAir(lx, ly, lz+1) || !s.isAir(lx, ly, lz-1) {
			return false
		}
	}
	for k := int32(1); k <= h; k++ {
		s.set(lx, int(base+k), lz, b.Cactus)
	}
	return true
}

func (s *featScratch) placeDeadBush(lx, lz int, base int32) bool {
	b := &s.blk
	if b.DeadBush == 0 {
		return false
	}
	if s.get(lx, int(base), lz) != b.Sand {
		return false
	}
	if !s.isAir(lx, int(base)+1, lz) {
		return false
	}
	s.set(lx, int(base)+1, lz, b.DeadBush)
	return true
}

func featBiomeAt(biomes []uint16, lx, ly, lz int) (uint16, bool) {
	sec := ly >> 4
	idx := sec*64 + ((ly&15)>>2)<<4 | (lz>>2)<<2 | (lx >> 2)
	if idx < 0 || idx >= len(biomes) {
		return 0, false
	}
	return biomes[idx], true
}

func (s *featScratch) placeTrees(f *FeaturePlacer, r *Xoroshiro, biomes []uint16) int {
	centerBiome, ok := featBiomeAt(biomes, 8, int(s.surf[8*16+8]), 8)
	if !ok {
		return 0
	}
	trees, cacti := featTreeCount(&f.biomes, centerBiome, r)
	placed := 0
	for i := 0; i < trees; i++ {
		lx := featMargin + rngInt(r, 16-2*featMargin)
		lz := featMargin + rngInt(r, 16-2*featMargin)
		k := lz*16 + lx
		if !s.surfOK[k] {
			continue
		}
		colBiome, ok := featBiomeAt(biomes, lx, int(s.surf[k]), lz)
		if !ok {
			continue
		}
		// Only place trees where the column's own biome supports trees.
		colTrees, _ := featTreeCount(&f.biomes, colBiome, r)
		if colTrees == 0 {
			continue
		}
		kind := featTreeKind(&f.biomes, colBiome, r)
		if s.placeTree(kind, lx, lz, s.surf[k], r) {
			placed++
		}
	}
	for i := 0; i < cacti; i++ {
		lx := featMargin + rngInt(r, 16-2*featMargin)
		lz := featMargin + rngInt(r, 16-2*featMargin)
		k := lz*16 + lx
		if s.surfOK[k] && s.placeCactus(lx, lz, s.surf[k], r) {
			placed++
		}
		if rngInt(r, 3) == 0 {
			lx2 := featMargin + rngInt(r, 16-2*featMargin)
			lz2 := featMargin + rngInt(r, 16-2*featMargin)
			k2 := lz2*16 + lx2
			if s.surfOK[k2] && s.placeDeadBush(lx2, lz2, s.surf[k2]) {
				placed++
			}
		}
	}
	return placed
}

// ---------------------------------------------------------------------------
// Phase 3 — surface flora
// ---------------------------------------------------------------------------

func (s *featScratch) placeFlora(f *FeaturePlacer, r *Xoroshiro, biomes []uint16) int {
	b := &s.blk
	n := 24 + rngInt(r, 24)
	placed := 0
	for i := 0; i < n; i++ {
		lx := int(rngU64(r) & 15)
		lz := int((rngU64(r) >> 8) & 15)
		k := lz*16 + lx
		if !s.surfOK[k] {
			continue
		}
		base := s.surf[k]
		colBiome, ok := featBiomeAt(biomes, lx, int(base), lz)
		if !ok {
			continue
		}
		switch colBiome {
		case f.biomes.Plains, f.biomes.Forest, f.biomes.Taiga:
		default:
			continue
		}
		if s.get(lx, int(base), lz) != b.GrassBlock {
			continue
		}
		if !s.isAir(lx, int(base)+1, lz) {
			continue
		}
		var id uint16
		switch rngInt(r, 3) {
		case 0:
			id = b.ShortGrass
		case 1:
			id = b.Poppy
		default:
			id = b.Dandelion
		}
		if id == 0 {
			continue
		}
		s.set(lx, int(base)+1, lz, id)
		placed++
	}
	return placed
}

// ---------------------------------------------------------------------------
// Entry points
// ---------------------------------------------------------------------------

// DecorateBuffers writes ore veins, trees and flora directly into the
// section-major chunk buffer (sections * world.Volume).
//
// Cell layout inside a section is (ly<<8)|(lz<<4)|lx.
// Biome layout is sections*64 with (by<<4)|(bz<<2)|bx per section.
//
// Zero heap allocations.
func (f *FeaturePlacer) DecorateBuffers(pos geom.ChunkPos, blocks []uint16, biomes []uint16) (oresPlaced, treesPlaced, floraPlaced int) {
	if f == nil || len(blocks) == 0 {
		return 0, 0, 0
	}
	sections := len(blocks) / world.Volume
	if sections <= 0 {
		return 0, 0, 0
	}
	height := int32(sections) * 16
	if f.height > 0 && f.height < height {
		height = f.height
	}
	if height <= 0 {
		return 0, 0, 0
	}

	var s featScratch
	s.buf = blocks
	s.blk = f.blk
	s.sections = sections
	s.height = height
	s.baseY = f.minY

	oreRNG := f.shield.ChunkRNG(DomainOre, pos.X, pos.Z)
	treeRNG := f.shield.ChunkRNG(DomainTree, pos.X, pos.Z)
	floraRNG := f.shield.ChunkRNG(DomainFlora, pos.X, pos.Z)

	oresPlaced = s.placeOres(f, &oreRNG)

	s.computeSurface()

	treesPlaced = s.placeTrees(f, &treeRNG, biomes)
	floraPlaced = s.placeFlora(f, &floraRNG, biomes)
	return oresPlaced, treesPlaced, floraPlaced
}

// DecorateColumn is a convenience wrapper over an unloaded *world.Column.
func (f *FeaturePlacer) DecorateColumn(col *world.Column) (oresPlaced, treesPlaced, floraPlaced int, err error) {
	if f == nil || col == nil || col.Dim == nil {
		return 0, 0, 0, nil
	}
	if col.Dim.MinY != f.minY {
		return 0, 0, 0, errors.New("worldgen: DecorateColumn: MinY mismatch")
	}
	sections := int(col.Dim.Sections)
	if sections <= 0 {
		return 0, 0, 0, nil
	}
	blocks := make([]uint16, sections*world.Volume)
	biomes := make([]uint16, sections*64)
	for sec := 0; sec < sections; sec++ {
		col.Blocks(sec + 1).Unpack(blocks[sec*world.Volume : (sec+1)*world.Volume])
		col.Biomes(sec + 1).Unpack(biomes[sec*64 : (sec+1)*64])
	}

	oresPlaced, treesPlaced, floraPlaced = f.DecorateBuffers(col.Pos, blocks, biomes)

	if oresPlaced|treesPlaced|floraPlaced != 0 {
		var secBuf [world.Volume]uint16
		for sec := 0; sec < sections; sec++ {
			copy(secBuf[:], blocks[sec*world.Volume:(sec+1)*world.Volume])
			if err := col.Fill(sec+1, &secBuf); err != nil {
				return oresPlaced, treesPlaced, floraPlaced, err
			}
		}
		col.BuildHeights()
	}
	return oresPlaced, treesPlaced, floraPlaced, nil
}
