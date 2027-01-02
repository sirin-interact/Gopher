package ambience_test

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/ambience"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// version has a dimension type, two biomes and two timelines, and what the files say about them.
func version(protocol int32, files map[string]string) *registry.Data {
	d := &registry.Data{Version: registry.Version{Protocol: protocol}, Reg: map[key.Key]*registry.Registry{}}
	for name, entries := range map[key.Key][]key.Key{
		"minecraft:dimension_type": {"minecraft:overworld"}, "minecraft:worldgen/biome": {"minecraft:desert", "minecraft:plains"},
		"minecraft:timeline": {"minecraft:day", "test:more"},
	} {
		r := &registry.Registry{Name: name, Keys: entries, ByKey: map[key.Key]registry.ID{}}
		for i, k := range entries {
			r.ByKey[k] = registry.ID(i)
		}
		d.Reg[name] = r
	}
	d.Tags = map[key.Key]map[key.Key][]registry.ID{"minecraft:timeline": {"minecraft:both": {0, 1}}}
	d.Files = func(path string) ([]byte, bool) {
		text, ok := files[strings.TrimSuffix(strings.TrimPrefix(path, "data/"), ".json")]
		return []byte(text), ok
	}
	return d
}

func at(now int64) *ambience.Scene {
	return &ambience.Scene{Biome: registry.None, Clock: func(key.Key) int64 { return now }}
}

const eggs = "minecraft:gameplay/turtle_egg_hatch_chance"

func TestLayers(t *testing.T) {
	const (
		world, plains, day, more = "minecraft/dimension_type/overworld", "minecraft/worldgen/biome/plains", "minecraft/timeline/day", "test/timeline/more"
		raid                     = "minecraft:gameplay/can_start_raid"
	)
	says := func(v string) string { return `{"attributes":{"` + raid + `":` + v + `}}` }
	runs := func(v string) string { return `{"tracks":{"` + raid + `":{` + v + `}}}` }
	for what, c := range map[string]struct {
		files         map[string]string
		there, plains any // at 6000
	}{
		"nothing":                 {nil, true, true},
		"a dimension":             {map[string]string{world: says("false")}, false, false},
		"a biome":                 {map[string]string{plains: says("false")}, true, false},
		"a biome over both":       {map[string]string{world: says("false"), plains: says(`{"modifier":"or","argument":true}`)}, false, true},
		"a biome that agrees":     {map[string]string{world: says("false"), plains: says(`{"modifier":"and","argument":true}`)}, false, false},
		"a word":                  {map[string]string{world: says(`"no"`)}, true, true},
		"a broken file":           {map[string]string{world: says("false"), plains: `{`}, false, false},
		"a timeline nobody has":   {map[string]string{day: runs(`"keyframes":[{"ticks":0,"value":false}]`)}, true, true},
		"a timeline over a biome": {map[string]string{world: `{"timelines":"day"}`, plains: says("true"), day: runs(`"keyframes":[{"ticks":0,"value":false}]`)}, false, false},
		"a list":                  {map[string]string{world: `{"timelines":["test:more"]}`, more: runs(`"keyframes":[{"ticks":6000,"value":false}]`)}, false, false},
		"a tag": {map[string]string{
			world: `{"timelines":"#minecraft:both"}`, day: runs(`"keyframes":[{"ticks":0,"value":false}]`), more: runs(`"modifier":"or","keyframes":[{"ticks":0,"value":false},{"ticks":6000,"value":true}]`),
		}, true, true},
	} {
		a, scene := ambience.New(version(776, c.files)).Attribute(raid), at(6000)
		there := a.Value(scene)
		scene.Biome = 1
		if plains := a.Value(scene); there != c.there || plains != c.plains {
			t.Errorf("%s: %v, in plains %v", what, there, plains)
		}
		if scene.Clock = nil; what == "a timeline over a biome" && !a.Is(scene) {
			t.Error("a timeline counts where the time does not matter")
		}
	}
}

