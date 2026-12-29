package loot

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// rarely reads the functions that no table of the game has, or returns nil.
func (p *parser) rarely(kind string, n datafile.Node) modifier {
	c := p.items
	switch kind {
	case "minecraft:set_item":
		id := c.Item(n.Field("item").Key())
		if id == registry.None {
			n.Failf("unknown item")
		}
		return func(_ *Context, s item.Stack) item.Stack { return c.Transmute(s, id, s.Count) }
	case "minecraft:set_custom_data":
		return p.mergeData(dataOf(n.Field("tag")))
	case "minecraft:copy_custom_data":
		return p.copyData(n)
	case "minecraft:set_attributes":
		return p.setAttributes(n)
	case "minecraft:copy_name":
		return p.copyName(n)
	case "minecraft:set_lore":
		lines, change, as := n.Field("lore").List(), p.listChange(n), p.speaker(n)
		var texts []any
		for _, line := range lines {
			texts = append(texts, line.NBT())
		}
		return func(x *Context, s item.Stack) item.Stack {
			added := slices.Clone(texts)
			for i := range added {
				if as != nil {
					added[i] = as(x, added[i])
				}
			}
			old, _ := c.Get(s, c.Types.Lore)
			return p.put(s, c.Types.Lore, listOf(change(elements(old), added)))
		}
	case "minecraft:set_contents":
		return p.setContents(n)
	case "minecraft:modify_contents":
		return p.modifyContents(n)
	case "minecraft:set_loot_table":
		value := nbt.NewCompound().Put("loot_table", n.Field("name", "loot_table_id").Name())
		if seed := n.Field("seed").FloatOr(0); seed != 0 {
			value.Put("seed", int64(seed))
		}
		return p.setComponent(n, c.Types.ContainerLoot, value)
	case "minecraft:fill_player_head":
		who, head, profile := entityOf(n.Field("entity")), c.Item("minecraft:player_head"), c.ID("minecraft:data_component_type", "minecraft:profile")
		return func(x *Context, s item.Stack) item.Stack {
			if e := beingOf(who(x)); e != nil && s.Item == head {
				if own := p.server().Profile(e); own != nil {
					return c.With(s, profile, own)
				}
			}
			return s
		}
	case "minecraft:set_banner_pattern":
		var layers []any
		for _, layer := range n.Field("patterns").List() {
			layers = append(layers, nbt.NewCompound().Put("pattern", layer.Field("pattern").Name()).Put("color", layer.Field("color").Text()))
		}
		add := n.Field("append").BoolOr(false)
		return func(_ *Context, s item.Stack) item.Stack {
			var old []any
			if v, _ := c.Get(s, c.Types.BannerPatterns); add {
				old = elements(v)
			}
			return p.put(s, c.Types.BannerPatterns, listOf(append(old, layers...)))
		}
	case "minecraft:set_fireworks":
		return p.setFireworks(n)
	case "minecraft:set_firework_explosion":
		return p.setExplosion(n)
	case "minecraft:set_book_cover":
		return p.setCover(n)
	case "minecraft:set_written_book_pages", "minecraft:set_writable_book_pages":
		return p.setPages(n, kind == "minecraft:set_written_book_pages")
	case "minecraft:toggle_tooltips":
		return p.toggleTooltips(n)
	case "minecraft:set_custom_model_data":
		return p.setModelData(n)
	}
	return nil
}

// put sets a component from its saved form. What the component cannot be is left out.
func (p *parser) put(s item.Stack, t registry.ID, data any) item.Stack {
	patch, err := p.items.DecodePatch(nbt.NewCompound().Put(string(p.items.Name("minecraft:data_component_type", t)), data))
	if err != nil || t == registry.None {
		return s
	}
	return p.items.Overlay(s, patch)
}

// compoundOf returns a component to change.
func (p *parser) compoundOf(s item.Stack, t registry.ID) *nbt.Compound {
	v, _ := p.items.Get(s, t)
	if c, ok := v.(*nbt.Compound); ok {
		return c.Clone()
	}
	return nbt.NewCompound()
}

func listOf(items []any) *nbt.List {
	l, _ := command.WithElements(&nbt.List{}, items)
	return l.(*nbt.List)
}

// speaker returns what replaces the scores, names and data in a text, or nil when the function names nobody whose they are.
func (p *parser) speaker(n datafile.Node) func(*Context, any) any {
	target := n.Field("entity")
	if !target.Present() {
		return nil
	}
	who := entityOf(target)
	return func(x *Context, text any) any { return p.server().Resolve(text, beingOf(who(x))) }
}

