package older

import (
	"encoding/json"
	"fmt"
)

// island is the density of the islands of the end, which the oldest form had as one function of its own. The game gives the same number for both forms at all of 3000 places.
const islands = `{"type":"minecraft:cache","input":{"type":"minecraft:max",
"left":{"type":"minecraft:slice","axis":"y","coordinate":0,"input":{"type":"minecraft:mul","right":0.0078125,"left":{"type":"minecraft:sub","right":8.0,
"left":{"type":"minecraft:clamp","min":-100.0,"max":80.0,"input":{"type":"minecraft:sub","left":100.0,"right":{"type":"minecraft:distance_to_point","metric":"euclidean","point":[0,0,0]}}}}}},
"right":{"type":"minecraft:end_outer_islands"}}}`

// density turns a density function: a number, a name or an object, and everything in it.
func (f *files) density(v any) (any, error) {
	if l, ok := v.([]any); ok { // the points of a spline
		for i := range l {
			var err error
			if l[i], err = f.density(l[i]); err != nil {
				return nil, err
			}
		}
		return l, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return v, nil
	}
	o := object(m)
	for name, inner := range o {
		turned, err := f.density(inner)
		if err != nil {
			return nil, err
		}
		o[name] = turned
	}
	kind, _ := o["type"].(string)
	if kind == "minecraft:interpolated" {
		return f.interpolated(o)
	}
	if f.form != first {
		return m, nil
	}
	switch kind {
	case "minecraft:add", "minecraft:mul", "minecraft:min", "minecraft:max":
		return m, o.moved("argument1", "left", "argument2", "right")
	case "minecraft:abs", "minecraft:square", "minecraft:cube", "minecraft:half_negative", "minecraft:quarter_negative", "minecraft:squeeze", "minecraft:blend_density":
		return m, o.moved("argument", "input")
	case "minecraft:invert":
		o["type"] = "minecraft:reciprocal"
		return m, o.moved("argument", "input")
	case "minecraft:cache_2d", "minecraft:cache_once", "minecraft:flat_cache":
		// A flat_cache has the value of the corner for all of its square of four blocks, but only near the chunk that is made. The ground and the biomes ask at the corners anyway, and
		// the fluids below the ground see to it themselves (terrain.fluids.excluded).
		o["type"] = "minecraft:cache"
		return m, o.moved("argument", "input")
	case "minecraft:y_clamped_gradient":
		o["type"], o["axis"] = "minecraft:gradient", "y"
		return m, o.moved("from_y", "from_coordinate", "to_y", "to_coordinate")
	case "minecraft:shifted_noise":
		o["type"] = "minecraft:noise"
		if y, err := o.must("shift_y"); err != nil || !isZero(y) {
			return nil, fmt.Errorf("%w: a noise that is shifted upwards", ErrUnsupported)
		}
		nether, still := toNether[o["noise"]]
		if still = still && f.legacy; still {
			o["noise"] = nether
		}
		for _, name := range [2]string{"shift_x", "shift_z"} {
			if still || isZero(o[name]) {
				delete(o, name)
			}
		}
		return m, nil
	case "minecraft:shift_a", "minecraft:shift_b":
		return m, o.moved("argument", "noise")
	case "minecraft:end_islands":
		var v any
		return v, json.Unmarshal([]byte(islands), &v)
	case "minecraft:weird_scaled_sampler":
		return sampler(o)
	}
	return m, nil
}

// sizes are what the two kinds of a sampler do: below the first limit the noise is so many times as large and as strong as the first number says, then up to the second limit
// as the second one, and so on. The files of 26.2 have them where those of 26.1.2 have a sampler.
var sizes = map[any]struct{ limits, sizes []float64 }{
	"type_1": {[]float64{-0.5, 0, 0.5}, []float64{0.75, 1, 1.5, 2}},
	"type_2": {[]float64{-0.75, -0.5, 0.5, 0.75}, []float64{0.5, 0.75, 1, 2, 3}},
}

func sampler(o object) (any, error) {
	of, ok := sizes[o.take("rarity_value_mapper")]
	if !ok {
		return nil, fmt.Errorf("%w: %v of an unknown kind", ErrUnsupported, o["type"])
	}
	noise, err := o.must("noise")
	if err != nil {
		return nil, err
	}
	input, err := o.must("input")
	if err != nil {
		return nil, err
	}
	var all []any
	for _, size := range of.sizes {
		all = append(all, map[string]any{"type": "minecraft:mul", "left": map[string]any{"type": "minecraft:noise", "noise": noise, "xz_scale": 1 / size, "y_scale": 1 / size}, "right": size})
	}
	chosen := map[string]any{"type": "minecraft:interval_select", "input": input, "thresholds": of.limits, "functions": all}
	return map[string]any{"type": "minecraft:abs", "input": chosen}, o.left()
}

// interpolated mixes the values at the corners of cells. Their size was a field of the function in 26.3, and one of the whole dimension before.
func (f *files) interpolated(o object) (any, error) {
	wide, tall := any(f.wide), any(f.tall)
	if f.form == first {
		if err := o.moved("argument", "input"); err != nil {
			return nil, err
		}
	} else {
		var err error
		if wide, err = o.must("cell_size_xz"); err != nil {
			return nil, err
		}
		if tall, err = o.must("cell_size_y"); err != nil {
			return nil, err
		}
	}
	return upscaled(o["input"], wide, tall), nil
}

// upscaled mixes the values of a function between the corners of cells of a size.
func upscaled(input, wide, tall any) any {
	o := map[string]any{"type": "minecraft:upscale", "input": input}
	for axis, size := range map[string]any{"x": wide, "y": tall, "z": wide} {
		o[axis] = map[string]any{"cell_size": size, "mode": "interpolate_linear"}
	}
	return o
}
