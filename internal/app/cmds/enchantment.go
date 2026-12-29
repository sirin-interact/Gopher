package cmds

import (
	"slices"
	"strconv"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// enchantment reads the rules of one enchantment from its registry entry.
type enchantment struct {
	c  *Commands
	id registry.ID
}

func (e enchantment) data(id registry.ID) *nbt.Compound {
	return e.c.env.Data.Reg[enchantments].Values[id]
}

func (e enchantment) levels() int32 {
	most, _ := e.data(e.id).Int32("max_level")
	return most
}

func (e enchantment) name(level int32) text.Text {
	description, _ := e.data(e.id).Get("description")
	name := text.Text{Value: description}
	if level != 1 || e.levels() != 1 {
		name = command.Join(name, text.Plain(" "), command.Translate("enchantment.level."+strconv.Itoa(int(level))))
	}
	if slices.Contains(e.c.env.Data.TagsOf(enchantments)["minecraft:curse"], e.id) {
		return styled(name, "red", false)
	}
	return styled(name, "gray", false)
}

// includes reports whether id is in a set written as one key, a list of keys or a tag.
func (c *Commands) includes(set any, name key.Key, id registry.ID) bool {
	switch v := set.(type) {
	case string:
		if v != "" && v[0] == '#' {
			return slices.Contains(c.env.Data.TagsOf(name)[key.Key(v[1:])], id)
		}
		return c.id(name, key.Key(v)) == id
	case *nbt.List:
		return slices.ContainsFunc(v.Items, func(x any) bool { return c.includes(x, name, id) })
	}
	return false
}

// fits reports whether the item supports the enchantment next to those it has.
func (e enchantment) fits(s item.Stack) bool {
	supported, _ := e.data(e.id).Get("supported_items")
	if !e.c.includes(supported, "minecraft:item", s.Item) {
		return false
	}
	for name := range e.present(s).All() {
		other := e.c.id(enchantments, key.Key(name))
		if other == registry.None || e.excludes(e.id, other) || e.excludes(other, e.id) {
			return false
		}
	}
	return true
}

func (e enchantment) excludes(a, b registry.ID) bool {
	set, _ := e.data(a).Get("exclusive_set")
	return a == b || e.c.includes(set, enchantments, b)
}

func (e enchantment) present(s item.Stack) *nbt.Compound {
	v, _ := e.c.component(s, "enchantments")
	levels, _ := v.(*nbt.Compound)
	return levels
}

// apply returns the stack with the enchantment. Level 0 changes nothing.
func (e enchantment) apply(s item.Stack, level int32) item.Stack {
	if level <= 0 {
		return s
	}
	levels := e.present(s).Clone()
	if levels == nil {
		levels = nbt.NewCompound()
	}
	levels.Put(string(e.c.env.Data.Reg[enchantments].Keys[e.id]), level)
	return withComponent(s, e.c.id("minecraft:data_component_type", "minecraft:enchantments"), levels)
}

// withComponent returns s with one component set. Patches are shared, so the old one stays as it is.
func withComponent(s item.Stack, id registry.ID, value any) item.Stack {
	patch := &item.Patch{}
	if s.Patch != nil {
		patch.Set = slices.Clone(s.Patch.Set)
		patch.Removed = slices.DeleteFunc(slices.Clone(s.Patch.Removed), func(r registry.ID) bool { return r == id })
	}
	v := item.Value{Type: id, Data: value}
	i, found := slices.BinarySearchFunc(patch.Set, id, func(v item.Value, id registry.ID) int { return int(v.Type - id) })
	if found {
		patch.Set[i] = v
	} else {
		patch.Set = slices.Insert(patch.Set, i, v)
	}
	s.Patch = patch
	return s
}