// listChange reads how new elements get into a list: instead of all, behind them, before one, or instead of some.
func (p *parser) listChange(n datafile.Node) func(old, added []any) []any {
	mode, offset, size := "replace_all", int(n.Field("offset").IntOr(0)), n.Field("size")
	if m := n.Field("mode"); m.Present() {
		mode = m.Text()
	}
	count := int(size.IntOr(0))
	if offset < 0 || count < 0 {
		n.Failf("negative offset or size")
	}
	switch mode {
	case "replace_all":
		return func(_, added []any) []any { return added }
	case "append":
		return func(old, added []any) []any { return append(slices.Clip(old), added...) }
	case "insert":
		return func(old, added []any) []any {
			if offset > len(old) {
				return old
			}
			return slices.Concat(old[:offset], added, old[offset:])
		}
	case "replace_section":
		return func(old, added []any) []any {
			if offset > len(old) {
				return old
			}
			gone := count
			if !size.Present() {
				gone = len(added)
			}
			return slices.Concat(old[:offset], added, old[min(offset+gone, len(old)):])
		}
	}
	n.Field("mode").Failf("unknown mode")
	return func(old, _ []any) []any { return old }
}

func (p *parser) customData() registry.ID {
	return p.items.ID("minecraft:data_component_type", "minecraft:custom_data")
}

func (p *parser) mergeData(more *nbt.Compound) modifier {
	t := p.customData()
	return func(_ *Context, s item.Stack) item.Stack {
		data := p.compoundOf(s, t)
		command.Merge(data, more)
		return p.items.With(s, t, data)
	}
}

func (p *parser) copyData(n datafile.Node) modifier {
	type op struct {
		from, to *command.Path
		how      string
	}
	var ops []op
	for _, one := range n.Field("ops").List() {
		how := one.Field("op").Text()
		if how != "replace" && how != "append" && how != "merge" {
			one.Field("op").Failf("unknown operation")
		}
		ops = append(ops, op{p.path(one.Field("source")), p.path(one.Field("target")), how})
	}
	from, t := p.dataSource(n.Field("source")), p.customData()
	return func(x *Context, s item.Stack) item.Stack {
		root := from(x)
		if root == nil {
			return s
		}
		data, changed := p.compoundOf(s, t), false
		for _, o := range ops {
			found := o.from.Find(root)
			if len(found) == 0 {
				continue
			}
			changed = true
			_, _, _ = o.to.Change(data, func(int) error { return nil }, func(old any) (any, error) { return joined(old, found, o.how), nil })
		}
		if !changed {
			return s
		}
		return p.items.With(s, t, data)
	}
}

func joined(old any, found []any, how string) any {
	switch how {
	case "append":
		list := elements(old)
		for _, v := range found {
			list = append(list, nbt.Clone(v))
		}
		return listOf(list)
	case "merge":
		into, ok := old.(*nbt.Compound)
		if into = into.Clone(); !ok {
			into = nbt.NewCompound()
		}
		for _, v := range found {
			if more, ok := v.(*nbt.Compound); ok {
				command.Merge(into, more)
			}
		}
		return into
	}
	return nbt.Clone(found[len(found)-1])
}

func (p *parser) dataSource(n datafile.Node) func(*Context) *nbt.Compound {
	if n.IsObject() {
		if bare(n.Field("type").Text()) == "storage" {
			name := n.Field("source").Key()
			return func(*Context) *nbt.Compound { return p.server().Storage(name) }
		}
		n = n.Field("target")
	}
	if n.Text() == "block_entity" {
		return func(x *Context) *nbt.Compound {
			if x.BlockData == nil {
				return nil
			}
			return x.BlockData()
		}
	}
	who := entityOf(n)
	return func(x *Context) *nbt.Compound {
		if e := beingOf(who(x)); e != nil {
			return p.server().Save(e)
		}
		return nil
	}
}

