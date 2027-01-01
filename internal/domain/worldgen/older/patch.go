package older

import (
	"encoding/json"
	"fmt"
)

// patch turns a feature that was tried at many places around one, as 1.21.11 had it, into places that 26.1.2 has for the same features.
func patch(o object) (any, error) {
	tries, err := o.must("tries")
	if err != nil {
		return nil, err
	}
	inner, ok := o.take("feature").(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: a patch of a feature with a name", ErrUnsupported)
	}
	places, ok := inner["placement"].([]any)
	if !ok {
		return nil, fmt.Errorf("%w: a patch of a feature without places", ErrUnsupported)
	}
	around := map[string]any{"type": "minecraft:offset"}
	for name, to := range map[string][]string{"xz_spread": {"x", "z"}, "y_spread": {"y"}} {
		n, ok := o.take(name).(json.Number)
		if !ok {
			return nil, fmt.Errorf("%w: a patch without %s", ErrUnsupported, name)
		}
		for _, axis := range to {
			around[axis] = map[string]any{"type": "minecraft:trapezoid", "min": json.Number("-" + string(n)), "max": n, "plateau": json.Number("0")}
		}
	}
	inner["placement"] = append([]any{map[string]any{"type": "minecraft:count", "count": tries}, around}, places...)
	delete(o, "type")
	if err := o.left(); err != nil {
		return nil, fmt.Errorf("random_patch: %w", err)
	}
	return before(inner), nil
}

// before makes a feature of one with its places.
func before(placed any) any {
	return map[string]any{"type": "minecraft:overlay", "features": []any{placed}}
}
