package worldgen

import (
	"context"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

func testAdapterRegistry() *registry.Data {
	blocks := []key.Key{
		"minecraft:air", "minecraft:stone", "minecraft:deepslate", "minecraft:bedrock",
		"minecraft:water", "minecraft:lava", "minecraft:grass_block", "minecraft:dirt",
		"minecraft:sand", "minecraft:sandstone", "minecraft:gravel", "minecraft:snow_block",
		"minecraft:terracotta", "minecraft:netherrack", "minecraft:soul_sand", "minecraft:soul_soil",
		"minecraft:crimson_nylium", "minecraft:warped_nylium", "minecraft:basalt", "minecraft:blackstone",
		"minecraft:end_stone", "minecraft:coal_ore", "minecraft:deepslate_coal_ore", "minecraft:iron_ore",
		"minecraft:deepslate_iron_ore", "minecraft:copper_ore", "minecraft:deepslate_copper_ore",
		"minecraft:gold_ore", "minecraft:deepslate_gold_ore", "minecraft:redstone_ore",
		"minecraft:deepslate_redstone_ore", "minecraft:diamond_ore", "minecraft:deepslate_diamond_ore",
		"minecraft:lapis_ore", "minecraft:deepslate_lapis_ore", "minecraft:oak_log", "minecraft:oak_leaves",
		"minecraft:birch_log", "minecraft:birch_leaves", "minecraft:spruce_log", "minecraft:spruce_leaves",
		"minecraft:cactus", "minecraft:short_grass", "minecraft:poppy", "minecraft:dandelion",
		"minecraft:dead_bush",
	}
	biomes := []key.Key{
		"minecraft:plains", "minecraft:forest", "minecraft:desert", "minecraft:taiga",
		"minecraft:snowy_plains", "minecraft:windswept_hills", "minecraft:ocean", "minecraft:deep_ocean",
		"minecraft:river", "minecraft:badlands", "minecraft:nether_wastes", "minecraft:soul_sand_valley",
		"minecraft:crimson_forest", "minecraft:warped_forest", "minecraft:basalt_deltas",
		"minecraft:the_end", "minecraft:end_highlands", "minecraft:end_midlands",
		"minecraft:small_end_islands", "minecraft:end_barrens",
	}
	mkReg := func(keys []key.Key) *registry.Registry {
		r := &registry.Registry{Keys: keys, ByKey: make(map[key.Key]registry.ID, len(keys))}
		for i, k := range keys {
			r.ByKey[k] = registry.ID(i)
		}
		return r
	}
	d := &registry.Data{
		Fluids:    []registry.FluidState{{}, {}},
		BiomeSize: 64,
		Blocks:    make([]registry.Block, len(blocks)),
		States:    make([]registry.StateInfo, len(blocks)),
		Reg: map[key.Key]*registry.Registry{
			"minecraft:block":             mkReg(blocks),
			"minecraft:fluid":             mkReg([]key.Key{"minecraft:empty", "minecraft:water", "minecraft:lava"}),
			"minecraft:block_entity_type": mkReg([]key.Key{"minecraft:chest"}),
			"minecraft:worldgen/biome":    mkReg(biomes),
		},
	}
	for i := range blocks {
		d.Blocks[i] = registry.Block{Default: registry.State(i)}
		if i == 0 {
			d.States[i] = registry.StateInfo{Flags: registry.Air}
		} else {
			d.States[i] = registry.StateInfo{Block: registry.ID(i), Heightmaps: 0x3F}
		}
	}
	return d
}

var adapterArena = sync.OnceValues(func() (*offheap.Arena[world.Class, world.Ref], error) {
	return offheap.New[world.Class, world.Ref](1<<30, nil)
})

func testAdapterDim(tb testing.TB, d *registry.Data, dimKey key.Key, minY, sections int32) (*world.Dimension, func()) {
	tb.Helper()
	states, err := world.NewStates(d)
	if err != nil {
		tb.Fatal(err)
	}
	slots, err := adapterArena()
	if err != nil {
		tb.Fatal(err)
	}
	dim := &world.Dimension{Key: dimKey, MinY: minY, Sections: sections, SkyLight: dimKey == "minecraft:overworld"}
	if err := dim.Bind(slots, states); err != nil {
		tb.Fatal(err)
	}
	return dim, slots.Reclaim
}

func TestNativeAdapterAllDimensionsAndAntiSeedCrack(t *testing.T) {
	data := testAdapterRegistry()

	// DefaultOptions MUST have AntiSeedCrack enabled!
	opt := DefaultOptions(123456789, data)
	if !opt.AntiSeedCrack {
		t.Fatal("DefaultOptions must enable AntiSeedCrack by default")
	}

	nativeOn, err := New(opt)
	if err != nil {
		t.Fatal(err)
	}
	if !nativeOn.Shield().Enabled() {
		t.Fatal("expected SeedShield enabled")
	}

	optOff := opt
	optOff.AntiSeedCrack = false
	nativeOff, err := New(optOff)
	if err != nil {
		t.Fatal(err)
	}
	if nativeOff.Shield().Enabled() {
		t.Fatal("expected SeedShield disabled when AntiSeedCrack=false")
	}

	// Overworld: full fused pipeline (terrain + carver + ores/trees/flora)
	owDim, reclaimOW := testAdapterDim(t, data, "minecraft:overworld", -64, 24)
	defer reclaimOW()
	owCol, _, err := nativeOn.Generate(context.Background(), owDim, geom.ChunkPos{X: 0, Z: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer owCol.Release()

	owColOff, _, err := nativeOff.Generate(context.Background(), owDim, geom.ChunkPos{X: 0, Z: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer owColOff.Release()

	// Shielded vs unshielded bedrock layers at y=-63..-60 MUST differ!
	bedrockDiffs := 0
	for y := int32(-63); y <= -60; y++ {
		for z := range int32(16) {
			for x := range int32(16) {
				if owCol.Get(x, y, z) != owColOff.Get(x, y, z) {
					bedrockDiffs++
				}
			}
		}
	}
	if bedrockDiffs == 0 {
		t.Fatal("expected AntiSeedCrack ON vs OFF to produce different bedrock patterns")
	}

	// Nether
	netherDim, reclaimN := testAdapterDim(t, data, "minecraft:the_nether", 0, 8)
	defer reclaimN()
	nCol, _, err := nativeOn.Generate(context.Background(), netherDim, geom.ChunkPos{X: 1, Z: -1})
	if err != nil {
		t.Fatal(err)
	}
	defer nCol.Release()

	// The End
	endDim, reclaimE := testAdapterDim(t, data, "minecraft:the_end", 0, 16)
	defer reclaimE()
	eCol, _, err := nativeOn.Generate(context.Background(), endDim, geom.ChunkPos{X: 0, Z: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer eCol.Release()

	// Fast /locate biome via port.Locator
	spot, err := nativeOn.Locate(context.Background(), owDim, port.Search{
		From:  geom.BlockPos{X: 0, Y: 64, Z: 0},
		Biome: true,
		Name:  "minecraft:plains",
	})
	if err != nil {
		t.Fatal(err)
	}
	if spot == nil {
		t.Fatal("expected /locate biome minecraft:plains to find a spot")
	}
	t.Logf("Located %s at %v", spot.Name, spot.At)
}

func BenchmarkNativeFullOverworldPipeline(b *testing.B) {
	data := testAdapterRegistry()
	native, err := New(DefaultOptions(42, data))
	if err != nil {
		b.Fatal(err)
	}
	dim, reclaim := testAdapterDim(b, data, "minecraft:overworld", -64, 24)
	ctx := context.Background()

	c0, _, err := native.Generate(ctx, dim, geom.ChunkPos{})
	if err != nil {
		b.Fatal(err)
	}
	c0.Release()
	reclaim()

	b.ReportAllocs()
	b.ResetTimer()
	i := int32(0)
	for b.Loop() {
		c, _, err := native.Generate(ctx, dim, geom.ChunkPos{X: i & 63, Z: i >> 6})
		if err != nil {
			b.Fatal(err)
		}
		c.Release()
		if i&63 == 63 {
			reclaim()
		}
		i++
	}
	reclaim()
	b.ReportMetric(float64(b.N)/b.Elapsed().Seconds(), "chunks/s")
}

func BenchmarkNativeLocateBiome(b *testing.B) {
	data := testAdapterRegistry()
	native, err := New(DefaultOptions(42, data))
	if err != nil {
		b.Fatal(err)
	}
	dim, reclaim := testAdapterDim(b, data, "minecraft:overworld", -64, 24)
	defer reclaim()
	ctx := context.Background()
	q := port.Search{From: geom.BlockPos{X: 0, Y: 64, Z: 0}, Biome: true, Name: "minecraft:desert"}
	b.ReportAllocs()
	for b.Loop() {
		spot, err := native.Locate(ctx, dim, q)
		if err != nil || spot == nil {
			b.Fatalf("locate failed: %v %v", spot, err)
		}
	}
}

func TestNativeAdapterAuditRegressions(t *testing.T) {
	data := testAdapterRegistry()
	data.Tags = map[key.Key]map[key.Key][]registry.ID{
		"minecraft:worldgen/biome": {
			"minecraft:is_forest": {1, 3}, // forest, taiga
		},
	}

	native, err := New(DefaultOptions(12345, data))
	if err != nil {
		t.Fatal(err)
	}

	// 1. Cancelled context MUST immediately abort Generate and Locate (even before Ring 0!)
	owDim, reclaimOW := testAdapterDim(t, data, "minecraft:overworld", -64, 24)
	defer reclaimOW()
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := native.Generate(canceled, owDim, geom.ChunkPos{}); err != context.Canceled {
		t.Fatalf("expected context.Canceled from Generate, got %v", err)
	}
	if _, err := native.Locate(canceled, owDim, port.Search{Biome: true, Name: "minecraft:plains"}); err != context.Canceled {
		t.Fatalf("expected context.Canceled from Locate, got %v", err)
	}

	// 2. Real 256-high Nether MUST work natively
	nether256, reclaimN := testAdapterDim(t, data, "minecraft:the_nether", 0, 16)
	defer reclaimN()
	nCol, _, err := native.Generate(context.Background(), nether256, geom.ChunkPos{X: 0, Z: 0})
	if err != nil {
		t.Fatalf("256-high Nether failed: %v", err)
	}
	nCol.Release()

	// 3. Locate MUST respect dimension key & #tag biome searches!
	if spot, err := native.Locate(context.Background(), nether256, port.Search{Biome: true, Name: "minecraft:plains"}); err != nil || spot != nil {
		t.Fatalf("Locate(plains) in Nether returned (%v, %v), want (nil, nil)", spot, err)
	}
	nSpot, err := native.Locate(context.Background(), nether256, port.Search{Biome: true, Name: "minecraft:nether_wastes"})
	if err != nil || nSpot == nil {
		t.Fatalf("Locate(nether_wastes) in Nether failed: (%v, %v)", nSpot, err)
	}
	tagSpot, err := native.Locate(context.Background(), owDim, port.Search{Biome: true, Name: "#minecraft:is_forest"})
	if err != nil || tagSpot == nil {
		t.Fatalf("Locate(#minecraft:is_forest) in Overworld failed: (%v, %v)", tagSpot, err)
	}

	// 4. Minecraft 26.4.1 BiomeSize == 4096 across Overworld, Nether (256), and End
	d4096 := testAdapterRegistry()
	d4096.BiomeSize = 4096
	nat4096, err := New(DefaultOptions(42, d4096))
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range []struct {
		k        key.Key
		minY     int32
		sections int32
	}{
		{"minecraft:overworld", -64, 24},
		{"minecraft:the_nether", 0, 16},
		{"minecraft:the_end", 0, 16},
	} {
		dim, rec := testAdapterDim(t, d4096, spec.k, spec.minY, spec.sections)
		col, _, err := nat4096.Generate(context.Background(), dim, geom.ChunkPos{X: 0, Z: 0})
		if err != nil {
			t.Fatalf("BiomeSize=4096 %s failed: %v", spec.k, err)
		}
		col.Release()
		rec()
	}

	// 5. Router per-dimension seed registration & drop
	router := NewRouter(data, nil)
	if err := router.Register("minecraft:overworld", 999999, true); err != nil {
		t.Fatal(err)
	}
	col, _, err := router.Generate(context.Background(), owDim, geom.ChunkPos{X: 1, Z: 1})
	if err != nil {
		t.Fatal(err)
	}
	col.Release()
	router.Drop("minecraft:overworld")
}
