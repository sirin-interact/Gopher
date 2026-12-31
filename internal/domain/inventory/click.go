package inventory

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/item"
)

// Mode is a way to click. The numbers are those of the protocol.
type Mode uint8

const (
	Pickup Mode = iota
	QuickMove
	Swap
	Clone
	Throw
	Drag
	PickupAll
)

const (
	Outside       = -999
	offhandButton = 40
)

// Click is what a player did with the mouse or keyboard in a menu.
type Click struct {
	Slot, Button int
	Mode         Mode
	Creative     bool
}

// Range is a part of a menu that items are moved to, from First to Last-1.
type Range struct {
	First, Last int
	Backwards   bool
}

// Menu is what a player sees in one window. Only the tick goroutine may use it.
type Menu struct {
	Items *item.Catalog
	Slots []Slot
	// Carried goes back to the player when a listener closes the window, so items leave it before a slot gets them.
	Carried item.Stack
	Player  *Inventory
	// Route names the places a shift-click on a slot moves its item to. The first range that takes something is used.
	Route func(slot int, s item.Stack) []Range
	// Drop receives items that leave the menu into the world.
	Drop func(item.Stack)
	// NoCollect turns off the double click that collects items on the cursor.
	NoCollect bool

	drag   drag
	chosen choice
}

type drag struct {
	phase, kind int
	slots       []int
}

const (
	dragIdle = iota
	dragging
)

const (
	dragSplit = iota
	dragOneEach
	dragClone
)

func (d *drag) reset() { d.phase, d.slots = dragIdle, d.slots[:0] }

// Click does what the game does for a click. Nonsense from a client changes nothing.
func (m *Menu) Click(c Click) {
	if c.Slot != Outside && c.Slot != -1 && (c.Slot < 0 || c.Slot >= len(m.Slots)) {
		return
	}
	if c.Mode == Drag {
		m.dragged(c)
		return
	}
	if m.drag.phase != dragIdle {
		m.drag.reset()
		return
	}
	switch c.Mode {
	case Pickup, QuickMove:
		if c.Button != 0 && c.Button != 1 {
			return
		}
		if c.Slot == Outside {
			n := m.Carried.Count
			if c.Button == 1 {
				n = 1
			}
			m.drop(m.Carried.Split(n))
			return
		}
		if c.Slot < 0 {
			return
		}
		if c.Mode == QuickMove {
			m.quickMove(c.Slot)
		} else {
			m.pickup(&m.Slots[c.Slot], c.Button == 1)
		}
	case Swap:
		if c.Slot >= 0 && (c.Button >= 0 && c.Button < HotbarSize || c.Button == offhandButton) {
			m.swap(&m.Slots[c.Slot], c.Button)
		}
	case Clone:
		if c.Slot < 0 || !c.Creative || !m.Carried.Empty() {
			return
		}
		if s := m.Slots[c.Slot].Get(); !s.Empty() {
			m.Carried = s.WithCount(m.Items.StackSize(s))
		}
	case Throw:
		if c.Slot >= 0 && m.Carried.Empty() {
			m.throw(&m.Slots[c.Slot], c.Button == 1)
		}
	case PickupAll:
		if c.Slot >= 0 {
			m.pickupAll(&m.Slots[c.Slot], c.Button == 0)
		}
	}
}

func (m *Menu) drop(s item.Stack) {
	if !s.Empty() && m.Drop != nil {
		m.Drop(s)
	}
}

// give returns an item to the player, or to the ground when there is no room.
func (m *Menu) give(s item.Stack) { m.drop(m.Player.Give(s, -1)) }

// carry puts an item on the cursor. Taking an output may have changed the cursor, so it can be in use.
func (m *Menu) carry(s item.Stack) {
	switch {
	case s.Empty():
	case m.Carried.Empty():
		m.Carried = s
	case item.Same(m.Carried, s):
		n := min(m.Items.StackSize(s)-m.Carried.Count, s.Count)
		if n > 0 {
			m.Carried.Count += n
			s = s.WithCount(s.Count - n)
		}
		m.give(s)
	default:
		m.give(s)
	}
}

