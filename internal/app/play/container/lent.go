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

// Reclaim undoes what players have exchanged with plugins through their open windows. It is for the loss of all plugins: they had no chance to
// note what is in there, so what was put in would be gone, and what was taken out would be there again. All players have to come at once, because
// one may have taken what another has put in.
func Reclaim(screens ...*Screen) {
	returned := map[*inventory.Inventory][]item.Stack{}
	for _, s := range screens {
		if w := s.borrows(); w != nil {
			shared := w.Slots[0].Inv
			returned[shared] = append(returned[shared], s.handBack(w)...)
		}
	}
	for _, s := range screens {
		if w := s.borrows(); w != nil {
			s.takeBack(w, returned[w.Slots[0].Inv])
			w.lent = nil
		}
	}
}

// borrows returns the open window when a plugin has made what it shows.
func (s *Screen) borrows() *Window {
	if w := s.open; w != nil && w.Station.Lent {
		return w
	}
	return nil
}

// handBack takes from the player what it took out.
func (s *Screen) handBack(w *Window) (list []item.Stack) {
	keep := func(x item.Stack) int32 {
		if !x.Empty() {
			list = append(list, x)
		}
		return x.Count
	}
	for _, l := range w.lent {
		if l.n < 0 {
			left := -l.n
			for i := 0; i < s.Inv.Len() && left > 0; i++ {
				if item.Same(s.Inv.Get(i), l.what) {
					left -= keep(s.Inv.Take(i, left))
				}
			}
			if item.Same(w.Carried, l.what) {
				keep(w.Carried.Split(left))
			}
		}
	}
	return list
}

// takeBack gives the player what it put in, out of what was handed back or else out of the window.
func (s *Screen) takeBack(w *Window, returned []item.Stack) {
	for _, l := range w.lent {
		for i := 0; i < len(returned) && l.n > 0; i++ {
			if item.Same(returned[i], l.what) {
				back := returned[i].Split(l.n)
				l.n -= back.Count
				s.Give(back)
			}
		}
		for i := 0; i < w.main.First && l.n > 0; i++ {
			if v := &w.Slots[i]; v.Inv != nil && item.Same(v.Get(), l.what) {
				back := v.Inv.Take(v.Index, l.n)
				l.n -= back.Count
				s.Give(back)
			}
		}
	}
}
