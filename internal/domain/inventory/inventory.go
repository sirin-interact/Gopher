// Package inventory holds rows of item slots and the rules by which clicks move items between them.
//
// Items are moved as values: whatever takes a stack out of a slot returns it, and whatever puts one in returns the rest.
// No stack is ever in two places, whatever a client sends.
package inventory

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Slots of a player inventory.
const (
	HotbarSize = 9
	MainSize   = 36 // with the hotbar
	Feet       = 36
	Legs       = 37
	Chest      = 38
	Head       = 39
	Offhand    = 40
	BodyArmor  = 41
	Saddle     = 42
	PlayerSize = 43
)

// Inventory is a row of slots. Only the tick goroutine may use it.
type Inventory struct {
	items   *item.Catalog
	slots   []item.Stack
	limit   int32
	rev     uint64
	watcher func(slot int)
	unread  []*nbt.Compound
	retired bool
	sealed  bool
	left    []item.Stack // what plugins still see in a retired one
}

func New(c *item.Catalog, size int) *Inventory {
	return &Inventory{items: c, slots: make([]item.Stack, size)}
}

func (v *Inventory) Len() int { return len(v.slots) }

// Rev grows with every change.
func (v *Inventory) Rev() uint64 { return v.rev }

// Watch sets the function that is told about every changed slot.
func (v *Inventory) Watch(f func(slot int)) { v.watcher = f }

// Limit caps every stack below what its item allows. 0 removes the cap.
func (v *Inventory) Limit(n int32) { v.limit = n }

// Size returns how many items like s fit into one slot.
func (v *Inventory) Size(s item.Stack) int32 {
	n := v.items.StackSize(s)
	if v.limit > 0 {
		n = min(n, v.limit)
	}
	return n
}

func (v *Inventory) Get(i int) item.Stack {
	if i < 0 || i >= len(v.slots) {
		return item.Stack{}
	}
	return v.slots[i]
}

// All returns a copy of the content.
func (v *Inventory) All() []item.Stack { return slices.Clone(v.slots) }

// Holds reports whether this is the content. Writing the same once more makes no difference, as plugins do with whole blocks.
func (v *Inventory) Holds(list []item.Stack) bool { return slices.EqualFunc(v.slots, list, item.Equal) }

// Set replaces the content of a slot. What was there is gone.
func (v *Inventory) Set(i int, s item.Stack) {
	if i < 0 || i >= len(v.slots) || v.retired {
		return
	}
	if s.Empty() {
		s = item.Stack{}
	}
	v.slots[i] = s
	v.rev++
	if v.watcher != nil {
		v.watcher(i)
	}
}

// Replace sets the first slots, all of them before anybody hears of the first change.
func (v *Inventory) Replace(list ...item.Stack) {
	if v.retired {
		return
	}
	n := copy(v.slots, list)
	for i := range n {
		v.Set(i, v.slots[i])
	}
}

// Take removes up to n items from a slot and returns them.
func (v *Inventory) Take(i int, n int32) item.Stack {
	s := v.Get(i)
	taken := s.Split(n)
	if !taken.Empty() {
		v.Set(i, s)
	}
	return taken
}

// Exchange swaps two slots of different inventories before anybody hears of the change.
func Exchange(a *Inventory, i int, b *Inventory, j int) {
	if a.retired || b.retired || i < 0 || i >= len(a.slots) || j < 0 || j >= len(b.slots) {
		return
	}
	mine, other := a.slots[i], b.slots[j]
	b.slots[j] = mine
	a.Set(i, other)
	b.Set(j, b.slots[j])
}

// Clear empties the inventory and returns what was in it.
func (v *Inventory) Clear() []item.Stack {
	var out []item.Stack
	for i := range v.slots {
		if s := v.Take(i, v.slots[i].Count); !s.Empty() {
			out = append(out, s)
		}
	}
	return out
}

// Retire empties the inventory for good and returns what was in it. Whoever still holds it can neither take from it nor
// put anything in, so a broken chest gives its items away once.
func (v *Inventory) Retire() []item.Stack {
	out := v.Clear()
	v.retired = true
	v.rev++
	return out
}

func (v *Inventory) Retired() bool { return v.retired }

// Abandon is Retire for a container that vanishes with all that is in it. Only plugins that hold it go on seeing what that was.
func (v *Inventory) Abandon() {
	if v.retired {
		return
	}
	left := v.All()
	v.Retire()
	v.left = left
}

// Seen is Get for plugins, who may still hold an inventory that nobody else can use any more.
func (v *Inventory) Seen(i int) item.Stack {
	if i >= 0 && i < len(v.left) {
		return v.left[i]
	}
	return v.Get(i)
}

// Change is Set for plugins. They see what they put into a retired one, but nobody else gets it.
func (v *Inventory) Change(i int, s item.Stack) {
	if !v.retired {
		v.Set(i, s)
		return
	}
	if i < 0 || i >= len(v.slots) {
		return
	}
	if v.left == nil {
		v.left = make([]item.Stack, len(v.slots))
	}
	if s.Empty() {
		s = item.Stack{}
	}
	v.left[i] = s
}

// Seal has nothing get in on top of what is there, because that is all that will be saved. Whoever puts something in gets it back.
func (v *Inventory) Seal() { v.sealed = true }

// Put adds s to a slot that is empty or holds the same item, and returns what did not fit.
func (v *Inventory) Put(i int, s item.Stack) item.Stack { return v.put(i, s, v.Size(s)) }

func (v *Inventory) put(i int, s item.Stack, size int32) item.Stack {
	have := v.Get(i)
	if s.Empty() || v.retired || v.sealed || i < 0 || i >= len(v.slots) || !have.Empty() && !item.Same(have, s) {
		return s
	}
	n := min(size-have.Count, s.Count)
	if n <= 0 {
		return s
	}
	v.Set(i, s.WithCount(have.Count+n))
	return s.WithCount(s.Count - n)
}

// Add puts s into the slots from first to last-1, on top of the same item before empty ones, and returns the rest.
func (v *Inventory) Add(s item.Stack, first, last int) item.Stack {
	for _, empty := range [...]bool{false, true} {
		for i := first; i < last && !s.Empty(); i++ {
			if v.Get(i).Empty() == empty {
				s = v.Put(i, s)
			}
		}
	}
	return s
}

// Give adds s to a player inventory in the order players expect, and returns the rest. held is the selected hotbar slot.
func (v *Inventory) Give(s item.Stack, held int) item.Stack {
	for _, i := range [...]int{held, Offhand} {
		if !v.Get(i).Empty() {
			s = v.Put(i, s)
		}
	}
	return v.Add(s, 0, MainSize)
}