func (m *Menu) pickup(s *Slot, right bool) {
	if m.clickBundle(s, right) {
		return
	}
	have := s.Get()
	switch {
	case have.Empty():
		m.place(s, right)
	case !s.open():
	case m.Carried.Empty():
		n := have.Count
		if right {
			n = (n + 1) / 2
		}
		m.carry(s.take(n))
	case s.accepts(m.Carried):
		if item.Same(have, m.Carried) {
			m.place(s, right)
		} else if m.Carried.Count <= s.size(m.Carried) {
			got := s.take(have.Count)
			rest := s.put(m.Carried.Split(m.Carried.Count))
			m.carry(got)
			m.give(rest)
		}
	case item.Same(have, m.Carried):
		if have.Count <= m.Items.StackSize(have)-m.Carried.Count {
			m.carry(s.take(have.Count))
		}
	}
}

// place moves the carried items, or one of them, into a slot.
func (m *Menu) place(s *Slot, one bool) {
	if !s.room(m.Carried) {
		return
	}
	n := m.Carried.Count
	if one {
		n = 1
	}
	m.carry(s.put(m.Carried.Split(n)))
}

func (m *Menu) quickMove(at int) {
	s := &m.Slots[at]
	first := s.Get()
	for !first.Empty() && s.open() {
		have := s.Get()
		if have.Empty() || have.Item != first.Item || !m.move(s, at, have) {
			return
		}
	}
}

// move sends the content of a slot along its route and reports whether something moved.
func (m *Menu) move(s *Slot, at int, have item.Stack) bool {
	if m.Route == nil {
		return false
	}
	ranges := m.Route(at, have)
	if s.Output != nil {
		for _, r := range ranges {
			if m.fits(have, r) {
				got := s.take(have.Count)
				m.drop(m.insert(got, r))
				return !got.Empty()
			}
		}
		return false
	}
	for _, r := range ranges {
		if !m.fits(have, r) {
			continue
		}
		got := s.Inv.Take(s.Index, have.Count)
		rest := m.insert(got, r)
		if s.Taken != nil && rest.Count < got.Count {
			s.Taken(got.WithCount(got.Count - rest.Count))
		}
		m.give(s.Inv.put(s.Index, rest, rest.Count+s.Get().Count))
		// Two slots can show the same place, and then the item may be back where it was.
		return s.Get().Count < have.Count
	}
	return false
}

// each calls f for the slots of r until it returns false.
func (m *Menu) each(r Range, f func(*Slot) bool) {
	for i := range r.Last - r.First {
		at := r.First + i
		if r.Backwards {
			at = r.Last - 1 - i
		}
		if !f(&m.Slots[at]) {
			return
		}
	}
}

func (m *Menu) fits(s item.Stack, r Range) bool {
	fits := false
	m.each(r, func(to *Slot) bool {
		fits = to.room(s)
		return !fits
	})
	return fits
}

// insert puts s on top of the same item, then into the first empty slot, and returns the rest.
func (m *Menu) insert(s item.Stack, r Range) item.Stack {
	if m.Items.StackSize(s) > 1 {
		m.each(r, func(to *Slot) bool {
			if !to.Get().Empty() {
				s = to.put(s)
			}
			return !s.Empty()
		})
	}
	m.each(r, func(to *Slot) bool {
		if to.Get().Empty() {
			s = to.put(s)
		}
		return !s.Empty()
	})
	return s
}

func (m *Menu) swap(s *Slot, button int) {
	have, hot := s.Get(), m.Player.Get(button)
	switch {
	case have.Empty() && hot.Empty():
	case hot.Empty():
		m.give(m.Player.put(button, s.take(have.Count), have.Count))
	case !s.accepts(hot) || !have.Empty() && !s.open():
	case have.Empty():
		m.give(s.put(m.Player.Take(button, s.size(hot))))
	default:
		got := s.take(have.Count)
		rest := s.put(m.Player.Take(button, hot.Count))
		m.give(m.Player.put(button, rest, rest.Count))
		m.give(m.Player.put(button, got, got.Count))
	}
}

func (m *Menu) throw(s *Slot, all bool) {
	first := s.Get()
	for {
		n := int32(1)
		if all {
			n = s.Get().Count
		}
		got := s.take(n)
		m.drop(got)
		// Only an output offers more. In any other slot it is the same item again, because the player may not drop it.
		if !all || s.Output == nil || got.Empty() || s.Get().Item != first.Item {
			return
		}
	}
}

