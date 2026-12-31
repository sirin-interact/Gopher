// Package worldgen adapts Gopher's pure-Go world generation engine
// (internal/domain/worldgen) onto the application ports port.Generator and
// port.Locator.
//
// The adapter is responsible for:
//
//   - resolving REAL block default-state IDs and biome IDs from a
//     *registry.Data (gracefully degrading to 0 / caller fallbacks when a
//     minimal test registry is supplied),
//   - wiring the Anti-SeedCracker SeedShield (enabled by default),
//   - running the whole Overworld pipeline (terrain -> carve -> decorate ->
//     column fill -> height build) in ONE fused pass over pooled scratch
//     buffers, so sections are never unpacked and repacked,
//   - dispatching Nether / End / custom dimensions to their dedicated
//     generators (or an optional user supplied fallback).
//
// Imports are restricted to the Go standard library, internal/app/* and
// internal/domain/* packages. No unsafe, no third-party code.
package worldgen

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	wg "github.com/sirin-interact/gopher/internal/domain/worldgen"
)

// Compile-time interface assertions.
var (
	_ port.Generator = (*Native)(nil)
	_ port.Locator   = (*Native)(nil)
)

// Dimension keys understood natively by this adapter.
const (
	keyOverworld = "minecraft:overworld"
	keyNether    = "minecraft:the_nether"
	keyEnd       = "minecraft:the_end"

	biomeRegistryKey = "minecraft:worldgen/biome"
	blockRegistryKey = "minecraft:block"
)

// Overworld geometry.
const (
	overworldMinY     int32 = -64
	overworldHeight   int32 = 384
	overworldSeaLevel int32 = 63
	overworldSections       = 24

	// biomeCellsPerSection is the 4x4x4 biome grid resolution (4*4*4 = 64).
	biomeCellsPerSection = 64
)

// Scratch geometry: one pooled []uint16 holding every block cell of every
// section followed by every biome cell of every section.
const (
	scratchBlocks = overworldSections * world.Volume
	scratchLen    = scratchBlocks + overworldSections*biomeCellsPerSection
)

// /locate tuning.
const (
	locateStep  = 32
	locateRings = 200
	locateSpotY = 64
)

// Options configures a Native generator.
type Options struct {
	Seed          int64
	Data          *registry.Data
	AntiSeedCrack bool           // defaults to true when using DefaultOptions; disables SeedShield only when false
	SeedPepper    []byte         // optional secret HMAC pepper for Anti-SeedCracker
	Carve         bool           // run WorldCarver on Overworld chunks
	Decorate      bool           // run FeaturePlacer (ores, trees, flora) on Overworld chunks
	Fallback      port.Generator // optional fallback for custom dimensions or structure /locate
}

// DefaultOptions returns the canonical Overworld configuration: Anti-SeedCracker
// on, carving and decoration on.
func DefaultOptions(seed int64, data *registry.Data) Options {
	return Options{
		Seed:          seed,
		Data:          data,
		AntiSeedCrack: true,
		Carve:         true,
		Decorate:      true,
	}
}

// Native is the concrete port.Generator / port.Locator implementation.
//
// All fields are immutable after New, and every mutable resource (scratch
// buffers) is pooled, so Native is safe for concurrent use.
type Native struct {
	opt      Options
	shield   *wg.SeedShield
	overworld *wg.ChunkGenerator
	carver   *wg.WorldCarver
	placer   *wg.FeaturePlacer
	nether   *wg.NetherGenerator
	end      *wg.EndGenerator

	fallback port.Generator
	locator  port.Locator

	// Resolved registries.
	states     map[key.Key]uint16 // block name -> default state id
	biomeIDs   map[key.Key]uint16 // biome name -> biome id
	biomeNames map[uint16]key.Key // biome id -> biome name

	// Pools. Both store pointer types so Put never boxes an allocation.
	bufPool sync.Pool // *[]uint16
	arrPool sync.Pool // *[world.Volume]uint16
}

