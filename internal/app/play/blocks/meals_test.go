package blocks

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// wild grows something for every feature.
type wild struct{ bush }

func (wild) Knows(key.Key) bool { return true }

// offer clicks a plant with five bone meals in hand and tells whether one was taken.
func (s *scene) offer(p *builder, plant, ground string, y int32) (took, known bool) {
	s.t.Helper()
	for _, text := range []string{plant, ground} {
		if name, _, _ := strings.Cut(text, "["); s.data.ID("minecraft:block", key.MC(name)) == registry.None {
			return false, false
		}
	}
	s.fill(p3(-6, y-8, -6), p3(6, y+8, 6), "air")
	at := p3(0, y, 0)
	s.fill(block.Next(at, geom.Down), p3(1, y-1, 0), ground)
	s.raw(at, plant)
	if strings.HasPrefix(plant, "small_dripleaf") && s.l.inside(block.Next(at, geom.Up)) {
		s.raw(block.Next(at, geom.Up), strings.Replace(plant, "lower", "upper", 1))
	}
	p.stand(0.5, float64(y), 1.5, 0, 0)
	p.hold("bone_meal", 5)
	p.click(at, geom.South)
	if left := p.holds(); left != "4 bone_meal" && left != "5 bone_meal" {
		s.t.Errorf("%s left of 5", left)
	}
	return p.hands[0].Count == 4, true
}

// Measured at both ends of the world in all versions: what takes bone meal although nothing can grow there.
func TestBoneMealAtTheEndsOfTheWorld(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld", func(e *Env) { e.Flora = wild{} })
		p, v := s.player(), d.Version.Protocol
		top, bottom := s.l.Dim.MinY+s.l.Dim.Height()-1, s.l.Dim.MinY
		const never, always = 1 << 20, 0
		for _, c := range []struct {
			plant, ground string
			keeps         int32 // first protocol that leaves the bone meal
			away          int32 // how far from the end it is taken
		}{
			{"short_grass", "grass_block", 775, 1}, {"fern", "grass_block", 775, 1}, {"grass_block", "dirt", 775, 1}, {"crimson_nylium", "netherrack", 775, 1}, {"warped_nylium", "netherrack", 775, 1},
			{"crimson_fungus", "crimson_nylium", 775, 1}, {"warped_fungus", "warped_nylium", 775, 1}, {"bamboo_sapling", "dirt", 775, 1}, {"twisting_vines", "netherrack", 775, 1}, {"big_dripleaf", "clay", 775, 1},
			{"pitcher_crop[age=0,half=lower]", "farmland", 775, 1}, {"pitcher_crop[age=2,half=lower]", "farmland", 775, 1}, {"pitcher_crop[age=3,half=lower]", "farmland", 775, 1},
			{"bamboo", "dirt", always, 1}, {"kelp", "sand", always, 0}, {"seagrass", "sand", always, 0}, {"small_dripleaf[half=lower]", "clay", 779, 1},
			{"oak_sapling", "dirt", 775, 4}, {"oak_sapling[stage=1]", "dirt", 775, 4}, {"jungle_sapling", "dirt", 775, 4}, {"spruce_sapling", "dirt", 775, 5}, {"birch_sapling", "dirt", 775, 5}, {"acacia_sapling", "dirt", 775, 5},
			{"cherry_sapling", "dirt", 775, 7}, {"poplar_sapling", "dirt", 775, 7}, {"azalea", "dirt", 775, 6}, {"flowering_azalea", "dirt", 775, 6}, {"red_mushroom", "podzol", 775, 6}, {"brown_mushroom", "podzol", 775, 7},
			{"mangrove_propagule", "dirt", never, 0}, {"moss_block", "stone", never, 0}, {"wheat", "farmland", never, 0}, {"glow_lichen[down=true]", "stone", never, 0},
			{"rooted_dirt", "", 775, -1}, {"weeping_vines", "", 775, -1}, {"pale_hanging_moss[tip=true]", "", 775, -1}, {"mangrove_leaves", "", never, 0},
		} {
			y, ground := top, c.ground
			if ground == "" {
				y, ground = bottom, "air"
			}
			took, known := s.offer(p, c.plant, ground, y)
			if !known {
				continue
			}
			if took != (v < c.keeps) {
				t.Errorf("%s at %d: takes bone meal %t", c.plant, y, took)
			}
			if c.away == 0 {
				continue
			}
			step := c.away / max(c.away, -c.away)
			if took, _ = s.offer(p, c.plant, ground, y-c.away+step); took != (v < c.keeps) {
				t.Errorf("%s at %d: takes bone meal %t", c.plant, y-c.away+step, took)
			}
			if took, _ = s.offer(p, c.plant, ground, y-c.away); !took {
				t.Errorf("%s at %d takes no bone meal", c.plant, y-c.away)
			}
		}
		if v < 775 { // only the lower half comes
			for plant, want := range map[string]string{"short_grass": "tall_grass[half=lower]", "fern": "large_fern[half=lower]", "pitcher_crop[age=2,half=lower]": "pitcher_crop[age=3,half=lower]", "big_dripleaf": "big_dripleaf", "twisting_vines": "twisting_vines[age=0]"} {
				ground := map[bool]string{true: "farmland", false: "grass_block"}[strings.HasPrefix(plant, "pitcher")]
				if _, known := s.offer(p, plant, ground, top); known {
					s.expect(p3(0, top, 0), want)
				}
			}
		}
	})
}

// Measured in all versions.
func TestBoneMealOnWrongGround(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld", func(e *Env) { e.Flora = wild{} })
		p := s.player()
		for text, want := range map[string]bool{
			"short_grass on dirt": true, "fern on farmland": true, "short_grass on glass": false, "short_grass on air": false, "short_grass on stone": false, "short_grass on sand": false, "fern on stone": false,
			"crimson_fungus on crimson_nylium": true, "crimson_fungus on warped_nylium": false, "crimson_fungus on dirt": false, "crimson_fungus on netherrack": false,
			"warped_fungus on warped_nylium": true, "warped_fungus on crimson_nylium": false, "warped_fungus on soul_soil": false, "warped_fungus on air": false,
			"oak_sapling on glass": true, "azalea on stone": true, "brown_mushroom on glass": true, "wheat on glass": true, "twisting_vines on glass": true, "bamboo_sapling on glass": true, "big_dripleaf on glass": true, "sweet_berry_bush on stone": true,
			"glow_lichen on stone": false, "glow_lichen[waterlogged=true] on stone": true, "glow_lichen[down=true] on stone": true,
		} {
			plant, ground, _ := strings.Cut(text, " on ")
			if took, known := s.offer(p, plant, ground, 20); known && took != want {
				t.Error(fmt.Sprint(text, ": takes bone meal ", took))
			}
		}
	})
}