func (p *parser) setAttributes(n datafile.Node) modifier {
	type entry struct {
		fixed  *nbt.Compound
		amount number
		slots  []string
	}
	var entries []entry
	for _, one := range n.Field("modifiers").List() {
		e := entry{fixed: nbt.NewCompound().Put("type", one.Field("attribute").Name()).Put("id", one.Field("id").Name()), amount: p.number(one.Field("amount"))}
		if p.items.ID("minecraft:attribute", one.Field("attribute").Key()) == registry.None {
			one.Failf("unknown attribute")
		}
		op := one.Field("operation").Text()
		if e.fixed.Put("operation", op); !slices.Contains(modifierOps, op) {
			one.Failf("unknown operation")
		}
		for _, slot := range one.Field("slot").List() {
			e.slots = append(e.slots, slot.Text())
		}
		if len(e.slots) == 0 {
			one.Failf("want a slot")
			return unchanged
		}
		entries = append(entries, e)
	}
	replace, t := n.Field("replace").BoolOr(true), p.items.ID("minecraft:data_component_type", "minecraft:attribute_modifiers")
	return func(x *Context, s item.Stack) item.Stack {
		var list []any
		if old, _ := p.items.Get(s, t); !replace {
			list = elements(old)
		}
		for _, e := range entries {
			slot := e.slots[0]
			if len(e.slots) > 1 {
				slot = e.slots[x.Rand.IntN(len(e.slots))]
			}
			list = append(list, e.fixed.Clone().Put("amount", float64(e.amount.real(x))).Put("slot", slot))
		}
		return p.put(s, t, listOf(list))
	}
}

func (p *parser) copyName(n datafile.Node) modifier {
	t := p.items.Types.CustomName
	source := n.Field("source")
	if source.IsObject() {
		source = source.Field("target")
	}
	if source.Text() == "block_entity" {
		return func(x *Context, s item.Stack) item.Stack {
			if x.BlockEntity != nil {
				if name, ok := x.BlockEntity(t); ok {
					return p.items.With(s, t, name)
				}
			}
			return s
		}
	}
	who := entityOf(source)
	return func(x *Context, s item.Stack) item.Stack {
		if e := beingOf(who(x)); e != nil {
			if name := p.server().Name(e); name != nil {
				return p.items.With(s, t, name)
			}
		}
		return s
	}
}

// contentIn reads which component holds the items inside of another one.
func (p *parser) contentIn(n datafile.Node) registry.ID {
	t := p.items.Types.Container
	if named := n.Field("component"); named.Present() {
		if t = p.items.ID("minecraft:data_component_type", named.Key()); t != p.items.Types.Container && t != p.items.Types.BundleContents && t != p.items.Types.ChargedProjectiles {
			named.Failf("holds no items")
		}
	}
	return t
}

// withContent puts stacks into a component. Those of a container have slots.
func (p *parser) withContent(s item.Stack, t registry.ID, stacks []item.Stack) item.Stack {
	const mostSlots = 256
	if t != p.items.Types.Container {
		return p.items.WithNested(s, t, slices.DeleteFunc(stacks, item.Stack.Empty))
	}
	var list []any
	for i, inner := range stacks {
		if !inner.Empty() && i < mostSlots {
			list = append(list, nbt.NewCompound().Put("slot", int32(i)).Put("item", p.items.EncodeNested(inner)))
		}
	}
	return p.items.With(s, t, listOf(list))
}

// content returns the stacks in a component, those of a container by slot.
func (p *parser) content(v any) (stacks []item.Stack) {
	const mostSlots = 256
	for _, one := range elements(v) {
		m, _ := one.(*nbt.Compound)
		at := len(stacks)
		if inner, ok := m.Compound("item"); ok {
			slot, _ := m.Int32("slot")
			at, m = int(slot), inner
		}
		if s, err := p.items.Decode(m); m != nil && err == nil && at >= 0 && at < mostSlots {
			for len(stacks) <= at {
				stacks = append(stacks, item.Stack{})
			}
			stacks[at] = s
		}
	}
	return stacks
}

// apart rolls something whose items are not part of what the table gives.
func (x *Context) apart(roll func()) []item.Stack {
	rolled, modifiers, options := x.rolled, x.modifiers, x.options
	x.rolled, x.modifiers, x.options = nil, nil, nil
	roll()
	inner := x.rolled
	x.rolled, x.modifiers, x.options = rolled, modifiers, options
	return inner
}

func (p *parser) setContents(n datafile.Node) modifier {
	t, entries := p.contentIn(n), p.entries(n.Field("entries"))
	return func(x *Context, s item.Stack) item.Stack {
		if s.Empty() {
			return s
		}
		x.items = p.items // a command changes items without a table
		return p.withContent(s, t, x.apart(func() {
			for _, e := range entries {
				e(x)
			}
			for _, o := range slices.Clone(x.options) {
				o.roll(x)
			}
		}))
	}
}

