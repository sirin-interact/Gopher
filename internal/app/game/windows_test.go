package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func TestCrafterSlotsAreToggled(t *testing.T) {
	d := newDisk(testData())
	register(d.data, "minecraft:menu", "crafter_3x3")
	r := start(t, d, nil)
	a := r.join("Alice")
	who, crafter := a.person(), container.NewCrafter(r.book)
	r.do(func() { who.screen.Open(who.screen.Crafter(container.Station{}, crafter), text.Plain("")) })
	a.push(in.ToggleSlot{Slot: 3, Container: last[*out.OpenScreen](a).Container})
	a.settle()
	r.do(func() {
		if !crafter.Off(3) {
			t.Error("the slot is still on")
		}
	})
}

func TestTablesOfPluginsKnowMaps(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		who := a.person()
		r.must("give Alice minecraft:map")
		a.push(in.Use{})
		a.settle()
		r.do(func() {
			menu := int32(r.data.ID("minecraft:menu", "minecraft:cartography_table"))
			if n, err := h.core.ViewOpenBlock(int32(who.body.ID), menu, plugapi.Loc{W: 0, Y: 4}); err != nil || n < 0 {
				t.Fatalf("window %d, %v", n, err)
			}
			w, inv := who.screen.Window(), who.screen.Inv
			chart, paper := inv.Take(0, 1), item.Stack{Item: r.items.Item("minecraft:paper"), Count: 1}
			w.Slots[0].Inv.Set(0, chart)
			w.Slots[1].Inv.Set(1, paper)
			made := w.Slots[2].Output.Take()
			if was, now := r.items.Int(chart, r.items.Types.MapID), r.items.Int(made, r.items.Types.MapID); made.Empty() || was == now {
				t.Errorf("map %d becomes %+v with the number %d", was, made, now)
			}
		})
	})
}
