package blocks

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/block/blocktest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// packed is the data with a pack that names other members of tags, such as "block/sand": "stone clay".
func packed(d *registry.Data, tags map[string]string) *registry.Data {
	all := maps.Clone(d.AllTags())
	for name, members := range tags {
		folder, tag, _ := strings.Cut(name, "/")
		reg := key.MC(folder)
		list := []registry.ID{}
		for _, m := range strings.Fields(members) {
			if id := d.ID(reg, key.MC(m)); id != registry.None {
				list = append(list, id)
			}
		}
		slices.Sort(list)
		of := maps.Clone(all[reg])
		of[key.MC(tag)] = list
		all[reg] = of
	}
	return d.With(&registry.Fresh{Tags: all, File: d.Files, List: d.Dir})
}

const (
	since261 = 775
	since263 = newTools
)

func lights(s *scene, frame string) bool {
	s.fill(p3(-1, 1, 0), p3(2, 5, 0), frame)
	s.fill(p3(0, 2, 0), p3(1, 4, 0), "air")
	s.put(p3(0, 2, 0), "fire")
	return s.name(p3(0, 2, 0)) == "nether_portal" && s.name(p3(1, 4, 0)) == "nether_portal"
}

// Measured: since 26.3 the tag names the frames, older versions ignore it.
func TestPacksChooseTheFramesOfPortals(t *testing.T) {
	stone := map[string]string{"block/nether_portal_frame": "stone"}
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == blocktest.New().Version.Name {
			d.Tags[blockTags]["minecraft:nether_portal_frame"] = []registry.ID{d.ID(blockTags, "minecraft:obsidian")} // as if it were a new version
		}
		if s := sceneOf(t, d, "minecraft:overworld").floor(); !lights(s, "obsidian") || lights(s, "stone") {
			t.Error("only obsidian makes portals without a pack")
		}
		named := d.Knows(blockTags, "minecraft:nether_portal_frame")
		s := sceneOf(t, packed(d, stone), "minecraft:overworld").floor()
		if got := lights(s, "stone"); got != named {
			t.Errorf("stone of the pack: %v, expected %v", got, named)
		}
		if got := lights(s, "obsidian"); got == named {
			t.Errorf("obsidian with the pack: %v, expected %v", got, !named)
		}
	})
}

// eachPacked runs a test with a pack in the real versions.
func eachPacked(t *testing.T, tags map[string]string, f func(t *testing.T, s *scene, protocol int32)) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name != blocktest.New().Version.Name {
			f(t, sceneOf(t, packed(d, tags), "minecraft:overworld").floor(), d.Version.Protocol)
		}
	})
}

// Measured with water and lava beside each block: true for what is gone after a while.
func TestPacksChooseWhatFluidsWashAway(t *testing.T) {
	usual := map[string]bool{"torch": true, "cobweb": true, "cake": false, "stone_pressure_plate": false, "oak_door": false, "oak_sign": false, "gold_block": false, "structure_void": false, "end_rod": true, "bamboo_sapling": true}
	check := func(s *scene, want map[string]bool) {
		for name, gone := range want {
			for _, fluid := range []string{"water", "lava"} {
				s.fill(p3(-2, 1, -1), p3(2, 2, 1), "bedrock")
				s.fill(p3(-1, 1, 0), p3(1, 2, 0), "air")
				s.raw(p3(0, 0, 0), "dirt")
				s.raw(p3(0, 1, 0), name)
				s.put(p3(-1, 1, 0), fluid)
				s.run(70)
				if got := s.name(p3(0, 1, 0)) == fluid; got != gone {
					t.Errorf("%s: %s washes away %s: %v, expected %v", s.data.Version.Name, fluid, name, got, gone)
				}
			}
		}
	}
	eachPacked(t, nil, func(_ *testing.T, s *scene, protocol int32) { check(s, usual) })
	eachPacked(t, map[string]string{"block/washed_away_by_fluids": "air cobweb cake oak_door oak_sign gold_block", "block/blocks_fluid_flow": "cobweb"}, func(_ *testing.T, s *scene, protocol int32) {
		if protocol < since263 {
			check(s, usual)
			return
		}
		check(s, map[string]bool{"torch": false, "end_rod": false, "cobweb": true, "cake": true, "oak_door": true, "oak_sign": false, "gold_block": false})
	})
}

