// Package worldgen adapts Gopher's pure-Go internal/domain/worldgen engine to
// Gopher's port.Generator, port.Locator, and optional helper capabilities.
package worldgen

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	wg "github.com/sirin-interact/gopher/internal/domain/worldgen"
)

const (
	keyOverworld key.Key = "minecraft:overworld"
	keyNether    key.Key = "minecraft:the_nether"
	keyEnd       key.Key = "minecraft:the_end"

	biomeRegistryKey key.Key = "minecraft:worldgen/biome"
	blockRegistryKey key.Key = "minecraft:block"

	overworldMinY     int32 = -64
	overworldHeight   int32 = 384
	overworldSections int   = 24
	overworldSeaLevel int32 = 63

	biomeCellsPerSection = 64
	scratchBlocks        = overworldSections * world.Volume
	scratchBiomes        = overworldSections * biomeCellsPerSection
	scratchLen           = scratchBlocks + scratchBiomes

	locateStep     int64 = 32
	locateMaxRings int64 = 200 // 200 * 32 == 6400 blocks
)

// Options configures a Native pure-Go world generator instance.
type Options struct {
	Seed          int64
	Data          *registry.Data
	AntiSeedCrack bool           // default true in DefaultOptions
	SeedPepper    []byte         // optional secret HMAC pepper
	Carve         bool           // run WorldCarver on Overworld chunks
	Decorate      bool           // run FeaturePlacer on Overworld chunks
	Fallback      port.Generator // optional fallback for custom dimensions / optional capabilities
}

// DefaultOptions returns recommended options with AntiSeedCrack enabled.
func DefaultOptions(seed int64, data *registry.Data) Options {
	return Options{
		Seed:          seed,
		Data:          data,
		AntiSeedCrack: true,
		Carve:         true,
		Decorate:      true,
	}
}

// Native implements port.Generator, port.Locator, and forwards optional
// capabilities (Treasurer, Painter, Fixer, Remaker, Renewer, Origin) to
// Fallback when present.
type Native struct {
	opt      Options
	shield   *wg.SeedShield
	fallback port.Generator

	overworld *wg.ChunkGenerator
	carver    *wg.WorldCarver
	placer    *wg.FeaturePlacer
	nether128 *wg.NetherGenerator
	nether256 *wg.NetherGenerator
	end       *wg.EndGenerator

	airIsZero  bool
	states     map[key.Key]uint16
	biomeIDs   map[key.Key]uint16
	biomeNames map[uint16]key.Key

	owBiomeSet     map[uint16]struct{}
	netherBiomeSet map[uint16]struct{}
	endBiomeSet    map[uint16]struct{}

	bufPool  sync.Pool // *[]uint16 of len scratchLen
	arrPool  sync.Pool // *[world.Volume]uint16
	bio4Pool sync.Pool // *[world.Volume]uint16 (for Minecraft 26.4.1 BiomeSize == 4096)
}

var (
	_ port.Generator = (*Native)(nil)
	_ port.Locator   = (*Native)(nil)
	_ port.Treasurer = (*Native)(nil)
	_ port.Painter   = (*Native)(nil)
	_ port.Fixer     = (*Native)(nil)
	_ port.Remaker   = (*Native)(nil)
	_ port.Renewer   = (*Native)(nil)
)

