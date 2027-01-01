package container

import (
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Numbers returns what a window knows besides its items: the numbers that clients get, in the same order, but without the limits of the network.
// An anvil has the materials that it takes behind its price, then its limit of levels and whether enchantments may get any level. A brewing stand
// always has four, and a stonecutter and a loom the choice that counts.
func (w *Window) Numbers() []int32 {
	if w.numbers != nil {
		return w.numbers()
	}
	if w.props == nil {
		return nil
	}
	var p properties
	w.props(&p)
	list := make([]int32, p.n)
	for i := range list {
		list[i] = int32(p.values[i])
	}
	return list
}

// Tune changes one of the numbers. It returns false for one that nobody can change.
func (w *Window) Tune(what int, v int32) bool {
	if w.tune == nil || what < 0 || !w.tune(what, v) {
		return false
	}
	w.seen.pending = true
	return true
}

// Choices returns the names of the recipes of a stonecutter or the patterns of a loom between which a player can choose now.
func (w *Window) Choices() []key.Key {
	if w.choices == nil {
		return nil
	}
	return w.choices()
}

// tuned changes one of the counters of a machine, which are never negative.
func tuned(slots *inventory.Inventory, what int, v int32, counters ...*int32) bool {
	if what >= len(counters) {
		return false
	}
	*counters[what] = max(v, 0)
	slots.Set(0, slots.Get(0)) // or a machine that waits for a change of its slots would go on waiting
	return true
}
