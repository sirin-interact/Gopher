package container

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

const mountRows = 3

// Mount returns the window of an animal over what it wears, of which every slot takes one item that fits, and over its chest,
// or nil.
func (s *Screen) Mount(st Station, mount int32, chest, worn *inventory.Inventory, fits ...func(item.Stack) bool) *Window {
	w := newWindow(s, "mount", st)
	w.mount = &out.MountScreen{Mount: mount}
	for i, fit := range fits {
		w.add(inventory.Slot{Inv: worn, Index: i, Accept: fit, Max: 1})
	}
	if chest != nil {
		w.mount.Columns = int32(chest.Len()) / mountRows
		for i := range chest.Len() {
			w.add(inventory.Slot{Inv: chest, Index: i})
		}
	}
	n := len(w.Slots)
	w.addPlayer()
	w.Route = func(at int, _ item.Stack) []inventory.Range {
		if at < n {
			return w.toPlayer(true)
		}
		return w.to(inventory.Range{Last: n}, w.otherRow(at))
	}
	return w
}

// MountID returns the number of the entity whose window this is, or 0.
func (w *Window) MountID() int32 {
	if w.mount == nil {
		return 0
	}
	return w.mount.Mount
}
