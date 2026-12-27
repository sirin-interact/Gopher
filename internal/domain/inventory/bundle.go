package inventory

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/item"
)

// clickBundle handles clicks that move items into or out of a bundle, on the cursor or in the slot. It is false when the
// click has nothing to do with a bundle.
func (m *Menu) clickBundle(s *Slot, right bool) bool {
	have := s.Get()
	if content, ok := m.bundle(m.Carried); ok && right == have.Empty() {
		if right {
			m.unpackInto(s, content)
		} else {
			m.packFrom(s, content)
		}
		return true
	}
	if s.Output != nil || right != m.Carried.Empty() {
		return false
	}
	content, ok := m.bundle(have)
	if !ok {
		return false
	}
	if !s.open() || !s.accepts(have) {
		return true
	}
	if right {
		if len(content) == 0 {
			return true
		}
		m.setBundle(s, have, content[1:])
		m.carry(content[0])
		return true
	}
	n := m.Items.BundleRoom(content, m.Carried)
	if n > 0 {
		m.setBundle(s, have, packed(content, m.Carried.Split(n)))
	}
	return true
}

// bundle returns the content of a single bundle. A stack of bundles is left alone, because one item put into it would
// become several.
func (m *Menu) bundle(s item.Stack) ([]item.Stack, bool) {
	if s.Count != 1 {
		return nil, false
	}
	return m.Items.Nested(s, m.Items.Types.BundleContents)
}

func (m *Menu) setBundle(s *Slot, bundle item.Stack, content []item.Stack) {
	s.Inv.Set(s.Index, m.Items.WithNested(bundle, m.Items.Types.BundleContents, content))
}

// packed adds s in front of the content, together with the same item from further back.
func packed(content []item.Stack, s item.Stack) []item.Stack {
	next := make([]item.Stack, 1, len(content)+1)
	for _, c := range content {
		if item.Same(c, s) {
			s.Count += c.Count
		} else {
			next = append(next, c)
		}
	}
	next[0] = s
	return next
}

// packFrom moves as much as possible from a slot into the carried bundle.
func (m *Menu) packFrom(s *Slot, content []item.Stack) {
	have := s.Get()
	n := m.Items.BundleRoom(content, have)
	if n <= 0 || s.Output != nil && n < have.Count {
		return
	}
	bundle := m.Carried
	got := s.takeUpTo(n)
	if got.Empty() {
		return
	}
	if !item.Equal(m.Carried, bundle) || s.Output != nil && m.Items.BundleRoom(content, got) < got.Count {
		m.give(got)
		return
	}
	m.Carried = m.Items.WithNested(bundle, m.Items.Types.BundleContents, packed(content, got))
}

// unpackInto moves the first stack of the carried bundle into a slot.
func (m *Menu) unpackInto(s *Slot, content []item.Stack) {
	if len(content) == 0 {
		return
	}
	rest := s.put(content[0])
	if rest.Count == content[0].Count {
		return
	}
	next := slices.Clone(content[1:])
	if !rest.Empty() {
		next = slices.Insert(next, 0, rest)
	}
	m.Carried = m.Items.WithNested(m.Carried, m.Items.Types.BundleContents, next)
}
