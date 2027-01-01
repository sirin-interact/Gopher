package older

import (
	"encoding/json"
	"errors"
	"io/fs"
	"reflect"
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
		{"cells of 26.3", middle, "density_function", "density_function", `{"type":"minecraft:abs","input":{"type":"minecraft:interpolated","cell_size_xz":8,"cell_size_y":4,"input":1.0}}`, `{"type":"minecraft:abs","input":{"type":"minecraft:upscale","input":1.0,` + cells + `}}`},
		{"a feature", oldest, "configured_feature", "feature", `{"type":"minecraft:simple_block","config":{"to_place":{"type":"minecraft:simple_state_provider","state":{"Name":"a:b","Properties":{"age":"1"}}}}}`,
			`{"type":"minecraft:simple_block","to_place":{"id":"a:b","properties":{"age":"1"}}}`},
		{"a disk of 1.21.11", oldest, "configured_feature", "feature", `{"type":"minecraft:disk","config":{"state_provider":{"fallback":{"type":"minecraft:simple_state_provider","state":{"Name":"a:b"}},"rules":[]}}}`,
			`{"type":"minecraft:disk","state_provider":{"type":"minecraft:rule_based","fallback":{"id":"a:b"},"rules":[]}}`},
		{"a place", oldest, "placed_feature", "placed_feature", `{"feature":"a:b","placement":[{"type":"minecraft:random_offset","xz_spread":{"type":"minecraft:uniform","min_inclusive":-1,"max_inclusive":1},"y_spread":3}]}`,
			`{"feature":"a:b","placement":[{"type":"minecraft:offset","x":{"type":"minecraft:uniform","min_inclusive":-1,"max_inclusive":1},"z":{"type":"minecraft:uniform","min_inclusive":-1,"max_inclusive":1},"y":3}]}`},
		{"a carver of the nether", oldest, "configured_carver", "carver", `{"type":"minecraft:nether_cave","config":{"probability":0.2,"yScale":0.5,"lava_level":{"above_bottom":10},"replaceable":"#a:b"}}`,
			`{"type":"minecraft:cave","probability":0.2,"room_vertical_radius_multiplier":0.5,"start_vertical_radius_multiplier":5.0,"count":{"type":"minecraft:very_biased_to_bottom","min_inclusive":0,"max_inclusive":9},
			"thickness":{"type":"minecraft:trapezoid","min":0.0,"max":6.0,"plateau":2.0}}`},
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
		"density_function a:f":  `{"type":"minecraft:weird_scaled_sampler","input":0.0,"noise":"a:n","rarity_value_mapper":"type_1"}`,
		"density_function a:g":  `{"type":"minecraft:shifted_noise","noise":"a:n","shift_x":0.0,"shift_y":1.0,"shift_z":0.0}`,
		"configured_carver a:c": `{"type":"minecraft:hole","config":{"yScale":1.0}}`,
		"noise a:n":             `{"firstOctave":-7,"amplitudes":[0.0]}`,
	}, "a:s")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range [][2]string{{"density_function", "a:f"}, {"density_function", "a:g"}, {"carver", "a:c"}, {"noise", "a:n"}} {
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