// New validates opt and builds every sub-generator.
func New(opt Options) (*Native, error) {
	if opt.Data == nil {
		return nil, errors.New("worldgen: Options.Data is required")
	}

	shield := wg.NewSeedShield(opt.Seed, wg.SeedShieldConfig{
		Disable: !opt.AntiSeedCrack,
		Pepper:  opt.SeedPepper,
	})

	n := &Native{
		opt:        opt,
		shield:     shield,
		fallback:   opt.Fallback,
		states:     make(map[key.Key]uint16, len(requiredBlocks)),
		biomeIDs:   make(map[key.Key]uint16, 128),
		biomeNames: make(map[uint16]key.Key, 128),
	}
	if l, ok := opt.Fallback.(port.Locator); ok && l != nil {
		n.locator = l
	}

	// --- block default states -------------------------------------------------
	for _, name := range requiredBlocks {
		n.states[name] = stateOf(opt.Data, name)
	}

	// --- biomes ---------------------------------------------------------------
	if reg, ok := opt.Data.Reg[biomeRegistryKey]; ok {
		for _, k := range reg.Keys {
			id := reg.ID(k)
			if id == registry.None {
				continue
			}
			u := uint16(id)
			n.biomeIDs[k] = u
			n.biomeNames[u] = k
		}
	}

	// --- sub generators -------------------------------------------------------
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

	n.nether, err = wg.NewNetherGenerator(wg.NetherConfig{
		Seed:    shield.DeriveSeed64(wg.DomainNether),
		MinY:    0,
		Height:  128,
		LavaSea: 31,
		Blocks: wg.NetherBlocks{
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
		},
		Biomes: wg.NetherBiomes{
			NetherWastes:   bio("minecraft:nether_wastes"),
			SoulSandValley: bio("minecraft:soul_sand_valley"),
			CrimsonForest:  bio("minecraft:crimson_forest"),
			WarpedForest:   bio("minecraft:warped_forest"),
			BasaltDeltas:   bio("minecraft:basalt_deltas"),
		},
	})
	if err != nil {
		return nil, err
	}

	n.end, err = wg.NewEndGenerator(wg.EndConfig{
		Seed:   shield.DeriveSeed64(wg.DomainEnd),
		MinY:   0,
		Height: 256,
		Blocks: wg.EndBlocks{
			Air:      owBlocks.Air,
			EndStone: st("minecraft:end_stone"),
		},
		Biomes: wg.EndBiomes{
			TheEnd:          bio("minecraft:the_end"),
			EndHighlands:    bio("minecraft:end_highlands"),
			EndMidlands:     bio("minecraft:end_midlands"),
			SmallEndIslands: bio("minecraft:small_end_islands"),
			EndBarrens:      bio("minecraft:end_barrens"),
		},
	})
	if err != nil {
		return nil, err
	}

	// --- pools ----------------------------------------------------------------
	n.bufPool.New = func() any {
		b := make([]uint16, scratchLen)
		return &b
	}
	n.arrPool.New = func() any {
		a := new([world.Volume]uint16)
		return a
	}

	return n, nil
}

// Shield exposes the Anti-SeedCracker shield used by this generator.
func (n *Native) Shield() *wg.SeedShield { return n.shield }

// BlockState resolves a block name to its default state ID (0 when unknown).
func (n *Native) BlockState(name key.Key) uint16 {
	if id, ok := n.states[normalizeKey(name)]; ok {
		return id
	}
	return stateOf(n.opt.Data, name)
}

// BiomeID resolves a biome name to its registry ID (fallback when unknown).
func (n *Native) BiomeID(name key.Key, fallback uint16) uint16 {
	if id, ok := n.biomeIDs[normalizeKey(name)]; ok {
		return id
	}
	return fallback
}