func TestModifiers(t *testing.T) {
	const world, on, light = "minecraft/dimension_type/overworld", "minecraft:gameplay/monsters_burn", "minecraft:visual/fog_end_distance"
	value := func(name, how, a, b string) any {
		files := map[string]string{
			world: `{"timelines":"minecraft:day","attributes":{"` + name + `":` + a + `}}`, "minecraft/timeline/day": `{"tracks":{"` + name + `":{"modifier":"` + how + `","keyframes":[{"ticks":0,"value":` + b + `}]}}}`,
		}
		return ambience.New(version(776, files)).Attribute(key.Key(name)).Value(at(0))
	}
	for how, want := range map[string][4]bool{ // for false and false, false and true, true and false, true and true
		"and": {false, false, false, true}, "nand": {true, true, true, false}, "or": {false, true, true, true}, "nor": {true, false, false, false},
		"xor": {false, true, true, false}, "xnor": {true, false, false, true}, "override": {false, true, false, true},
	} {
		for i, w := range want {
			if got := value(on, how, fmt.Sprint(i&2 != 0), fmt.Sprint(i&1 != 0)); got != w {
				t.Errorf("%t %s %t is %v", i&2 != 0, how, i&1 != 0, got)
			}
		}
	}
	for how, want := range map[string]float64{"add": 10, "subtract": 6, "multiply": 16, "minimum": 2, "maximum": 8, "override": 2, "alpha_blend": 2} {
		if got := value(light, how, "8", "2"); got != want {
			t.Errorf("8 %s 2 is %v", how, got)
		}
	}
	if got := value(light, "alpha_blend", "8", `{"value":4,"alpha":0.25}`); got != 7.0 {
		t.Errorf("a quarter of the way from 8 to 4 is %v", got)
	}
}

// TestOverlays has a value of parts with entries, as the lists of beings that appear by themselves.
func TestOverlays(t *testing.T) {
	const world, day, list = "minecraft/dimension_type/overworld", "minecraft/timeline/day", "minecraft:gameplay/natural_mob_spawns"
	for above, want := range map[string]string{
		`{}`: `map[a:map[x:1 y:2] b:3]`, `{"a":{}}`: `map[a:map[x:1 y:2] b:3]`, `{"a":{"y":[4]}}`: `map[a:map[x:1 y:[4]] b:3]`, `{"b":{"z":5}}`: `map[a:map[x:1 y:2] b:map[z:5]]`, `6`: `6`,
	} {
		a := ambience.New(version(776, map[string]string{
			world: `{"timelines":"minecraft:day","attributes":{"` + list + `":{"a":{"x":1,"y":2},"b":3}}}`,
			day:   `{"period_ticks":100,"tracks":{"` + list + `":{"modifier":"overlay","keyframes":[{"ticks":10,"value":{"c":7}},{"ticks":50,"value":` + above + `}]}}}`,
		})).Attribute(list)
		if got := fmt.Sprint(a.Value(at(60))); got != want {
			t.Errorf("%s makes %s, want %s", above, got, want)
		}
		if !a.Beyond(0) || a.Beyond(1) || a.Beyond(registry.None) {
			t.Error("only the first dimension type says something")
		}
		if early, late := a.Hour(at(10)), a.Hour(at(149)); early != late || early == a.Hour(at(50)) || early == a.Hour(at(5)) {
			t.Errorf("hours %d, %d, %d and %d", a.Hour(at(5)), early, a.Hour(at(50)), late)
		}
	}
}

