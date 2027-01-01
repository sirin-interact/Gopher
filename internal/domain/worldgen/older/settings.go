package older

import (
	"encoding/json"
	"fmt"
)

// climate are the parts of the noise router that both forms have under the same name.
var climate = [...]string{"temperature", "vegetation", "continents", "erosion", "depth", "ridges"}

// settings turns noise settings with everything in them.
func (f *files) settings(v any) (any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: noise settings that are no object", ErrUnsupported)
	}
	o := object(m)
	block, err := o.must("default_block")
	if err != nil {
		return nil, err
	}
	rule := o["material_rule"]
	if f.form == first {
		if rule, err = o.must("surface_rule"); err != nil {
			return nil, err
		}
		if rule, err = feature(rule); err != nil { // the blocks in it
			return nil, err
		}
		if block, err = feature(block); err != nil {
			return nil, err
		}
		if o["default_fluid"], err = feature(o["default_fluid"]); err != nil {
			return nil, err
		}
	}
	// Ground that no rule turns into something stayed the usual block. Now there is none, the rules have to end with it.
	o["material_rule"] = map[string]any{"type": "minecraft:sequence", "sequence": []any{rule, map[string]any{"type": "minecraft:block", "result_state": block}}}

	parts, ok := o["noise_router"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: noise settings without a router", ErrUnsupported)
	}
	for name, inner := range parts {
		if parts[name], err = f.density(inner); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	if f.form != first {
		return m, nil
	}
	level := parts["preliminary_surface_level"]
	router := map[string]any{"chunk_surface_level": level}
	if !isZero(level) {
		router["chunk_surface_level"] = upscaled(level, 16, 1)
	}
	for _, name := range climate {
		if router[name], err = object(parts).must(name); err != nil {
			return nil, err
		}
	}
	// What structures add to the ground is a function of its own now.
	router["final_density"] = map[string]any{"type": "minecraft:add", "left": parts["final_density"], "right": map[string]any{"type": "minecraft:beardifier"}}
	for name, v := range router { // must takes what it returns away
		parts[name] = v
	}
	if on, _ := o.take("aquifers_enabled").(bool); on {
		if o["aquifers"], err = aquifers(parts, level); err != nil {
			return nil, err
		}
	}
	if on, _ := o.take("ore_veins_enabled").(bool); on {
		veins, err := veins(parts)
		if err != nil {
			return nil, err
		}
		rules := o["material_rule"].(map[string]any)
		rules["sequence"] = append(veins, rules["sequence"].([]any)...)
	}
	o["noise_router"] = router
	return m, nil
}

// read turns a text with names of functions in the place of $NAME into a value.
func read(text string, names map[string]any) (any, error) {
	var v any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		return nil, err
	}
	var fill func(v any) any
	fill = func(v any) any {
		switch v := v.(type) {
		case string:
			if of, ok := names[v]; ok {
				return of
			}
		case []any:
			for i := range v {
				v[i] = fill(v[i])
			}
		case map[string]any:
			for k := range v {
				v[k] = fill(v[k])
			}
		}
		return v
	}
	return fill(v), nil
}

// aquifers puts together what the newer forms have in one place. What keeps aquifers out of the deep dark was code then. It is taken from the files of 26.3, and agrees with the land.
func aquifers(router map[string]any, level any) (any, error) {
	return read(`{"barrier":"$barrier","fluid_level_floodedness":"$floodedness","fluid_level_spread":"$spread","lava":"$lava","surface_level":"$level",
		"exclusion":{"type":"minecraft:min","left":{"type":"minecraft:sub","left":-0.225,"right":"$erosion"},
			"right":{"type":"minecraft:max","left":{"type":"minecraft:sub","left":"$depth","right":0.9},"right":0.0}}}`, map[string]any{
		"$barrier": router["barrier"], "$floodedness": router["fluid_level_floodedness"], "$spread": router["fluid_level_spread"], "$lava": router["lava"],
		"$level": level, "$erosion": router["erosion"], "$depth": router["depth"],
	})
}

// veins are the two rules for ore in long veins, which were code as well. They come from the files of 26.3, with the functions of the router: the toggle says which of the two a vein
// is, and the ridges where it runs.
func veins(router map[string]any) ([]any, error) {
	var all []any
	for _, v := range [2]struct {
		side, low, high, end, filler, ore, raw string // high belongs to it, unlike in 26.3
	}{{"$toggle", "0.0", "50.0", "51.0", "granite", "copper_ore", "raw_copper_block"}, {"$other", "-60.0", "-8.0", "-7.0", "tuff", "deepslate_iron_ore", "raw_iron_block"}} {
		const choice = `{"type":"minecraft:range_choice","min_inclusive":0.0,"max_exclusive":1000000.0,"when_out_of_range":-1.0,`
		one, err := read(`{"type":"minecraft:ore_vein","filler_block":"minecraft:`+v.filler+`","ore_block":"minecraft:`+v.ore+`","raw_ore_block":"minecraft:`+v.raw+`","raw_ore_chance":0.02,
			"filler_gap":{"type":"minecraft:sub","left":-0.3,"right":"$gap"},
			"richness":{"type":"minecraft:add","right":-0.3,"left":{"type":"minecraft:mul","right":1.0,"left":{"type":"minecraft:clamp","min":0.4,"max":0.6,"input":{"type":"minecraft:abs","input":"$toggle"}}}},
			"density":{"type":"minecraft:range_choice","input":"minecraft:y","min_inclusive":`+v.low+`,"max_exclusive":`+v.end+`,"when_out_of_range":-1.0,
				"when_in_range":`+choice+`"input":"$mask","when_in_range":`+choice+`"when_in_range":0.7,"input":
					{"type":"minecraft:add","left":{"type":"minecraft:sub","left":"`+v.side+`","right":0.4},"right":{"type":"minecraft:add","right":-0.2,"left":{"type":"minecraft:mul","right":0.01,
						"left":{"type":"minecraft:clamp","min":0.0,"max":20.0,"input":{"type":"minecraft:min",
							"left":{"type":"minecraft:sub","left":`+v.high+`,"right":"minecraft:y"},"right":{"type":"minecraft:sub","left":"minecraft:y","right":`+v.low+`}}}}}}}}}}`, map[string]any{
			"$gap": router["vein_gap"], "$toggle": router["vein_toggle"], "$other": map[string]any{"type": "minecraft:negate", "input": router["vein_toggle"]},
			"$mask": map[string]any{"type": "minecraft:cache", "input": map[string]any{"type": "minecraft:range_choice", "input": router["vein_toggle"], "min_inclusive": -0.4, "max_exclusive": 0.4,
				"when_in_range": -1.0, "when_out_of_range": map[string]any{"type": "minecraft:negate", "input": router["vein_ridged"]}}},
		})
		if err != nil {
			return nil, err
		}
		all = append(all, one)
	}
	return all, nil
}
