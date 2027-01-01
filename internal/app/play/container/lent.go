package container

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// lending is what a player has put into an inventory that only a plugin knows, less what it took out of it.
type lending struct {
	what item.Stack
	n    int32
}

func (w *Window) lend(x item.Stack, n int32) {
	if x.Empty() {
		return
	}
	i := slices.IndexFunc(w.lent, func(l lending) bool { return item.Same(l.what, x) })
	if i < 0 {
		i, w.lent = len(w.lent), append(w.lent, lending{what: x})
	}
	w.lent[i].n += n
}

// click carries out a click and notes what the player exchanges with a plugin that way.
func (w *Window) click(c inventory.Click) {
	if !w.Station.Lent {
		w.Click(c)
		return
	}
	before := make([]item.Stack, w.main.First)
	for i := range before {
		before[i] = w.Slots[i].Get()
	}
	w.Click(c)
	for i, had := range before {
		if have := w.Slots[i].Get(); !item.Equal(had, have) {
			w.lend(had, -had.Count)
			w.lend(have, have.Count)
		}
	}
}

// Reclaim undoes what the player has exchanged with a plugin through the open window. It is for the loss of all plugins: they had no chance to
// note what is in there, so what was put in would be gone, and what was taken out would be there again.
func (s *Screen) Reclaim() {
	w := s.open
	if w == nil || !w.Station.Lent {
		return
	}
	for _, l := range w.lent {
		if l.n < 0 {
			left := -l.n
			for i := 0; i < s.Inv.Len() && left > 0; i++ {
				if item.Same(s.Inv.Get(i), l.what) {
					left -= s.Inv.Take(i, left).Count
				}
			}
			if item.Same(w.Carried, l.what) {
				w.Carried.Split(left)
			}
		}
	}
	for _, l := range w.lent {
		for i := 0; i < w.main.First && l.n > 0; i++ {
			if v := &w.Slots[i]; v.Inv != nil && item.Same(v.Get(), l.what) {
				back := v.Inv.Take(v.Index, l.n)
				l.n -= back.Count
				s.Give(back)
			}
		}
	}
	w.lent = nil
}
