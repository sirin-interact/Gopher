package older

import (
	"encoding/json"
	"fmt"
)

// carver turns a carver. The caves of the nether were a kind of their own, and what made them and the other kinds different stands in the files of 26.3.
func carver(v any) (any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return v, nil
	}
	kind, _ := m["type"].(string)
	inner, ok := m["config"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: a carver without config", ErrUnsupported)
	}
	o := object(inner)
	// The blocks of debug_settings are only for looking at caves. Lava fills the caves of the overworld up to the same height in all versions, and in the
	// nether that of the sea stands higher than lava_level says. replaceable, the blocks that can be dug, stays: 26.3 digs everything but bedrock.
	for _, name := range [...]string{"debug_settings", "lava_level"} {
		delete(o, name)
	}
	tall, err := o.must("yScale")
	if err != nil {
		return nil, err
	}
	o["type"] = kind
	more := ""
	switch kind {
	case "minecraft:canyon":
		shape, ok := o["shape"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%w: a canyon without a shape", ErrUnsupported)
		}
		shape["y_scale"] = tall
		return inner, nil
	case "minecraft:cave":
		more = `{"count":{"type":"minecraft:very_biased_to_bottom","min_inclusive":0,"max_inclusive":14},"thickness":{"type":"minecraft:trapezoid","min":0.0,"max":3.0,"plateau":1.0},"weird_thickness_bias":true}`
	case "minecraft:nether_cave":
		o["type"] = "minecraft:cave"
		o["leaves"] = "minecraft:cave_air" // all 63362 blocks of the samples, where 26.3 has air (src/measure/n_dug.py of the oracle). 12 of gravel stay, which is not replaceable
		more = `{"count":{"type":"minecraft:very_biased_to_bottom","min_inclusive":0,"max_inclusive":9},"thickness":{"type":"minecraft:trapezoid","min":0.0,"max":6.0,"plateau":2.0},"start_vertical_radius_multiplier":5.0}`
	default:
		return nil, fmt.Errorf("%w: the carver %s", ErrUnsupported, kind)
	}
	o["room_vertical_radius_multiplier"] = tall
	return inner, json.Unmarshal([]byte(more), &inner)
}
