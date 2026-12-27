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