// TestTimelinesAsMeasured has values that the official 26.2 gave for these timelines, with the number provider for environment attributes.
func TestTimelinesAsMeasured(t *testing.T) {
	const day = "minecraft/timeline/day"
	long := `"keyframes":[{"ticks":0,"value":0},{"ticks":10000,"value":1000}]`
	eased := func(name string) string {
		return `{"tracks":{"minecraft:visual/sun_angle":{"ease":` + name + `,` + long + `}}}`
	}
	for file, want := range map[string]map[int64]float64{
		`{"period_ticks":24000,"tracks":{"minecraft:visual/sun_angle":{"keyframes":[{"ticks":6000,"value":0},{"ticks":18000,"value":120}]}}}`: {
			0: 60, 133: 58.67, 5000: 10, 6000: 0, 7500: 15, 12000: 60, 18000: 120, 19000: 110, 23999: 60.01, 24050: 59.5, 120000: 60,
		},
		`{"period_ticks":24000,"tracks":{"minecraft:visual/sun_angle":{"keyframes":[{"ticks":1000,"value":10}]}}}`: {0: 10, 1000: 10, 23999: 10},
		`{"period_ticks":24000,"tracks":{"minecraft:visual/sun_angle":{"ease":"constant","keyframes":[{"ticks":6000,"value":1},{"ticks":18000,"value":2}]}}}`: {
			0: 2, 6000: 1, 12000: 1, 18000: 2, 24200: 2,
		},
		`{"tracks":{"minecraft:visual/sun_angle":{"keyframes":[{"ticks":1000,"value":10},{"ticks":2000,"value":100}]}}}`: {0: 10, 500: 10, 1500: 55, 2500: 100, 24000: 100},
		eased(`"in_elastic"`):                       {500: 0.69053, 1500: 1.38107, 7500: 88.38837, 12000: 1000},
		eased(`"out_elastic"`):                      {133: 123.2183, 500: 646.4466, 1500: 1353.5535, 3000: 875, 7500: 1005.5243},
		eased(`"in_out_elastic"`):                   {133: 0.30486, 500: 0.97656, 1500: -3.67067, 3000: 23.93889, 5000: 500, 7500: 988.0306, 9000: 999.6608},
		eased(`"in_out_bounce"`):                    {133: 6.47, 500: 5.94, 1500: 34.69, 3000: 45, 2500: 117.19, 6000: 651.25, 7500: 882.81, 9000: 970},
		eased(`"in_out_expo"`):                      {133: 0.59, 1500: 3.91, 2500: 15.62, 3000: 31.25, 6000: 875, 7500: 984.38},
		eased(`"in_out_quad"`):                      {500: 5, 1500: 45, 2500: 125, 3000: 180, 6000: 680, 9000: 980},
		eased(`"in_out_back"`):                      {133: -0.8842, 500: -11.1771, 1500: -68.2397, 3000: -78.8335, 7500: 1099.6819, 9000: 1037.5186},
		eased(`"in_out_circ"`):                      {133: 0.1769, 1500: 23.0304, 3000: 100, 2500: 66.9873, 7500: 933.0127},
		eased(`{"cubic_bezier":[0.25,0.1,0.25,1]}`): {133: 6.1874, 500: 32.9515, 1500: 185.4559, 3000: 513.3154, 5000: 802.4034, 9000: 994.3164},
	} {
		r := ambience.New(version(776, map[string]string{"minecraft/dimension_type/overworld": `{"timelines":"minecraft:day"}`, day: file}))
		for now, want := range want {
			if got := r.Attribute("minecraft:visual/sun_angle").Number(at(now)); math.Abs(got-want) > 0.006 {
				t.Errorf("%s at %d: %.5f, not %.5f", file, now, got, want)
			}
		}
	}
}

// TestWeatherAsMeasured has the light of the sky at noon on the official 26.2 while rain and thunder came and went, 0.01 further in each tick.
func TestWeatherAsMeasured(t *testing.T) {
	r := ambience.New(version(776, nil))
	light, bees := r.Attribute("minecraft:gameplay/sky_light_level"), r.Attribute("minecraft:gameplay/bees_stay_in_hive")
	for _, c := range []struct{ rain, thunder, light float64 }{
		{0.01, 0.01, 14.965391}, {0.1, 0.1, 14.634249}, {0.25, 0.25, 14.014163}, {0.5, 0.5, 12.803727}, {0.75, 0.75, 11.28372}, {0.9, 0.9, 10.124146},
		{0.36, 0, 13.7625}, {1, 0, 11.5625}, {1, 0.01, 11.556813}, {1, 0.44, 10.969317}, {1, 0.99, 9.240797}, {1, 1, 9.199219}, {0, 0, 15}, {0, 1, 15},
	} {
		x := at(6000)
		x.Rain, x.Thunder = c.rain, c.thunder
		if got := light.Number(x); math.Abs(got-c.light) > 0.00001 {
			t.Errorf("light with %v rain and %v thunder: %v, not %v", c.rain, c.thunder, got, c.light)
		}
		if got := bees.Is(x); got != (c.rain > 0) {
			t.Errorf("bees stay inside with %v rain and %v thunder: %t", c.rain, c.thunder, got)
		}
	}
}

// TestSoundsOfTheSurroundings has attributes that jump from one keyframe to the next.
func TestSoundsOfTheSurroundings(t *testing.T) {
	r := ambience.New(version(776, map[string]string{
		"minecraft/dimension_type/overworld": `{"timelines":"minecraft:day"}`,
		"minecraft/timeline/day":             `{"tracks":{"minecraft:audio/music_volume":{"keyframes":[{"ticks":0,"value":0},{"ticks":1000,"value":1}]}}}`,
	}))
	for now, want := range map[int64]float64{0: 0, 500: 0, 999: 0, 1000: 1} {
		if got := r.Attribute("minecraft:audio/music_volume").Number(at(now)); got != want {
			t.Errorf("volume at %d: %v", now, got)
		}
	}
	if got := r.Attribute("minecraft:audio/firefly_bush_sounds").Value(at(0)); got != false {
		t.Errorf("sounds of firefly bushes: %v", got)
	}
}

