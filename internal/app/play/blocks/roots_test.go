package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestWhatMushroomsStandOn: what was seen on the official servers, in the sun and below a roof.
func TestWhatMushroomsStandOn(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		bright := d.Version.Protocol >= 779
		for dimension, lit := range map[string]bool{"minecraft:overworld": true, "minecraft:the_nether": false} {
			s, at := sceneOf(t, d, key.Key(dimension)), p3(0, 1, 0)
			for ground, stays := range map[string]bool{
				"mycelium": true, "crimson_nylium": true, "stone": bright || !lit, "glass": bright, "oak_slab[type=top]": bright,
				"oak_slab[type=bottom]": false, "oak_fence": bright, "oak_stairs[half=top]": bright,
			} {
				s.raw(p3(0, 0, 0), ground)
				s.raw(at, "brown_mushroom")
				s.put(p3(1, 1, 0), "stone")
				s.put(p3(1, 1, 0), "air")
				if got := s.name(at) == "brown_mushroom"; got != stays {
					t.Errorf("a mushroom on %s stays: %v, in the light: %v", ground, got, lit)
				}
			}
		}
	})
}

func TestMushroomsSpreadInTheDark(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct {
			dimension, ground string
			spreads           bool
		}{
			{"minecraft:overworld", "stone", false}, {"minecraft:overworld", "mycelium", true}, {"minecraft:the_nether", "stone", true},
			{"minecraft:the_nether", "glass", d.Version.Protocol >= 779}, {"minecraft:the_nether", "oak_slab[type=bottom]", false},
		} {
			s, at := sceneOf(t, d, key.Key(c.dimension)), p3(0, 1, 0)
			s.fill(p3(-4, 0, -4), p3(4, 0, 4), c.ground)
			s.raw(at, "brown_mushroom")
			for range 2000 {
				randomMushroom(s.l, at, s.l.get(at))
			}
			n := 0
			for x := int32(-4); x <= 4; x++ {
				for z := int32(-4); z <= 4; z++ {
					if s.name(p3(x, 1, z)) == "brown_mushroom" {
						n++
					}
				}
			}
			if n > 1 != c.spreads {
				t.Errorf("%d mushrooms on %s in %s", n, c.ground, c.dimension)
			}
		}
	})
}

func TestHangingRootsNeedAWholeCeiling(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, at := sceneOf(t, d, "minecraft:overworld"), p3(0, 5, 0)
		for ceiling, stays := range map[string]bool{"stone": true, "glass": true, "oak_slab[type=bottom]": true, "oak_slab[type=top]": false, "oak_fence": false, "cobblestone_wall": false} {
			s.raw(block.Next(at, geom.Up), ceiling)
			s.raw(at, "hanging_roots")
			s.put(p3(1, 5, 0), "stone")
			s.put(p3(1, 5, 0), "air")
			if got := s.name(at) == "hanging_roots"; got != stays {
				t.Errorf("roots below %s stay: %v", ceiling, got)
			}
		}
	})
}