func (m *Menu) pickupAll(s *Slot, forwards bool) {
	if m.NoCollect || m.Carried.Empty() || !s.Get().Empty() && s.open() {
		return
	}
	all := Range{0, len(m.Slots), !forwards}
	for _, fullStacks := range [...]bool{false, true} {
		m.each(all, func(from *Slot) bool {
			size := m.Items.StackSize(m.Carried)
			have := from.Get()
			if from.Output == nil && item.Same(have, m.Carried) && (fullStacks || have.Count != size) {
				m.carry(from.takeUpTo(size - m.Carried.Count))
			}
			return m.Carried.Count < size
		})
	}
}

// Steps of a drag.
const (
	dragStart = iota
	dragAdd
	dragEnd
)

func (m *Menu) dragged(c Click) {
	step, kind := c.Button&3, c.Button>>2&3
	d := &m.drag
	switch {
	case m.Carried.Empty(), d.phase == dragging && d.kind == dragClone && !c.Creative: // the mode can change while somebody drags
		d.reset()
	case step == dragStart && d.phase == dragIdle && (kind == dragSplit || kind == dragOneEach || kind == dragClone && c.Creative):
		d.phase, d.kind = dragging, kind
	case step == dragAdd && d.phase == dragging:
		if c.Slot >= 0 && m.dragFits(m.Carried, c.Slot, len(d.slots)+1) && !slices.Contains(d.slots, c.Slot) {
			d.slots = append(d.slots, c.Slot)
		}
	case step == dragEnd && d.phase == dragging:
		if one, ok := m.SingleDrag(c); ok {
			d.reset()
			m.Click(one)
			return
		}
		m.spread()
		d.reset()
	default:
		d.reset()
	}
}

func (m *Menu) dragFits(carried item.Stack, at, slots int) bool {
	s := &m.Slots[at]
	have := s.Get()
	return s.accepts(carried) && (have.Empty() || item.Same(have, carried) && have.Count <= m.Items.StackSize(have)) &&
		(m.drag.kind == dragClone || int(carried.Count) >= slots)
}

// shares calls f with what every slot of a drag gets of the carried items, and returns how many of them are left.
func (m *Menu) shares(carried item.Stack, f func(at int, share item.Stack) (rest item.Stack)) int32 {
	d := &m.drag
	left := carried.Count
	if len(d.slots) == 0 {
		return left
	}
	share := int32(1)
	switch d.kind {
	case dragSplit:
		share = left / int32(len(d.slots))
	case dragClone:
		share = m.Items.StackSize(carried)
	}
	for _, at := range d.slots {
		if !m.dragFits(carried, at, len(d.slots)) {
			continue
		}
		n := share
		if d.kind != dragClone {
			n = min(n, left)
		}
		rest := f(at, carried.WithCount(n))
		left -= n - rest.Count
	}
	return left
}

func (m *Menu) spread() {
	carried := m.Carried
	m.Carried = item.Stack{}
	left := m.shares(carried, func(at int, share item.Stack) item.Stack { return m.Slots[at].put(share) })
	m.carry(carried.WithCount(left))
}

// Spread is what a drag over several slots will do.
type Spread struct {
	One   bool // one item for each slot, not an equal share
	Slots []int
	Items []item.Stack // what the slots will hold
	Left  item.Stack   // on the cursor
}

// Spreads reports whether c finishes a drag over several slots, and what the drag will do.
func (m *Menu) Spreads(c Click) (Spread, bool) {
	if c.Mode != Drag || c.Button&3 != dragEnd || m.drag.phase != dragging || len(m.drag.slots) < 2 || m.Carried.Empty() {
		return Spread{}, false
	}
	d := Spread{One: m.drag.kind == dragOneEach}
	left := m.shares(m.Carried, func(at int, share item.Stack) item.Stack {
		s := &m.Slots[at]
		have := s.Get().Count
		n := min(share.Count, max(s.size(share)-have, 0))
		d.Slots, d.Items = append(d.Slots, at), append(d.Items, share.WithCount(have+n))
		return share.WithCount(share.Count - n)
	})
	d.Left = m.Carried.WithCount(left)
	return d, true
}

// SingleDrag returns the plain click that a drag over only one slot amounts to.
func (m *Menu) SingleDrag(c Click) (Click, bool) {
	if c.Mode != Drag || c.Button&3 != dragEnd || m.drag.phase != dragging || len(m.drag.slots) != 1 {
		return c, false
	}
	return Click{Slot: m.drag.slots[0], Button: m.drag.kind, Creative: c.Creative}, true
}

// Reset forgets an unfinished drag.
func (m *Menu) Reset() { m.drag.reset() }
