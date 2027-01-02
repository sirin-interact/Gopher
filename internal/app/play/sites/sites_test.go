package sites

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block/blocktest"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func meadow(d *registry.Data) (Site, *entitytest.Blocks) {
	blocks := entitytest.NewBlocks(d, 1)
	return Site{Level: &tick.Level{Dim: &world.Dimension{Key: "a:b", MinY: -64, Sections: 24}, Blocks: blocks}, Data: d}, blocks
}

func TestSmokey(t *testing.T) {
	for _, c := range []struct {
		below []string // from the top
		want  bool
	}{
		{nil, false},
		{[]string{"campfire"}, true},
		{[]string{"campfire[lit=false]"}, false},
		{[]string{"campfire[lit=false]", "air", "campfire"}, false},
		{[]string{"air", "air", "air", "air", "campfire"}, true},
		{[]string{"air", "air", "air", "air", "air", "campfire"}, false},
		{[]string{"air", "stone", "campfire"}, true},
		{[]string{"stone", "air", "campfire"}, false},
		{[]string{"stone", "stone", "campfire"}, false},
		{[]string{"air", "air", "air", "air", "stone", "campfire"}, false},
		{[]string{"oak_trapdoor", "campfire"}, true},
		{[]string{"oak_trapdoor", "air", "campfire"}, false},
		{[]string{"oak_trapdoor[open=true]", "air", "campfire"}, true},
		{[]string{"white_carpet", "stone", "campfire"}, true},
		{[]string{"water", "campfire"}, true},
	} {
		s, blocks := meadow(blocktest.New())
		blocks.Put(0, 64, 0, "stone")
		for i, name := range c.below {
			blocks.Put(0, 63-int32(i), 0, name)
		}
		if got := s.Smokey(geom.BlockPos{Y: 64}); got != c.want {
			t.Errorf("above %q: %v", c.below, got)
		}
	}
}

// The names of the classes are those of every version.
func TestPackSmokeThroughCarpets(t *testing.T) {
	load := func(pack, bundle string) (*registry.Data, error) {
		return versionpack.Load(versionpack.Options{Pack: pack, Bundle: bundle})
	}
	itemtest.EachPack(t, load, func(t *testing.T, d *registry.Data) {
		s, blocks := meadow(d)
		blocks.Put(0, 60, 0, "campfire")
		n := 0
		for i := range d.Blocks {
			if name := string(d.Blocks[i].Key); strings.HasSuffix(name, "_carpet") || strings.HasSuffix(name, "copper_grate") {
				n++
				if blocks.Put(0, 62, 0, name); !s.Smokey(geom.BlockPos{Y: 63}) {
					t.Errorf("%s stops the smoke", name)
				}
			}
		}
		if n != 26 {
			t.Errorf("%d carpets and grates", n)
		}
	})
}

func TestPlaces(t *testing.T) {
	s, blocks := meadow(blocktest.New())
	blocks.Put(1, 64, 1, "stone")
	if state, ok := s.Block(geom.BlockPos{X: 1, Y: 64, Z: 1}); !ok || s.Data.BlockOf(state).Key != "minecraft:stone" {
		t.Errorf("block %d, %v", state, ok)
	}
	for at, want := range map[geom.BlockPos]registry.ID{{Y: -64}: 0, {Y: 319}: 0, {Y: -65}: registry.None, {Y: 320}: registry.None, {X: 99}: registry.None} {
		if got := s.Biome(at); got != want {
			t.Errorf("biome at %v: %d, want %d", at, got, want)
		}
	}
	if s.Dimension() != "a:b" || s.Smokey(geom.BlockPos{X: 99}) || s.Within(geom.BlockPos{}, nil) {
		t.Error("another dimension, or smoke and structures out of nothing")
	}
}

func TestHeights(t *testing.T) {
	s, _ := meadow(blocktest.New())
	for y, want := range map[int32]bool{-65: false, -64: true, 319: true, 320: false} {
		if s.Inside(y) != want {
			t.Errorf("%d is inside: %t", y, !want)
		}
	}
	for name, want := range map[key.Key][3]int32{"minecraft:overworld": {-64, 320, 63}, "minecraft:the_nether": {0, 128, 32}, "minecraft:the_end": {0, 128, 0}} {
		s.Dim = &world.Dimension{Key: name, MinY: -64, Sections: 24}
		if bottom, top, sea := s.Ends(); [3]int32{bottom, top, sea} != want {
			t.Errorf("%s: %d, %d, %d", name, bottom, top, sea)
		}
	}
}
