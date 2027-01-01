package container

import (
	"errors"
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

func TestStationsMindRecipesThatComeLate(t *testing.T) {
	p := newTest(t)
	f, b := NewFurnace(p.book, recipe.Furnace), NewBrewing(p.book)
	f.Slots.Set(furnaceInput, p.of("stick", 1))
	f.Slots.Set(furnaceFuel, p.of("coal", 1))
	b.Slots.Set(0, p.of("stick", 1))
	b.Slots.Set(brewReagent, p.of("bucket", 1))
	b.Slots.Set(brewFuel, p.of("blaze_powder", 1))
	for range 3 {
		f.Tick()
		b.Tick()
	}
	if f.Burning() || b.left != 0 {
		t.Fatal("something is made of a stick without a recipe")
	}
	stick, bucket := p.of("stick", 1).Item, p.of("bucket", 1).Item
	if err := errors.Join(p.book.AddCooking(recipe.Furnace, recipe.Cooking{Name: "my:torch", Input: recipe.Ingredient{stick}, Result: p.of("coal", 1), Ticks: 5}),
		p.book.AddMix(recipe.Mix{Name: "my:mix", Input: recipe.Choice{Items: recipe.Ingredient{stick}}, Reagent: recipe.Choice{Items: recipe.Ingredient{bucket}}, Result: p.of("coal", 1)})); err != nil {
		t.Fatal(err)
	}
	if f.Tick(); !f.Burning() {
		t.Error("the furnace does not notice the new recipe")
	}
	if b.Tick(); b.left == 0 {
		t.Error("the brewing stand does not notice the new mix")
	}
}