func TestEasings(t *testing.T) {
	for _, name := range []string{"back", "bounce", "circ", "cubic", "elastic", "expo", "quad", "quart", "quint", "sine"} {
		for _, how := range []string{"in_", "out_", "in_out_"} {
			r := ambience.New(version(776, map[string]string{
				"minecraft/dimension_type/overworld": `{"timelines":"minecraft:day"}`,
				"minecraft/timeline/day":             `{"tracks":{"visual/star_angle":{"ease":"` + how + name + `","keyframes":[{"ticks":0,"value":0},{"ticks":1000,"value":1}]}}}`,
			}))
			var got [4]float64
			for i, now := range []int64{0, 250, 500, 1000} {
				got[i] = r.Attribute("minecraft:visual/star_angle").Number(at(now))
			}
			if got[0] > 0.001 || got[0] < 0 || got[3] != 1 || got[1] == 0.25 || how == "in_out_" && math.Abs(got[2]-0.5) > 1e-9 {
				t.Errorf("%s%s: %v", how, name, got)
			}
		}
	}
}

// TestPlainGame asks what no datapack has changed, in all versions. The numbers are those of the official 26.2.
func TestPlainGame(t *testing.T) {
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	for _, name := range []string{"1.21.11", "26.1.2", "26.2", "26.3", "26.4.1"} {
		d, err := versionpack.Load(versionpack.Options{Pack: filepath.Join(dir, name+".gvp"), Bundle: filepath.Join(dir, name+".gvpd")})
		if err != nil {
			t.Fatal(err)
		}
		r, types := ambience.New(d), d.Reg["minecraft:dimension_type"]
		value := func(dimension, attribute key.Key, now int64, rain, thunder float64) any {
			scene := at(now)
			scene.Dimension, scene.Rain, scene.Thunder = types.ID("minecraft:"+dimension), rain, thunder
			return r.Attribute("minecraft:gameplay/" + attribute).Value(scene)
		}
		for attribute, on := range map[key.Key][2]int64{
			"monsters_burn": {23460, 12542}, "bees_stay_in_hive": {12542, 23460}, "creaking_active": {12600, 23401}, "eyeblossom_open": {12600, 23401},
		} {
			for _, at := range []struct {
				now  int64
				want bool
			}{{on[0] - 1, false}, {on[0], true}, {on[1] - 1, true}, {on[1], false}, {24000 + on[0], true}} {
				if got := value("overworld", attribute, at.now, 0, 0); got != at.want {
					t.Errorf("%s: %s at %d: %v", name, attribute, at.now, got)
				}
			}
			usual := any(false)
			if attribute == "eyeblossom_open" {
				usual = "default"
			}
			if got := value("the_end", attribute, on[0], 0, 0); got != usual {
				t.Errorf("%s: %s in the end: %v", name, attribute, got)
			}
		}
		for _, c := range []struct {
			now           int64
			rain, thunder float64
			light         float64
			dark          uint8
		}{
			{0, 0, 0, 14.18858, 0}, {6000, 0, 0, 15, 0}, {12100, 0, 0, 13.57848, 1}, {12522, 0, 0, 11.00388, 3}, {12523, 0, 0, 10.99778, 4}, {13000, 0, 0, 8.08763, 6}, {13700, 0, 0, 4, 11},
			{19000, 0, 0, 4, 11}, {22400, 0, 0, 4.42707, 10}, {23500, 0, 0, 11.1381, 3}, {6000, 0.36, 0, 13.7625, 1}, {6000, 1, 0, 11.5625, 3}, {6000, 1, 0.44, 10.96932, 4}, {6000, 1, 1, 9.19922, 5}, {6000, 0, 1, 15, 0},
			{13000, 1, 0, 6.81025, 8}, {13000, 1, 1, 5.93204, 9}, {19000, 1, 1, 4, 11},
		} {
			got, _ := value("overworld", "sky_light_level", c.now, c.rain, c.thunder).(float64)
			if math.Abs(got-c.light) > 0.00002 || ambience.Darkness(got) != c.dark {
				t.Errorf("%s: light of the sky at %d with %v and %v: %v, dark %d", name, c.now, c.rain, c.thunder, got, ambience.Darkness(got))
			}
		}
		for rain, hours := range map[float64][2]int64{0: {12523, 23477}, 1: {12002, 23998}} { // when people can sleep, as the wiki has it
			for now, dark := range map[int64]bool{hours[0] - 1: false, hours[0]: true, hours[1]: true, hours[1] + 1: false} {
				if got, _ := value("overworld", "sky_light_level", now, rain, 0).(float64); ambience.Darkness(got) >= 4 != dark {
					t.Errorf("%s: light of the sky at %d with %v rain: %v", name, now, rain, got)
				}
			}
		}
		for _, c := range []struct {
			dimension, attribute key.Key
			now                  int64
			rain                 float64
			want                 any
		}{
			{"overworld", "bees_stay_in_hive", 6000, 0.04, true}, {"overworld", "monsters_burn", 6000, 1, true}, {"overworld", "creaking_active", 6000, 1, false},
			{"overworld", "can_pillager_patrol_spawn", 119999, 0, false}, {"overworld", "can_pillager_patrol_spawn", 120000, 0, true}, {"the_nether", "can_pillager_patrol_spawn", 0, 0, true},
			{"overworld", "surface_slime_spawn_chance", 0, 0, 0.5}, {"overworld", "surface_slime_spawn_chance", 96000, 0, 0.0}, {"overworld", "surface_slime_spawn_chance", 191999, 0, 0.375},
			{"overworld", "cat_waking_up_gift_chance", 361, 0, 0.7}, {"overworld", "cat_waking_up_gift_chance", 362, 0, 0.0}, {"overworld", "cat_waking_up_gift_chance", 23667, 0, 0.7},
			{"overworld", "turtle_egg_hatch_chance", 21500, 0, 1.0}, {"overworld", "turtle_egg_hatch_chance", 6000, 0, 0.002}, {"overworld", "can_start_raid", 0, 0, true},
			{"the_nether", "can_start_raid", 0, 0, false}, {"the_nether", "fast_lava", 0, 0, true}, {"overworld", "fast_lava", 0, 0, false}, {"the_nether", "piglins_zombify", 0, 0, false},
			{"the_end", "piglins_zombify", 0, 0, true}, {"the_end", "villager_activity", 2000, 0, "minecraft:work"}, {"overworld", "baby_villager_activity", 9, 0, "minecraft:rest"},
		} {
			if got := value(c.dimension, c.attribute, c.now, c.rain, 0); got != c.want {
				t.Errorf("%s: %s in %s at %d: %v", name, c.attribute, c.dimension, c.now, got)
			}
		}
		lonely := map[string]any{"1.21.11": 0.0}[name]
		if lonely == nil {
			lonely = 0.002
		}
		if got := value("the_end", key.Key(strings.TrimPrefix(eggs, "minecraft:gameplay/")), 21500, 0, 0); got != lonely {
			t.Errorf("%s: turtle eggs in the end: %v", name, got)
		}
		var hot []key.Key
		biomes := d.Reg["minecraft:worldgen/biome"]
		for i, k := range biomes.Keys {
			if r.Attribute("minecraft:gameplay/snow_golem_melts").Is(&ambience.Scene{Dimension: types.ID("minecraft:overworld"), Biome: registry.ID(i)}) {
				hot = append(hot, k)
			}
		}
		if len(hot) != 7 || !slices.Contains(hot, "minecraft:desert") {
			t.Errorf("%s: snow golems melt in %v", name, hot)
		}
	}
}

func TestEggsWithoutFiles(t *testing.T) {
	for protocol, want := range map[int32]float64{774: 0, 775: 0.002} {
		if got := ambience.New(&registry.Data{Version: registry.Version{Protocol: protocol}}).Attribute(eggs).Number(at(0)); got != want {
			t.Errorf("protocol %d: %v", protocol, got)
		}
	}
	if v := ambience.New(&registry.Data{}).Attribute("test:nobody_knows").Value(at(0)); v != nil {
		t.Errorf("an unknown attribute is %v", v)
	}
}

func TestSwitch(t *testing.T) {
	for name, want := range map[key.Key]bool{"gameplay/water_evaporates": true, "minecraft:audio/firefly_bush_sounds": true, "minecraft:gameplay/sky_light_level": false, "minecraft:gameplay/bed_rule": false, "test:nobody_knows": false} {
		if got := ambience.Switch(779, name); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func BenchmarkNew(b *testing.B) {
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		b.Skip("GOPHER_PACK_DIR is not set")
	}
	d, err := versionpack.Load(versionpack.Options{Pack: filepath.Join(dir, "26.4.1.gvp"), Bundle: filepath.Join(dir, "26.4.1.gvpd")})
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		ambience.New(d)
	}
}