// Measured: what plants stand on, hang from or need beside them, asked when something changes beside them.
func TestPacksChooseWhatPlantsNeed(t *testing.T) {
	tags := map[string]string{
		"block/supports_frogspawn": "gold_block", "fluid/supports_frogspawn": "lava flowing_lava", "block/supports_hanging_mangrove_propagule": "gold_block",
		"block/supports_sugar_cane_adjacently": "gold_block", "fluid/supports_sugar_cane_adjacently": "lava flowing_lava",
		"block/cannot_support_kelp": "gold_block", "block/cannot_support_seagrass": "gold_block",
	}
	type row struct {
		plant, needs string // what it stands on, below it or beside what it stands on
		usual, now   bool
	}
	const hangs = "mangrove_propagule[hanging=true]"
	rows := []row{
		{"frogspawn", "gold_block", false, true}, {"frogspawn", "water", true, false}, {"frogspawn", "lava", false, true},
		{hangs, "gold_block", false, true}, {hangs, "mangrove_leaves", true, false}, {hangs, "oak_leaves", false, false},
		{"sugar_cane", "gold_block", false, true}, {"sugar_cane", "frosted_ice", true, false}, {"sugar_cane", "water", true, false}, {"sugar_cane", "lava", false, true},
		{"kelp", "gold_block", true, false}, {"kelp", "magma_block", false, true}, {"seagrass", "gold_block", true, false}, {"seagrass", "magma_block", false, true},
	}
	stands := func(s *scene, r row) bool {
		p := p3(0, 3, 0)
		s.fill(p3(-2, 1, -2), p3(2, 5, 2), "air")
		switch r.plant {
		case hangs:
			s.raw(block.Next(p, geom.Up), r.needs)
		case "sugar_cane":
			s.raw(p3(0, 2, 0), "sand")
			s.raw(p3(1, 2, 0), r.needs)
		default:
			s.raw(p3(0, 2, 0), r.needs)
		}
		st := s.state(r.plant)
		return s.l.kind(st).stands(s.l, p, st)
	}
	for _, pack := range []map[string]string{nil, tags} {
		eachPacked(t, pack, func(t *testing.T, s *scene, protocol int32) {
			for _, r := range rows {
				want := r.usual
				if pack != nil && protocol >= since261 {
					want = r.now
				}
				if got := stands(s, r); got != want {
					t.Errorf("with a pack: %v, %s and %s: %v, expected %v", pack != nil, r.plant, r.needs, got, want)
				}
			}
		})
	}
}

// Measured: melons and pumpkins have tags of their own.
func TestPacksChooseWhereFruitGrows(t *testing.T) {
	eachPacked(t, map[string]string{"block/supports_melon_stem_fruit": "gold_block", "block/supports_pumpkin_stem_fruit": "diamond_block"}, func(t *testing.T, s *scene, protocol int32) {
		for fruit, ground := range map[string]pos{"melon": p3(1, 2, 0), "pumpkin": p3(-1, 2, 0)} {
			if protocol < since261 {
				ground = p3(0, 2, 1)
			}
			s.fill(p3(-2, 1, -2), p3(2, 1, 2), "glowstone")
			s.fill(p3(-2, 2, -2), p3(2, 2, 2), "air")
			for p, name := range map[pos]string{p3(0, 1, 0): "farmland[moisture=7]", p3(1, 1, 0): "gold_block", p3(-1, 1, 0): "diamond_block", p3(0, 1, 1): "dirt", p3(0, 2, 0): fruit + "_stem[age=7]"} {
				s.raw(p, name)
			}
			for range 200 {
				if stem := s.l.get(p3(0, 2, 0)); s.name(p3(0, 2, 0)) == fruit+"_stem" {
					s.l.bearFruit(p3(0, 2, 0), stem)
				}
			}
			if got := s.name(ground); got != fruit {
				t.Errorf("%s: %s", fruit, got)
			}
		}
	})
}

// Measured: bubbles rise in the fluid that the tag names.
func TestPacksChooseWhereBubblesRise(t *testing.T) {
	for _, pack := range []map[string]string{nil, {"fluid/bubble_column_can_occupy": "lava flowing_lava"}} {
		eachPacked(t, pack, func(t *testing.T, s *scene, protocol int32) {
			for _, fluid := range []string{"water", "lava"} {
				s.fill(p3(-1, 1, -1), p3(1, 5, 1), "bedrock")
				s.fill(p3(0, 2, 0), p3(0, 4, 0), fluid)
				s.put(p3(0, 1, 0), "soul_sand")
				s.run(30)
				want := fluid
				if (fluid == "lava") == (pack != nil && protocol >= since261) {
					want = "bubble_column"
				}
				if low, high := s.name(p3(0, 2, 0)), s.name(p3(0, 4, 0)); low != want || high != want {
					t.Errorf("with a pack: %v, %s: %s and %s", pack != nil, fluid, low, high)
				}
			}
		})
	}
}

// Measured: three blocks of the tag keep new sensors and shriekers away.
func TestPacksChooseWhatCrowdsSculk(t *testing.T) {
	eachPacked(t, map[string]string{"block/sculk_growth_inhibitors": "gold_block"}, func(t *testing.T, s *scene, protocol int32) {
		for name, crowds := range map[string]bool{"gold_block": protocol >= since263, "sculk_sensor": protocol < since263} {
			s.fill(p3(0, 2, 0), p3(2, 2, 0), name)
			if got := s.l.crowdedSculk(p3(0, 1, 1)); got != crowds {
				t.Errorf("%s: %v", name, got)
			}
		}
	})
}

