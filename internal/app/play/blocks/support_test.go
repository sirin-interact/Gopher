package blocks

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Measured: rails vanish without particles and noise, candles need something below them only when somebody puts them down.
func TestWhatLosesItsHold(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, x := range []struct {
			name         string
			stays, heard bool
		}{
			{"rail", false, false}, {"powered_rail", false, false}, {"detector_rail", false, false}, {"activator_rail", false, false},
			{"candle", true, false}, {"candle[candles=3,lit=true]", true, false}, {"redstone_wire", false, true}, {"repeater", false, true}, {"torch", false, true},
		} {
			if _, err := d.ParseState(x.name); err != nil {
				continue
			}
			s := sculkScene(t, d)
			s.crowd.keen = []*entity.Entity{s.crowd.add("cow", geom.Vec3{X: 4.5, Y: 1, Z: 0.5})}
			at := p3(0, 2, 0)
			s.put(p3(0, 1, 0), "stone")
			s.put(at, x.name)
			bare := s.name(at)
			s.run(20)
			s.crowd.heard, s.news.happens = nil, nil
			s.put(p3(0, 1, 0), "air")
			s.run(20)
			if stays := s.name(at) == bare; stays != x.stays {
				t.Errorf("%s stays: %v", x.name, stays)
			}
			if heard := slices.Contains(s.crowd.heard, s.b.noises[noise.BlockDestroy]); heard != x.heard || len(s.news.happens) > 0 != x.heard {
				t.Errorf("%s: heard %v, %d effects", x.name, heard, len(s.news.happens))
			}
			if dropped := s.crowd.dropped[bare]; !x.stays && x.name != "redstone_wire" && dropped != 1 {
				t.Errorf("%s leaves %d items", x.name, dropped)
			}
		}
	})
}

func TestMossHangsBelowLeaves(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if _, err := d.ParseState("pale_hanging_moss"); err != nil {
			t.Skip("no moss")
		}
		s, at := sceneOf(t, d, "minecraft:overworld"), p3(0, 5, 0)
		for ceiling, stays := range map[string]bool{"stone": true, "pale_oak_leaves": true, "azalea_leaves": true, "glass": true, "oak_slab": true, "oak_slab[type=top]": false, "oak_fence": false, "hopper": false} {
			s.raw(block.Next(at, geom.Up), ceiling)
			s.raw(at, "pale_hanging_moss")
			s.put(p3(1, 5, 0), "stone")
			s.put(p3(1, 5, 0), "air")
			if s.run(3); s.name(at) == "pale_hanging_moss" != stays {
				t.Errorf("moss below %s: %s", ceiling, s.name(at))
			}
		}
	})
}

// Measured: cobwebs give way to running water and lava in all versions.
func TestFluidsTakeCobwebs(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if _, err := d.ParseState("cobweb"); err != nil {
			t.Skip("no cobweb")
		}
		for _, fluid := range []string{"water", "lava"} {
			s := sceneOf(t, d, "minecraft:overworld").floor()
			s.put(p3(0, 1, 0), "cobweb")
			s.put(p3(0, 2, 0), fluid)
			if s.run(60); s.name(p3(0, 1, 0)) != fluid {
				t.Errorf("below %s is %s", fluid, s.name(p3(0, 1, 0)))
			}
		}
	})
}
