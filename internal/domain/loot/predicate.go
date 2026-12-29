package loot

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

type (
	itemTest   func(item.Stack) bool
	entityTest func(Entity) bool
	stateTest  func(registry.State) bool
	placeTest  func(World, geom.BlockPos) bool
)

func has(ids []registry.ID, id registry.ID) bool {
	_, ok := slices.BinarySearch(ids, id)
	return ok
}

func bare(name string) string { return strings.TrimPrefix(name, "minecraft:") }

func all[T any](tests []func(T) bool) func(T) bool {
	return func(v T) bool {
		for _, test := range tests {
			if !test(v) {
				return false
			}
		}
		return true
	}
}

func (p *parser) itemTest(n datafile.Node) itemTest {
	c := p.items
	var tests []func(item.Stack) bool
	names, values := n.Fields()
	for i, name := range names {
		v := values[i]
		switch name {
		case "items":
			ids := v.Set(c, "minecraft:item")
			tests = append(tests, func(s item.Stack) bool { return has(ids, s.Item) })
		case "count":
			count := readBounds(v)
			tests = append(tests, func(s item.Stack) bool { return count.has(float64(s.Count)) })
		case "components":
			patch := v.Patch(c)
			tests = append(tests, func(s item.Stack) bool { return item.Same(c.Overlay(s, patch), s) })
		case "predicates":
			kinds, wanted := v.Fields()
			for k, kind := range kinds {
				tests = append(tests, p.componentTest(bare(kind), wanted[k]))
			}
		default:
			v.Failf("unknown item condition")
		}
	}
	return all(tests)
}

func (p *parser) componentTest(kind string, n datafile.Node) func(item.Stack) bool {
	c := p.items
	switch kind {
	case "enchantments", "stored_enchantments":
		return p.enchantmentTest(kind == "stored_enchantments", n)
	}
	t := c.ID("minecraft:data_component_type", key.MC(kind))
	if names, _ := n.Fields(); t == registry.None || len(names) > 0 {
		n.Failf("unknown component condition")
	}
	return func(s item.Stack) bool { return c.Has(s, t) }
}

func (p *parser) enchantmentTest(stored bool, n datafile.Node) func(item.Stack) bool {
	type wanted struct {
		ids    []registry.ID
		any    bool
		levels bounds
	}
	var list []wanted
	for _, w := range n.List() {
		ids := w.Field("enchantments")
		want := wanted{any: !ids.Present(), levels: readBounds(w.Field("levels"))}
		if !want.any {
			want.ids = ids.Set(p.items, enchant.Registry)
		}
		list = append(list, want)
	}
	return func(s item.Stack) bool {
		levels := p.enchantments.Attached(s)
		if stored {
			levels = p.enchantments.Stored(s)
		}
		for _, w := range list {
			if !slices.ContainsFunc(levels, func(l enchant.Level) bool { return (w.any || has(w.ids, l.ID)) && w.levels.has(float64(l.Level)) }) {
				return false
			}
		}
		return true
	}
}

// entityTest reads both grammars: up to 26.1 the keys are bare and one key holds the details of a kind of entity, later
// every key is the name of a condition.
func (p *parser) entityTest(n datafile.Node) entityTest {
	var tests []func(Entity) bool
	names, values := n.Fields()
	for i, name := range names {
		v := values[i]
		switch name = bare(name); name {
		case "type", "entity_type":
			ids := v.Set(p.items, "minecraft:entity_type")
			tests = append(tests, func(e Entity) bool { return has(ids, e.Type()) })
		case "flags":
			flags, wanted := v.Fields()
			for k, flag := range flags {
				want := wanted[k].BoolOr(true)
				tests = append(tests, func(e Entity) bool { return e.Flag(flag) == want })
			}
		case "equipment":
			slots, wanted := v.Fields()
			for k, slot := range slots {
				test := p.itemTest(wanted[k])
				tests = append(tests, func(e Entity) bool { return test(e.Equipment(slot)) })
			}
		case "vehicle":
			test := p.entityTest(v)
			tests = append(tests, func(e Entity) bool { mount := e.Vehicle(); return mount != nil && test(mount) })
		case "components":
			kinds, wanted := v.Fields()
			for k, kind := range kinds {
				want := wanted[k].NBT()
				tests = append(tests, func(e Entity) bool { return sameValue(e.Component(key.Key(item.Canonical(kind))), want) })
			}
		case "predicates":
			kinds, wanted := v.Fields()
			for k, kind := range kinds {
				tests = append(tests, p.variantTest(key.Key(item.Canonical(kind)), wanted[k]))
			}
		case "type_specific":
			tests = append(tests, p.details(bare(v.Field("type").Name()), v)...)
		default:
			kind, specific := strings.CutPrefix(name, "type_specific/")
			if !specific {
				v.Failf("unknown entity condition")
			}
			tests = append(tests, p.details(kind, v)...)
		}
	}
	return all(tests)
}