// Measured with a player who puts a block beside a shrieker, with no sensor near.
func TestPacksChooseWhatShriekersHear(t *testing.T) {
	for _, pack := range []map[string]string{nil, {"game_event/shrieker_can_listen": "block_place"}} {
		eachPacked(t, pack, func(t *testing.T, s *scene, _ int32) {
			at := p3(0, 1, 0)
			player := s.crowd.add("player", geom.Vec3{X: 0.5, Y: 1, Z: 3.5})
			for what, heard := range map[noise.Event]bool{noise.BlockPlace: pack != nil, noise.SensorClicks: pack == nil} {
				s.put(at, "air")
				s.put(at, "sculk_shrieker[can_summon=false]")
				s.hears(what, p3(3, 1, 0), player, "")
				s.run(10)
				if got := s.b.table.Is(s.l.get(at), block.Shrieking); got != heard {
					t.Errorf("with a pack: %v, event %d: %v, expected %v", pack != nil, what, got, heard)
				}
			}
		})
	}
}

// Measured with a pickaxe that takes the ice: what stays is the block under it.
func TestPacksChooseWhatIceMeltsOver(t *testing.T) {
	usual := map[string]bool{"stone": true, "gold_block": true, "glass": true, "oak_slab[type=bottom]": true, "water": true, "short_grass": false, "torch": false, "cobweb": false, "air": false}
	check := func(t *testing.T, s *scene, want map[string]bool) {
		p := s.player()
		p.stand(2.5, 1, 0.5, 90, 0)
		p.hold("netherite_pickaxe", 1)
		for name, melts := range want {
			s.fill(p3(-1, 1, -1), p3(1, 3, 1), "bedrock")
			s.fill(p3(0, 1, 0), p3(0, 3, 0), "air")
			s.raw(p3(0, 0, 0), "grass_block")
			s.raw(p3(0, 1, 0), name)
			s.put(p3(0, 2, 0), "ice")
			s.b.Dig(p, &in.Dig{Action: in.StartDig, Pos: p3(0, 2, 0), Face: geom.Up})
			s.run(20)
			s.b.Dig(p, &in.Dig{Action: in.FinishDig, Pos: p3(0, 2, 0), Face: geom.Up})
			if got := s.name(p3(0, 2, 0)) == "water"; got != melts {
				t.Errorf("%s: ice over %s leaves water: %v, expected %v", s.data.Version.Name, name, got, melts)
			}
		}
	}
	eachPacked(t, nil, func(t *testing.T, s *scene, protocol int32) {
		check(t, s, usual)
		check(t, s, map[string]bool{"oak_sign": protocol < since263})
	})
	eachPacked(t, map[string]string{"block/ice_melts_when_destroyed_above": "gold_block short_grass"}, func(t *testing.T, s *scene, protocol int32) {
		if protocol < since263 {
			check(t, s, usual)
			return
		}
		check(t, s, map[string]bool{"gold_block": true, "short_grass": true, "water": true, "stone": false, "glass": false, "oak_slab[type=bottom]": false, "torch": false})
	})
}

// Each version asks for its own name of the tag only, also after a pack has changed.
func TestPacksChooseWhatTurnsToMud(t *testing.T) {
	eachPacked(t, map[string]string{"block/convertable_to_mud": "stone", "block/convertible_to_mud": "gravel"}, func(t *testing.T, s *scene, protocol int32) {
		at, p := p3(0, 1, 2), s.player()
		check := func(names map[string]bool) {
			t.Helper()
			for name, soaks := range names {
				s.put(at, name)
				p.hold("potion", 1)
				p.click(at, geom.Up)
				if got := s.name(at) == "mud"; got != soaks {
					t.Errorf("%s: %s becomes mud: %v, expected %v", s.data.Version.Name, name, got, soaks)
				}
			}
		}
		check(map[string]bool{"stone": protocol < since263, "gravel": protocol >= since263, "dirt": false})
		s.data.Renew(&registry.Fresh{Tags: packed(s.data, map[string]string{"block/convertable_to_mud": "glass", "block/convertible_to_mud": "glass"}).AllTags(), File: s.data.Files, List: s.data.Dir})
		s.b.Renew()
		check(map[string]bool{"stone": false, "gravel": false, "glass": true})
	})
}

// A tag that a pack hides, or spoils with a name that is not there, is an empty one. No plant goes back to the rules of older versions.
func TestHiddenTagsHoldNothing(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for plant, field := range map[string]string{"melon_stem": "stemSupportBlocks", "pumpkin_stem": "fruitSupportBlocks"} {
			id := d.ID(blockTags, key.MC(plant))
			if id == registry.None {
				continue
			}
			tag, _ := d.Blocks[id].Extra[field].(string)
			if !d.Knows(blockTags, registryKey(tag)) {
				continue
			}
			all := maps.Clone(d.AllTags())
			all[blockTags] = maps.Clone(all[blockTags])
			delete(all[blockTags], registryKey(tag))
			s := sceneOf(t, d.With(&registry.Fresh{Tags: all, File: d.Files, List: d.Dir}), "minecraft:overworld")
			set := s.b.kinds[id].support
			if field == "fruitSupportBlocks" {
				set = s.b.kinds[id].soil
			}
			if slices.ContainsFunc(set, func(word uint64) bool { return word != 0 }) {
				t.Errorf("%s: %s has a place without %s", d.Version.Name, plant, tag)
			}
		}
	})
}
