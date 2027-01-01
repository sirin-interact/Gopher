package density

import (
	"errors"
	"fmt"
	"math"
	"testing"
)

// pack is a data pack held in a map, by "kind:id".
type pack map[string]string

func (p pack) JSON(kind, id string) ([]byte, error) {
	data, ok := p[kind+":"+id]
	if !ok {
		return nil, fmt.Errorf("no %s file %s", kind, id)
	}
	return []byte(data), nil
}

// build reads one function of a data pack.
func build(tb testing.TB, files pack, json string) *Function {
	tb.Helper()

	b := NewBuilder(Config{Seed: 7, Files: files})
	f, err := b.Function([]byte(json))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

const (
	c2 = `{"type":"constant","value":2}`
	c3 = `{"type":"constant","value":3}`
	c4 = `{"type":"constant","value":4}`
)

func TestSmallFunctions(t *testing.T) {
	files := pack{
		"density_function:test:sum":  `{"type":"add","left":` + c2 + `,"right":` + c3 + `}`,
		"density_function:test:ramp": `{"type":"gradient","axis":"y","from_coordinate":-10,"to_coordinate":10,"from_value":0,"to_value":100}`,
	}

	for _, c := range []struct {
		name, json string
		at         [3]int32
		want       float32
	}{
		{name: "constant", json: `{"type":"minecraft:constant","value":2.5}`, want: 2.5},
		{name: "number", json: `1.5`, want: 1.5},
		{name: "reference", json: `"test:sum"`, want: 5},
		{name: "sub", json: `{"type":"sub","left":` + c3 + `,"right":` + c2 + `}`, want: 1},
		{name: "mul", json: `{"type":"mul","left":` + c2 + `,"right":` + c3 + `}`, want: 6},
		{name: "div by a constant", json: `{"type":"div","left":` + c3 + `,"right":` + c4 + `}`, want: 0.75},
		{name: "min", json: `{"type":"min","left":` + c3 + `,"right":` + c2 + `}`, want: 2},
		{name: "max", json: `{"type":"max","left":` + c3 + `,"right":` + c2 + `}`, want: 3},
		{name: "abs", json: `{"type":"abs","input":-3}`, want: 3},
		{name: "square", json: `{"type":"square","input":3}`, want: 9},
		{name: "cube", json: `{"type":"cube","input":3}`, want: 27},
		{name: "negate", json: `{"type":"negate","input":3}`, want: -3},
		{name: "reciprocal", json: `{"type":"reciprocal","input":4}`, want: 0.25},
		{name: "sqrt", json: `{"type":"sqrt","input":4}`, want: 2},
		{name: "sign of a negative", json: `{"type":"sign","input":-0.5}`, want: -1},
		{name: "sign of zero", json: `{"type":"sign","input":0}`, want: 0},
		{name: "half_negative", json: `{"type":"half_negative","input":-3}`, want: -1.5},
		{name: "half_negative of a positive", json: `{"type":"half_negative","input":3}`, want: 3},
		{name: "quarter_negative", json: `{"type":"quarter_negative","input":-3}`, want: -0.75},
		{name: "squeeze of nothing", json: `{"type":"squeeze","input":0}`, want: 0},
		{name: "clamp", json: `{"type":"clamp","input":5,"min":-1,"max":1}`, want: 1},
		{name: "lerp", json: `{"type":"lerp","alpha":0.5,"first":0,"second":10}`, want: 5},
		{name: "lerp of one", json: `{"type":"lerp","alpha":{"type":"blend_alpha"},"first":0,"second":10}`, want: 10},
		{name: "lerp of none", json: `{"type":"lerp","alpha":{"type":"blend_offset"},"first":7,"second":10}`, want: 7},
		{name: "range_choice in", json: `{"type":"range_choice","input":5,"min_inclusive":0,"max_exclusive":10,"when_in_range":1,"when_out_of_range":-1}`, want: 1},
		{name: "range_choice out", json: `{"type":"range_choice","input":15,"min_inclusive":0,"max_exclusive":10,"when_in_range":1,"when_out_of_range":-1}`, want: -1},
		{name: "interval_select", json: `{"type":"interval_select","input":5,"thresholds":[0,10],"functions":[1,2,3]}`, want: 2},
		{name: "interval_select below", json: `{"type":"interval_select","input":-5,"thresholds":[0,10],"functions":[1,2,3]}`, want: 1},
		{name: "cache", json: `{"type":"cache","input":` + c3 + `}`, want: 3},
		{name: "blend_density", json: `{"type":"blend_density","input":` + c3 + `}`, want: 3},
		{name: "blend_alpha", json: `{"type":"blend_alpha"}`, want: 1},
		{name: "blend_offset", json: `{"type":"blend_offset"}`, want: 0},
		{name: "beardifier", json: `{"type":"beardifier"}`, want: 0},
		{name: "gradient below", json: `{"type":"gradient","axis":"y","from_coordinate":0,"to_coordinate":10,"from_value":0,"to_value":100}`, at: [3]int32{0, -5, 0}, want: 0},
		{name: "gradient in", json: `{"type":"gradient","axis":"y","from_coordinate":0,"to_coordinate":10,"from_value":0,"to_value":100}`, at: [3]int32{0, 5, 0}, want: 50},
		{name: "gradient of a pack", json: `"test:ramp"`, at: [3]int32{0, 0, 0}, want: 50},
		{name: "distance", json: `{"type":"distance_to_point","metric":"minecraft:euclidean","point":[0,0,0]}`, at: [3]int32{3, 4, 12}, want: 13},
		{name: "slice", json: `{"type":"slice","input":{"type":"gradient","axis":"x","from_coordinate":0,"to_coordinate":10,"from_value":0,"to_value":100},"axis":"x","coordinate":5}`, at: [3]int32{1, 0, 0}, want: 50},
		{name: "spline of a number", json: `{"type":"spline","spline":1.25}`, want: 1.25},
		{name: "spline of one point", json: `{"type":"spline","spline":{"coordinate":0,"points":[{"location":0,"value":1.5}]}}`, want: 1.5},
	} {
		c := c
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			if got := build(t, files, c.json).At(c.at[0], c.at[1], c.at[2]); got != c.want {
				t.Errorf("At(%d, %d, %d) = %v, want %v", c.at[0], c.at[1], c.at[2], got, c.want)
			}
		})
	}
}

