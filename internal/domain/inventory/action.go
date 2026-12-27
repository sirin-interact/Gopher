package inventory

import "github.com/sirin-interact/gopher/internal/domain/item"

// Action says what a click is about to do, in the terms of the plugin API.
type Action uint8

const (
	Nothing Action = iota
	PickupEverything
	PickupSome
	PickupHalf
	PickupOne
	PlaceAll
	PlaceSome
	PlaceOne
	SwapWithCursor
	DropCursor
	DropOneOfCursor
	DropSlot
	DropOneOfSlot
	MoveToOther
	HotbarReadd
	HotbarSwap
	CloneStack
	CollectToCursor
	Unknown
	PickupFromBundle
	PickupAllIntoBundle
	PickupSomeIntoBundle
	PlaceFromBundle
	PlaceAllIntoBundle
	PlaceSomeIntoBundle
)

// Describe predicts what Click would do without doing it. Drags are reported slot by slot by DragSlots instead.
func (m *Menu) Describe(c Click) Action {
	if c.Slot == Outside && (c.Mode == Pickup || c.Mode == QuickMove) {
		switch {
		case m.Carried.Empty():
			return Nothing
		case c.Button == 1:
			return DropOneOfCursor
		}
		return DropCursor
	}
	if c.Slot < 0 || c.Slot >= len(m.Slots) || m.drag.phase != dragIdle {
		return Nothing
	}
	s := &m.Slots[c.Slot]
	have, takes := s.Get(), s.open()
	switch c.Mode {
	case Pickup:
		if a, ok := m.describeBundle(s, c.Button == 1); ok {
			return a
		}
		return m.describePickup(s, c.Button == 1)
	case QuickMove:
		if !have.Empty() && takes {
			return MoveToOther
		}
	case Swap:
		return m.describeSwap(s, c.Button)
	case Clone:
		if c.Creative && m.Carried.Empty() && !have.Empty() {
			return CloneStack
		}
	case Throw:
		if m.Carried.Empty() && !have.Empty() && takes {
			if c.Button == 1 {
				return DropSlot
			}
			return DropOneOfSlot
		}
	case PickupAll:
		if !m.Carried.Empty() && (have.Empty() || !takes) {
			return CollectToCursor
		}
	}
	return Nothing
}

func (m *Menu) describePickup(s *Slot, right bool) Action {
	have := s.Get()
	switch {
	case m.Carried.Empty():
		switch {
		case have.Empty() || !s.open():
			return Nothing
		case right:
			return PickupHalf
		}
		return PickupEverything
	case !have.Empty() && !s.open():
		return Nothing
	case s.accepts(m.Carried) && (have.Empty() || item.Same(have, m.Carried)):
		wanted := m.Carried.Count
		if right {
			wanted = 1
		}
		room := s.size(m.Carried) - have.Count
		switch n := min(wanted, room); {
		case n <= 0:
			return Nothing
		case n == m.Carried.Count:
			return PlaceAll
		case n == 1:
			return PlaceOne
		}
		return PlaceSome
	case s.accepts(m.Carried) && m.Carried.Count <= s.size(m.Carried):
		return SwapWithCursor
	case item.Same(have, m.Carried) && !s.accepts(m.Carried) && have.Count+m.Carried.Count <= m.Items.StackSize(have):
		return PickupEverything
	}
	return Nothing
}

func (m *Menu) describeSwap(s *Slot, button int) Action {
	if button < 0 || button >= HotbarSize && button != offhandButton {
		return Nothing
	}
	have, hot := s.Get(), m.Player.Get(button)
	if have.Empty() && hot.Empty() || !have.Empty() && !s.open() || !hot.Empty() && !s.accepts(hot) {
		return Nothing
	}
	return HotbarSwap
}

func (m *Menu) describeBundle(s *Slot, right bool) (Action, bool) {
	have := s.Get()
	if content, ok := m.bundle(m.Carried); ok && right == have.Empty() {
		if right {
			if len(content) == 0 || !s.accepts(content[0]) {
				return Nothing, true
			}
			return PlaceFromBundle, true
		}
		return m.fill(content, have, PickupAllIntoBundle, PickupSomeIntoBundle), true
	}
	content, ok := m.bundle(have)
	if !ok || s.Output != nil || right != m.Carried.Empty() {
		return Nothing, false
	}
	if !s.open() || !s.accepts(have) {
		return Nothing, true
	}
	if right {
		if len(content) == 0 {
			return Nothing, true
		}
		return PickupFromBundle, true
	}
	return m.fill(content, m.Carried, PlaceAllIntoBundle, PlaceSomeIntoBundle), true
}

func (m *Menu) fill(content []item.Stack, s item.Stack, all, some Action) Action {
	switch n := m.Items.BundleRoom(content, s); {
	case n <= 0:
		return Nothing
	case n < s.Count:
		return some
	}
	return all
}
