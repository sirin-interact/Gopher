package itemtest

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Spec describes an item of hand-made data.
type Spec struct {
	Name       string
	Stack      int32 // 0 means 64
	Durability int32
	Remainder  string
	Components map[string]any // defaults in saved form
}

var componentNames = []string{
	"custom_data", "max_stack_size", "max_damage", "damage", "unbreakable", "custom_name", "item_name", "lore", "rarity", "enchantments",
	"repair_cost", "enchantment_glint_override", "food", "enchantable", "equippable", "repairable", "dyed_color", "bundle_contents", "container",
	"potion_contents", "stored_enchantments", "banner_patterns", "base_color", "provides_banner_patterns", "provides_trim_material", "trim",
	"firework_explosion", "fireworks", "written_book_content", "pot_decorations", "dye", "map_id", "block_state", "suspicious_stew_effects",
	"attribute_modifiers", "creative_slot_lock",
}

// Data returns version data with the given items after air. Every item carries the components all items have.
func Data(specs ...Spec) *registry.Data {
	d := &registry.Data{
		Version: registry.Version{Name: "test", Protocol: 779},
		Reg:     map[key.Key]*registry.Registry{},
		Tags:    map[key.Key]map[key.Key][]registry.ID{},
		Enums: map[string][]string{"DyeColor": {
			"white", "orange", "magenta", "light_blue", "yellow", "lime", "pink", "gray",
			"light_gray", "cyan", "purple", "blue", "brown", "green", "red", "black",
		}},
	}
	types := addRegistry(d, "minecraft:data_component_type", componentNames)
	specs = append([]Spec{{Name: "air"}}, specs...)
	names := make([]string, len(specs))
	for i, s := range specs {
		names[i] = s.Name
	}
	items := addRegistry(d, "minecraft:item", names)
	for i, s := range specs {
		it := registry.Item{Key: items.Keys[i], Block: registry.None, Remainder: registry.None, Dye: registry.None}
		if s.Remainder != "" {
			it.Remainder = items.ByKey[key.MC(s.Remainder)]
		}
		add := func(name string, v any) {
			it.Components = append(it.Components, registry.Component{Type: types.ByKey[key.MC(name)], Value: v})
		}
		size := s.Stack
		if size == 0 {
			size = 64
		}
		if s.Durability > 0 {
			size = 1
			add("max_damage", s.Durability)
			add("damage", int32(0))
		}
		add("max_stack_size", size)
		add("repair_cost", int32(0))
		add("enchantments", nbt.NewCompound())
		for name, v := range s.Components {
			add(name, v)
		}
		d.Items = append(d.Items, it)
	}
	d.Files = func(string) ([]byte, bool) { return nil, false }
	return d
}

// Tag adds a tag. Unknown entries panic.
func Tag(d *registry.Data, reg, name string, entries ...string) {
	r := d.Reg[key.Key(full(reg))]
	ids := make([]registry.ID, len(entries))
	for i, e := range entries {
		id, ok := r.ByKey[key.Key(full(e))]
		if !ok {
			panic("itemtest: no " + e + " in " + reg)
		}
		ids[i] = id
	}
	slices.Sort(ids)
	if d.Tags[r.Name] == nil {
		d.Tags[r.Name] = map[key.Key][]registry.ID{}
	}
	d.Tags[r.Name][key.Key(full(name))] = ids
}

// Registry adds a registry whose entries have the given data.
func Registry(d *registry.Data, name string, entries []string, values ...*nbt.Compound) {
	addRegistry(d, full(name), entries).Values = values
}

// Files makes documents available under their paths and returns the sorted paths.
func Files(d *registry.Data, docs map[string]string) []string {
	d.Files = func(path string) ([]byte, bool) {
		doc, ok := docs[path]
		return []byte(doc), ok
	}
	var paths []string
	for path := range docs {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	return paths
}
