package container

import (
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
)

// Heat is a recipe check for one turn. Only the tick goroutine may use an
// inventory. Workers get copies of the stacks and a read-only recipe book.
type Heat struct {
	book                *recipe.Book
	slots               *inventory.Inventory // identity only, never read by Compute
	revision, recipes   uint64
	at                  recipe.Station
	in                  item.Stack
	cooking             *recipe.Cooking
	brewing, can, ready bool
	made                [bottles]item.Stack
}

func (h *Heat) valid(book *recipe.Book, slots *inventory.Inventory) bool {
	return h != nil && h.ready && h.book == book && h.slots == slots && h.revision == slots.Rev() && h.recipes == book.Rev()
}

// SampleHeat takes the inputs while nobody else uses the inventory.
func (f *Furnace) SampleHeat(h *Heat) bool {
	in := f.Slots.Get(furnaceInput)
	if in.Empty() || f.lit == 0 && f.done == 0 && f.idle == f.Slots.Rev() && f.recipes == f.book.Rev() {
		return false
	}
	*h = Heat{book: f.book, slots: f.Slots, at: f.at, revision: f.Slots.Rev(), recipes: f.book.Rev(), in: in}
	return true
}

// SampleHeat snapshots the reagent and bottles on a change or completion.
func (b *Brewing) SampleHeat(h *Heat) bool {
	// Between changes brewable is cached. Only completion needs the
	// actual outputs, and refuelling can change the slots first.
	if b.left != 1 && b.checked == b.Slots.Rev() && b.recipes == b.book.Rev() {
		return false
	}
	in := b.Slots.Get(brewReagent)
	if in.Empty() {
		return false
	}
	*h = Heat{book: b.book, slots: b.Slots, brewing: true, revision: b.Slots.Rev(), recipes: b.book.Rev(), in: in}
	for i := range h.made {
		h.made[i] = b.Slots.Get(i)
	}
	return true
}

// Compute finds the recipe or the results in all three bottles.
func (h *Heat) Compute() {
	if h.ready || h.book == nil {
		return
	}
	h.ready = true
	if !h.brewing {
		h.cooking = h.book.Cook(h.at, h.in)
		return
	}
	for i, s := range h.made {
		if x, ok := h.book.Brew(s, h.in); ok {
			h.made[i], h.can = x, true
		}
	}
}
