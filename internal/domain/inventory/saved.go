package inventory

import "github.com/sirin-interact/gopher/internal/domain/nbt"

// Read replaces the content by a saved list of items with slots. Entries that cannot be used, such as items of another
// version, are kept aside and written back by Write.
func (v *Inventory) Read(l *nbt.List) {
	v.Clear()
	v.unread = nil
	if l == nil {
		return
	}
	for _, x := range l.Items {
		c, _ := x.(*nbt.Compound)
		slot, ok := c.Int64("Slot")
		s, err := v.items.Decode(c)
		if at := int(uint8(slot)); ok && err == nil && at < len(v.slots) && v.slots[at].Empty() {
			v.Set(at, s)
		} else if c != nil {
			v.unread = append(v.unread, c)
		}
	}
}

// Unread reports whether entries are kept aside.
func (v *Inventory) Unread() bool { return len(v.unread) > 0 }

// Write returns the saved form of everything the inventory holds.
func (v *Inventory) Write() *nbt.List {
	l := &nbt.List{}
	for i, s := range v.slots {
		if !s.Empty() {
			l.Append(v.items.Encode(s).Put("Slot", int8(i)))
		}
	}
	for _, c := range v.unread {
		l.Append(c)
	}
	return l
}