// New constructs a concurrency-safe Native generator bound to opt.Data.
func New(opt Options) (*Native, error) {
	if opt.Data == nil {
		return nil, errors.New("worldgen: nil registry data")
	}

	shield := wg.NewSeedShield(opt.Seed, wg.SeedShieldConfig{
		Disable: !opt.AntiSeedCrack,
		Pepper:  opt.SeedPepper,
	})

	n := &Native{
		opt:        opt,
		shield:     shield,
		fallback:   opt.Fallback,
		states:     make(map[key.Key]uint16, 48),
		biomeIDs:   make(map[key.Key]uint16, 64),
		biomeNames: make(map[uint16]key.Key, 64),
	}

	// Cache default states for all blocks referenced by the generators.
	for _, bk := range usedBlockKeys {
		n.states[bk] = stateOf(opt.Data, bk)
	}
	n.airIsZero = n.states["minecraft:air"] == 0

	// Build bidirectional biome registry maps (guarding nil *registry.Registry).
	if reg := opt.Data.Reg[biomeRegistryKey]; reg != nil {
		for _, k := range reg.Keys {
			id := reg.ID(k)
			if id == registry.None {
				continue
			}
			u := uint16(id)
			nk := normalizeKey(k)
			n.biomeIDs[nk] = u
			n.biomeNames[u] = nk
		}
	}

	st := func(name key.Key) uint16 { return n.BlockState(name) }
	bio := func(name key.Key) uint16 { return n.BiomeID(name, 0) }

	owBlocks := wg.ChunkBlocks{
		Air:        st("minecraft:air"),
		Stone:      st("minecraft:stone"),
		Deepslate:  st("minecraft:deepslate"),
		Bedrock:    st("minecraft:bedrock"),
		Water:      st("minecraft:water"),
		GrassBlock: st("minecraft:grass_block"),
		Dirt:       st("minecraft:dirt"),
		Sand:       st("minecraft:sand"),
		Sandstone:  st("minecraft:sandstone"),
		Gravel:     st("minecraft:gravel"),
		SnowBlock:  st("minecraft:snow_block"),
		Terracotta: st("minecraft:terracotta"),
	}
	owBiomes := wg.OverworldBiomes{
		Plains:      bio("minecraft:plains"),
		Forest:      bio("minecraft:forest"),
		Desert:      bio("minecraft:desert"),
		Taiga:       bio("minecraft:taiga"),
		SnowyPlains: bio("minecraft:snowy_plains"),
		Mountains:   bio("minecraft:windswept_hills"),
		Ocean:       bio("minecraft:ocean"),
		DeepOcean:   bio("minecraft:deep_ocean"),
		River:       bio("minecraft:river"),
		Badlands:    bio("minecraft:badlands"),
	}
	n.owBiomeSet = idSet(
		owBiomes.Plains, owBiomes.Forest, owBiomes.Desert, owBiomes.Taiga,
		owBiomes.SnowyPlains, owBiomes.Mountains, owBiomes.Ocean,
		owBiomes.DeepOcean, owBiomes.River, owBiomes.Badlands,
	)

	var err error
	n.overworld, err = wg.NewOverworldGenerator(wg.GeneratorConfig{
		Seed:     opt.Seed,
		Shield:   shield,
		MinY:     overworldMinY,
		Height:   overworldHeight,
		SeaLevel: overworldSeaLevel,
		Blocks:   owBlocks,
		Biomes:   owBiomes,
	})
	if err != nil {
		return nil, err
	}

	if opt.Carve {
		n.carver = wg.NewWorldCarver(wg.CarverConfig{
			Seed:      opt.Seed,
			Shield:    shield,
			MinY:      overworldMinY,
			Height:    overworldHeight,
			LavaLevel: -54,
			Blocks: wg.CarverBlocks{
				Air:        owBlocks.Air,
				Lava:       st("minecraft:lava"),
				Water:      owBlocks.Water,
				Bedrock:    owBlocks.Bedrock,
				Stone:      owBlocks.Stone,
				Deepslate:  owBlocks.Deepslate,
				Dirt:       owBlocks.Dirt,
				GrassBlock: owBlocks.GrassBlock,
				Sand:       owBlocks.Sand,
				Sandstone:  owBlocks.Sandstone,
				Gravel:     owBlocks.Gravel,
				Terracotta: owBlocks.Terracotta,
			},
		})
	}
	if opt.Decorate {
		n.placer = wg.NewFeaturePlacer(wg.FeatureConfig{
			Seed:   opt.Seed,
			Shield: shield,
			MinY:   overworldMinY,
			Height: overworldHeight,
			Blocks: wg.FeatureBlocks{
				Air:               owBlocks.Air,
				Stone:             owBlocks.Stone,
				Deepslate:         owBlocks.Deepslate,
				GrassBlock:        owBlocks.GrassBlock,
				Dirt:              owBlocks.Dirt,
				Sand:              owBlocks.Sand,
				SnowBlock:         owBlocks.SnowBlock,
				Water:             owBlocks.Water,
				CoalOre:           st("minecraft:coal_ore"),
				DeepslateCoal:     st("minecraft:deepslate_coal_ore"),
				IronOre:           st("minecraft:iron_ore"),
				DeepslateIron:     st("minecraft:deepslate_iron_ore"),
				CopperOre:         st("minecraft:copper_ore"),
				DeepslateCopper:   st("minecraft:deepslate_copper_ore"),
				GoldOre:           st("minecraft:gold_ore"),
				DeepslateGold:     st("minecraft:deepslate_gold_ore"),
				RedstoneOre:       st("minecraft:redstone_ore"),
				DeepslateRedstone: st("minecraft:deepslate_redstone_ore"),
				DiamondOre:        st("minecraft:diamond_ore"),
				DeepslateDiamond:  st("minecraft:deepslate_diamond_ore"),
				LapisOre:          st("minecraft:lapis_ore"),
				DeepslateLapis:    st("minecraft:deepslate_lapis_ore"),
				OakLog:            st("minecraft:oak_log"),
				OakLeaves:         st("minecraft:oak_leaves"),
				BirchLog:          st("minecraft:birch_log"),
				BirchLeaves:       st("minecraft:birch_leaves"),
				SpruceLog:         st("minecraft:spruce_log"),
				SpruceLeaves:      st("minecraft:spruce_leaves"),
				Cactus:            st("minecraft:cactus"),
				ShortGrass:        st("minecraft:short_grass"),
				Poppy:             st("minecraft:poppy"),
				Dandelion:         st("minecraft:dandelion"),
				DeadBush:          st("minecraft:dead_bush"),
			},
			Biomes: owBiomes,
		})
	}

	netherBlocks := wg.NetherBlocks{
		Air:           owBlocks.Air,
		Netherrack:    st("minecraft:netherrack"),
		Bedrock:       owBlocks.Bedrock,
		Lava:          st("minecraft:lava"),
		SoulSand:      st("minecraft:soul_sand"),
		SoulSoil:      st("minecraft:soul_soil"),
		Gravel:        owBlocks.Gravel,
		CrimsonNylium: st("minecraft:crimson_nylium"),
		WarpedNylium:  st("minecraft:warped_nylium"),
		Basalt:        st("minecraft:basalt"),
		Blackstone:    st("minecraft:blackstone"),
	}
	netherBiomes := wg.NetherBiomes{
		NetherWastes:   bio("minecraft:nether_wastes"),
		SoulSandValley: bio("minecraft:soul_sand_valley"),
		CrimsonForest:  bio("minecraft:crimson_forest"),
		WarpedForest:   bio("minecraft:warped_forest"),
		BasaltDeltas:   bio("minecraft:basalt_deltas"),
	}
	n.netherBiomeSet = idSet(
		netherBiomes.NetherWastes, netherBiomes.SoulSandValley,
		netherBiomes.CrimsonForest, netherBiomes.WarpedForest, netherBiomes.BasaltDeltas,
	)

	n.nether128, err = wg.NewNetherGenerator(wg.NetherConfig{
		Seed: opt.Seed, Shield: shield, MinY: 0, Height: 128, LavaSea: 31,
		Blocks: netherBlocks, Biomes: netherBiomes,
	})
	if err != nil {
		return nil, err
	}
	n.nether256, err = wg.NewNetherGenerator(wg.NetherConfig{
		Seed: opt.Seed, Shield: shield, MinY: 0, Height: 256, LavaSea: 31,
		Blocks: netherBlocks, Biomes: netherBiomes,
	})
	if err != nil {
		return nil, err
	}

	endBiomes := wg.EndBiomes{
		TheEnd:          bio("minecraft:the_end"),
		EndHighlands:    bio("minecraft:end_highlands"),
		EndMidlands:     bio("minecraft:end_midlands"),
		SmallEndIslands: bio("minecraft:small_end_islands"),
		EndBarrens:      bio("minecraft:end_barrens"),
	}
	n.endBiomeSet = idSet(
		endBiomes.TheEnd, endBiomes.EndHighlands, endBiomes.EndMidlands,
		endBiomes.SmallEndIslands, endBiomes.EndBarrens,
	)
	n.end, err = wg.NewEndGenerator(wg.EndConfig{
		Seed:   opt.Seed,
		Shield: shield,
		MinY:   0,
		Height: 256,
		Blocks: wg.EndBlocks{Air: owBlocks.Air, EndStone: st("minecraft:end_stone")},
		Biomes: endBiomes,
	})
	if err != nil {
		return nil, err
	}

	n.bufPool.New = func() any { b := make([]uint16, scratchLen); return &b }
	n.arrPool.New = func() any { return new([world.Volume]uint16) }
	n.bio4Pool.New = func() any { return new([world.Volume]uint16) }
	return n, nil
}

