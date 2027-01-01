package older

import "fmt"

// providers are the new names of the types that say which block is put somewhere.
var providers = map[string]string{
	"minecraft:weighted_state_provider": "minecraft:weighted", "minecraft:noise_provider": "minecraft:noise", "minecraft:dual_noise_provider": "minecraft:dual_noise",
	"minecraft:noise_threshold_provider": "minecraft:noise_threshold", "minecraft:randomized_int_state_provider": "minecraft:randomized_int",
	"minecraft:rotated_block_provider": "minecraft:rotated", "minecraft:rule_based_state_provider": "minecraft:rule_based",
}

// feature turns features, their places and everything else that has blocks in it.
func feature(v any) (any, error) {
	if l, ok := v.([]any); ok {
		for i := range l {
			var err error
			if l[i], err = feature(l[i]); err != nil {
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
	if _, ok := o["Name"]; ok { // a block state
		state := map[string]any{"id": o.take("Name")}
		if p, ok := o["Properties"]; ok {
			state["properties"] = p
			delete(o, "Properties")
		}
		return state, o.left()
	}
	if _, ok := o["firstOctave"]; ok {
		return noise(v)
	}
	for name, inner := range o {
		turned, err := feature(inner)
		if err != nil {
			return nil, err
		}
		o[name] = turned
	}
	kind, _ := o["type"].(string)
	if rules, ok := o["rules"]; ok && kind == "" && o["fallback"] != nil && len(o) == 2 && rules != nil {
		o["type"] = "minecraft:rule_based" // the only kind of provider that a disk of 1.21.11 could have
	}
	if name, ok := providers[kind]; ok {
		o["type"] = name
	}
	switch kind {
	case "minecraft:simple_state_provider": // a state is a provider of itself now
		return o.must("state")
	case "minecraft:random_offset":
		o["type"] = "minecraft:offset"
		wide, err := o.must("xz_spread")
		if err != nil {
			return nil, err
		}
		o["x"], o["z"] = wide, wide
		return m, o.moved("y_spread", "y")
	}
	// The fields of a feature were in one of their own.
	if inner, ok := o["config"].(map[string]any); ok {
		delete(o, "config")
		for name, v := range inner {
			if _, twice := o[name]; twice {
				return nil, fmt.Errorf("%w: %s has %s twice", ErrUnsupported, kind, name)
			}
			o[name] = v
		}
	}
	switch kind {
	case "minecraft:random_patch", "minecraft:flower", "minecraft:no_bonemeal_flower": // three names of the same, as far as the land goes
		return patch(o)
	case "minecraft:tree":
		return m, trunk(o)
	case "minecraft:alter_ground":
		return m, beneath(o)
	}
	return m, retell(kind, o)
}