func (p *parser) modifyContents(n datafile.Node) modifier {
	t, change := p.contentIn(n), p.modifiers(n.Field("modifier"))
	return func(x *Context, s item.Stack) item.Stack {
		v, ok := p.items.Get(s, t)
		if !ok || change == nil {
			return s
		}
		stacks := p.content(v)
		for i := range stacks {
			if !stacks[i].Empty() {
				stacks[i] = p.items.Clean(change(x, stacks[i]))
			}
		}
		return p.withContent(s, t, stacks)
	}
}

func (p *parser) explosion(n datafile.Node) *nbt.Compound {
	e := nbt.NewCompound()
	for name, as := range map[string]string{"shape": "shape", "colors": "colors", "fade_colors": "fade_colors", "trail": "has_trail", "twinkle": "has_twinkle", "has_trail": "has_trail", "has_twinkle": "has_twinkle"} {
		if v := n.Field(name); v.Present() {
			e.Put(as, v.NBT())
		}
	}
	return e
}

func (p *parser) setExplosion(n datafile.Node) modifier {
	some, t := p.explosion(n), p.items.Types.FireworkExplosion
	return func(_ *Context, s item.Stack) item.Stack {
		e := p.compoundOf(s, t)
		if !e.Has("shape") {
			e.Put("shape", "small_ball")
		}
		for name, v := range some.All() {
			e.Put(name, v)
		}
		return p.put(s, t, e)
	}
}

func (p *parser) setFireworks(n datafile.Node) modifier {
	t, flight, explosions := p.items.Types.Fireworks, n.Field("flight_duration"), n.Field("explosions")
	long := int8(min(max(flight.IntOr(0), 0), math.MaxInt8))
	var added []any
	change := p.listChange(explosions)
	for _, one := range explosions.Field("values").List() {
		added = append(added, p.explosion(one))
	}
	return func(_ *Context, s item.Stack) item.Stack {
		f := p.compoundOf(s, t)
		if flight.Present() {
			f.Put("flight_duration", long)
		}
		if explosions.Present() {
			old, _ := f.Get("explosions")
			f.Put("explosions", listOf(change(elements(old), added)))
		}
		return p.put(s, t, f)
	}
}

func (p *parser) setCover(n datafile.Node) modifier {
	t, title, author, generation := p.items.Types.WrittenBookContent, n.Field("title"), n.Field("author"), n.Field("generation")
	return func(_ *Context, s item.Stack) item.Stack {
		b := p.compoundOf(s, t)
		for name, v := range map[string]datafile.Node{"title": title, "author": author, "generation": generation} {
			if v.Present() {
				b.Put(name, v.NBT())
			} else if !b.Has(name) && name != "generation" {
				b.Put(name, "")
			}
		}
		return p.put(s, t, b)
	}
}

func (p *parser) setPages(n datafile.Node, written bool) modifier {
	t, change := p.items.Types.WritableBookContent, p.listChange(n)
	if written {
		t = p.items.Types.WrittenBookContent
	}
	var pages []any
	for _, page := range n.Field("pages").List() {
		pages = append(pages, page.NBT())
	}
	return func(_ *Context, s item.Stack) item.Stack {
		b := p.compoundOf(s, t)
		for _, name := range [...]string{"title", "author"} {
			if written && !b.Has(name) {
				b.Put(name, "")
			}
		}
		old, _ := b.Get("pages")
		return p.put(s, t, b.Put("pages", listOf(change(elements(old), pages))))
	}
}

func (p *parser) toggleTooltips(n datafile.Node) modifier {
	t := p.items.ID("minecraft:data_component_type", "minecraft:tooltip_display")
	names, values := n.Field("toggles").Fields()
	show := make([]bool, len(names))
	for i := range names {
		names[i], show[i] = item.Canonical(names[i]), values[i].BoolOr(true)
		if p.items.ID("minecraft:data_component_type", key.Key(names[i])) == registry.None {
			values[i].Failf("unknown component")
		}
	}
	return func(_ *Context, s item.Stack) item.Stack {
		d := p.compoundOf(s, t)
		old, _ := d.Get("hidden_components")
		hidden := elements(old)
		for i, name := range names {
			hidden = slices.DeleteFunc(hidden, func(v any) bool { return v == name })
			if !show[i] {
				hidden = append(hidden, name)
			}
		}
		return p.put(s, t, d.Put("hidden_components", listOf(hidden)))
	}
}

