package older

import (
	"encoding/json"
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"testing"
)

// pack holds files by folder and id.
type pack map[string]string

func (p pack) JSON(kind, id string) ([]byte, error) {
	if f, ok := p[kind+" "+id]; ok {
		return []byte(f), nil
	}
	return nil, fs.ErrNotExist
}

func (p pack) Structure(string) ([]byte, error) { return nil, fs.ErrNotExist }

// The smallest noise settings of each form, with a cell of 8 by 4 blocks in the oldest.
const (
	oldest = `{"aquifers_enabled":false,"ore_veins_enabled":false,"legacy_random_source":true,"default_block":{"Name":"stone"},"default_fluid":{"Name":"air"},
		"surface_rule":{"type":"minecraft:bandlands"},"noise":{"size_horizontal":2,"size_vertical":1},"noise_router":{"preliminary_surface_level":0.0,
		"temperature":0.0,"vegetation":0.0,"continents":0.0,"erosion":0.0,"depth":0.0,"ridges":0.0,"final_density":{"type":"minecraft:interpolated","argument":1.5}}}`
	middle = `{"default_block":"stone","material_rule":"minecraft:end","noise":{"height":128},"noise_router":{"final_density":{"type":"minecraft:interpolated","cell_size_xz":8,"cell_size_y":4,"input":"a:b"}}}`
	latest = `{"material_rule":"minecraft:end","noise":{"height":128},"noise_router":{"final_density":1.0}}`
)