// Shield exposes the Anti-SeedCracker shield used by this generator.
func (n *Native) Shield() *wg.SeedShield { return n.shield }

// BlockState resolves a block name to its default state ID (0 when unknown).
func (n *Native) BlockState(name key.Key) uint16 {
	nk := normalizeKey(name)
	if id, ok := n.states[nk]; ok {
		return id
	}
	return stateOf(n.opt.Data, nk)
}

// BiomeID resolves a biome name to its registry ID (fallback when unknown).
func (n *Native) BiomeID(name key.Key, fallback uint16) uint16 {
	if id, ok := n.biomeIDs[normalizeKey(name)]; ok {
		return id
	}
	return fallback
}

// Generate implements port.Generator for Overworld, Nether (128 or 256 high), and The End.
func (n *Native) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
	}
	if d == nil {
		return nil, nil, errors.New("worldgen: nil dimension")
	}

	switch d.Key {
	case keyOverworld:
		if d.MinY == overworldMinY && d.Height() == overworldHeight {
			return n.generateOverworld(ctx, d, p)
		}
	case keyNether:
		if d.MinY == 0 {
			switch d.Height() {
			case 128:
				return n.nether128.Generate(ctx, d, p)
			case 256:
				return n.nether256.Generate(ctx, d, p)
			}
		}
	case keyEnd:
		if d.MinY == 0 && d.Height() == 256 {
			return n.end.Generate(ctx, d, p)
		}
	}

	if n.fallback != nil {
		return n.fallback.Generate(ctx, d, p)
	}
	return nil, nil, fmt.Errorf("worldgen: no generator for dimension %q (minY=%d height=%d)",
		string(d.Key), d.MinY, d.Height())
}

