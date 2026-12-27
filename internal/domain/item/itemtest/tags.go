package itemtest

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// resolveTags reads data/<namespace>/tags/<registry>/<path>.json for every registry of d.
func resolveTags(d *registry.Data, files map[string][]byte) (map[key.Key]map[key.Key][]registry.ID, error) {
	type tag struct{ registry, name key.Key }
	raw := map[tag][]string{}
	for path, doc := range files {
		parts := strings.SplitN(path, "/", 4)
		if len(parts) != 4 || parts[2] != "tags" {
			continue
		}
		name := strings.TrimSuffix(parts[3], ".json")
		for i := len(name) - 1; i > 0; i-- {
			reg := key.MC(name[:i])
			if name[i] != '/' || d.Reg[reg] == nil {
				continue
			}
			var file struct{ Values []any }
			if err := json.Unmarshal(doc, &file); err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			id := tag{reg, key.Key(parts[1] + ":" + name[i+1:])}
			raw[id] = []string{}
			for _, v := range file.Values {
				if m, ok := v.(map[string]any); ok {
					v = m["id"]
				}
				raw[id] = append(raw[id], v.(string))
			}
			break
		}
	}
	out := map[key.Key]map[key.Key][]registry.ID{}
	var collect func(id tag, dst []registry.ID, depth int) []registry.ID
	collect = func(id tag, dst []registry.ID, depth int) []registry.ID {
		if depth > 32 {
			return dst
		}
		for _, v := range raw[id] {
			if inner, ok := strings.CutPrefix(v, "#"); ok {
				dst = collect(tag{id.registry, key.Key(full(inner))}, dst, depth+1)
			} else if entry, ok := d.Reg[id.registry].ByKey[key.Key(full(v))]; ok {
				dst = append(dst, entry)
			}
		}
		return dst
	}
	for id := range raw {
		if out[id.registry] == nil {
			out[id.registry] = map[key.Key][]registry.ID{}
		}
		ids := collect(id, nil, 0)
		slices.Sort(ids)
		out[id.registry][id.name] = slices.Compact(ids)
	}
	return out, nil
}
