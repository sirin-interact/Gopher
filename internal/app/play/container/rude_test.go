package container

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// TestNothingIsLostWithAPlayerWhoLeaves: whoever hears of what a click has made sends the player away, whose inventory is saved then.
func TestNothingIsLostWithAPlayerWhoLeaves(t *testing.T) {
	r, b := rand.New(rand.NewPCG(5, 6)), bareBook(t)
	for _, m := range makers(newTester(t, b, nil)) {
		for _, way := range ways {
			p := newTester(t, b, nil)
			var saved []item.Stack
			leave := func() {
				if saved == nil {
					p.Close(Disconnected)
					saved = p.Inv.All()
				}
			}
			p.SetHooks(Hooks{Crafted: func(key.Key, []item.Stack) { leave() }, Cooked: func([]key.Key) { leave() }, Brewed: func(item.Stack) { leave() }})
			m.open(p)
			g := newRoom(t, r, b, nil)
			g.players[0], g.chest[0] = p, inventory.New(b.Items, 0)
			if v := p.Window().Slots[0].Inv; v != nil {
				g.chest[0] = v
			}
			before := g.worth()
			p.Click(in.Click{Container: p.Window().ID(), Slot: int16(m.slot), Button: int8(way.button), Mode: way.mode})
			if after := g.worth(); saved == nil || after != before {
				t.Errorf("%s, %s: everything was worth %d and is worth %d now", m.name, way.name, before, after)
			}
			if !slices.EqualFunc(saved, p.Inv.All(), item.Equal) {
				t.Errorf("%s, %s: something got into the inventory after it was saved", m.name, way.name)
			}
		}
	}
}

// TestNoWindowForWhoHasLeft: a listener opens another window meanwhile, and sends the player away when that one closes.
func TestNoWindowForWhoHasLeft(t *testing.T) {
	p, j := newJudged(t)
	_, first := p.chest(Station{})
	_, second := p.chest(Station{})
	j.opening = func(w *Window) bool {
		if w == first {
			p.Open(second, text.Plain("x"))
		}
		return true
	}
	j.closed = func(w *Window, _ Reason) {
		if w == second {
			p.Close(Disconnected)
		}
	}
	if p.Open(first, text.Plain("x")) || p.Window().ID() != 0 {
		t.Error("a window is open for somebody who has left")
	}
}

// TestMachinesThatBreakAtWork: whoever hears of the first change of a slot breaks the block, and its content comes out.
func TestMachinesThatBreakAtWork(t *testing.T) {
	p := newTest(t)
	var out []item.Stack
	breaks := func(v *inventory.Inventory, at int, now item.Stack) {
		out = nil
		v.Watch(func(slot int) {
			if slot == at && v.Get(slot).Item == now.Item {
				v.Watch(nil)
				out = append(out, v.Retire()...)
			}
		})
	}
	f := NewFurnace(p.book, recipe.Furnace)
	f.Spill = func(x item.Stack) { out = append(out, x) }
	f.Slots.Set(furnaceInput, p.of("raw_iron", 1))
	f.Slots.Set(furnaceFuel, p.of("coal", 1))
	breaks(f.Slots, furnaceInput, item.Stack{})
	for range 60 {
		f.Tick()
	}
	if left := p.list(out); !slices.Equal(left, []string{"1 minecraft:iron_ingot"}) {
		t.Errorf("a furnace leaves %v", left)
	}
	b := NewBrewing(p.book)
	b.Slots.Set(0, p.potion("splash_potion", "awkward"))
	b.Slots.Set(brewReagent, p.of("dragon_breath", 1))
	b.Slots.Set(brewFuel, p.of("blaze_powder", 1))
	breaks(b.Slots, 0, p.of("lingering_potion", 1))
	for range 500 {
		if done := b.Tick(); !done.Spill.Empty() {
			out = append(out, done.Spill)
		}
	}
	if left := p.list(out); !slices.Equal(left, []string{"1 minecraft:lingering_potion", "1 minecraft:dragon_breath"}) {
		t.Errorf("a brewing stand leaves %v", left)
	}
}
