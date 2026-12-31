package encounters

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/ambience"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const raidRule = "minecraft:gameplay/can_start_raid"

func raidRules(d *registry.Data) *ambience.Attribute { return ambience.New(d).Attribute(raidRule) }

// TestWhereRaidsBegin has datapacks that change the attribute for a dimension, a biome and a time of the day, which is 6000 here.
func TestWhereRaidsBegin(t *testing.T) {
	const files = "data/minecraft/"
	track := func(more, frames string) string {
		return fmt.Sprintf(`{%s"tracks":{"minecraft:gameplay/sky_light_level":{"keyframes":[{"ticks":0,"value":0.5}]},"%s":{%s}}}`, more, raidRule, frames)
	}
	eachVersion(t, func(b *lab) {
		d := b.data
		plains, day := d.ID("minecraft:worldgen/biome", "minecraft:plains"), d.ID("minecraft:timeline", "minecraft:day")
		if !b.land.Blocks.Column(pos(40, 64, 0).Chunk()).SetBiome(40, 64, 0, plains) || b.land.Blocks.Column(pos(0, 64, 0).Chunk()).Biome(0, 64, 0) == plains {
			b.t.Fatal("no plains")
		}
		for _, c := range []struct {
			what          string
			files         map[string]string
			there, plains bool
		}{
			{"nothing", nil, true, true},
			{"a dimension", map[string]string{"dimension_type/overworld": `{"attributes":{"` + raidRule + `":false}}`}, false, false},
			{"a biome", map[string]string{"worldgen/biome/plains": `{"attributes":{"minecraft:visual/fog_color":"#c0d8ff","` + raidRule + `":false}}`}, true, false},
			{"a biome above a dimension", map[string]string{
				"dimension_type/overworld": `{"attributes":{"` + raidRule + `":false}}`, "worldgen/biome/plains": `{"attributes":{"` + raidRule + `":{"modifier":"or","argument":true}}}`,
			}, false, true},
			{"a biome that agrees", map[string]string{
				"dimension_type/overworld": `{"attributes":{"` + raidRule + `":false}}`, "worldgen/biome/plains": `{"attributes":{"` + raidRule + `":{"modifier":"and","argument":true}}}`,
			}, false, false},
			{"a morning", map[string]string{
				"dimension_type/overworld": `{"timelines":"#test:some"}`, "timeline/day": track(`"period_ticks":24000,`, `"modifier":"and","keyframes":[{"ticks":100,"value":true},{"ticks":5000,"value":false}]`),
			}, false, false},
			{"an evening", map[string]string{
				"dimension_type/overworld": `{"timelines":["minecraft:day"]}`, "timeline/day": track(`"period_ticks":24000,`, `"keyframes":[{"ticks":7000,"value":true},{"ticks":15000,"value":false}]`),
			}, false, false},
			{"a short day", map[string]string{
				"dimension_type/overworld": `{"timelines":"minecraft:day"}`, "timeline/day": track(`"period_ticks":4000,`, `"keyframes":[{"ticks":1000,"value":false},{"ticks":3000,"value":true}]`),
			}, false, false},
			{"a day to come", map[string]string{
				"dimension_type/overworld": `{"timelines":"minecraft:day"}`, "timeline/day": track("", `"keyframes":[{"ticks":7000,"value":true},{"ticks":15000,"value":false}]`),
			}, true, true},
			{"another timeline", map[string]string{"dimension_type/overworld": `{}`, "timeline/day": track("", `"keyframes":[{"ticks":0,"value":false}]`)}, true, true},
			{"a broken file", map[string]string{"dimension_type/overworld": `{"attributes":{"` + raidRule + `":"no"}}`, "worldgen/biome/plains": `{`}, true, true},
		} {
			b.s.mayBegin = raidRules(d.With(&registry.Fresh{
				Tags: map[key.Key]map[key.Key][]registry.ID{"minecraft:timeline": {"test:some": {day}}},
				File: func(path string) ([]byte, bool) {
					for name, text := range c.files {
						if path == files+name+".json" {
							return []byte(text), true
						}
					}
					return d.Files(path)
				},
			}))
			if there, plains := b.s.raidsBegin(b.land, pos(0, 64, 0)), b.s.raidsBegin(b.land, pos(40, 64, 0)); there != c.there || plains != c.plains {
				b.t.Errorf("%s: raids begin: %t, in plains %t", c.what, there, plains)
			}
		}
	})
}

// TestRaidsBeginByTheClock asks timelines with and without a clock for the time in all three dimensions. The nether has none itself.
func TestRaidsBeginByTheClock(t *testing.T) {
	eachVersion(t, func(b *lab) {
		d := b.data
		for l := range b.lands() {
			for clock, want := range map[string]int64{"": 6000, `"clock":"minecraft:overworld",`: 6000, `"clock":"minecraft:the_end",`: 14000} {
				for from, now := range map[int64]int64{0: 0, 1000: 6000, 10000: 14000} {
					b.s.mayBegin = raidRules(d.With(&registry.Fresh{File: func(path string) ([]byte, bool) {
						if strings.HasPrefix(path, "data/minecraft/dimension_type/") {
							return []byte(`{"timelines":["minecraft:day"]}`), true
						}
						return fmt.Appendf(nil, `{%s"period_ticks":24000,"tracks":{"%s":{"keyframes":[{"ticks":%d,"value":true},{"ticks":%d,"value":false}]}}}`, clock, raidRule, from, now+1), true
					}}))
					if b.s.raidsBegin(l, pos(0, 64, 0)) != (now == want) {
						b.t.Errorf("in %s with {%s}: it is %d: %t", l.Dim.Key, clock, now, now != want)
					}
				}
			}
		}
	})
}
