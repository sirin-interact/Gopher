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
		next := m.chosenIn(s, len(content))
		out := content[next]
		m.setBundle(s, have, slices.Delete(slices.Clone(content), next, next+1))
		m.carry(out)
		return true
	}
	n := m.Items.BundleRoom(content, m.Carried)
	if n > 0 {
		m.setBundle(s, have, m.packed(content, m.Carried.Split(n)))
	}
	return true
}

// Choose sets which item the bundle in a slot gives out next, negative for the first one. The same one twice takes that back.
func (m *Menu) Choose(slot, item int) {
	if slot < 0 || slot >= len(m.Slots) || item < 0 || m.chosen == (choice{&m.Slots[slot], item}) {
		m.chosen = choice{}
		return
	}
	m.chosen = choice{&m.Slots[slot], item}
}

// Chosen returns which item of the bundle in a slot was chosen, or -1.
func (m *Menu) Chosen(slot int) int {
	if slot < 0 || slot >= len(m.Slots) || m.chosen.slot != &m.Slots[slot] {
		return -1
	}
	return m.chosen.item
}

// choice is an item in a bundle that somebody has scrolled to.
type choice struct {
	slot *Slot
	item int
}

// chosenIn returns which of n items a bundle gives out, and forgets the choice.
func (m *Menu) chosenIn(s *Slot, n int) int {
	c := m.chosen
	if m.chosen = (choice{}); c.slot == s && c.item < n {
		return c.item
	}
	return 0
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

// packed adds s in front of the content, on top of the same item from further back when it stacks.
func (m *Menu) packed(content []item.Stack, s item.Stack) []item.Stack {
	next := append(make([]item.Stack, 0, len(content)+1), s)
	if m.Items.StackSize(s) > 1 {
		if at := slices.IndexFunc(content, func(c item.Stack) bool { return item.Same(c, s) }); at >= 0 {
			next[0].Count += content[at].Count
			return append(append(next, content[:at]...), content[at+1:]...)
		}
	}
	return append(next, content...)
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
	m.Carried = m.Items.WithNested(bundle, m.Items.Types.BundleContents, m.packed(content, got))
}

// unpackInto moves the first stack of the carried bundle into a slot.
func (m *Menu) unpackInto(s *Slot, content []item.Stack) {
	if len(content) == 0 || !s.room(content[0]) {
		return
	}
	bundle := m.Items.WithNested(m.Carried, m.Items.Types.BundleContents, content[1:])
	m.Carried = bundle
	switch rest := s.put(content[0]); {
	case rest.Empty():
	case item.Equal(m.Carried, bundle):
		content[0] = rest
		m.Carried = m.Items.WithNested(bundle, m.Items.Types.BundleContents, content)
	default:
		m.give(rest)
	}
}