func TestForms(t *testing.T) {
	const cells = `"x":{"cell_size":8,"mode":"interpolate_linear"},"y":{"cell_size":4,"mode":"interpolate_linear"},"z":{"cell_size":8,"mode":"interpolate_linear"}`
	for _, c := range []struct{ name, settings, folder, kind, from, want string }{
		{"settings of the oldest form", oldest, "", "noise_settings", "", `{"legacy_random_source":true,"default_fluid":{"id":"air"},"noise":{"size_horizontal":2,"size_vertical":1},
			"material_rule":{"type":"minecraft:sequence","sequence":[{"type":"minecraft:bandlands"},{"type":"minecraft:block","result_state":{"id":"stone"}}]},
			"noise_router":{"chunk_surface_level":0.0,"temperature":0.0,"vegetation":0.0,"continents":0.0,"erosion":0.0,"depth":0.0,"ridges":0.0,
			"final_density":{"type":"minecraft:add","left":{"type":"minecraft:upscale","input":1.5,` + cells + `},"right":{"type":"minecraft:beardifier"}}}}`},
		{"settings of 26.3", middle, "", "noise_settings", "", `{"noise":{"height":128},"material_rule":{"type":"minecraft:sequence","sequence":["minecraft:end",{"type":"minecraft:block","result_state":"stone"}]},
			"noise_router":{"final_density":{"type":"minecraft:upscale","input":"a:b",` + cells + `}}}`},
		{"settings of today", latest, "", "noise_settings", "", latest},
		{"two arguments", oldest, "density_function", "density_function", `{"type":"minecraft:add","argument1":-0.07999999821186066,"argument2":{"type":"minecraft:invert","argument":{"type":"minecraft:cache_2d","argument":"a:b"}}}`,
			`{"type":"minecraft:add","left":-0.07999999821186066,"right":{"type":"minecraft:reciprocal","input":{"type":"minecraft:cache","input":"a:b"}}}`},
		{"a gradient", oldest, "density_function", "density_function", `{"type":"minecraft:y_clamped_gradient","from_y":4,"to_y":32,"from_value":0.0,"to_value":1.0}`,
			`{"type":"minecraft:gradient","axis":"y","from_coordinate":4,"to_coordinate":32,"from_value":0.0,"to_value":1.0}`},
		{"a spline", oldest, "density_function", "density_function", `{"type":"minecraft:spline","spline":{"coordinate":"a:b","points":[{"derivative":0.0,"location":1.0,"value":{"coordinate":{"type":"minecraft:abs","argument":"a:c"},"points":[]}}]}}`,
			`{"type":"minecraft:spline","spline":{"coordinate":"a:b","points":[{"derivative":0.0,"location":1.0,"value":{"coordinate":{"type":"minecraft:abs","input":"a:c"},"points":[]}}]}}`},
		{"a shifted noise", oldest, "density_function", "density_function", `{"type":"minecraft:shifted_noise","noise":"a:n","shift_x":{"type":"minecraft:shift_a","argument":"a:o"},"shift_y":0.0,"shift_z":0.0,"xz_scale":0.25,"y_scale":0.0}`,
			`{"type":"minecraft:noise","noise":"a:n","shift_x":{"type":"minecraft:shift_a","noise":"a:o"},"xz_scale":0.25,"y_scale":0.0}`},
		{"the climate of the nether in 1.21.11", oldest, "density_function", "density_function", `{"type":"minecraft:shifted_noise","noise":"minecraft:vegetation","shift_x":"a:x","shift_y":0.0,"shift_z":"a:z","xz_scale":0.25,"y_scale":0.0}`,
			`{"type":"minecraft:noise","noise":"minecraft:nether/vegetation","xz_scale":0.25,"y_scale":0.0}`},
		{"a noise whose size hangs on another one", oldest, "density_function", "density_function", `{"type":"minecraft:weird_scaled_sampler","input":"a:b","noise":"a:n","rarity_value_mapper":"type_1"}`,
			`{"type":"minecraft:abs","input":{"type":"minecraft:interval_select","input":"a:b","thresholds":[-0.5,0,0.5],"functions":[
			{"type":"minecraft:mul","left":{"type":"minecraft:noise","noise":"a:n","xz_scale":1.3333333333333333,"y_scale":1.3333333333333333},"right":0.75},
			{"type":"minecraft:mul","left":{"type":"minecraft:noise","noise":"a:n","xz_scale":1,"y_scale":1},"right":1},
			{"type":"minecraft:mul","left":{"type":"minecraft:noise","noise":"a:n","xz_scale":0.6666666666666666,"y_scale":0.6666666666666666},"right":1.5},
			{"type":"minecraft:mul","left":{"type":"minecraft:noise","noise":"a:n","xz_scale":0.5,"y_scale":0.5},"right":2}]}}`},
		{"cells of 26.3", middle, "density_function", "density_function", `{"type":"minecraft:abs","input":{"type":"minecraft:interpolated","cell_size_xz":8,"cell_size_y":4,"input":1.0}}`, `{"type":"minecraft:abs","input":{"type":"minecraft:upscale","input":1.0,` + cells + `}}`},
		{"a feature", oldest, "configured_feature", "feature", `{"type":"minecraft:simple_block","config":{"to_place":{"type":"minecraft:simple_state_provider","state":{"Name":"a:b","Properties":{"age":"1"}}}}}`,
			`{"type":"minecraft:simple_block","to_place":{"id":"a:b","properties":{"age":"1"}}}`},
		{"a disk of 1.21.11", oldest, "configured_feature", "feature", `{"type":"minecraft:disk","config":{"state_provider":{"fallback":{"type":"minecraft:simple_state_provider","state":{"Name":"a:b"}},"rules":[]}}}`,
			`{"type":"minecraft:disk","state_provider":{"type":"minecraft:rule_based","fallback":{"id":"a:b"},"rules":[]}}`},
		{"a patch of 1.21.11", oldest, "configured_feature", "feature", `{"type":"minecraft:random_patch","config":{"tries":96,"xz_spread":7,"y_spread":3,"feature":{"feature":"a:b","placement":[{"type":"minecraft:in_square"}]}}}`,
			`{"type":"minecraft:overlay","features":[{"feature":"a:b","placement":[{"type":"minecraft:count","count":96},{"type":"minecraft:offset","x":{"type":"minecraft:trapezoid","min":-7,"max":7,"plateau":0},
			"y":{"type":"minecraft:trapezoid","min":-3,"max":3,"plateau":0},"z":{"type":"minecraft:trapezoid","min":-7,"max":7,"plateau":0}},{"type":"minecraft:in_square"}]}]}`},
		{"a rock of 1.21.11", oldest, "configured_feature", "feature", `{"type":"minecraft:forest_rock","config":{"state":{"Name":"a:b"}}}`, `{"type":"minecraft:block_blob","state":{"id":"a:b"},
			"can_place_on":{"type":"minecraft:any_of","predicates":[{"type":"minecraft:matching_block_tag","tag":"minecraft:dirt"},{"type":"minecraft:matching_block_tag","tag":"minecraft:base_stone_overworld"}]}}`},
		{"roots without a level", oldest, "configured_feature", "feature", `{"type":"minecraft:root_system","config":{"root_radius":3}}`, `{"type":"minecraft:root_system","root_radius":3,"level_test_distance":0,"max_level_deviation":0}`},
		{"a field that is there stays", oldest, "configured_feature", "feature", `{"type":"minecraft:root_system","config":{"level_test_distance":4,"max_level_deviation":1}}`,
			`{"type":"minecraft:root_system","level_test_distance":4,"max_level_deviation":1}`},
		{"a tree that forces dirt", oldest, "configured_feature", "feature", `{"type":"minecraft:tree","config":{"dirt_provider":{"type":"minecraft:simple_state_provider","state":{"Name":"a:b"}},"force_dirt":true}}`,
			`{"type":"minecraft:tree","below_trunk_provider":{"id":"a:b"}}`},
		{"a tree that leaves some soil", oldest, "configured_feature", "feature", `{"type":"minecraft:tree","config":{"dirt_provider":{"type":"minecraft:simple_state_provider","state":{"Name":"a:b"}},"force_dirt":false}}`,
			`{"type":"minecraft:tree","below_trunk_provider":{"type":"minecraft:rule_based","rules":[{"if_true":` + trunkSoil + `,"then":{"id":"a:b"}}]}}`},
		{"podzol below large trees", oldest, "configured_feature", "feature", `{"type":"minecraft:tree","config":{"decorators":[{"type":"minecraft:alter_ground","provider":{"type":"minecraft:simple_state_provider","state":{"Name":"a:b"}}}]}}`,
			`{"type":"minecraft:tree","decorators":[{"type":"minecraft:alter_ground","provider":{"type":"minecraft:rule_based","rules":[{"if_true":` + soil + `,"then":{"id":"a:b"}}]}}]}`},
		{"large dripstone of 26.3", middle, "feature", "feature", `{"type":"a:b","feature":{"type":"minecraft:large_dripstone","min_radius_for_wind":4}}`,
			`{"type":"a:b","feature":{"type":"minecraft:large_speleothem","min_radius_for_wind":4,"base_block":{"id":"minecraft:dripstone_block"},"replaceable_blocks":"#minecraft:dripstone_replaceable_blocks"}}`},
		{"large dripstone of 26.1.2", oldest, "configured_feature", "feature", `{"type":"minecraft:large_dripstone","config":{"floor_to_ceiling_search_range":30}}`,
			`{"type":"minecraft:large_speleothem","base_block":{"id":"minecraft:dripstone_block"},"replaceable_blocks":"#minecraft:dripstone_replaceable_blocks"}`},
		{"boxes of 26.3", middle, "feature", "feature", `{"type":"a:b","placement":[{"type":"minecraft:cuboid","xz_size":{"type":"minecraft:uniform","min_inclusive":3,"max_inclusive":5},"y_size":2}]}`,
			`{"type":"a:b","placement":[{"type":"minecraft:cuboid","xz_size":{"type":"minecraft:uniform","min_inclusive":4,"max_inclusive":6},"y_size":3}]}`},
		{"a feature that was code", oldest, "configured_feature", "feature", `{"type":"minecraft:basalt_columns","config":{"height":4,"reach":1}}`, `{"type":"minecraft:basalt_columns","height":4,"reach":1}`},
		{"a place", oldest, "placed_feature", "placed_feature", `{"feature":"a:b","placement":[{"type":"minecraft:random_offset","xz_spread":{"type":"minecraft:uniform","min_inclusive":-1,"max_inclusive":1},"y_spread":3}]}`,
			`{"feature":"a:b","placement":[{"type":"minecraft:offset","x":{"type":"minecraft:uniform","min_inclusive":-1,"max_inclusive":1},"z":{"type":"minecraft:uniform","min_inclusive":-1,"max_inclusive":1},"y":3}]}`},
		{"a carver of the nether", oldest, "configured_carver", "carver", `{"type":"minecraft:nether_cave","config":{"probability":0.2,"yScale":0.5,"lava_level":{"above_bottom":10},"replaceable":"#a:b"}}`,
			`{"type":"minecraft:cave","probability":0.2,"room_vertical_radius_multiplier":0.5,"start_vertical_radius_multiplier":5.0,"count":{"type":"minecraft:very_biased_to_bottom","min_inclusive":0,"max_inclusive":9},
			"thickness":{"type":"minecraft:trapezoid","min":0.0,"max":6.0,"plateau":2.0},"replaceable":"#a:b","leaves":"minecraft:cave_air"}`},
		{"a feature of 26.3", middle, "feature", "feature", `{"type":"minecraft:lake","config":{}}`, `{"type":"minecraft:lake","config":{}}`},
	} {
		p := pack{"noise_settings a:s": c.settings}
		id := "a:s"
		if c.folder != "" {
			id = "a:file"
			p[c.folder+" "+id] = c.from
		}
		f, err := Open(p, "a:s")
		if err != nil {
			t.Fatal(c.name, err)
		}
		got, err := f.JSON(c.kind, id)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		var a, b any
		if err := errors.Join(json.Unmarshal(got, &a), json.Unmarshal([]byte(c.want), &b)); err != nil {
			t.Fatal(c.name, err)
		}
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}

// TestWater looks for what the settings of the oldest form say with two switches only: the fluids below the ground and the two long veins.
func TestWater(t *testing.T) {
	wet := strings.NewReplacer(`"aquifers_enabled":false`, `"aquifers_enabled":true`, `"ore_veins_enabled":false`, `"ore_veins_enabled":true`, `"preliminary_surface_level":0.0`,
		`"preliminary_surface_level":"a:level","barrier":"a:barrier","fluid_level_floodedness":"a:flooded","fluid_level_spread":"a:spread","lava":"a:lava","vein_toggle":"a:toggle","vein_ridged":"a:ridged","vein_gap":"a:gap"`,
		`"erosion":0.0`, `"erosion":"a:erosion"`, `"depth":0.0`, `"depth":"a:depth"`).Replace(oldest)
	f, err := Open(pack{"noise_settings a:s": wet}, "a:s")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.JSON("noise_settings", "a:s")
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Aquifers map[string]any `json:"aquifers"`
		Router   struct {
			Level struct {
				Type, Input string
				X, Y        struct {
					Size int `json:"cell_size"`
				}
			} `json:"chunk_surface_level"`
		} `json:"noise_router"`
		Rule struct {
			Sequence []map[string]any `json:"sequence"`
		} `json:"material_rule"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"barrier": "a:barrier", "fluid_level_floodedness": "a:flooded", "fluid_level_spread": "a:spread", "lava": "a:lava", "surface_level": "a:level"} {
		if s.Aquifers[name] != want {
			t.Errorf("the aquifers have %v as %s, want %s", s.Aquifers[name], name, want)
		}
	}
	if l := s.Router.Level; l.Type != "minecraft:upscale" || l.Input != "a:level" || l.X.Size != 16 || l.Y.Size != 1 {
		t.Errorf("the surface of a chunk is %+v", l)
	}
	var order []any
	for _, rule := range s.Rule.Sequence {
		order = append(order, rule["type"], rule["ore_block"])
	}
	if want := []any{"minecraft:ore_vein", "minecraft:copper_ore", "minecraft:ore_vein", "minecraft:deepslate_iron_ore", "minecraft:bandlands", nil, "minecraft:block", nil}; !reflect.DeepEqual(order, want) {
		t.Errorf("the rules are %v, want %v", order, want)
	}
	for _, name := range []string{"$", "aquifers_enabled", "ore_veins_enabled"} {
		if strings.Contains(string(raw), name) {
			t.Errorf("%s is left in %s", name, raw)
		}
	}
}

// TestNoise compares the amplitude of a noise with that in the file that 26.3 has for it.
func TestNoise(t *testing.T) {
	for from, want := range map[string]float64{
		`[1.0]`: 0.955388882960065, `[1.0,1.0]`: 0.9494731054427981, `[1.0,1.0,1.0,0.0]`: 0.9381732587751005, `[1.5,0.0,1.0,0.0,0.0,0.0]`: 1.2453007926713473,
		`[0.5,1.0,2.0,1.0,2.0,1.0,0.0,2.0,0.0]`: 0.8361300524356068,
	} {
		f, err := Open(pack{"noise_settings a:s": oldest, "noise a:n": `{"firstOctave":-7,"amplitudes":` + from + `}`}, "a:s")
		if err != nil {
			t.Fatal(err)
		}
		raw, err := f.JSON("noise", "a:n")
		if err != nil {
			t.Fatal(err)
		}
		var n struct {
			Octave     int       `json:"base_octave"`
			Count      int       `json:"octave_count"`
			Base       float64   `json:"base_amplitude"`
			Amplitudes []float64 `json:"amplitude_modifiers"`
		}
		if err := json.Unmarshal(raw, &n); err != nil {
			t.Fatal(err)
		}
		if d := n.Base/want - 1; d > 1e-12 || d < -1e-12 || n.Octave != -7 || n.Count != len(n.Amplitudes) {
			t.Errorf("%s gives %s, want the amplitude %v", from, raw, want)
		}
	}
}

// TestUnknownForms says no to what nobody has measured.
func TestUnknownForms(t *testing.T) {
	f, err := Open(pack{"noise_settings a:s": oldest,
		"density_function a:f":   `{"type":"minecraft:weird_scaled_sampler","input":0.0,"noise":"a:n","rarity_value_mapper":"type_3"}`,
		"density_function a:g":   `{"type":"minecraft:shifted_noise","noise":"a:n","shift_x":0.0,"shift_y":1.0,"shift_z":0.0}`,
		"configured_carver a:c":  `{"type":"minecraft:hole","config":{"yScale":1.0}}`,
		"noise a:n":              `{"firstOctave":-7,"amplitudes":[0.0]}`,
		"configured_feature a:p": `{"type":"minecraft:random_patch","config":{"tries":96,"xz_spread":7,"y_spread":3,"feature":"a:b"}}`,
		"configured_feature a:r": `{"type":"minecraft:pointed_dripstone","config":{"chance_of_taller_dripstone":0.3}}`,
		"configured_feature a:q": `{"type":"minecraft:random_patch","config":{"tries":96,"xz_spread":7,"feature":{"feature":"a:b","placement":[]}}}`,
	}, "a:s")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range [][2]string{{"density_function", "a:f"}, {"density_function", "a:g"}, {"carver", "a:c"}, {"noise", "a:n"}, {"feature", "a:p"}, {"feature", "a:q"}, {"feature", "a:r"}} {
		if _, err := f.JSON(file[0], file[1]); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%v: %v", file, err)
		}
	}
	if _, err := f.JSON("feature", "a:none"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file that is not there: %v", err)
	}
	if d, ok := f.(interface{ Doubles() bool }); !ok || !d.Doubles() {
		t.Error("the oldest form is not said to compute with doubles")
	}
}
