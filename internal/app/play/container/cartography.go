package container

import (
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// Maps knows the maps of a server by their numbers. Only the tick goroutine calls it, so it must not wait for the disk.
type Maps interface {
	// Map is false for a number that no map has, and for a map that is still being read.
	Map(id int32) (scale int32, locked, ok bool)
	// Extend and Lock make a new map from one that Map knows, a scale larger or never to change again, and return its number.
	Extend(id int32) int32
	Lock(id int32) int32
}

const (
	largestScale = 4

	// What happens to a map once it is taken, in the words of its component.
	extended = "scale"
	locked   = "lock"
)

// about is what decides on the use of a map.
type about struct {
	scale      int32
	locked, ok bool
}

// redrawn makes the new map only when it is taken, because an offer is looked at many times.
type redrawn struct {
	*computed
	items *item.Catalog
	maps  Maps
	known about // what the offer is based on
}

func (r *redrawn) about(x item.Stack) (a about) {
	if r.maps != nil && !x.Empty() {
		a.scale, a.locked, a.ok = r.maps.Map(r.items.Int(x, r.items.Types.MapID))
	}
	return a
}

func (r *redrawn) Take() item.Stack {
	made := r.computed.Take()
	how, _ := r.items.Get(made, r.items.Types.MapPostProcessing)
	if how == nil || !r.about(made).ok { // a plugin can offer any item
		return made
	}
	id := r.items.Int(made, r.items.Types.MapID)
	if how == extended {
		id = r.maps.Extend(id)
	} else {
		id = r.maps.Lock(id)
	}
	return r.items.With(r.items.Without(made, r.items.Types.MapPostProcessing), r.items.Types.MapID, id)
}

// CartographyTable returns the window of a cartography table. Without maps it only makes copies.
func (s *Screen) CartographyTable(st Station, maps Maps) *Window {
	const chart, extra, result = 0, 1, 2
	w := newWindow(s, "cartography_table", st)
	c := s.book.Items
	paper, glass, blank := c.Item("minecraft:paper"), c.Item("minecraft:glass_pane"), c.Item("minecraft:map")
	inputs := [result]inventory.Slot{
		chart: {Accept: func(x item.Stack) bool { return c.Has(x, c.Types.MapID) }},
		extra: {Accept: func(x item.Stack) bool { return x.Item == paper || x.Item == glass || x.Item == blank }},
	}
	r := &redrawn{items: c, maps: maps}
	r.computed = w.station(s, false, func(in *inventory.Inventory) item.Stack {
		r.known = r.about(in.Get(chart))
		x, more := c.Without(in.Get(chart), c.Types.MapPostProcessing), in.Get(extra)
		if !c.Has(x, c.Types.MapID) || more.Empty() || !r.known.ok && maps != nil {
			return item.Stack{}
		}
		open := r.known.ok && !r.known.locked
		switch {
		case more.Item == blank:
			return x.WithCount(2)
		case more.Item == paper && open && r.known.scale < largestScale && listed(c, "minecraft:extendable_maps", x):
			return c.With(x.WithCount(1), c.Types.MapPostProcessing, extended)
		case more.Item == glass && open:
			return c.With(x.WithCount(1), c.Types.MapPostProcessing, locked)
		}
		return item.Stack{}
	}, func(in *inventory.Inventory) {
		in.Take(chart, 1)
		in.Take(extra, 1)
	}, inputs[:]...)
	w.Slots[result].Output, r.count = r, s.countMade
	w.addPlayer()
	w.refresh = func() {
		if r.about(r.in.Get(chart)) != r.known {
			w.again(r.computed)
		}
	}
	w.Route = func(at int, x item.Stack) []inventory.Range {
		if at <= result {
			return w.toPlayer(at == result)
		}
		for i := range inputs {
			if inputs[i].Accept(x) {
				return w.to(slotAt(i))
			}
		}
		return w.to(w.otherRow(at))
	}
	return w
}
