package container

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
)

func TestWorkerMachineHeat(t *testing.T) {
	p := newTest(t)
	raw := p.of("raw_iron", 1)
	for _, change := range []string{"none", "uncomputed", "replace", "slots", "recipes"} {
		t.Run("furnace/"+change, func(t *testing.T) {
			makeOven := func() *Furnace {
				f := NewFurnace(p.book, recipe.Furnace)
				f.Slots.Set(furnaceInput, raw)
				f.Slots.Set(furnaceFuel, p.of("coal", 1))
				return f
			}
			f := makeOven()
			var h Heat
			if !f.SampleHeat(&h) {
				t.Fatal("missed input")
			}
			if change != "uncomputed" {
				h.Compute()
			}
			switch change {
			case "replace":
				f = makeOven()
			case "slots":
				f.Slots.Set(furnaceInput, p.of("coal", 1))
			case "recipes":
				if !p.book.Remove(h.cooking.Name) {
					t.Fatal("could not remove recipe")
				}
				defer p.book.Restore()
			}
			if valid := h.valid(f.book, f.Slots); valid != (change == "none") {
				t.Fatalf("valid = %v", valid)
			}
			f.TickHeated(&h)
			if f.Burning() != (change != "slots" && change != "recipes") {
				t.Fatalf("wrong fuel use for %+v", f.Slots.All())
			}
		})
	}
}

func TestWorkerMachineBottles(t *testing.T) {
	p := newTest(t)
	for _, replace := range []bool{false, true} {
		b := NewBrewing(p.book)
		water := p.potion("potion", "water")
		b.Slots.Set(0, water)
		b.Slots.Set(1, p.of("glass_bottle", 1))
		b.Slots.Set(2, water)
		b.Slots.Set(brewReagent, p.of("nether_wart", 1))
		b.fuel = 1
		var h Heat
		if !b.SampleHeat(&h) {
			t.Fatal("missed initial recipe")
		}
		h.Compute()
		b.TickHeated(&h)
		if b.left != brewTicks || b.SampleHeat(&h) {
			t.Fatal("did not use the cached recipe")
		}
		b.left = 1
		if !b.SampleHeat(&h) {
			t.Fatal("missed completion")
		}
		h.Compute()
		if replace {
			b.Slots.Set(0, item.Stack{})
		}
		if !b.TickHeated(&h).Done || !item.Equal(b.Slots.Get(2), p.potion("potion", "awkward")) ||
			b.Slots.Get(0).Empty() != replace || b.Slots.Get(1) != p.of("glass_bottle", 1) {
			t.Fatalf("replaced %v, got %+v", replace, b.Slots.All())
		}
	}
}
