package container

import (
	"errors"
	"math"
	"slices"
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

// Plugins change the numbers of a window while its machine has nothing to do.
func TestNumbersWakeMachines(t *testing.T) {
	p := newTest(t)
	if err := p.book.AddMix(recipe.Mix{
		Name: "my:mix", Input: recipe.Choice{Items: recipe.Ingredient{p.of("stick", 1).Item}}, Reagent: recipe.Choice{Items: recipe.Ingredient{p.of("bucket", 1).Item}}, Result: p.of("coal", 1),
	}); err != nil {
		t.Fatal(err)
	}
	b, f, stirs := NewBrewing(p.book), NewFurnace(p.book, recipe.Furnace), 0
	b.Slots.Set(0, p.of("stick", 1))
	b.Slots.Set(brewReagent, p.of("bucket", 1))
	f.Slots.Set(furnaceInput, p.of("raw_iron", 1))
	for range 3 {
		b.Tick()
		f.Tick()
	}
	b.Slots.Watch(func(int) { stirs++ })
	f.Slots.Watch(func(int) { stirs++ })
	if !p.BrewingStand(Station{}, b).Tune(1, 20) || !p.Furnace(Station{}, f).Tune(0, 400) || stirs != 2 {
		t.Fatalf("%d of two machines hear of their numbers", stirs)
	}
	if b.Tick(); b.left == 0 || b.fuel != 19 {
		t.Errorf("a stand with fuel has %d ticks left and %d uses", b.left, b.fuel)
	}
	if f.Tick(); f.lit != 399 || f.done != 1 {
		t.Errorf("a furnace with a fire burns for %d ticks and has cooked for %d", f.lit, f.done)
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

// mixer changes how long something brews, as plugins do.
type mixer struct {
	Worker
	stand       *Brewing
	left, whole int32
}

func (m mixer) Mixing(_ item.Stack, usual int32) int32 {
	m.stand.needed = m.whole
	return m.left
}

// TestBrewingStandsShowTheTimeOfAPlugin: older clients know only the usual time, of which they show a share.
func TestBrewingStandsShowTheTimeOfAPlugin(t *testing.T) {
	for protocol, want := range map[int32][]int16{fuelHasSpeed - 1: {100, 19}, fuelHasSpeed: {50, 19, 200, 20}} {
		p := newTest(t)
		p.c.Data.Version.Protocol = protocol
		b := NewBrewing(p.book)
		b.Meter = func(s item.Stack) (int32, float32, bool) { return 20, 1, s.Item == p.of("blaze_powder", 1).Item }
		b.Slots.Set(0, p.potion("potion", "water"))
		b.Slots.Set(brewReagent, p.of("nether_wart", 1))
		b.Slots.Set(brewFuel, p.of("blaze_powder", 1))
		b.Tick()
		b.left, b.fuel, b.Listener = 0, 20, mixer{stand: b, left: 50, whole: 200}
		b.Slots.Set(brewReagent, p.of("nether_wart", 2))
		b.Tick()
		p.open(p.BrewingStand(Station{}, b))
		var shown properties
		if p.Window().props(&shown); !slices.Equal(shown.values[:shown.n], want) {
			t.Errorf("protocol %d: the window shows %v, want %v", protocol, shown.values[:shown.n], want)
		}
		ticks := 0
		for b.Listener = nil; b.left > 0; ticks++ {
			b.Tick()
		}
		if ticks != 50 || !item.Equal(b.Slots.Get(0), p.potion("potion", "awkward")) {
			t.Errorf("protocol %d: %v after %d ticks", protocol, b.Slots.Get(0), ticks)
		}
	}
}

// TestOddBrewingTimes: a saved world or a plugin may name times that make no sense.
func TestOddBrewingTimes(t *testing.T) {
	p := newTest(t)
	b := NewBrewing(p.book)
	for _, x := range []struct {
		left, whole int32
		want        int16
	}{{400, 400, 400}, {399, 400, 399}, {1, 400, 1}, {600, 800, 300}, {200, 0, 200}, {30000, 1, math.MaxInt16}} {
		if b.left, b.needed = x.left, x.whole; b.share() != x.want {
			t.Errorf("%d of %d: older clients see %d, want %d", x.left, x.whole, b.share(), x.want)
		}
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
