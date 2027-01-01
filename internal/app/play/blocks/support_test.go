package blocks

import (
	"slices"
	"strings"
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

// Measured: what hangs in the air falls when the side that holds it changes, and only then, plants and carpets with every side.
func TestWhichSideTakesAHoldAway(t *testing.T) {
	const all = "DUNSWE"
	list := []struct{ name, falls string }{
		{"wall_torch[facing=south]", "N"}, {"redstone_wall_torch[facing=south]", "N"}, {"oak_wall_sign[facing=south]", "N"}, {"white_wall_banner[facing=south]", "N"},
		{"ladder[facing=south]", "N"}, {"tripwire_hook[facing=south]", "N"}, {"dead_tube_coral_wall_fan[facing=south,waterlogged=false]", "N"}, {"shelf_mushroom[facing=south]", "N"},
		{"stone_button[face=wall,facing=south]", "N"}, {"stone_button[face=floor]", "D"}, {"lever[face=ceiling]", "U"}, {"piston_head[facing=up]", "D"}, {"piston_head[facing=south]", "N"},
		{"amethyst_cluster[facing=up]", "D"}, {"small_amethyst_bud[facing=down]", "U"}, {"ice_crystal", "D"}, {"cocoa[facing=south]", "S"},
		{"oak_hanging_sign", "U"}, {"hanging_roots", "U"}, {"spore_blossom", "U"}, {"lantern[hanging=true]", "U"}, {"lantern[hanging=false]", "D"},
		{"bell[attachment=floor]", "D"}, {"bell[attachment=ceiling]", "U"}, {"bell[attachment=single_wall,facing=south]", "S"}, {"bell[attachment=double_wall,facing=south]", ""},
		{"vine[south=true]", "UNSWE"}, {"vine[up=true]", "UNSWE"}, {"glow_lichen[south=true]", "S"}, {"glow_lichen[down=true]", "D"},
		{"twisting_vines", "D"}, {"weeping_vines", "U"}, {"big_dripleaf", "D"}, {"big_dripleaf_stem", "DU"}, {"chorus_flower", "DNSWE"}, {"chorus_plant", all},
		{"pointed_dripstone[vertical_direction=up]", "D"}, {"sulfur_spike[vertical_direction=up]", "D"}, {"icicle", "D"},
		{"pale_moss_carpet", "UNSWE"}, {"white_carpet", "UNSWE"}, {"moss_carpet", "UNSWE"}, {"repeater", all}, {"comparator", all},
		{"sunflower[half=lower]", all}, {"tall_grass[half=upper]", all}, {"pitcher_crop[half=lower]", all}, {"small_dripleaf[half=lower]", all},
	}
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		falls := make([]string, len(list))
		for i, side := range []geom.Face{geom.Down, geom.Up, geom.North, geom.South, geom.West, geom.East} {
			s := sceneOf(t, d, "minecraft:overworld")
			place := func(n int) pos { return p3(int32(2+4*(n%7)), int32(4+4*(n/7)), 4) }
			for n, x := range list {
				if _, err := d.ParseState(x.name); err == nil {
					s.raw(place(n), x.name)
					s.put(block.Next(place(n), side), "torch")
				}
			}
			s.run(6)
			for n, x := range list {
				if kind, _, _ := strings.Cut(x.name, "["); s.name(place(n)) != kind {
					falls[n] += all[i : i+1]
				}
			}
		}
		for n, x := range list {
			if _, err := d.ParseState(x.name); err == nil && falls[n] != x.falls {
				t.Errorf("%s falls by a change at %q, not %q", x.name, falls[n], x.falls)
			}
		}
	})
}

// Measured: each hold counts only when its own side changes.
func TestBlocksWithSeveralHolds(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, x := range []struct {
			name string
			side geom.Face
			to   string
			want string
		}{
			{"glow_lichen[south=true,down=true]", geom.South, "air", "glow_lichen[south=false,down=true]"},
			{"glow_lichen[south=true,down=true]", geom.North, "stone", "glow_lichen[south=true,down=true,north=false]"},
			{"bell[attachment=double_wall,facing=south]", geom.South, "torch", "bell[attachment=single_wall,facing=north]"},
			{"bell[attachment=double_wall,facing=south]", geom.North, "torch", "bell[attachment=single_wall,facing=south]"},
			{"bell[attachment=single_wall,facing=south]", geom.North, "glass", "bell[attachment=double_wall]"},
			{"bell[attachment=floor,facing=south]", geom.North, "stone", "bell[attachment=floor,facing=south]"},
		} {
			s, at := sceneOf(t, d, "minecraft:overworld"), p3(4, 8, 4)
			if x.to == "air" {
				s.raw(block.Next(at, x.side), "stone")
			}
			s.raw(at, x.name)
			s.put(block.Next(at, x.side), x.to)
			s.expect(at, x.want)
		}
	})
}
