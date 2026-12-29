package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/container"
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
