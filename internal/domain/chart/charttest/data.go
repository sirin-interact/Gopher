// Package charttest has a small version of the game for tests with maps.
package charttest

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Blocks of the data, by state.
const (
	Air registry.State = iota
	Stone
	Grass
	Glass // has no colour
	Water
	Coral // is in water
	Bedrock
	Dirt
	RedBanner
	Kinds
)

// Colours of the blocks.
const (
	StoneColor = 11
	GrassColor = 1
	WaterColor = 12
	CoralColor = 28
	DirtColor  = 10
)

// New returns data with these blocks, maps as items and two types of dimensions, of which the second one has a roof.
func New() *registry.Data {
	d := itemtest.Data(itemtest.Spec{Name: "map"}, itemtest.Spec{Name: "filled_map"}, itemtest.Spec{Name: "paper"}, itemtest.Spec{Name: "carved_pumpkin"})
	types := d.Reg["minecraft:data_component_type"]
	for _, name := range []key.Key{"minecraft:map_decorations", "minecraft:map_post_processing"} {
		types.ByKey[name] = registry.ID(len(types.Keys))
		types.Keys = append(types.Keys, name)
	}
	itemtest.Tag(d, "minecraft:item", "map_invisibility_equipment", "carved_pumpkin")
	names := []string{"air", "stone", "grass_block", "glass", "water", "coral", "bedrock", "dirt", "red_banner"}
	itemtest.Registry(d, "minecraft:block", names)
	itemtest.Registry(d, "minecraft:map_decoration_type", []string{"player", "frame", "player_off_map", "player_off_limits", "red_x", "banner_red", "mansion"})
	itemtest.Registry(d, "minecraft:dimension_type", []string{"open", "roofed"}, nbt.NewCompound(), nbt.NewCompound().PutBool("has_ceiling", true))
	d.BiomeSize = 64
	d.Fluids = []registry.FluidState{{}, {Fluid: 1, Amount: 8, Source: true, Block: Water}}
	surface := uint8(1<<world.WorldSurface | 1<<world.MotionBlocking)
	d.States = []registry.StateInfo{
		Air: {Flags: registry.Air}, Stone: {MapColor: StoneColor}, Grass: {MapColor: GrassColor}, Glass: {}, Water: {MapColor: WaterColor, Fluid: 1},
		Coral: {MapColor: CoralColor, Fluid: 1}, Bedrock: {MapColor: StoneColor}, Dirt: {MapColor: DirtColor}, RedBanner: {MapColor: 13},
	}
	for i := range d.States {
		d.States[i].Block = registry.ID(i)
		if registry.State(i) != Air {
			d.States[i].Heightmaps = surface
		}
		class := "Block"
		if registry.State(i) == RedBanner {
			class = "BannerBlock"
		}
		d.Blocks = append(d.Blocks, registry.Block{Key: key.MC(names[i]), Class: class, First: registry.State(i), Default: registry.State(i)})
	}
	return d
}

// World returns loaded, empty chunks up to a distance around the middle.
func World(t testing.TB, d *registry.Data, slots world.Slots, dim key.Key, kind registry.ID, radius int32) *world.World {
	t.Helper()
	states, err := world.NewStates(d)
	if err != nil {
		t.Fatal(err)
	}
	about := &world.Dimension{Key: dim, Type: kind, MinY: -64, Sections: 8}
	if err := about.Bind(slots, states); err != nil {
		t.Fatal(err)
	}
	w := world.New(about)
	for x := -radius; x < radius; x++ {
		for z := -radius; z < radius; z++ {
			if err := w.Add(about.NewColumn(geom.ChunkPos{X: x, Z: z})); err != nil {
				t.Fatal(err)
			}
		}
	}
	return w
}

// Fill sets blocks.
func Fill(w *world.World, x0, y0, z0, x1, y1, z1 int32, s registry.State) {
	for x := x0; x <= x1; x++ {
		for z := z0; z <= z1; z++ {
			for y := y0; y <= y1; y++ {
				w.Set(geom.BlockPos{X: x, Y: y, Z: z}, s)
			}
		}
	}
}
