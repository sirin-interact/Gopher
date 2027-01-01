package older

import "fmt"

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

	router, ok := o["noise_router"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: noise settings without a router", ErrUnsupported)
	}
	if f.form == first {
		for _, name := range [2]string{"aquifers_enabled", "ore_veins_enabled"} {
			if on, _ := o.take(name).(bool); on {
				return nil, fmt.Errorf("%w: %s", ErrUnsupported, name)
			}
		}
		old := object(router)
		router = map[string]any{"chunk_surface_level": old["preliminary_surface_level"]}
		if !isZero(old["preliminary_surface_level"]) {
			return nil, fmt.Errorf("%w: a preliminary surface", ErrUnsupported)
		}
		for _, name := range climate {
			if router[name], err = old.must(name); err != nil {
				return nil, err
			}
		}
		ground, err := old.must("final_density")
		if err != nil {
			return nil, err
		}
		// What structures add to the ground is a function of its own now.
		router["final_density"] = map[string]any{"type": "minecraft:add", "argument1": ground, "argument2": map[string]any{"type": "minecraft:beardifier"}}
	}
	for name, inner := range router {
		if router[name], err = f.density(inner); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
	}
	o["noise_router"] = router
	return m, nil
}
