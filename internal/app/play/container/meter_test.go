package container

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
)

func TestFurnacesAskAgainForTheTimeOfAFuel(t *testing.T) {
	p := newTest(t)
	f, lasts := NewFurnace(p.book, recipe.Furnace), int32(0)
	f.Meter = func(s item.Stack) (int32, float32, bool) { return lasts, 2, s.Item == p.of("stick", 1).Item }
	f.Slots.Set(furnaceInput, p.of("raw_iron", 2))
	f.Slots.Set(furnaceFuel, p.of("stick", 2))
	for range 3 {
		f.Tick()
	}
	if f.Burning() || f.Slots.Get(furnaceFuel).Count != 2 {
		t.Errorf("a fuel for no time burns, %d are left", f.Slots.Get(furnaceFuel).Count)
	}
	lasts = 30
	f.Tick()
	if !f.Burning() || f.burn != 30 || f.Slots.Get(furnaceFuel).Count != 1 {
		t.Errorf("the fuel burns for %d ticks, %d are left", f.burn, f.Slots.Get(furnaceFuel).Count)
	}
	for range 5 { // at twice the speed
		f.Tick()
	}
	if made := f.Slots.Get(furnaceResult); made.Item != p.of("iron_ingot", 1).Item {
		t.Errorf("made %+v", made)
	}
}

func TestBrewingStandsUseUpFuelWithoutUses(t *testing.T) {
	p := newTest(t)
	b, uses := NewBrewing(p.book), int32(0)
	b.Meter = func(s item.Stack) (int32, float32, bool) { return uses, 1, s.Item == p.of("blaze_powder", 1).Item }
	b.Slots.Set(brewFuel, p.of("blaze_powder", 3))
	b.Tick()
	b.Tick()
	if left := b.Slots.Get(brewFuel).Count; left != 1 || b.fuel != 0 {
		t.Errorf("%d are left with %d uses, want 1 and 0", left, b.fuel)
	}
	uses = 4
	b.Tick()
	b.Tick()
	if left := b.Slots.Get(brewFuel); !left.Empty() || b.fuel != 4 {
		t.Errorf("%d are left with %d uses, want 0 and 4", left.Count, b.fuel)
	}
	b.fuel = 0
	b.Slots.Set(brewFuel, p.of("lava_bucket", 1))
	b.Meter = func(item.Stack) (int32, float32, bool) { return 1, 1, true }
	if b.Tick(); b.Slots.Get(brewFuel).Item != p.of("bucket", 1).Item {
		t.Error("the bucket of a fuel is gone")
	}
}