func (p *parser) details(kind string, n datafile.Node) []func(Entity) bool {
	if kind == "slime" {
		kind = "cube_mob"
	}
	var tests []func(Entity) bool
	names, values := n.Fields()
	for i, name := range names {
		if v := values[i]; name == "type" {
			continue
		} else if v.IsNumber() || v.IsObject() {
			want := readBounds(v)
			tests = append(tests, func(e Entity) bool {
				have, ok := amount(e.Detail(kind, name))
				return ok && want.has(have)
			})
		} else {
			want := v.BoolOr(true)
			tests = append(tests, func(e Entity) bool { return e.Detail(kind, name) == want })
		}
	}
	return tests
}

// amount is a detail as a number. True is 1, because a command cannot write it in another way.
func amount(detail any) (float64, bool) {
	if yes, ok := detail.(bool); ok {
		if yes {
			return 1, true
		}
		return 0, true
	}
	return nbt.AsFloat64(detail)
}

// variantTest compares the variant of an entity with a name, a tag or a list of names.
func (p *parser) variantTest(kind key.Key, n datafile.Node) func(Entity) bool {
	var names []string
	for _, v := range n.List() {
		names = append(names, v.Name())
	}
	return func(e Entity) bool {
		name, ok := e.Component(kind).(string)
		return ok && slices.Contains(names, item.Canonical(name))
	}
}

func sameValue(have, want any) bool {
	a, okA := have.(string)
	b, okB := want.(string)
	if okA && okB {
		return item.Canonical(a) == item.Canonical(b)
	}
	return have != nil && nbt.Equal(have, want)
}

// stateTest reads what a block has to be. Conditions for the data of a block are refused, because nobody can answer them here.
func (p *parser) stateTest(n datafile.Node) stateTest {
	if data := n.Field("nbt", "components", "predicates"); data.Present() {
		data.Failf("unknown block condition")
	}
	d, blocks, state := p.items.Data, n.Field("blocks", "block"), n.Field("state", "properties")
	var ids []registry.ID
	if blocks.Present() {
		ids = blocks.Set(p.items, "minecraft:block")
	}
	type wanted struct {
		name, value string
		levels      bounds
		ranged      bool
	}
	var properties []wanted
	names, values := state.Fields()
	for i, name := range names {
		w := wanted{name: name}
		if v := values[i]; v.IsObject() {
			low, high := v.Field("min"), v.Field("max")
			w.ranged = true
			if low.Present() {
				w.levels.least, w.levels.hasLeast = wholeText(low), true
			}
			if high.Present() {
				w.levels.most, w.levels.hasMost = wholeText(high), true
			}
		} else {
			w.value = v.Text()
		}
		properties = append(properties, w)
	}
	return func(s registry.State) bool {
		if int(s) >= len(d.States) || blocks.Present() && !has(ids, d.States[s].Block) {
			return false
		}
		for _, w := range properties {
			value, ok := property(d, s, w.name)
			if !ok || !w.ranged && value != w.value || w.ranged && !w.levels.has(textNumber(value)) {
				return false
			}
		}
		return true
	}
}

func property(d *registry.Data, s registry.State, name string) (string, bool) {
	b := &d.Blocks[d.States[s].Block]
	for i := range b.Props {
		if p := &b.Props[i]; p.Name == name {
			return p.Values[int32(s-b.First)/p.Stride%int32(len(p.Values))], true
		}
	}
	return "", false
}

func (p *parser) placeTest(n datafile.Node) placeTest {
	var tests []placeTest
	names, values := n.Fields()
	for i, name := range names {
		v := values[i]
		switch name {
		case "biomes":
			ids := v.Set(p.items, "minecraft:worldgen/biome")
			tests = append(tests, func(w World, at geom.BlockPos) bool { return has(ids, w.Biome(at)) })
		case "block":
			test := p.stateTest(v)
			tests = append(tests, func(w World, at geom.BlockPos) bool {
				s, ok := w.Block(at)
				return ok && test(s)
			})
		default:
			v.Failf("unknown place condition")
		}
	}
	return func(w World, at geom.BlockPos) bool {
		return !slices.ContainsFunc(tests, func(test placeTest) bool { return !test(w, at) })
	}
}
