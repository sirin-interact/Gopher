package blocks

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func TestSnowOnTrees(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		leaves := "spruce_leaves[persistent=false,distance=1,waterlogged=false]"
		if _, err := d.ParseState(leaves); err != nil || d.ID("minecraft:worldgen/biome", "minecraft:snowy_plains") == registry.None {
			t.Skip("no such trees")
		}
		s := sceneOf(t, d, "minecraft:overworld")
		state := func(name string) registry.State {
			x, err := d.ParseState(name)
			if err != nil {
				t.Fatal(err)
			}
			return x
		}
		c := s.l.world.Dim.NewColumn(geom.ChunkPos{X: 50, Z: 50})
		for i := range int32(256) {
			for y := int32(56); y < 90; y++ {
				name := key.Key("minecraft:snowy_plains")
				if i>>2&3 == 1 {
					name = "minecraft:plains"
				}
				c.SetBiome(i&15, y, i>>4, d.ID("minecraft:worldgen/biome", name))
			}
		}
		put := func(x, y, z int32, name string) { c.Set(x, y, z, state(name)) }
		for x := range int32(16) {
			for z := range int32(16) {
				put(x, 63, z, "grass_block[snowy=false]")
			}
		}
		// A tree over two layers of leaves, once with the snow that the game has laid on its top.
		for _, x := range []int32{0, 1, 4} {
			put(x, 67, 0, leaves)
			put(x, 70, 0, leaves)
		}
		put(1, 71, 0, "snow[layers=1]")
		put(8, 70, 0, leaves)
		put(8, 64, 0, "short_grass")
		put(9, 70, 0, leaves)
		put(9, 64, 0, "water[level=0]")
		put(10, 70, 0, leaves)
		put(10, 63, 0, "ice")
		put(11, 70, 0, "spruce_planks")
		c.BuildHeights()
		if err := s.b.TreeSnow(63)(c); err != nil {
			t.Fatal(err)
		}
		white := func(x, z int32) (at []int32) {
			for y := int32(60); y < 90; y++ {
				if s.b.table.Block(c.Get(x, y, z)) == s.b.table.Block(state("snow[layers=1]")) {
					at = append(at, y)
				}
			}
			return at
		}
		for _, x := range []struct {
			name string
			x, z int32
			want []int32
		}{
			{"a tree without snow", 0, 0, []int32{64, 68, 71}}, {"one with snow on top", 1, 0, []int32{64, 68, 71}}, {"one where it is warm", 4, 0, nil},
			{"above grass", 8, 0, []int32{71}}, {"above water", 9, 0, []int32{71}}, {"above ice", 10, 0, []int32{71}}, {"a roof", 11, 0, []int32{71}},
		} {
			if got := white(x.x, x.z); !slices.Equal(got, x.want) {
				t.Errorf("%s: snow at %v, want %v", x.name, got, x.want)
			}
		}
		if got := c.Get(0, 63, 0); got != state("grass_block[snowy=true]") {
			t.Error("the grass below the snow is green")
		}
		if top := c.Height(world.WorldSurface, 0, 0); top != 72 {
			t.Errorf("the land ends at %d", top)
		}
	})
}
