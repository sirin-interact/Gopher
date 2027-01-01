package loot

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// yard is a world of a few blocks, with the heights of a usual one.
type yard struct {
	blocks map[geom.BlockPos]registry.State
	biome  registry.ID
	stands func(geom.BlockPos, registry.State) bool
}

func (y yard) Block(p geom.BlockPos) (registry.State, bool)  { return y.blocks[p], true }
func (y yard) Biome(geom.BlockPos) registry.ID               { return y.biome }
func (yard) Open(geom.BlockPos) bool                         { return true }
func (y yard) Stands(p geom.BlockPos, s registry.State) bool { return y.stands(p, s) }
func (yard) Inside(y int32) bool                             { return y >= -64 && y < 320 }
func (yard) Ends() (bottom, top, sea int32)                  { return -64, 320, 63 }
func (yard) Surface(kind string, _, _ int32) (y int32, ok bool) {
	return map[string]int32{"WORLD_SURFACE": 100, "OCEAN_FLOOR": 60}[kind], true
}

// The answers are those of official servers, each version from which it knows the question.
func TestQuestionsAboutBlocks(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		l := tables(t, d)
		state := func(text string) registry.State {
			s, err := d.ParseState(text)
			if err != nil {
				t.Fatal(err)
			}
			return s
		}
		at := func(y int32) geom.BlockPos { return geom.BlockPos{X: 5, Y: y, Z: -5} }
		poppy := state("poppy")
		w := yard{map[geom.BlockPos]registry.State{at(99): state("oak_stairs[facing=south]"), at(50): state("water[level=3]"), at(51): state("water")},
			d.ID("minecraft:worldgen/biome", "minecraft:desert"), func(p geom.BlockPos, s registry.State) bool { return p == at(101) && s == poppy }}
		range_ := func(low, high string) string {
			return `{"type":"height_range","min_inclusive":{` + low + `},"max_inclusive":{` + high + `}}`
		}
		fluid := func(state string) string {
			return `{"type":"matching_fluids","fluids":"water","state":{` + state + `}}`
		}
		const air = `{"type":"matching_blocks","blocks":"air"}`
		for _, c := range []struct {
			since int32
			doc   string
			y     int32
			want  bool
		}{
			{774, `{"type":"has_sturdy_face","direction":"south"}`, 99, true},
			{774, `{"type":"has_sturdy_face","direction":"north"}`, 99, false},
			{774, `{"type":"has_sturdy_face","direction":"down","offset":[0,-1,0]}`, 100, true},
			{774, `{"type":"has_sturdy_face","direction":"up"}`, 100, false},
			{774, `{"type":"inside_world_bounds"}`, 319, true},
			{774, `{"type":"inside_world_bounds","offset":[0,1,0]}`, 319, false},
			{774, `{"type":"inside_world_bounds","offset":[0,-1,0]}`, -64, false},
			{774, `{"type":"would_survive","state":{"Name":"minecraft:poppy"}}`, 101, true},
			{774, `{"type":"would_survive","state":{"Name":"minecraft:poppy"},"offset":[0,1,0]}`, 101, false},
			{776, `{"type":"matching_biomes","biomes":["desert","plains"]}`, 0, true},
			{776, `{"type":"matching_biomes","biomes":"plains"}`, 0, false},
			{777, range_(`"absolute":100`, `"absolute":100`), 100, true},
			{777, range_(`"absolute":90`, `"absolute":99`), 100, false},
			{777, range_(`"absolute":110`, `"absolute":90`), 100, false},
			{777, range_(`"above_bottom":164`, `"below_top":219`), 100, true},
			{777, range_(`"above_bottom":165`, `"below_top":219`), 100, false},
			{777, range_(`"above_bottom":164`, `"below_top":220`), 100, false},
			{777, range_(`"relative_to_sea_level":0`, `"relative_to_sea_level":0`), 63, true},
			{777, range_(`"relative_to_sea_level":1`, `"relative_to_sea_level":1`), 63, false},
			{777, `{"type":"volume_match","min":[-1,-1,-1],"max":[1,1,1],"match":` + air + `}`, 97, true},
			{777, `{"type":"volume_match","min":[-1,-1,-1],"max":[1,1,1],"match":` + air + `}`, 98, false},
			{777, `{"type":"volume_match","min":[-1,-1,-1],"max":[1,1,1],"match":` + air + `}`, 100, false},
			{779, `{"type":"below_heightmap","heightmap":"WORLD_SURFACE"}`, 99, true},
			{779, `{"type":"below_heightmap","heightmap":"WORLD_SURFACE"}`, 100, false},
			{779, `{"type":"below_heightmap","heightmap":"OCEAN_FLOOR"}`, 60, false},
			{779, fluid(`"level":"5"`), 50, true},
			{779, fluid(`"level":{"min":"5"}`), 50, true},
			{779, fluid(`"level":{"max":"5"},"source":"false"`), 50, true},
			{779, fluid(`"level":"8","source":"true"`), 51, true},
			{779, fluid(``), 50, true},
		} {
			doc, err := datafile.Parse([]byte(c.doc))
			if err != nil {
				t.Fatal(err)
			}
			test := l.parser.groundTest(doc)
			if known := d.Version.Protocol >= c.since; !known && c.since == fluidStates {
				continue
			} else if (doc.Err() == nil) != known {
				t.Errorf("%s: %v", c.doc, doc.Err())
			} else if known && test(w, at(c.y)) != c.want {
				t.Errorf("%s at %d is %t", c.doc, c.y, !c.want)
			}
		}
		for _, state := range []string{`"level":"7"`, `"level":{"min":"9"}`, `"level":{"max":"7"}`, `"level":{"min":"x"}`, `"level":{"max":"x"}`, `"source":"false"`, `"falling":"false"`, `"nothing":"1"`} { // older versions do not care
			doc, _ := datafile.Parse([]byte(fluid(state)))
			if got, old := l.parser.groundTest(doc)(w, at(51)), d.Version.Protocol < fluidStates; got != old {
				t.Errorf("a source of water fits to %s: %t", state, got)
			}
		}
		if doc, _ := datafile.Parse([]byte(`{"type":"below_heightmap","heightmap":"WORLD_SURFACE"}`)); d.Version.Protocol < 779 {
			if l.parser.groundTest(doc); doc.Err() == nil {
				t.Error("asks for a height map")
			}
		}
	})
}
