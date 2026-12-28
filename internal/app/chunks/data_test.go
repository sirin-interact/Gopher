package chunks

import (
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	air = iota
	bedrock
	stone
	cobblestone
	dirt
	grass
	torch
	water
	blockCount
)

func testData() *registry.Data {
	full := registry.StateInfo{Flags: registry.Solid | registry.Occludes, Dampening: 15, Heightmaps: 0b111111, Occlusion: 1, Sturdy: 1<<18 - 1}
	d := &registry.Data{
		BiomeSize: world.Volume,
		Fluids:    []registry.FluidState{{}, {Fluid: 1, Amount: 8, Source: true}},
		Shapes:    [][]geom.AABB{nil, {{Max: geom.Vec3{X: 1, Y: 1, Z: 1}}}},
		States: []registry.StateInfo{
			air: {Flags: registry.Air}, bedrock: full, stone: full, cobblestone: full, dirt: full, grass: full,
			torch: {Light: 14, Heightmaps: 0b000011},
			water: {Fluid: 1, Dampening: 1, Heightmaps: 0b110011},
		},
		Reg: map[key.Key]*registry.Registry{},
	}
	names := []key.Key{"minecraft:air", "minecraft:bedrock", "minecraft:stone", "minecraft:cobblestone", "minecraft:dirt", "minecraft:grass_block", "minecraft:torch", "minecraft:water"}
	for i, name := range names {
		d.States[i].Block = registry.ID(i)
		d.Blocks = append(d.Blocks, registry.Block{Key: name, Class: "Block", First: registry.State(i), Default: registry.State(i)})
	}
	add := func(name key.Key, keys ...key.Key) {
		r := &registry.Registry{Name: name, Keys: keys, ByKey: map[key.Key]registry.ID{}}
		for i, k := range keys {
			r.ByKey[k] = registry.ID(i)
		}
		d.Reg[name] = r
	}
	add("minecraft:block", names...)
	add("minecraft:worldgen/biome", "minecraft:desert", "minecraft:plains", "minecraft:the_void")
	return d
}

func must(t testing.TB, err error) {
	if err != nil {
		t.Helper()
		t.Fatal(err)
	}
}

func seeded(a, b uint64) *rand.Rand { return rand.New(rand.NewPCG(a, b)) }

func at(x, z int32) geom.ChunkPos { return geom.ChunkPos{X: x, Z: z} }
