package inventory

import "github.com/sirin-interact/gopher/internal/domain/item"

// Slot is a place in a menu: one slot of an inventory, or the output of something that is computed from other slots.
type Slot struct {
	Inv    *Inventory
	Index  int
	Accept func(item.Stack) bool // nil takes everything
	Max    int32                 // most items here, 0 for no limit of its own
	Single func(item.Stack) bool // items of which only one fits here
	Locked func() bool           // nil for a slot players may always take from
	Taken  func(item.Stack)      // told when a player took items out
	Output Output                // replaces Inv
}

// Output offers something that does not exist before it is taken.
type Output interface {
	Offer() item.Stack
	// Take uses up what the offer costs and returns the item. It returns the empty stack and changes nothing when the
	// offer no longer holds.
	Take() item.Stack
}

func (s *Slot) Get() item.Stack {
	if s.Output != nil {
		return s.Output.Offer()
	}
	return s.Inv.Get(s.Index)
}

func (s *Slot) accepts(v item.Stack) bool {
	return s.Output == nil && !v.Empty() && (s.Accept == nil || s.Accept(v))
}

func (s *Slot) open() bool { return s.Locked == nil || !s.Locked() }

func (s *Slot) size(v item.Stack) int32 {
	n := s.Inv.Size(v)
	if s.Single != nil && s.Single(v) {
		n = 1
	}
	if s.Max > 0 {
		n = min(n, s.Max)
	}
	return n
}

// room reports whether at least one item like v can be put here.
func (s *Slot) room(v item.Stack) bool {
	have := s.Get()
	return s.accepts(v) && (have.Empty() || item.Same(have, v) && have.Count < s.size(v))
}

// put returns what the slot does not take.
func (s *Slot) put(v item.Stack) item.Stack {
	if !s.accepts(v) {
		return v
	}
	return s.Inv.put(s.Index, v, s.size(v))
}

// take removes up to n items on behalf of a player. An output gives all or nothing.
func (s *Slot) take(n int32) item.Stack {
	if !s.open() || n <= 0 {
		return item.Stack{}
	}
	if s.Output != nil {
		return s.Output.Take()
	}
	got := s.Inv.Take(s.Index, n)
	if s.Taken != nil && !got.Empty() {
		s.Taken(got)
	}
	return got
}

// takeUpTo removes up to n items. A slot that would not take them back only gives everything at once.
func (s *Slot) takeUpTo(n int32) item.Stack {
	have := s.Get()
	if n < have.Count && !s.accepts(have) {
		return item.Stack{}
	}
	return s.take(min(n, have.Count))
}
