package container

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

const (
	chestRow  = 9
	chestRows = 6
)

// Chest returns a window over slots that only store items. A large chest has two parts, shown one after the other.
func (s *Screen) Chest(st Station, parts ...*inventory.Inventory) (*Window, error) {
	n := 0
	for _, v := range parts {
		n += v.Len()
	}
	if n == 0 || n > chestRows*chestRow || n%chestRow != 0 {
		return nil, fmt.Errorf("no chest window has %d slots", n)
	}
	return s.storage(fmt.Sprintf("generic_9x%d", n/chestRow), st, nil, parts...), nil
}

// Playlist shows a single chest on a jukebox. turn returns the slot that gave the record, or -1.
func (s *Screen) Playlist(st Station, v *inventory.Inventory, turn func() int) *Window {
	w := s.storage("jukebox", st, nil, v)
	w.props = func(p *properties) { p.add(int16(turn())) }
	return w
}

// Dispenser is for dispensers and droppers.
func (s *Screen) Dispenser(st Station, v *inventory.Inventory) *Window {
	return s.storage("generic_3x3", st, nil, v)
}

func (s *Screen) Hopper(st Station, v *inventory.Inventory) *Window {
	return s.storage("hopper", st, nil, v)
}

func (s *Screen) ShulkerBox(st Station, v *inventory.Inventory) *Window {
	return s.storage("shulker_box", st, s.book.Items.FitsInContainers, v)
}

func (s *Screen) storage(kind string, st Station, accept func(item.Stack) bool, parts ...*inventory.Inventory) *Window {
	w := newWindow(s, kind, st)
	for _, v := range parts {
		w.addAll(v, accept)
	}
	n := len(w.Slots)
	w.addPlayer()
	w.Route = func(at int, _ item.Stack) []inventory.Range {
		if at < n {
			return w.toPlayer(true)
		}
		return w.to(inventory.Range{Last: n})
	}
	return w
}
