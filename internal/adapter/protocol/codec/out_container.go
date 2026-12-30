package codec

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func addContainers(t *Table) {
	Out(t, 774, func(e *Encoder, m *out.OpenScreen) {
		e.VarInt(m.Container)
		e.ID("minecraft:menu", m.Menu)
		e.Component(m.Title)
	}, "open_screen")
	Out(t, 774, func(e *Encoder, m *out.MountScreen) {
		e.VarInt(m.Container)
		e.VarInt(m.Columns)
		e.I32(m.Mount)
	}, "mount_screen_open")
	Out(t, 774, func(e *Encoder, m *out.CloseScreen) { e.VarInt(m.Container) }, "container_close")
	Out(t, 774, func(e *Encoder, m *out.Contents) {
		e.VarInt(m.Container)
		e.VarInt(m.State)
		e.VarInt(int32(len(m.Items)))
		for _, s := range m.Items {
			e.Item(s)
		}
		e.Item(m.Carried)
	}, "container_set_content")
	Out(t, 774, func(e *Encoder, m *out.Slot) {
		e.VarInt(m.Container)
		e.VarInt(m.State)
		e.I16(m.Slot)
		e.Item(m.Item)
	}, "container_set_slot")
	Out(t, 774, func(e *Encoder, m *out.CursorItem) { e.Item(m.Item) }, "set_cursor_item")
	Out(t, 774, func(e *Encoder, m *out.Recipes) { e.recipes(m, (*Encoder).CountedTemplate) }, "update_recipes")
	Out(t, 774, func(e *Encoder, m *out.ContainerProperty) {
		e.VarInt(m.Container)
		e.I16(m.Prop)
		e.I16(m.Value)
	}, "container_set_data")
	Out(t, 775, recipes, "update_recipes")
	Out(t, 774, offers, "merchant_offers")
}

func offers(e *Encoder, m *out.Offers) {
	e.VarInt(m.Container)
	e.VarInt(int32(len(m.List)))
	for i := range m.List {
		o := &m.List[i]
		if o.First.Empty() || o.Result.Empty() {
			e.Fail(errEmpty)
			return
		}
		e.price(o.First)
		e.Item(o.Result)
		e.Bool(!o.Second.Empty())
		if !o.Second.Empty() {
			e.price(o.Second)
		}
		e.Bool(o.SoldOut())
		e.I32(o.Uses)
		e.I32(o.MaxUses)
		e.I32(o.XP)
		e.I32(o.Discount)
		e.F32(o.PriceFactor)
		e.I32(o.Demand)
	}
	e.VarInt(m.Level)
	e.VarInt(m.XP)
	e.Bool(m.Progress)
	e.Bool(m.Restock)
}

// price writes what a trade asks for. Only components that have to be there matter.
func (e *Encoder) price(s item.Stack) {
	e.ID(items, s.Item)
	e.VarInt(s.Count)
	if s.Patch == nil {
		e.VarInt(0)
		return
	}
	e.VarInt(int32(len(s.Patch.Set)))
	for i := range s.Patch.Set {
		e.component(&s.Patch.Set[i])
	}
}

func recipes(e *Encoder, m *out.Recipes) { e.recipes(m, (*Encoder).Template) }

func (e *Encoder) recipes(m *out.Recipes, template func(*Encoder, item.Stack)) {
	data, ok := m.Data.(out.RecipeData)
	if !ok {
		e.want("out.RecipeData", m.Data)
		return
	}
	e.VarInt(int32(len(data.Sets)))
	for name, set := range data.Sets {
		e.Key(name)
		e.IDs(items, set)
	}
	e.VarInt(int32(len(data.Stonecutter)))
	for _, r := range data.Stonecutter {
		e.VarInt(int32(len(r.Input)) + 1)
		for _, id := range r.Input {
			e.ID(items, id)
		}
		e.Named("minecraft:slot_display", "item_stack")
		template(e, r.Result)
	}
}

func (e *Encoder) IDs(reg key.Key, ids []registry.ID) {
	e.VarInt(int32(len(ids)))
	for _, id := range ids {
		e.ID(reg, id)
	}
}
