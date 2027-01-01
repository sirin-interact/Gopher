package bind

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	componentTypes = "minecraft:data_component_type"
	entityTypes    = "minecraft:block_entity_type"
	customName     = "minecraft:custom_name"
	rawData        = "minecraft:block_entity_data"
)

// home is where a block entity keeps a component that it knows itself.
type home struct {
	component key.Key
	field     string
}

// homes are the components that block entities know, by their type. All others lie in their "components".
var homes = func() map[key.Key][]home {
	named, locked := home{customName, "CustomName"}, home{"minecraft:lock", "lock"}
	filled, looted := home{"minecraft:container", "Items"}, home{"minecraft:container_loot", "LootTable"}
	sign := []home{{"minecraft:sign_text_front", "front_text"}, {"minecraft:sign_text_back", "back_text"}, {"minecraft:waxed", "is_waxed"}}
	all := map[key.Key][]home{
		"minecraft:enchanting_table": {named}, "minecraft:command_block": {named}, "minecraft:beacon": {named, locked},
		"minecraft:banner":        {named, {"minecraft:banner_patterns", "patterns"}},
		"minecraft:skull":         {{customName, "custom_name"}, {"minecraft:note_block_sound", "note_block_sound"}, {"minecraft:profile", "profile"}},
		"minecraft:beehive":       {{"minecraft:bees", "bees"}},
		"minecraft:decorated_pot": {{"minecraft:pot_decorations", "sherds"}, {"minecraft:container", "item"}},
		"minecraft:sign":          sign, "minecraft:hanging_sign": sign,
	}
	for _, name := range [...]string{"chest", "trapped_chest", "barrel", "shulker_box", "hopper", "dispenser", "dropper", "crafter"} {
		all[key.MC(name)] = []home{named, locked, filled, looted}
	}
	for _, name := range [...]string{"furnace", "blast_furnace", "smoker", "brewing_stand"} {
		all[key.MC(name)] = []home{named, locked, filled}
	}
	for _, name := range [...]string{"chiseled_bookshelf", "shelf", "campfire"} {
		all[key.MC(name)] = []home{filled}
	}
	return all
}()

// homesOf leaves out what the version has no component for. There such fields are plain data.
func (g *Goods) homesOf(kind registry.ID) (list []home) {
	for _, h := range homes[g.Items.Name(entityTypes, kind)] {
		if g.Items.ID(componentTypes, h.component) != registry.None {
			list = append(list, h)
		}
	}
	return list
}

// Imprint moves the components that the block entity knows into their place and keeps the others as components. They count more
// than raw data, also those that are missing.
func (g *Goods) Imprint(s item.Stack, kind registry.ID, bare bool) *nbt.Compound {
	saved, data, rest := nbt.NewCompound(), nbt.NewCompound(), nbt.NewCompound()
	if s.Patch != nil {
		saved = g.Items.EncodePatch(s.Patch)
	}
	if own, ok := saved.Compound(rawData); ok && !bare {
		if id, ok := own.String("id"); !ok || key.Key(item.Canonical(id)) == g.Items.Name(entityTypes, kind) {
			data = own.Clone()
			forget(data)
		}
	}
	for _, h := range g.homesOf(kind) {
		if h.field != "LootTable" {
			data.Delete(h.field)
		}
		if v, ok := saved.Get(string(h.component)); ok {
			saved.Delete(string(h.component))
			h.keep(data, v)
		} else if h.field == "sherds" && !saved.Has("!"+string(h.component)) && g.bare() {
			h.keep(data, g.bricks())
		}
	}
	for name, v := range saved.All() {
		if name != rawData && name != "minecraft:block_state" && !strings.HasPrefix(name, "!") {
			rest.Put(name, v)
		}
	}
	if rest.Len() > 0 {
		data.Put("components", rest)
	}
	if data.Len() == 0 {
		return nil
	}
	return data
}

// forget deletes what says which block entity it is, and its components.
func forget(data *nbt.Compound) {
	for _, name := range [...]string{"id", "x", "y", "z", "keepPacked", "components"} {
		data.Delete(name)
	}
}

