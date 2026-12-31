package item

import (
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Hidden says what nobody but its owner sees of an item.
type Hidden struct {
	More, Less []string // components besides the usual ones, and those of them that everybody sees
	Count      bool
}

// Veil hides what the look of an item does not depend on. It never changes, so all goroutines may use it.
type Veil struct {
	items  *Catalog
	usual  veiled
	models map[string]veiled
	tint   func(Stack) int32
	model  registry.ID
	glint  registry.ID
}

type veiled struct {
	parts map[registry.ID]bool
	count bool
}

// secrets are the components that tell others more than they can see.
var secrets = []key.Key{
	"minecraft:custom_data", "minecraft:damage", "minecraft:unbreakable", "minecraft:custom_name", "minecraft:item_name", "minecraft:lore", "minecraft:rarity",
	"minecraft:enchantments", "minecraft:stored_enchantments", "minecraft:can_place_on", "minecraft:can_break", "minecraft:attribute_modifiers", "minecraft:tooltip_display",
	"minecraft:repair_cost", "minecraft:use_remainder", "minecraft:map_decorations", "minecraft:bundle_contents", "minecraft:potion_contents",
	"minecraft:potion_duration_scale", "minecraft:suspicious_stew_effects", "minecraft:writable_book_content", "minecraft:written_book_content",
	"minecraft:entity_data", "minecraft:bucket_entity_data", "minecraft:block_entity_data", "minecraft:ominous_bottle_amplifier", "minecraft:recipes",
	"minecraft:lodestone_tracker", "minecraft:container", "minecraft:bees", "minecraft:lock", "minecraft:container_loot", "minecraft:debug_stick_state",
}

// NewVeil hides usual from all items but those whose model is a key of models. tint is the color of a potion. unknown are names that this version does not have.
func (c *Catalog) NewVeil(usual Hidden, models map[string]Hidden, tint func(Stack) int32) (v *Veil, unknown []string) {
	of := func(h Hidden) veiled {
		w := veiled{parts: map[registry.ID]bool{}, count: h.Count}
		for _, name := range secrets {
			w.parts[c.ID(componentRegistry, name)] = true
		}
		for hide, names := range map[bool][]string{true: h.More, false: h.Less} {
			for _, name := range names {
				id := c.ID(componentRegistry, key.Key(Canonical(name)))
				if id == registry.None {
					unknown = append(unknown, name)
					continue
				}
				w.parts[id] = hide
			}
		}
		return w
	}
	v = &Veil{items: c, usual: of(usual), models: map[string]veiled{}, tint: tint,
		model: c.ID(componentRegistry, "minecraft:item_model"), glint: c.ID(componentRegistry, "minecraft:enchantment_glint_override")}
	for name, h := range models {
		v.models[Canonical(name)] = of(h)
	}
	return v, unknown
}

// Over returns what others see of a stack.
func (v *Veil) Over(s Stack) Stack {
	if v == nil || s.Empty() {
		return s
	}
	hide := v.usual
	if len(v.models) > 0 {
		if own, ok := v.models[v.modelOf(s)]; ok {
			hide = own
		}
	}
	if hide.count {
		s.Count = 1
	}
	if s.Patch == nil {
		return s
	}
	seen, types := &Patch{}, &v.items.Types
	for _, x := range s.Patch.Set {
		if x.Type == types.ChargedProjectiles {
			x.Data = Bare(x.Data)
		}
		if !hide.parts[x.Type] {
			seen.Set = append(seen.Set, x)
		}
	}
	for _, id := range s.Patch.Removed {
		if !hide.parts[id] {
			seen.Removed = append(seen.Removed, id)
		}
	}
	full := s
	s.Patch = seen
	if seen.empty() {
		s.Patch = nil
	}
	if hide.parts[types.Enchantments] && !v.items.Has(s, v.glint) {
		if spells, _ := v.items.Get(full, types.Enchantments); filled(spells) {
			s = v.items.With(s, v.glint, true)
		}
	}
	if _, brewed, _ := full.Patch.Lookup(types.PotionContents); brewed && hide.parts[types.PotionContents] && v.tint != nil {
		s = v.items.With(s, types.PotionContents, nbt.NewCompound().Put("custom_color", v.tint(full)))
	}
	return s
}

func (v *Veil) modelOf(s Stack) string {
	name, _ := v.items.Get(s, v.model)
	if wire, ok := name.(Opaque); ok {
		name, _ = identifier(wire)
	}
	word, _ := name.(string)
	return Canonical(word)
}

func filled(spells any) bool {
	c, ok := spells.(*nbt.Compound)
	return ok && c.Len() > 0
}

// Bare returns the saved form of the stacks in a container, a bundle or a crossbow without what is special about them.
func Bare(content any) any {
	n := Length(content)
	if n < 0 {
		return &nbt.List{}
	}
	plain := make([]any, n)
	for i := range plain {
		plain[i] = bare(Element(content, i))
	}
	return Pack(plain)
}

func bare(stack any) any {
	c, ok := stack.(*nbt.Compound)
	if !ok {
		return stack // only a name
	}
	out := nbt.NewCompound()
	for name, v := range c.All() {
		switch name {
		case "item":
			out.Put(name, bare(v))
		case "components":
		default:
			out.Put(name, v)
		}
	}
	return out
}
