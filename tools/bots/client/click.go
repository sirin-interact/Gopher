package client

import (
	"fmt"
	"maps"
	"slices"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

// Mode is a way to click on a slot.
type Mode int32

const (
	Pickup Mode = iota
	QuickMove
	Swap
	Clone
	Throw
	QuickCraft
	PickupAll
)

const (
	leftButton  = 0
	rightButton = 1

	// Outside is the slot to click on to drop what the pointer holds.
	Outside = -999
)

// Choose pushes a button of the open window, such as an offer of an enchanting table.
func (b *Bot) Choose(button int32) error {
	return b.act(func() error {
		b.send("container_button_click", func(w *wire.Writer) {
			w.VarInt(b.windows.id)
			w.VarInt(button)
		})
		return nil
	})
}

// Toggle turns a slot of the open crafter on or off.
func (b *Bot) Toggle(slot int, on bool) error {
	return b.act(func() error {
		b.send("container_slot_state_changed", func(w *wire.Writer) {
			w.VarInt(int32(slot))
			w.VarInt(b.windows.id)
			w.Bool(on)
		})
		return nil
	})
}

// PlaceRecipe clicks on a recipe in the book beside the open window.
func (b *Bot) PlaceRecipe(recipe int32, all bool) error {
	return b.act(func() error {
		b.send("place_recipe", func(w *wire.Writer) {
			w.VarInt(b.windows.id)
			w.VarInt(recipe)
			w.Bool(all)
		})
		return nil
	})
}

// Recipe returns the number of the first recipe that the server has taught last, or -1.
func (b *Bot) Recipe() int32 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.recipe
}

func (b *Bot) onRecipes(r *layout.Reader) error {
	if r.VarInt() > 0 {
		b.recipe = r.VarInt()
	}
	return nil
}

// Click clicks on a slot of the open window or the inventory. The bot foresees the result of ordinary clicks as a client does;
// everything else is left to the server, which has to send every slot that it changes.
func (b *Bot) Click(slot int, button int8, mode Mode) error {
	return b.act(func() error {
		w := &b.windows
		if w.id != 0 && !w.filled {
			return fmt.Errorf("window %d has no content yet", w.id)
		}
		if slot != Outside && w.slot(w.id, slot) == nil {
			return fmt.Errorf("window %d has no slot %d", w.id, slot)
		}
		changed := map[int]layout.Stack{}
		if mode == Pickup {
			b.pickUp(slot, button, changed)
		}
		b.send("container_click", func(p *wire.Writer) {
			p.VarInt(w.id)
			p.VarInt(*w.state(w.id))
			p.I16(int16(slot))
			p.I8(button)
			p.VarInt(int32(mode))
			p.VarInt(int32(len(changed)))
			for _, i := range slices.Sorted(maps.Keys(changed)) {
				p.I16(int16(i))
				writeClaim(p, changed[i])
			}
			writeClaim(p, w.cursor)
		})
		return nil
	})
}

// writeClaim tells what a slot should hold. Bots do not compute the hashes of components, so the server corrects such slots.
func writeClaim(w *wire.Writer, s layout.Stack) {
	w.Bool(s.Count > 0)
	if s.Count > 0 {
		w.VarInt(s.Item)
		w.VarInt(s.Count)
		w.VarInt(0)
		w.VarInt(0)
	}
}

// pickUp moves items between a slot and the pointer.
func (b *Bot) pickUp(slot int, button int8, changed map[int]layout.Stack) {
	w := &b.windows
	held := &w.cursor
	if slot == Outside {
		take(held, amount(held.Count, button == rightButton, 1))
		return
	}
	s := w.slot(w.id, slot)
	before := *s
	switch {
	case s.Patched || held.Patched:
		return
	case held.Count == 0:
		n := amount(s.Count, button == rightButton, (s.Count+1)/2)
		*held = layout.Stack{Item: s.Item, Count: n}
		take(s, n)
	case s.Count == 0 || s.Item == held.Item:
		n := min(amount(held.Count, button == rightButton, 1), b.game.limits[held.Item]-s.Count)
		if n <= 0 {
			return
		}
		*s = layout.Stack{Item: held.Item, Count: s.Count + n}
		take(held, n)
	default:
		*s, *held = *held, *s
	}
	if *s != before {
		changed[slot] = *s
	}
}

func amount(all int32, right bool, part int32) int32 {
	if right {
		return min(part, all)
	}
	return all
}

func take(s *layout.Stack, n int32) {
	if s.Count -= n; s.Count <= 0 {
		*s = layout.Stack{}
	}
}