func (n *Native) generateOverworld(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
	}

	bufp := n.bufPool.Get().(*[]uint16)
	buf := *bufp
	blocks := buf[:scratchBlocks]
	biomes := buf[scratchBlocks:scratchLen]

	// 1. Terrain + 6D biomes
	n.overworld.GenerateIntoBuffers(p, blocks, biomes)
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			n.bufPool.Put(bufp)
			return nil, nil, err
		}
	}

	// 2. Cross-chunk cave & canyon carving
	if n.carver != nil {
		n.carver.CarveBuffers(p, blocks)
		if ctx != nil {
			if err := ctx.Err(); err != nil {
				n.bufPool.Put(bufp)
				return nil, nil, err
			}
		}
	}

	// 3. Ores, biome trees & surface flora
	if n.placer != nil {
		n.placer.DecorateBuffers(p, blocks, biomes)
		if ctx != nil {
			if err := ctx.Err(); err != nil {
				n.bufPool.Put(bufp)
				return nil, nil, err
			}
		}
	}

	col := d.NewColumn(p)
	if col == nil {
		n.bufPool.Put(bufp)
		return nil, nil, errors.New("worldgen: dimension returned a nil column")
	}

	sections := int(d.Sections)
	if sections > overworldSections {
		sections = overworldSections
	}

	// 4. Fill block sections (skip uniform-air sections only when Air == 0).
	arrp := n.arrPool.Get().(*[world.Volume]uint16)
	for i := 1; i <= sections; i++ {
		off := (i - 1) * world.Volume
		seg := blocks[off : off+world.Volume]

		if n.airIsZero {
			air := true
			for _, v := range seg {
				if v != 0 {
					air = false
					break
				}
			}
			if air {
				continue
			}
		}

		copy(arrp[:], seg)
		if err := col.Fill(i, arrp); err != nil {
			col.Release()
			n.arrPool.Put(arrp)
			n.bufPool.Put(bufp)
			return nil, nil, fmt.Errorf("worldgen: fill section %d: %w", i, err)
		}
	}
	n.arrPool.Put(arrp)

	// 5. Fill biome sections (supports both BiomeSize == 64 and MC 26.4.1 BiomeSize == 4096).
	if d.BiomeSize() == world.Volume {
		b4 := n.bio4Pool.Get().(*[world.Volume]uint16)
		for i := 1; i <= sections; i++ {
			off := (i - 1) * biomeCellsPerSection
			quart := biomes[off : off+biomeCellsPerSection]
			for ly := 0; ly < 16; ly++ {
				byOff := (ly >> 2) << 4
				yOff := ly << 8
				for lz := 0; lz < 16; lz++ {
					bzOff := byOff | ((lz >> 2) << 2)
					zOff := yOff | (lz << 4)
					for lx := 0; lx < 16; lx++ {
						b4[zOff|lx] = quart[bzOff|(lx>>2)]
					}
				}
			}
			if err := col.FillBiomes(i, b4[:]); err != nil {
				col.Release()
				n.bio4Pool.Put(b4)
				n.bufPool.Put(bufp)
				return nil, nil, fmt.Errorf("worldgen: fill biomes section %d: %w", i, err)
			}
		}
		n.bio4Pool.Put(b4)
	} else {
		for i := 1; i <= sections; i++ {
			off := (i - 1) * biomeCellsPerSection
			if err := col.FillBiomes(i, biomes[off:off+biomeCellsPerSection]); err != nil {
				col.Release()
				n.bufPool.Put(bufp)
				return nil, nil, fmt.Errorf("worldgen: fill biomes section %d: %w", i, err)
			}
		}
	}

	col.BuildHeights()
	n.bufPool.Put(bufp)
	return col, nil, nil
}