// Generate implements port.Generator.
func (n *Native) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	if d == nil {
		return nil, nil, errors.New("worldgen: nil dimension")
	}

	switch d.Key {
	case keyOverworld:
		if d.MinY == overworldMinY && d.Height() == overworldHeight {
			return n.generateOverworld(d, p)
		}
	case keyNether:
		if d.MinY == 0 && d.Height() == 128 {
			return n.nether.Generate(ctx, d, p)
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

// generateOverworld runs terrain, carving and decoration into pooled scratch
// buffers and fills the column exactly once.
func (n *Native) generateOverworld(d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	if err := ctxNoop(); err != nil {
		return nil, nil, err
	}

	bufp := n.bufPool.Get().(*[]uint16)
	buf := *bufp
	blocks := buf[:scratchBlocks]
	biomes := buf[scratchBlocks:scratchLen]

	col := d.NewColumn(p)
	if col == nil {
		n.bufPool.Put(bufp)
		return nil, nil, errors.New("worldgen: dimension returned a nil column")
	}

	sections := int(d.Sections)
	if sections > overworldSections {
		sections = overworldSections
	}
	if sections < 0 {
		sections = 0
	}

	// 1. terrain
	n.overworld.GenerateIntoBuffers(p, blocks, biomes)

	// 2. carving
	if n.carver != nil {
		n.carver.CarveBuffers(p, blocks)
	}

	// 3. decoration
	if n.placer != nil {
		n.placer.DecorateBuffers(p, blocks, biomes)
	}

	// 4. fill blocks (skip uniform-air sections entirely)
	arrp := n.arrPool.Get().(*[world.Volume]uint16)
	arr := arrp
	for i := 1; i <= sections; i++ {
		off := (i - 1) * world.Volume
		seg := blocks[off : off+world.Volume]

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

		copy(arr[:], seg)
		if err := col.Fill(i, arr); err != nil {
			col.Release()
			n.arrPool.Put(arrp)
			n.bufPool.Put(bufp)
			return nil, nil, fmt.Errorf("worldgen: fill section %d: %w", i, err)
		}
	}
	n.arrPool.Put(arrp)

	// 5. fill biomes
	for i := 1; i <= sections; i++ {
		off := (i - 1) * biomeCellsPerSection
		if err := col.FillBiomes(i, biomes[off:off+biomeCellsPerSection]); err != nil {
			col.Release()
			n.bufPool.Put(bufp)
			return nil, nil, fmt.Errorf("worldgen: fill biomes %d: %w", i, err)
		}
	}

	// 6. heights
	col.BuildHeights()

	n.bufPool.Put(bufp)
	return col, nil, nil
}

// Locate implements port.Locator.
func (n *Native) Locate(ctx context.Context, d *world.Dimension, s port.Search) (*port.Spot, error) {
	if !s.Biome {
		if n.locator != nil {
			return n.locator.Locate(ctx, d, s)
		}
		return nil, nil
	}

	target := normalizeKey(key.Key(s.Name))
	id, ok := n.biomeIDs[target]
	if !ok {
		if n.locator != nil {
			return n.locator.Locate(ctx, d, s)
		}
		return nil, nil
	}

	fx, fz := int32(s.From.X), int32(s.From.Z)

	// Ring 0.
	if n.overworld.BiomeAt(fx, fz) == id {
		return &port.Spot{At: geom.BlockPos{X: fx, Y: locateSpotY, Z: fz}, Name: n.biomeNames[id]}, nil
	}

	// Outward square spiral, step 32, up to 6400 blocks (200 rings).
	for ring := 1; ring <= locateRings; ring++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		rad := int32(ring * locateStep)

		for dz := -rad; dz <= rad; dz += locateStep {
			if n.overworld.BiomeAt(fx+rad, fz+dz) == id {
				return &port.Spot{At: geom.BlockPos{X: fx + rad, Y: locateSpotY, Z: fz + dz}, Name: n.biomeNames[id]}, nil
			}
			if n.overworld.BiomeAt(fx-rad, fz+dz) == id {
				return &port.Spot{At: geom.BlockPos{X: fx - rad, Y: locateSpotY, Z: fz + dz}, Name: n.biomeNames[id]}, nil
			}
			if dz != -rad && dz != rad {
				if n.overworld.BiomeAt(fx+dz, fz+rad) == id {
					return &port.Spot{At: geom.BlockPos{X: fx + dz, Y: locateSpotY, Z: fz + rad}, Name: n.biomeNames[id]}, nil
				}
				if n.overworld.BiomeAt(fx+dz, fz-rad) == id {
					return &port.Spot{At: geom.BlockPos{X: fx + dz, Y: locateSpotY, Z: fz - rad}, Name: n.biomeNames[id]}, nil
				}
			}
		}
	}

	if n.locator != nil {
		return n.locator.Locate(ctx, d, s)
	}
	return nil, nil
}

// ---------------------------------------------------------------------------
// registry helpers
// ---------------------------------------------------------------------------

// blockRegistries are probed in order so that minimal / renamed test
// registries still resolve.
var blockRegistries = [...]key.Key{
	blockRegistryKey,
	"minecraft:block_state",
	"minecraft:state",
}

// normalizeKey adds the "minecraft:" namespace when one is missing.
func normalizeKey(name key.Key) key.Key {
	if name == "" {
		return name
	}
	for i := 0; i < len(name); i++ {
		if name[i] == ':' {
			return name
		}
	}
	return key.Key("minecraft:" + string(name))
}

// stateOf resolves the default block state ID for name, returning 0 when the
// registry (or the entry) is missing so minimal test registries keep working.
func stateOf(d *registry.Data, name key.Key) uint16 {
	if d == nil {
		return 0
	}
	n := normalizeKey(name)
	for _, reg := range blockRegistries {
		id := d.ID(reg, n)
		if id == registry.None {
			continue
		}
		if int(id) < len(d.Blocks) {
			return uint16(d.Blocks[id].Default)
		}
	}
	return 0
}

// biomeOf resolves a biome registry ID, falling back to fallback when the
// biome registry or the entry is missing.
func biomeOf(d *registry.Data, name key.Key, fallback uint16) uint16 {
	if d == nil {
		return fallback
	}
	reg, ok := d.Reg[biomeRegistryKey]
	if !ok {
		return fallback
	}
	id := reg.ID(normalizeKey(name))
	if id == registry.None {
		return fallback
	}
	return uint16(id)
}

// ctxNoop is a tiny indirection keeping the hot path free of a nil-context
// branch at every call site.
func ctxNoop() error { return nil }

// requiredBlocks lists every block the adapter resolves up front. Missing
// entries degrade to state 0 (air) instead of failing construction.
var requiredBlocks = [...]key.Key{
	"minecraft:air", "minecraft:stone", "minecraft:bedrock",
	"minecraft:water", "minecraft:lava",
	"minecraft:granite", "minecraft:diorite", "minecraft:andesite", "minecraft:deepslate",
	"minecraft:dirt", "minecraft:grass_block", "minecraft:sand", "minecraft:gravel",
	"minecraft:sandstone", "minecraft:obsidian", "minecraft:netherrack", "minecraft:end_stone",
	"minecraft:coal_ore", "minecraft:iron_ore", "minecraft:copper_ore", "minecraft:gold_ore",
	"minecraft:redstone_ore", "minecraft:lapis_ore", "minecraft:emerald_ore", "minecraft:diamond_ore",
	"minecraft:deepslate_coal_ore", "minecraft:deepslate_iron_ore", "minecraft:deepslate_copper_ore",
	"minecraft:deepslate_gold_ore", "minecraft:deepslate_redstone_ore", "minecraft:deepslate_lapis_ore",
	"minecraft:deepslate_emerald_ore", "minecraft:deepslate_diamond_ore",
	"minecraft:nether_gold_ore", "minecraft:nether_quartz_ore", "minecraft:ancient_debris",
	"minecraft:oak_log", "minecraft:spruce_log", "minecraft:birch_log", "minecraft:jungle_log",
	"minecraft:oak_leaves", "minecraft:spruce_leaves",
	"minecraft:short_grass", "minecraft:tall_grass", "minecraft:fern", "minecraft:large_fern",
	"minecraft:poppy", "minecraft:dandelion",
}
