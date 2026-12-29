package client

import (
	"errors"
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

// Slots of window 0, the inventory of the player.
const (
	inventorySize = 46
	firstArmor    = 5
	lastArmor     = 8
	firstCarried  = 9
	firstHotbar   = 36
	offHand       = 45
	hotbarSize    = 9
	carriedSize   = offHand - firstCarried
)

// windows are the inventory of the player and the container that is open on top of it.
type windows struct {
	inventory [inventorySize]layout.Stack
	known     bool // the server has sent the inventory
	cursor    layout.Stack
	held      int32    // slot in the hotbar
	states    [2]int32 // of the last contents from the server: inventory and open container

	id     int32 // of the open container, 0 for none
	menu   registry.ID
	filled bool           // the server has sent the content
	top    []layout.Stack // slots that are not those of the inventory
	below  int            // how many of them come after the inventory
	hidden bool           // the container does not show the inventory
	closed int32          // container that was closed last, whose last updates may still arrive
}

func (w *windows) size() int {
	switch {
	case w.id == 0:
		return inventorySize
	case w.hidden:
		return len(w.top)
	}
	return len(w.top) + carriedSize
}

// slot finds a slot of the open container or the inventory, nil when it does not exist.
func (w *windows) slot(id int32, i int) *layout.Stack {
	if id == 0 && i >= 0 && i < inventorySize {
		return &w.inventory[i]
	}
	if id == 0 || i < 0 || i >= w.size() {
		return nil
	}
	above := len(w.top) - w.below
	switch {
	case i < above:
		return &w.top[i]
	case i >= above+carriedSize:
		return &w.top[i-carriedSize]
	}
	return &w.inventory[firstCarried+i-above]
}

func (w *windows) close() {
	if w.id != 0 {
		w.closed = w.id
	}
	w.id, w.top, w.filled, w.cursor = 0, nil, false, layout.Stack{}
}

// state is the number of the last content of a window, which clicks have to repeat.
func (w *windows) state(id int32) *int32 {
	if id == 0 {
		return &w.states[0]
	}
	return &w.states[1]
}

func (b *Bot) onOpenWindow(r *layout.Reader) error {
	id, menu := r.VarInt(), registry.ID(r.VarInt())
	err := b.windows.open(id, menu)
	if menu == b.id("minecraft:menu", "minecraft:crafter_3x3") {
		b.windows.below = 1 // what it is about to make
	}
	return err
}

func (b *Bot) onOpenMount(r *layout.Reader) error { return b.windows.open(r.VarInt(), registry.None) }

func (w *windows) open(id int32, menu registry.ID) error {
	if id == 0 {
		return errors.New("window 0 is always open")
	}
	w.id, w.menu, w.top, w.below, w.filled = id, menu, nil, 0, false
	return nil
}

func (b *Bot) onCloseWindow(r *layout.Reader) error {
	if open, err := b.window(r.VarInt()); err != nil || !open {
		return err
	}
	b.windows.close()
	return nil
}

// window reports whether id is still open. False without an error means that the bot has just closed it.
func (b *Bot) window(id int32) (open bool, err error) {
	w := &b.windows
	if id == 0 || id == w.id {
		return true, nil
	}
	if id == w.closed {
		return false, nil
	}
	return false, fmt.Errorf("%w: window %d is not open", errOrder, id)
}

func (b *Bot) onContent(r *layout.Reader) error {
	id, state := r.VarInt(), r.VarInt()
	open, err := b.window(id)
	if err != nil || !open {
		return err
	}
	w, n := &b.windows, int(r.VarInt())
	switch {
	case id == 0 && n != inventorySize:
		return fmt.Errorf("the inventory has %d slots", n)
	case id == 0:
		w.known = true
	case w.filled && n != w.size():
		return fmt.Errorf("window %d had %d slots and now has %d", id, w.size(), n)
	case !w.filled:
		w.filled, w.hidden = true, n < carriedSize
		if !w.hidden {
			n -= carriedSize
		}
		w.top = make([]layout.Stack, n)
		n = w.size()
	}
	for i := range n {
		*w.slot(id, i) = r.Stack()
	}
	w.cursor, *w.state(id) = r.Stack(), state
	return nil
}

func (b *Bot) onSlot(r *layout.Reader) error {
	id, state, i := r.VarInt(), r.VarInt(), int(r.I16())
	open, err := b.window(id)
	if err != nil || !open {
		return err
	}
	w := &b.windows
	if id != 0 && !w.filled {
		return fmt.Errorf("%w: slot %d of window %d before its content", errOrder, i, id)
	}
	s := w.slot(id, i)
	if s == nil {
		return fmt.Errorf("window %d has no slot %d", id, i)
	}
	*s, *w.state(id) = r.Stack(), state
	return nil
}

func (b *Bot) onProperty(r *layout.Reader) error {
	_, err := b.window(r.VarInt())
	return err
}

func (b *Bot) onCursor(r *layout.Reader) error {
	b.windows.cursor = r.Stack()
	return nil
}

// onInventory uses the numbers of the player's inventory: hotbar, the rest, armor from the feet up, off hand.
func (b *Bot) onInventory(r *layout.Reader) error {
	i, s := int(r.VarInt()), r.Stack()
	const armor, off = firstHotbar, firstHotbar + 4
	switch {
	case i < 0:
		return fmt.Errorf("no slot %d", i)
	case i < hotbarSize:
		i += firstHotbar
	case i < armor:
	case i < off:
		i = lastArmor - (i - armor)
	case i == off:
		i = offHand
	default: // worn by the player's body, never shown in a window
		return nil
	}
	b.windows.inventory[i] = s
	return nil
}

func (b *Bot) onHeldSlot(r *layout.Reader) error {
	b.windows.held = r.VarInt()
	return nil
}
