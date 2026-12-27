package inventory

import "github.com/sirin-interact/gopher/internal/domain/item"

// Slots returns every slot of the given inventories, one inventory after the other.
func Slots(accept func(item.Stack) bool, parts ...*Inventory) []Slot {
	var out []Slot
	for _, v := range parts {
		for i := range v.Len() {
			out = append(out, Slot{Inv: v, Index: i, Accept: accept})
		}
	}
	return out
}

// MoveOne moves one item the way hoppers do: from the first slot that gives something up to the first slot that takes
// it. allow may forbid the move, nil allows every one.
func MoveOne(from, to []Slot, allow func(item.Stack) bool) bool {
	for i := range from {
		s := &from[i]
		one := s.Get().WithCount(1)
		if one.Empty() || !s.open() {
			continue
		}
		for k := range to {
			t := &to[k]
			if !t.room(one) {
				continue
			}
			if allow != nil && !allow(one) {
				return false
			}
			taken := s.Inv.Take(s.Index, 1)
			rest := t.put(taken)
			s.Inv.put(s.Index, rest, s.Get().Count+rest.Count)
			return !taken.Empty() && rest.Empty()
		}
	}
	return false
}
