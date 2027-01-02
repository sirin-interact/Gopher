package blocks

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// patched is a version with a datapack that replaces files of data/minecraft.
func patched(d *registry.Data, files map[string]string) *registry.Data {
	return d.With(&registry.Fresh{Tags: d.Tags, List: d.Dir, File: func(path string) ([]byte, bool) {
		if text, ok := files[strings.TrimSuffix(strings.TrimPrefix(path, "data/minecraft/"), ".json")]; ok {
			return []byte(text), true
		}
		return d.Files(path)
	}})
}

// TestBiomesDecideAboutBlocks has a datapack that turns everything around in the plains.
func TestBiomesDecideAboutBlocks(t *testing.T) {
	const own = `{"attributes":{"minecraft:gameplay/water_evaporates":true,"minecraft:gameplay/respawn_anchor_works":true,"minecraft:gameplay/increased_fire_burnout":true,
		"minecraft:gameplay/eyeblossom_open":true,"minecraft:gameplay/creaking_active":{"modifier":"or","argument":true},"minecraft:gameplay/turtle_egg_hatch_chance":0,"minecraft:gameplay/bees_stay_in_hive":{"modifier":"or","argument":true},
		"minecraft:gameplay/bed_rule":{"can_sleep":"always","can_set_spawn":"never","error_message":"no"}}}`
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		plains, desert := d.ID("minecraft:worldgen/biome", "minecraft:plains"), d.ID("minecraft:worldgen/biome", "minecraft:desert")
		s := sceneOf(t, patched(d, map[string]string{"worldgen/biome/plains": own, "dimension_type/overworld": `{"infiniburn":"#minecraft:infiniburn_overworld"}`}), "minecraft:overworld").floor()
		here, there := p3(4, 1, 4), p3(20, 1, 4)
		for x := range int32(32) {
			for z := range int32(16) {
				for y := range int32(4) {
					id := desert
					if x < 16 {
						id = plains
					}
					s.l.world.Column(p3(x, y, z).Chunk()).SetBiome(x, y, z, id)
				}
			}
		}
		for at, want := range map[pos]bool{here: true, there: false} {
			open, known := s.l.flowering(at)
			for what, got := range map[string]bool{
				"water evaporates": s.l.hot(at), "fire burns out": s.l.humid(at), "anchors work": s.l.grants(s.b.says.anchors, at), "eyeblossoms are open": open && known, "creakings are about": s.l.creaks(at), "bees stay inside": !s.l.beesFly(at),
			} {
				if got != want {
					t.Errorf("%s at %v: %t", what, at, got)
				}
			}
			s.put(at, "white_bed[part=foot,facing=east]")
			s.put(p3(at.X+1, 1, 4), "white_bed[part=head,facing=east]")
			bed, ok := s.b.BedAt(s.l.Level, at)
			rule := BedRule{Sleep: InTheDark, Home: Always, Refusal: `{"translate":"block.minecraft.bed.no_sleep"}`}
			if want {
				rule = BedRule{Sleep: Always, Home: Never, Refusal: `"no"`}
			}
			if !ok || bed.Rule != rule {
				t.Errorf("a bed at %v: %+v", at, bed.Rule)
			}
			s.put(p3(at.X, 1, 8), "wet_sponge")
			s.expect(p3(at.X, 1, 8), map[bool]string{true: "sponge", false: "wet_sponge"}[want])
		}
	})
}

// TestOddBedRules has datapacks that give lists and objects where a word belongs.
func TestOddBedRules(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, rule := range []string{`{"can_sleep":["always"],"can_set_spawn":"always"}`, `{"can_sleep":{"a":1},"can_set_spawn":["never"]}`, `{"can_sleep":null,"can_set_spawn":3}`, `["always"]`} {
			s := sceneOf(t, patched(d, map[string]string{"dimension_type/overworld": `{"attributes":{"minecraft:gameplay/bed_rule":` + rule + `}}`}), "minecraft:overworld").floor()
			s.put(p3(4, 1, 4), "white_bed[part=foot,facing=east]")
			s.put(p3(5, 1, 4), "white_bed[part=head,facing=east]")
			if bed, ok := s.b.BedAt(s.l.Level, p3(4, 1, 4)); !ok || bed.Rule.Sleep != InTheDark {
				t.Errorf("%s: %t, %+v", rule, ok, bed.Rule)
			}
		}
	})
}