func (p *parser) setModelData(n datafile.Node) modifier {
	type group struct {
		name   string
		change func(old, added []any) []any
		values []func(*Context) any
	}
	var groups []group
	for _, name := range [...]string{"floats", "flags", "strings", "colors"} {
		part := n.Field(name)
		if !part.Present() {
			continue
		}
		g := group{name: name, change: p.listChange(part)}
		for _, v := range part.Field("values").List() {
			if name == "floats" || name == "colors" && v.IsObject() {
				x := p.number(v)
				g.values = append(g.values, func(c *Context) any {
					if name == "colors" {
						return x.whole(c)
					}
					return x.real(c)
				})
				continue
			}
			fixed := v.NBT()
			g.values = append(g.values, func(*Context) any { return fixed })
		}
		groups = append(groups, g)
	}
	t := p.items.ID("minecraft:data_component_type", "minecraft:custom_model_data")
	return func(x *Context, s item.Stack) item.Stack {
		d := p.compoundOf(s, t)
		for _, g := range groups {
			added := make([]any, len(g.values))
			for i, v := range g.values {
				added[i] = v(x)
			}
			old, _ := d.Get(g.name)
			d.Put(g.name, listOf(g.change(elements(old), added)))
		}
		return p.put(s, t, d)
	}
}

// slotSource reads where items are taken from.
func (p *parser) slotSource(n datafile.Node) func(*Context) []item.Stack {
	if n.IsList() {
		return p.slotGroup(n)
	}
	switch kind := n.Field("type").Name(); kind {
	case "minecraft:empty":
		return func(*Context) []item.Stack { return nil }
	case "minecraft:group":
		return p.slotGroup(n.Field("terms"))
	case "minecraft:filtered":
		from, test := p.slotSource(n.Field("slot_source")), p.itemTest(n.Field("item_filter"))
		return func(x *Context) []item.Stack {
			return slices.DeleteFunc(from(x), func(s item.Stack) bool { return !test(s) })
		}
	case "minecraft:limit_slots":
		from, limit := p.slotSource(n.Field("slot_source")), n.Field("limit").Int()
		return func(x *Context) []item.Stack {
			list := from(x)
			return list[:min(len(list), int(max(limit, 0)))]
		}
	case "minecraft:contents":
		from, t := p.slotSource(n.Field("slot_source")), p.contentIn(n)
		return func(x *Context) (list []item.Stack) {
			for _, s := range from(x) {
				if v, ok := p.items.Get(s, t); ok {
					list = append(list, slices.DeleteFunc(p.content(v), item.Stack.Empty)...)
				}
			}
			return list
		}
	case "minecraft:slot_range":
		return p.slotRange(n)
	default:
		p.unknown(n, "source of items", kind)
		return func(*Context) []item.Stack { return nil }
	}
}

func (p *parser) slotGroup(n datafile.Node) func(*Context) []item.Stack {
	var parts []func(*Context) []item.Stack
	for _, one := range n.List() {
		parts = append(parts, p.slotSource(one))
	}
	return func(x *Context) (list []item.Stack) {
		for _, part := range parts {
			list = append(list, part(x)...)
		}
		return list
	}
}

func (p *parser) slotRange(n datafile.Node) func(*Context) []item.Stack {
	slots, source := p.slotNumbers(n, n.Field("slots").Text()), n.Field("source")
	if source.Text() == "block_entity" {
		return func(x *Context) (list []item.Stack) {
			if x.BlockEntity == nil {
				return nil
			}
			v, _ := x.BlockEntity(p.items.Types.Container)
			stacks := p.content(v)
			for _, slot := range slots {
				if slot < len(stacks) && !stacks[slot].Empty() {
					list = append(list, stacks[slot])
				}
			}
			return list
		}
	}
	who := entityOf(source)
	return func(x *Context) (list []item.Stack) {
		e := beingOf(who(x))
		if e == nil {
			return nil
		}
		return slotsOf(p.server(), e, slots)
	}
}

func slotsOf(server Server, e *entity.Entity, slots []int) (list []item.Stack) {
	for _, slot := range slots {
		if s, ok := server.Slot(e, slot); ok && !s.Empty() {
			list = append(list, s)
		}
	}
	return list
}