// Locate implements port.Locator. Biomes in Overworld, Nether, and The End are
// located via fast spiral search over the native climate/biome generators
// (supporting both individual biome keys and #tag searches); structures and
// custom dimensions delegate to Fallback.
func (n *Native) Locate(ctx context.Context, d *world.Dimension, s port.Search) (*port.Spot, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	if d == nil {
		return nil, errors.New("worldgen: Locate: nil dimension")
	}
	if !s.Biome {
		if loc, ok := n.fallback.(port.Locator); ok {
			return loc.Locate(ctx, d, s)
		}
		return nil, nil
	}

	var (
		dimSet   map[uint16]struct{}
		sampleFn func(x, z int32, hint *int32) uint16
	)
	switch d.Key {
	case keyOverworld:
		dimSet = n.owBiomeSet
		sampleFn = func(x, z int32, hint *int32) uint16 {
			id, nh := n.overworld.BiomeAtWithHint(x, z, *hint)
			*hint = nh
			return id
		}
	case keyNether:
		dimSet = n.netherBiomeSet
		sampleFn = func(x, z int32, _ *int32) uint16 {
			return n.nether256.BiomeAt(x, z)
		}
	case keyEnd:
		dimSet = n.endBiomeSet
		sampleFn = func(x, z int32, _ *int32) uint16 {
			return n.end.BiomeAt(x, z)
		}
	default:
		if loc, ok := n.fallback.(port.Locator); ok {
			return loc.Locate(ctx, d, s)
		}
		return nil, nil
	}

	targets := n.resolveBiomeTargets(s.Name, dimSet)
	if len(targets) == 0 {
		return nil, nil
	}

	fx := int64(s.From.X)
	fz := int64(s.From.Z)
	hint := int32(-1)
	checks := 0

	check := func(x64, z64 int64) (*port.Spot, error) {
		if x64 < math.MinInt32 || x64 > math.MaxInt32 || z64 < math.MinInt32 || z64 > math.MaxInt32 {
			return nil, nil
		}
		checks++
		if checks&31 == 0 && ctx != nil {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		x, z := int32(x64), int32(z64)
		id := sampleFn(x, z, &hint)
		if _, ok := targets[id]; ok {
			name := n.biomeNames[id]
			if name == "" {
				name = normalizeKey(key.Key(strings.TrimPrefix(s.Name, "#")))
			}
			return &port.Spot{At: geom.BlockPos{X: x, Y: 64, Z: z}, Name: name}, nil
		}
		return nil, nil
	}

	if spot, err := check(fx, fz); spot != nil || err != nil {
		return spot, err
	}

	for ring := int64(1); ring <= locateMaxRings; ring++ {
		if ctx != nil {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		rad := ring * locateStep
		for x := fx - rad; x <= fx+rad; x += locateStep {
			if spot, err := check(x, fz-rad); spot != nil || err != nil {
				return spot, err
			}
			if spot, err := check(x, fz+rad); spot != nil || err != nil {
				return spot, err
			}
		}
		for z := fz - rad + locateStep; z <= fz+rad-locateStep; z += locateStep {
			if spot, err := check(fx-rad, z); spot != nil || err != nil {
				return spot, err
			}
			if spot, err := check(fx+rad, z); spot != nil || err != nil {
				return spot, err
			}
		}
	}
	return nil, nil
}

func (n *Native) resolveBiomeTargets(query string, dimSet map[uint16]struct{}) map[uint16]struct{} {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil
	}
	out := make(map[uint16]struct{}, 4)
	if strings.HasPrefix(q, "#") {
		tagKey := normalizeKey(key.Key(strings.TrimPrefix(q, "#")))
		if tags := n.opt.Data.Tags[biomeRegistryKey]; tags != nil {
			for _, id := range tags[tagKey] {
				u := uint16(id)
				if _, ok := dimSet[u]; ok {
					out[u] = struct{}{}
				}
			}
		}
		return out
	}
	if id, ok := n.biomeIDs[normalizeKey(key.Key(q))]; ok {
		if _, inDim := dimSet[id]; inDim {
			out[id] = struct{}{}
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Optional capability forwarding (preserves all helper features)
// ---------------------------------------------------------------------------

func (n *Native) Treasure(ctx context.Context, d *world.Dimension, w port.Treasure) (*port.Found, error) {
	if tr, ok := n.fallback.(port.Treasurer); ok {
		return tr.Treasure(ctx, d, w)
	}
	return nil, nil
}

func (n *Native) Paint(ctx context.Context, d *world.Dimension, w port.Painting) (*port.Painted, error) {
	if p, ok := n.fallback.(port.Painter); ok {
		return p.Paint(ctx, d, w)
	}
	return nil, errors.ErrUnsupported
}

func (n *Native) Fix(ctx context.Context, kind port.OldKind, from int32, data []byte) ([]byte, error) {
	if f, ok := n.fallback.(port.Fixer); ok {
		return f.Fix(ctx, kind, from, data)
	}
	return nil, errors.ErrUnsupported
}

func (n *Native) Remake(ctx context.Context, d *world.Dimension, seed *int64, p geom.ChunkPos) (*world.Column, error) {
	if seed == nil {
		col, _, err := n.Generate(ctx, d, p)
		return col, err
	}
	if r, ok := n.fallback.(port.Remaker); ok {
		return r.Remake(ctx, d, seed, p)
	}
	return nil, errors.ErrUnsupported
}

func (n *Native) Structure(ctx context.Context, from int32, data []byte) ([]byte, error) {
	if r, ok := n.fallback.(port.Renewer); ok {
		return r.Structure(ctx, from, data)
	}
	return nil, errors.ErrUnsupported
}

// Origin implements chunks.Seeker by delegating spawn origin lookup to Fallback.
func (n *Native) Origin(ctx context.Context, d *world.Dimension) (geom.ChunkPos, error) {
	type seeker interface {
		Origin(context.Context, *world.Dimension) (geom.ChunkPos, error)
	}
	if s, ok := n.fallback.(seeker); ok {
		return s.Origin(ctx, d)
	}
	return geom.ChunkPos{}, nil
}

// ---------------------------------------------------------------------------
// Multi-world Router (authoritative per-world seed from level.dat / AddWorld)
// ---------------------------------------------------------------------------

// Router routes per-dimension chunk generation and /locate calls to per-world
// *Native generators initialized with each world's authoritative level.dat
// seed and AntiSeedCrack setting, while forwarding all other operations to
// Fallback.
type Router struct {
	data     *registry.Data
	fallback port.Generator

	mu     sync.RWMutex
	worlds map[key.Key]*Native
}

var (
	_ port.Generator = (*Router)(nil)
	_ port.Locator   = (*Router)(nil)
	_ port.Treasurer = (*Router)(nil)
	_ port.Painter   = (*Router)(nil)
	_ port.Fixer     = (*Router)(nil)
	_ port.Remaker   = (*Router)(nil)
	_ port.Renewer   = (*Router)(nil)
)

// NewRouter creates a multi-world native generator router backed by fallback.
func NewRouter(data *registry.Data, fallback port.Generator) *Router {
	return &Router{
		data:     data,
		fallback: fallback,
		worlds:   make(map[key.Key]*Native),
	}
}

// Register creates and binds a *Native generator for dimKey using its
// authoritative seed and AntiSeedCrack flag.
func (r *Router) Register(dimKey key.Key, seed int64, antiSeedCrack bool) error {
	nat, err := New(Options{
		Seed:          seed,
		Data:          r.data,
		AntiSeedCrack: antiSeedCrack,
		Carve:         true,
		Decorate:      true,
		Fallback:      r.fallback,
	})
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.worlds[dimKey] = nat
	r.mu.Unlock()
	return nil
}

// Drop removes a world's native generator when the world is unloaded.
func (r *Router) Drop(dimKey key.Key) {
	r.mu.Lock()
	delete(r.worlds, dimKey)
	r.mu.Unlock()
}

func (r *Router) of(d *world.Dimension) *Native {
	if d == nil {
		return nil
	}
	r.mu.RLock()
	nat := r.worlds[d.Key]
	r.mu.RUnlock()
	return nat
}

func (r *Router) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	if nat := r.of(d); nat != nil {
		return nat.Generate(ctx, d, p)
	}
	if r.fallback != nil {
		return r.fallback.Generate(ctx, d, p)
	}
	return nil, nil, errors.New("worldgen: no generator registered for dimension")
}

func (r *Router) Locate(ctx context.Context, d *world.Dimension, s port.Search) (*port.Spot, error) {
	if nat := r.of(d); nat != nil {
		return nat.Locate(ctx, d, s)
	}
	if loc, ok := r.fallback.(port.Locator); ok {
		return loc.Locate(ctx, d, s)
	}
	return nil, nil
}

func (r *Router) Treasure(ctx context.Context, d *world.Dimension, w port.Treasure) (*port.Found, error) {
	if tr, ok := r.fallback.(port.Treasurer); ok {
		return tr.Treasure(ctx, d, w)
	}
	return nil, nil
}

func (r *Router) Paint(ctx context.Context, d *world.Dimension, w port.Painting) (*port.Painted, error) {
	if p, ok := r.fallback.(port.Painter); ok {
		return p.Paint(ctx, d, w)
	}
	return nil, errors.ErrUnsupported
}

func (r *Router) Fix(ctx context.Context, kind port.OldKind, from int32, data []byte) ([]byte, error) {
	if f, ok := r.fallback.(port.Fixer); ok {
		return f.Fix(ctx, kind, from, data)
	}
	return nil, errors.ErrUnsupported
}

func (r *Router) Remake(ctx context.Context, d *world.Dimension, seed *int64, p geom.ChunkPos) (*world.Column, error) {
	if nat := r.of(d); nat != nil {
		return nat.Remake(ctx, d, seed, p)
	}
	if rm, ok := r.fallback.(port.Remaker); ok {
		return rm.Remake(ctx, d, seed, p)
	}
	return nil, errors.ErrUnsupported
}

func (r *Router) Structure(ctx context.Context, from int32, data []byte) ([]byte, error) {
	if rn, ok := r.fallback.(port.Renewer); ok {
		return rn.Structure(ctx, from, data)
	}
	return nil, errors.ErrUnsupported
}

func (r *Router) Origin(ctx context.Context, d *world.Dimension) (geom.ChunkPos, error) {
	type seeker interface {
		Origin(context.Context, *world.Dimension) (geom.ChunkPos, error)
	}
	if s, ok := r.fallback.(seeker); ok {
		return s.Origin(ctx, d)
	}
	return geom.ChunkPos{}, nil
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func normalizeKey(k key.Key) key.Key {
	s := strings.TrimSpace(string(k))
	if s == "" {
		return ""
	}
	if !strings.Contains(s, ":") {
		return key.Key("minecraft:" + s)
	}
	return key.Key(s)
}

func stateOf(d *registry.Data, name key.Key) uint16 {
	if d == nil {
		return 0
	}
	id := d.ID(blockRegistryKey, normalizeKey(name))
	if id == registry.None {
		return 0
	}
	idx := int(id)
	if idx < 0 || idx >= len(d.Blocks) {
		return 0
	}
	return uint16(d.Blocks[idx].Default)
}

func idSet(ids ...uint16) map[uint16]struct{} {
	m := make(map[uint16]struct{}, len(ids))
	for _, id := range ids {
		m[id] = struct{}{}
	}
	return m
}

var usedBlockKeys = [...]key.Key{
	"minecraft:air",
	"minecraft:stone",
	"minecraft:deepslate",
	"minecraft:bedrock",
	"minecraft:water",
	"minecraft:lava",
	"minecraft:grass_block",
	"minecraft:dirt",
	"minecraft:sand",
	"minecraft:sandstone",
	"minecraft:gravel",
	"minecraft:snow_block",
	"minecraft:terracotta",
	"minecraft:netherrack",
	"minecraft:soul_sand",
	"minecraft:soul_soil",
	"minecraft:crimson_nylium",
	"minecraft:warped_nylium",
	"minecraft:basalt",
	"minecraft:blackstone",
	"minecraft:end_stone",
	"minecraft:coal_ore",
	"minecraft:deepslate_coal_ore",
	"minecraft:iron_ore",
	"minecraft:deepslate_iron_ore",
	"minecraft:copper_ore",
	"minecraft:deepslate_copper_ore",
	"minecraft:gold_ore",
	"minecraft:deepslate_gold_ore",
	"minecraft:redstone_ore",
	"minecraft:deepslate_redstone_ore",
	"minecraft:diamond_ore",
	"minecraft:deepslate_diamond_ore",
	"minecraft:lapis_ore",
	"minecraft:deepslate_lapis_ore",
	"minecraft:oak_log",
	"minecraft:oak_leaves",
	"minecraft:birch_log",
	"minecraft:birch_leaves",
	"minecraft:spruce_log",
	"minecraft:spruce_leaves",
	"minecraft:cactus",
	"minecraft:short_grass",
	"minecraft:poppy",
	"minecraft:dandelion",
	"minecraft:dead_bush",
}