// TestUpscale checks one interpolation step against the corners it mixes.
func TestUpscale(t *testing.T) {
	files := pack{
		"density_function:test:one": `{"type":"constant","value":1}`,
	}
	// The input is the x of the place, in blocks, so that the corners are known.
	json := `{"type":"upscale","input":{"type":"gradient","axis":"x","from_coordinate":-100,"to_coordinate":100,"from_value":-100,"to_value":100},
		"x":{"cell_size":4,"mode":"interpolate_linear"},"y":{"cell_size":4,"mode":"interpolate_linear"},"z":{"cell_size":4,"mode":"interpolate_linear"}}`

	f := build(t, files, json)
	// At x = 2 in a cell of 4 blocks that starts at 0: half way between the corners.
	got := f.At(2, 0, 0)
	if want := mix(0.5, float32(0), float32(4)); got != want {
		t.Errorf("At(2, 0, 0) = %v, want %v", got, want)
	}
	// A place on a corner is the corner itself.
	if got := f.At(0, 0, 0); got != 0 {
		t.Errorf("At(0, 0, 0) = %v, want 0", got)
	}
}

func TestErrors(t *testing.T) {
	files := pack{
		"density_function:test:circle":  `{"type":"add","left":"test:circle","right":0}`,
		"density_function:test:through": `{"type":"sub","left":0,"right":"test:circle"}`,
	}

	for _, c := range []struct {
		name, json string
		want       error
	}{
		{name: "a circle", json: `"test:circle"`, want: ErrCircle},
		{name: "a circle through another", json: `"test:through"`, want: ErrCircle},
		{name: "an unknown type", json: `{"type":"nonsense","input":0}`, want: ErrUnsupported},
		{name: "an unknown field", json: `{"type":"constant","value":0,"extra":1}`, want: ErrUnsupported},
		{name: "an unknown mode", json: `{"type":"upscale","input":0,"x":{"cell_size":1,"mode":"nearest"},"y":{"cell_size":1,"mode":"interpolate_linear"},"z":{"cell_size":1,"mode":"interpolate_linear"}}`, want: ErrUnsupported},
		{name: "a cell of size -1", json: `{"type":"upscale","input":0,"x":{"cell_size":1,"mode":"interpolate_linear"},"y":{"cell_size":1,"mode":"interpolate_linear"},"z":{"cell_size":-1,"mode":"interpolate_linear"}}`, want: ErrUnsupported},
		{name: "a cell of size 0", json: `{"type":"upscale","input":0,"x":{"cell_size":1,"mode":"interpolate_linear"},"y":{"cell_size":1,"mode":"interpolate_linear"},"z":{"cell_size":0,"mode":"interpolate_linear"}}`, want: ErrUnsupported},
		{name: "a cell of size 0.5", json: `{"type":"upscale","input":0,"x":{"cell_size":1,"mode":"interpolate_linear"},"y":{"cell_size":1,"mode":"interpolate_linear"},"z":{"cell_size":0.5,"mode":"interpolate_linear"}}`, want: ErrUnsupported},
		{name: "a cell of size 1000000", json: `{"type":"upscale","input":0,"x":{"cell_size":1,"mode":"interpolate_linear"},"y":{"cell_size":1,"mode":"interpolate_linear"},"z":{"cell_size":1000000,"mode":"interpolate_linear"}}`, want: ErrUnsupported},
		{name: "a missing file", json: `"test:nowhere"`, want: nil},
	} {
		c := c
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			b := NewBuilder(Config{Seed: 7, Files: files})
			f, err := b.Function([]byte(c.json))
			if c.want == nil {
				if err == nil {
					t.Fatalf("Function(%s) = %v, want an error", c.json, f)
				}
				return
			}
			if !errors.Is(err, c.want) {
				t.Fatalf("Function(%s): %v, want %v", c.json, err, c.want)
			}
			if f != nil {
				t.Errorf("Function(%s) returned a function and an error", c.json)
			}
		})
	}
}

// TestSharedNoise says that the same noise and the same reference are read once.
func TestSharedNoise(t *testing.T) {
	files := pack{"noise:test:flat": `{"base_amplitude":1,"base_octave":0,"octave_count":1,"amplitude_modifiers":[1]}`}

	b := NewBuilder(Config{Seed: 7, Files: files})
	first, err := b.Noise("test:flat")
	if err != nil {
		t.Fatal(err)
	}
	second, err := b.Noise("test:flat")
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Error("the same noise twice is two noises")
	}
	if math.IsNaN(float64(first.Get(0.5, 0.25, -1))) {
		t.Error("a noise that is not a number")
	}
}
