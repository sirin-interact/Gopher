package item

import (
	"encoding/binary"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Before this protocol some components named their tags and holders in a form of their own.
const holderSetsInItems = 775

type wireDecoder func(c *Catalog, wire []byte) (any, bool)

// defaultDecoders read the default components the game logic needs. The rest stays in its network form.
var defaultDecoders = map[key.Key]wireDecoder{
	"minecraft:max_stack_size":           number,
	"minecraft:max_damage":               number,
	"minecraft:damage":                   number,
	"minecraft:repair_cost":              number,
	"minecraft:unbreakable":              unit,
	"minecraft:rarity":                   rarity,
	"minecraft:enchantments":             emptyMap,
	"minecraft:stored_enchantments":      emptyMap,
	"minecraft:bundle_contents":          emptyList,
	"minecraft:container":                emptyList,
	"minecraft:bees":                     emptyList,
	"minecraft:banner_patterns":          emptyList,
	"minecraft:charged_projectiles":      emptyList,
	"minecraft:suspicious_stew_effects":  emptyList,
	"minecraft:ominous_bottle_amplifier": number,
	"minecraft:fireworks":                plainRocket,
	"minecraft:pot_decorations":          plainPot,
	"minecraft:potion_contents":          emptyPotion,
	"minecraft:enchantable":              enchantable,
	"minecraft:block_state":              blockState,
	"minecraft:dye":                      dyeColor,
	"minecraft:repairable":               repairable,
	"minecraft:provides_banner_patterns": bannerPatterns,
	"minecraft:provides_trim_material":   holder("minecraft:trim_material"),
	"minecraft:instrument":               holder("minecraft:instrument"),
	"minecraft:jukebox_playable":         holder("minecraft:jukebox_song"),
	"minecraft:cooking_fuel":             providers("burn_time", "speed_multiplier"),
	"minecraft:brewing_fuel":             providers("uses", "speed_multiplier"),
	"minecraft:compostable":              providers("layers"),
	"minecraft:block_transformer":        transformer,
	"minecraft:dispense_behavior":        behaviour,
	"minecraft:attribute_modifiers":      modifiers,
}

func (c *Catalog) readDefaults() {
	names := c.Data.Reg[componentRegistry].Keys
	type blob struct {
		t    registry.ID
		wire string
	}
	seen := map[blob]any{}
	c.defaults = make([][]Value, len(c.Data.Items))
	c.models = map[registry.ID][]model{}
	for _, t := range [...]registry.ID{c.Types.CookingFuel, c.Types.BrewingFuel, c.Types.Compostable, c.Types.DispenseBehavior, c.Types.BlockTransformer} {
		if t != registry.None {
			c.models[t] = nil
		}
	}
	c.stackSizes = make([]int32, len(c.Data.Items))
	for i := range c.Data.Items {
		components := c.Data.Items[i].Components
		values := make([]Value, len(components))
		for k, v := range components {
			data := v.Value
			if data == nil {
				id := blob{v.Type, string(v.Wire)}
				if data = seen[id]; data == nil {
					data = c.decodeDefault(names[v.Type], v.Wire)
					seen[id] = data
				}
			}
			values[k] = Value{Type: v.Type, Data: data}
			if models, wanted := c.models[v.Type]; wanted && !slices.ContainsFunc(models, func(m model) bool { return equalData(m.data, data) }) {
				c.models[v.Type] = append(models, model{data, registry.ID(i)})
			}
		}
		c.defaults[i] = values
		size, _ := c.Default(registry.ID(i), c.Types.MaxStackSize)
		n, _ := nbt.AsInt64(size)
		c.stackSizes[i] = clampStackSize(int32(n))
	}
}

func (c *Catalog) decodeDefault(name key.Key, wire []byte) any {
	if decode := defaultDecoders[name]; decode != nil {
		if v, ok := decode(c, wire); ok {
			return v
		}
	}
	return Opaque(wire)
}

func varInt(b []byte) (int32, []byte, bool) {
	var v uint32
	for i := range min(len(b), 5) {
		v |= uint32(b[i]&0x7F) << (7 * i)
		if b[i] < 0x80 {
			return int32(v), b[i+1:], true
		}
	}
	return 0, nil, false
}

func number(_ *Catalog, wire []byte) (any, bool) {
	v, rest, ok := varInt(wire)
	return v, ok && len(rest) == 0
}

func unit(_ *Catalog, wire []byte) (any, bool) { return Unit{}, len(wire) == 0 }

func rarity(_ *Catalog, wire []byte) (any, bool) {
	names := [...]string{"common", "uncommon", "rare", "epic"}
	if v, rest, ok := varInt(wire); ok && len(rest) == 0 && v >= 0 && int(v) < len(names) {
		return names[v], true
	}
	return nil, false
}

func isZero(wire []byte) bool { return len(wire) == 1 && wire[0] == 0 }

func emptyMap(_ *Catalog, wire []byte) (any, bool)  { return nbt.NewCompound(), isZero(wire) }
func emptyList(_ *Catalog, wire []byte) (any, bool) { return &nbt.List{}, isZero(wire) }

func emptyPotion(_ *Catalog, wire []byte) (any, bool) {
	return nbt.NewCompound(), string(wire) == "\x00\x00\x00\x00"
}

func enchantable(_ *Catalog, wire []byte) (any, bool) {
	v, rest, ok := varInt(wire)
	return nbt.NewCompound().Put("value", v), ok && len(rest) == 0
}

// blockState reads the names and values of properties.
func blockState(_ *Catalog, wire []byte) (any, bool) {
	n, rest, ok := varInt(wire)
	data := nbt.NewCompound()
	for range n {
		var words [2]string
		for i := range words {
			size, after, fine := varInt(rest)
			if ok = ok && fine && size >= 0 && int(size) <= len(after); !ok {
				return nil, false
			}
			words[i], rest = string(after[:size]), after[size:]
		}
		data.Put(words[0], words[1])
	}
	return data, ok && len(rest) == 0
}

func dyeColor(c *Catalog, wire []byte) (any, bool) {
	v, rest, ok := varInt(wire)
	if !ok || len(rest) > 0 || v < 0 || int(v) >= len(c.dyes) {
		return nil, false
	}
	return c.dyes[v], true
}

func identifier(wire []byte) (any, bool) {
	n, rest, ok := varInt(wire)
	return Canonical(string(rest)), ok && int(n) == len(rest)
}

// providers reads fields that name where their numbers come from.
func providers(fields ...string) wireDecoder {
	return func(_ *Catalog, wire []byte) (any, bool) {
		data := nbt.NewCompound()
		for _, field := range fields {
			if len(wire) == 0 || wire[0] != 0 {
				return nil, false
			}
			n, rest, ok := varInt(wire[1:])
			if !ok || n < 0 || int(n) > len(rest) {
				return nil, false
			}
			data.Put(field, Canonical(string(rest[:n])))
			wire = rest[n:]
		}
		return data, len(wire) == 0
	}
}

func transformer(c *Catalog, wire []byte) (any, bool) {
	id, rest, ok := varInt(wire)
	name := c.Name("minecraft:block_transformer", registry.ID(id))
	return string(name), ok && len(rest) == 0 && name != ""
}

// behaviour reads a name that is sent as NBT.
func behaviour(_ *Catalog, wire []byte) (any, bool) {
	if len(wire) < 3 || wire[0] != byte(nbt.String) || int(wire[1])<<8|int(wire[2]) != len(wire)-3 {
		return nil, false
	}
	return Canonical(string(wire[3:])), true
}

func tag(wire []byte) (any, bool) {
	name, ok := identifier(wire)
	return "#" + name.(string), ok
}

func (c *Catalog) holderSet(reg key.Key, wire []byte) (any, bool) {
	n, rest, ok := varInt(wire)
	if !ok || n < 0 || int(n)-1 > len(rest) {
		return nil, false
	}
	if n == 0 {
		return tag(rest)
	}
	names := make([]any, n-1)
	for i := range names {
		var id int32
		if id, rest, ok = varInt(rest); !ok {
			return nil, false
		}
		name := c.Name(reg, registry.ID(id))
		if name == "" {
			return nil, false
		}
		names[i] = string(name)
	}
	if len(names) == 1 {
		return names[0], len(rest) == 0
	}
	return Pack(names), len(rest) == 0
}

func repairable(c *Catalog, wire []byte) (any, bool) {
	set, ok := c.holderSet(itemRegistry, wire)
	if !ok {
		return nil, false
	}
	return nbt.NewCompound().Put("items", set), true
}

func bannerPatterns(c *Catalog, wire []byte) (any, bool) {
	if c.Data.Version.Protocol < holderSetsInItems {
		return tag(wire)
	}
	return c.holderSet("minecraft:banner_pattern", wire)
}

func holder(reg key.Key) wireDecoder {
	return func(c *Catalog, wire []byte) (any, bool) {
		if c.Data.Version.Protocol < holderSetsInItems {
			if len(wire) == 0 {
				return nil, false
			}
			if byKey := wire[0] == 0; byKey {
				return identifier(wire[1:])
			}
			wire = wire[1:]
		}
		id, rest, ok := varInt(wire)
		name := c.Name(reg, registry.ID(id-1))
		return string(name), ok && len(rest) == 0 && name != ""
	}
}

// modifiers reads what an item does to attributes, unless it has words of its own for it.
func modifiers(c *Catalog, wire []byte) (any, bool) {
	n, rest, good := varInt(wire)
	next := func() (v int32) {
		var ok bool
		v, rest, ok = varInt(rest)
		good = good && ok
		return v
	}
	list := &nbt.List{}
	for ; n > 0 && good; n-- {
		of := c.Name("minecraft:attribute", registry.ID(next()))
		long := int(next())
		if !good || long < 0 || long+8 > len(rest) || of == "" {
			return nil, false
		}
		name, amount := string(rest[:long]), math.Float64frombits(binary.BigEndian.Uint64(rest[long:]))
		rest = rest[long+8:]
		operation, slot, display := next(), next(), next()
		if !good || int(operation) >= len(registry.Operations) || int(slot) >= len(registry.SlotGroups) || operation < 0 || slot < 0 || display < 0 || display > 1 {
			return nil, false
		}
		m := nbt.NewCompound().Put("type", string(of)).Put("id", Canonical(name)).Put("amount", amount).Put("operation", registry.Operations[operation])
		if slot > 0 {
			m.Put("slot", registry.SlotGroups[slot])
		}
		if display == 1 {
			m.Put("display", nbt.NewCompound().Put("type", "hidden"))
		}
		list.Append(m)
	}
	return list, good && len(rest) == 0
}

func plainRocket(_ *Catalog, wire []byte) (any, bool) {
	flight, rest, ok := varInt(wire)
	return nbt.NewCompound().Put("flight_duration", int8(flight)), ok && isZero(rest)
}

func plainPot(c *Catalog, wire []byte) (any, bool) {
	named := c.Data.Version.Protocol >= potSidesNamed
	if !named {
		if len(wire) == 0 || wire[0] != 4 {
			return nil, false
		}
		wire = wire[1:]
	}
	var sides [4]string
	for i := range sides {
		if named {
			if len(wire) == 0 || wire[0] != 1 {
				return nil, false
			}
			wire = wire[1:]
		}
		id, rest, ok := varInt(wire)
		name := c.Name(itemRegistry, registry.ID(id))
		if !ok || name == "" {
			return nil, false
		}
		if named {
			if len(rest) < 3 || string(rest[:3]) != "\x01\x00\x00" {
				return nil, false
			}
			rest = rest[3:]
		}
		sides[i], wire = string(name), rest
	}
	return c.PotSides(sides), len(wire) == 0
}

// PotSides returns the data of a decorated pot with the given items at the back, left, right and front.
func (c *Catalog) PotSides(items [4]string) any {
	if c.Data.Version.Protocol < potSidesNamed {
		return nbt.NewList(nbt.String, items[0], items[1], items[2], items[3])
	}
	sides := nbt.NewCompound()
	for i, name := range potSides {
		sides.Put(name, nbt.NewCompound().Put("id", items[i]))
	}
	return sides
}

var potSides = [...]string{"back", "left", "right", "front"}

// PotOf is PotSides for items whose components count. Up to 26.2 a pot does not know them.
func (c *Catalog) PotOf(items [4]Stack) any {
	var names [4]string
	for i, s := range items {
		names[i] = string(c.Name(itemRegistry, s.Item))
	}
	pot := c.PotSides(names)
	if sides, ok := pot.(*nbt.Compound); ok {
		for i, name := range potSides {
			sides.Put(name, c.EncodeNested(items[i].WithCount(1)))
		}
	}
	return pot
}
