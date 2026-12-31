package item

import (
	"bytes"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func (s Stack) Empty() bool { return s.Count <= 0 }

// WithCount returns the stack with another count, or the empty stack when n is not positive. An empty stack stays empty.
func (s Stack) WithCount(n int32) Stack {
	if n <= 0 || s.Empty() {
		return Stack{}
	}
	s.Count = n
	return s
}

// Split takes up to n items off s and returns them.
func (s *Stack) Split(n int32) Stack {
	n = min(n, s.Count)
	taken := s.WithCount(n)
	*s = s.WithCount(s.Count - max(n, 0))
	return taken
}

// Same reports whether two stacks hold the same item with the same components, whatever their counts are.
func Same(a, b Stack) bool {
	if a.Empty() || b.Empty() {
		return a.Empty() && b.Empty()
	}
	return a.Item == b.Item && a.Patch.Equal(b.Patch)
}

// Equal is Same with equal counts.
func Equal(a, b Stack) bool { return Same(a, b) && (a.Empty() || a.Count == b.Count) }

func (p *Patch) empty() bool { return p == nil || len(p.Set)+len(p.Removed) == 0 }

func (p *Patch) Equal(q *Patch) bool {
	if p == q || p.empty() && q.empty() {
		return true
	}
	if p.empty() || q.empty() {
		return false
	}
	return slices.Equal(p.Removed, q.Removed) && slices.EqualFunc(p.Set, q.Set, func(a, b Value) bool {
		return a.Type == b.Type && equalData(a.Data, b.Data)
	})
}

func equalData(a, b any) bool {
	if raw, ok := a.(Opaque); ok {
		other, ok := b.(Opaque)
		return ok && bytes.Equal(raw, other)
	}
	return nbt.Equal(a, b)
}

// Lookup returns the data the patch sets for a component, and whether the patch removes it.
func (p *Patch) Lookup(t registry.ID) (data any, set, removed bool) {
	if p == nil {
		return nil, false, false
	}
	for i := range p.Set {
		if p.Set[i].Type == t {
			return p.Set[i].Data, true, false
		}
	}
	return nil, false, slices.Contains(p.Removed, t)
}

// with returns a patch that sets t, or that no longer mentions t when data is nil.
func (p *Patch) with(t registry.ID, data any, removed bool) *Patch {
	room := 0
	if data != nil {
		room = 1
	}
	next := p.copied(room)
	next.change(t, data, removed)
	return next.settled()
}

// copied returns a patch of its own that has room for more components, so that several changes need only one copy.
func (p *Patch) copied(room int) *Patch {
	next := &Patch{}
	if p != nil {
		room += len(p.Set)
	}
	if room > 0 {
		next.Set = make([]Value, 0, room)
	}
	if p != nil {
		next.Set, next.Removed = append(next.Set, p.Set...), slices.Clone(p.Removed)
	}
	return next
}

// change is with for a patch that nobody else has yet.
func (p *Patch) change(t registry.ID, data any, removed bool) {
	if t == registry.None { // the version lacks it
		return
	}
	p.Set = slices.DeleteFunc(p.Set, func(v Value) bool { return v.Type == t })
	p.Removed = slices.DeleteFunc(p.Removed, func(id registry.ID) bool { return id == t })
	if data != nil {
		at, _ := slices.BinarySearchFunc(p.Set, t, func(v Value, t registry.ID) int { return int(v.Type - t) })
		p.Set = slices.Insert(p.Set, at, Value{Type: t, Data: data})
	}
	if removed {
		at, _ := slices.BinarySearch(p.Removed, t)
		p.Removed = slices.Insert(p.Removed, at, t)
	}
}

// settled returns a patch that nothing changes any more, nil when there is nothing in it.
func (p *Patch) settled() *Patch {
	if p.empty() {
		return nil
	}
	return p
}