func (h home) keep(data *nbt.Compound, v any) {
	switch h.field {
	case "Items":
		data.Put("Items", itemsOf(v))
	case "item":
		if list := itemsOf(v); list.Len() > 0 {
			one, _ := list.Items[0].(*nbt.Compound)
			one.Delete("Slot")
			data.Put("item", one)
		}
	case "LootTable":
		about, _ := v.(*nbt.Compound)
		table, _ := about.String("loot_table")
		seed, _ := about.Int64("seed")
		data.Put("LootTable", table).Put("LootTableSeed", seed)
	case "is_waxed":
		data.PutBool("is_waxed", true)
	default:
		data.Put(h.field, v)
	}
}

// certain are the fields that count also when they are missing. What lies among the components instead says nothing.
var certain = []string{"CustomName", "custom_name", "Items", "item", "patterns", "sherds", "bees", "profile"}

// kept returns a component that a block entity gives to the item it becomes. saved is all that it knows.
func (g *Goods) kept(e *world.BlockEntity, saved *nbt.Compound, component key.Key) (any, bool) {
	rest, _ := saved.Compound("components")
	for _, h := range g.homesOf(e.Type) {
		if h.component == component {
			if v, ok := g.taken(h, e, saved); ok {
				return g.exact(component, v)
			}
			if slices.Contains(certain, h.field) {
				rest = nil
			}
			break
		}
	}
	if v, ok := rest.Get(string(component)); ok {
		return g.exact(component, v)
	}
	if name, ok := saved.Get("CustomName"); ok && component == customName { // of a block that has no such field, in worlds of old versions of Gopher
		return name, true
	}
	return nil, false
}

// taken is the way back from keep.
func (g *Goods) taken(h home, e *world.BlockEntity, saved *nbt.Compound) (any, bool) {
	switch h.field {
	case "Items", "item":
		list, _ := saved.List("Items")
		content := contentOf(list)
		if d, ok := e.Data.(*blocks.Storage); ok && d.Inventory != nil {
			content = g.contentOf(d.Inventory)
		}
		return content, content.Len() > 0
	case "LootTable":
		table, ok := saved.String("LootTable")
		if d, holds := e.Data.(*blocks.Storage); holds && !d.Unrolled() { // or every new block of the item would be full again
			return nil, false
		}
		loot := nbt.NewCompound().Put("loot_table", table)
		if seed, _ := saved.Int64("LootTableSeed"); seed != 0 {
			loot.Put("seed", seed)
		}
		return loot, ok
	case "is_waxed":
		waxed, _ := saved.Bool("is_waxed")
		return nbt.NewCompound(), waxed
	case "front_text", "back_text":
		side, ok := saved.Compound(h.field)
		return side, ok && !blocks.Unwritten(side)
	case "sherds":
		return g.sides(e), saved.Has("sherds") || g.bare()
	}
	v, ok := saved.Get(h.field)
	return v, ok
}

// exact gives a saved component the types that it has in an item.
func (g *Goods) exact(component key.Key, v any) (any, bool) {
	p, err := g.Items.DecodePatch(nbt.NewCompound().Put(string(component), v))
	if err != nil || p == nil || len(p.Set) == 0 {
		return nil, false
	}
	return p.Set[0].Data, true
}

// itemsOf turns the content of a container item into that of a container block.
func itemsOf(v any) *nbt.List {
	list, _ := v.(*nbt.List)
	items := &nbt.List{}
	if list == nil {
		return items
	}
	for _, x := range list.Items {
		c, _ := x.(*nbt.Compound)
		inner, ok := c.Compound("item")
		slot, _ := c.Int32("slot")
		if ok {
			items.Append(inner.Clone().Put("Slot", int8(slot)))
		}
	}
	return items
}

// contentOf is the way back.
func contentOf(items *nbt.List) *nbt.List {
	list := &nbt.List{}
	if items == nil {
		return list
	}
	for _, x := range items.Items {
		if c, ok := x.(*nbt.Compound); ok {
			slot, _ := c.Int32("Slot")
			inner := c.Clone()
			inner.Delete("Slot")
			list.Append(nbt.NewCompound().Put("slot", slot).Put("item", inner))
		}
	}
	return list
}

func (g *Goods) contentOf(v blocks.Inventory) *nbt.List {
	list := &nbt.List{}
	for i := range v.Len() {
		if s := v.Get(i); !s.Empty() {
			list.Append(nbt.NewCompound().Put("slot", int32(i)).Put("item", g.Items.EncodeNested(s)))
		}
	}
	return list
}