// TestPacksChooseWhatCoversBeds has what was measured on Paper in 1.21.11 and 26.4.1.
func TestPacksChooseWhatCoversBeds(t *testing.T) {
	eachPacked(t, map[string]string{"block/causes_suffocation": "gold_block glass"}, func(t *testing.T, s *scene, protocol int32) {
		s.put(p3(4, 1, 4), "white_bed[part=foot,facing=east]")
		s.put(p3(5, 1, 4), "white_bed[part=head,facing=east]")
		for above, covered := range map[string]bool{"air": false, "stone": protocol < since263, "gold_block": true, "glass": false} {
			s.put(p3(5, 2, 4), above)
			if bed, ok := s.b.BedAt(s.l.Level, p3(4, 1, 4)); !ok || bed.Covered != covered {
				t.Errorf("below %s: %t, covered %t", above, ok, bed.Covered)
			}
		}
	})
}

// TestTimelinesDecideAboutBlocks has a datapack with a day of 1000 ticks.
func TestTimelinesDecideAboutBlocks(t *testing.T) {
	const day = `{"period_ticks":1000,"tracks":{"minecraft:gameplay/eyeblossom_open":{"keyframes":[{"ticks":100,"value":true},{"ticks":300,"value":"default"},{"ticks":500,"value":false}]},
		"minecraft:gameplay/fast_lava":{"keyframes":[{"ticks":100,"value":true},{"ticks":300,"value":false}]},"minecraft:gameplay/creaking_active":{"keyframes":[{"ticks":100,"value":true},{"ticks":300,"value":false}]}}}`
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, patched(d, map[string]string{"dimension_type/the_nether": `{"infiniburn":"#minecraft:infiniburn_nether","timelines":"minecraft:day"}`, "timeline/day": day}), "minecraft:the_nether")
		for time, want := range map[int64][4]bool{0: {false, true, false, false}, 100: {true, true, true, true}, 5299: {true, true, true, true}, 300: {false, false, false, false}, 24500: {false, true, false, false}} {
			s.sky.time = time
			open, known := s.l.flowering(p3(0, 1, 0))
			if got := [4]bool{open, known, s.l.fastLava(), s.l.creaks(p3(0, 1, 0))}; got != want {
				t.Errorf("at %d: %v", time, got)
			}
		}
	})
}

// TestFlowersOfTheEnd has eyeblossoms where no timeline says anything about them, at an hour at which they are open in the overworld.
func TestFlowersOfTheEnd(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, name := range []key.Key{"minecraft:the_end", "minecraft:the_nether"} {
			if d.ID("minecraft:dimension_type", name) == registry.None || d.ID("minecraft:block", "minecraft:closed_eyeblossom") == registry.None {
				continue
			}
			s := sceneOf(t, d, name)
			s.sky.time = 18000
			s.raw(p3(0, 1, 0), "closed_eyeblossom")
			randomBlossom(s.l, p3(0, 1, 0), s.l.get(p3(0, 1, 0)))
			s.expect(p3(0, 1, 0), "closed_eyeblossom")
		}
	})
}

// TestTimelinesOfOtherWorlds has another time in the overworld. What a timeline decides in the nether goes by the clocks of the nether, as on Paper.
func TestTimelinesOfOtherWorlds(t *testing.T) {
	const day = `{"period_ticks":1000,"tracks":{"minecraft:gameplay/fast_lava":{"keyframes":[{"ticks":100,"value":true},{"ticks":300,"value":false}]}}}`
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, patched(d, map[string]string{"dimension_type/the_nether": `{"infiniburn":"#minecraft:infiniburn_nether","timelines":"minecraft:day"}`, "timeline/day": day}), "minecraft:the_nether")
		over := &tick.Level{Index: 1, Dim: &world.Dimension{Key: "minecraft:overworld", Type: d.ID("minecraft:dimension_type", "minecraft:overworld"), Sections: 6}, Blocks: s.l.Blocks, Ents: s.crowd.store}
		s.b.AddLevel(over, s.l.world)
		s.sky.time, s.sky.over = 100, 300
		if !s.l.fastLava() {
			t.Error("the nether goes by the clock of the overworld")
		}
	})
}
