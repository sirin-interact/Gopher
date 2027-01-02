package container

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func (p *tester) enchanted(name string, levels ...any) item.Stack {
	p.t.Helper()
	var list []enchant.Level
	for i := 0; i < len(levels); i += 2 {
		id := p.c.ID(enchant.Registry, key.MC(levels[i].(string)))
		if id == registry.None {
			p.t.Fatalf("no enchantment %v", levels[i])
		}
		list = append(list, enchant.Level{ID: id, Level: int32(levels[i+1].(int))})
	}
	return p.book.Enchantments.With(p.of(name, 1), list)
}

func (p *tester) potion(name, potion string) item.Stack {
	return p.with(p.of(name, 1), p.c.Types.PotionContents, compound("potion", "minecraft:"+potion))
}

func TestFurnaceCooks(t *testing.T) {
	p := newTest(t)
	f := NewFurnace(p.book, recipe.Furnace)
	p.open(p.Furnace(Station{}, f))
	if f.Tick() || f.Burning() {
		t.Error("an empty furnace burns")
	}
	p.Inv.Set(0, p.of("raw_iron", 5))
	p.Inv.Set(1, p.of("coal", 2))
	p.Sync()
	p.click(30, 0, in.QuickMove)
	p.click(31, 0, in.QuickMove)
	p.expect("input", furnaceInput, p.of("raw_iron", 5))
	p.expect("fuel", furnaceFuel, p.of("coal", 2))
	for range 45 {
		f.Tick()
		p.Sync()
		p.check("burning")
	}
	if !f.Burning() || p.props[0] != 36 || p.props[1] != 40 || p.props[2] != 5 || p.props[3] != 10 {
		t.Errorf("after 45 ticks the client shows %v", p.props)
	}
	p.expect("result", furnaceResult, p.of("iron_ingot", 4))
	for range 5 {
		f.Tick()
	}
	p.click(furnaceResult, 0, in.QuickMove)
	if p.Inv.Get(8) != p.of("iron_ingot", 5) || p.reward < 2 || p.reward > 3 {
		t.Errorf("got %+v and %d experience", p.Inv.Get(8), p.reward)
	}
	if f.Experience(p.rand) != 0 {
		t.Error("experience was paid twice")
	}
	for f.Tick() {
	}
	if f.Burning() || !p.at(furnaceFuel).Empty() {
		t.Errorf("the second coal did not burn out: %+v", p.at(furnaceFuel))
	}
	if n := testing.AllocsPerRun(100, func() { f.Tick() }); n != 0 {
		t.Errorf("an idle furnace costs %v allocations", n)
	}
	f.Slots.Set(furnaceInput, p.of("raw_iron", 64))
	f.Slots.Set(furnaceFuel, p.of("coal", 64))
	f.Tick()
	if n := testing.AllocsPerRun(100, func() { f.Tick() }); n != 0 {
		t.Errorf("a burning furnace costs %v allocations", n)
	}
}

func TestBurningFurnaceFollowsRecipes(t *testing.T) {
	p := newTester(t, newBook(t, testData()), nil)
	f := NewFurnace(p.book, recipe.Furnace)
	ore := p.of("raw_iron", 2)
	f.Slots.Set(furnaceInput, ore)
	f.Slots.Set(furnaceFuel, p.of("coal", 2))
	for range 3 {
		f.Tick()
	}
	// The input stays the same while a plugin replaces its recipe.
	r := recipe.Cooking{Name: "test:alternate", Exact: []item.Stack{ore}, Result: p.of("sponge", 1), Ticks: 10}
	if err := p.book.AddCooking(recipe.Furnace, r); err != nil {
		t.Fatal(err)
	}
	for range 7 {
		f.Tick()
	}
	if got := f.Slots.Take(furnaceResult, 1); got != r.Result {
		t.Fatal("did not use the new recipe", got)
	}
	p.book.Remove(r.Name)
	for range 10 {
		f.Tick()
	}
	if got := f.Slots.Get(furnaceResult); got != p.of("iron_ingot", 1) {
		t.Fatal("kept the removed recipe", got)
	}

	other := NewFurnace(p.book, recipe.Furnace)
	other.Slots.Set(furnaceInput, p.of("wet_sponge", 1))
	other.Slots.Set(furnaceFuel, p.of("coal", 1))
	for range 9 {
		other.Tick()
	}
	saved := nbt.NewCompound()
	other.Write(saved)
	f.Read(saved)
	f.Tick()
	if got := f.Slots.Get(furnaceResult); got != p.of("sponge", 1) {
		t.Fatal("used a recipe from before the read", got)
	}
}

func BenchmarkBurningFurnace(b *testing.B) {
	p := newTest(b)
	f := NewFurnace(p.book, recipe.Furnace)
	ore, fuel := p.of("raw_iron", 64), p.of("coal", 64)
	b.ReportAllocs()
	for b.Loop() {
		if f.Slots.Get(furnaceInput).Empty() {
			f.Slots.Set(furnaceInput, ore)
			f.Slots.Set(furnaceFuel, fuel)
			f.Slots.Set(furnaceResult, item.Stack{})
		}
		f.Tick()
	}
}

func TestFurnaceProgress(t *testing.T) {
	p := newTest(t)
	f := NewFurnace(p.book, recipe.Furnace)
	f.Slots.Set(furnaceInput, p.of("raw_iron", 1))
	f.Slots.Set(furnaceFuel, p.of("coal", 1))
	for range 6 {
		f.Tick()
	}
	f.Slots.Set(furnaceInput, p.of("raw_iron", 2))
	f.Tick()
	if f.done != 7 {
		t.Errorf("more of the same input changed the progress to %d", f.done)
	}
	f.Slots.Set(furnaceInput, p.of("wet_sponge", 1))
	f.Tick()
	if f.done != 1 {
		t.Errorf("another input keeps the progress %d", f.done)
	}
	f.Slots.Set(furnaceResult, p.of("iron_ingot", 64))
	f.Tick()
	if f.done != 0 || !f.Burning() {
		t.Errorf("a blocked furnace has the progress %d", f.done)
	}

	f = NewFurnace(p.book, recipe.Furnace)
	f.Slots.Set(furnaceInput, p.of("wet_sponge", 2))
	f.Slots.Set(furnaceFuel, p.of("lava_bucket", 1))
	f.Tick()
	if f.Slots.Get(furnaceFuel) != p.of("bucket", 1) {
		t.Errorf("lava leaves %+v", f.Slots.Get(furnaceFuel))
	}
	for range 9 {
		f.Tick()
	}
	if f.Slots.Get(furnaceFuel) != p.of("water_bucket", 1) || f.Slots.Get(furnaceResult) != p.of("sponge", 1) {
		t.Errorf("a wet sponge leaves %+v", f.Slots.All())
	}

	f = NewFurnace(p.book, recipe.Furnace)
	var spilled item.Stack
	f.Spill = func(s item.Stack) { spilled = s }
	f.Slots.Set(furnaceInput, p.of("raw_iron", 1))
	f.Slots.Set(furnaceFuel, p.with(p.of("lava_bucket", 1), p.c.Types.MaxStackSize, int32(4)).WithCount(3))
	f.Tick()
	if spilled != p.of("bucket", 1) || f.Slots.Get(furnaceFuel).Count != 2 {
		t.Errorf("a stack of lava buckets spills %+v and leaves %+v", spilled, f.Slots.Get(furnaceFuel))
	}

	blast := NewFurnace(p.book, recipe.BlastFurnace)
	blast.Slots.Set(furnaceInput, p.of("raw_iron", 9))
	blast.Slots.Set(furnaceFuel, p.of("coal", 1))
	ticks := 0
	for blast.Tick(); blast.Burning(); blast.Tick() {
		ticks++
	}
	if ticks != 20 || blast.Slots.Get(furnaceResult).Count != 4 {
		t.Errorf("a fast furnace burnt for %d ticks and made %+v", ticks, blast.Slots.Get(furnaceResult))
	}
}

func TestFreshFurnaceIsSaved(t *testing.T) {
	p := newTester(t, newBook(t, testData()), nil)
	f, saved := NewFurnace(p.book, recipe.Furnace), nbt.NewCompound()
	f.Write(saved)
	if total, _ := saved.Int64("cooking_total_time"); total != 0 {
		t.Errorf("a furnace that never had anything to cook saves %s", nbt.Format(saved))
	}
	f.Slots.Set(furnaceInput, p.of("raw_iron", 1))
	f.Write(saved)
	next := NewFurnace(p.book, recipe.Furnace) // which knows its item from the start, but not how long it takes
	next.Read(saved.Put("lit_time_remaining", int16(100)))
	next.Tick()
	if left := next.Slots.Get(furnaceInput); left != p.of("raw_iron", 1) {
		t.Errorf("after one tick there is %+v", left)
	}
}

func TestFurnaceIsSaved(t *testing.T) {
	for _, protocol := range []int32{776, 779} {
		d := testData()
		d.Version.Protocol = protocol
		p := newTester(t, newBook(t, d), nil)
		f := NewFurnace(p.book, recipe.Furnace)
		f.Slots.Set(furnaceInput, p.of("raw_iron", 3))
		f.Slots.Set(furnaceFuel, p.of("coal", 1))
		for range 13 {
			f.Tick()
		}
		saved := nbt.NewCompound()
		f.Write(saved)
		counterKind := any(int16(3))
		if protocol >= fuelHasSpeed {
			counterKind = int32(3)
		}
		if v, _ := saved.Get("cooking_time_spent"); v != counterKind || saved.Has("speed_multiplier") != (protocol >= fuelHasSpeed) {
			t.Errorf("protocol %d saves %s", protocol, nbt.Format(saved))
		}
		next := NewFurnace(p.book, recipe.Furnace)
		next.Read(saved)
		again := nbt.NewCompound()
		next.Write(again)
		if !nbt.Equal(saved, again) {
			t.Errorf("%s became %s", nbt.Format(saved), nbt.Format(again))
		}
		for range 17 {
			next.Tick()
		}
		if next.Slots.Get(furnaceResult) != p.of("iron_ingot", 3) {
			t.Errorf("the loaded furnace made %+v", next.Slots.Get(furnaceResult))
		}
		next.Read(compound("cooking_time_spent", "x", "lit_time_remaining", int32(-5), "RecipesUsed", compound("gone", int32(3), "x", "y"), "Items", int32(3)))
		if next.Tick(); next.Burning() || next.Experience(p.rand) != 0 {
			t.Error("a broken save made a furnace burn")
		}
	}
}

func TestHoppersAtStations(t *testing.T) {
	p := newTest(t)
	f := NewFurnace(p.book, recipe.Furnace)
	store := inventory.New(p.c, 5)
	for i, s := range []item.Stack{p.of("coal", 2), p.of("raw_iron", 2), p.of("bucket", 2)} {
		store.Set(i, s)
	}
	from := inventory.Slots(nil, store)
	for range 9 {
		inventory.MoveOne(from, f.Reach(geom.North), nil)
	}
	if f.Slots.Get(furnaceFuel) != p.of("coal", 2) || !f.Slots.Get(furnaceInput).Empty() {
		t.Errorf("through the side came %+v", f.Slots.All())
	}
	for inventory.MoveOne(from, f.Reach(geom.Up), func(s item.Stack) (item.Stack, bool) { return s, s.Item == p.of("raw_iron", 1).Item }) {
	}
	if f.Slots.Get(furnaceInput) != p.of("raw_iron", 2) {
		t.Errorf("from above came %+v", f.Slots.All())
	}
	below := inventory.Slots(nil, inventory.New(p.c, 5))
	if inventory.MoveOne(f.Reach(geom.Down), below, nil) {
		t.Error("fuel or input fell out of the furnace")
	}
	f.Slots.Set(furnaceFuel, p.of("bucket", 1))
	f.Slots.Set(furnaceResult, p.of("iron_ingot", 1))
	moved := 0
	for inventory.MoveOne(f.Reach(geom.Down), below, nil) {
		moved++
	}
	if moved != 2 || below[0].Get() != p.of("iron_ingot", 1) || below[1].Get() != p.of("bucket", 1) {
		t.Errorf("%d items fell out", moved)
	}

	b := NewBrewing(p.book)
	b.Slots.Set(0, p.potion("potion", "water"))
	b.Slots.Set(brewReagent, p.of("nether_wart", 1))
	b.Slots.Set(brewFuel, p.of("blaze_powder", 1))
	taken := inventory.Slots(nil, inventory.New(p.c, 5))
	if !inventory.MoveOne(b.Reach(geom.Down), taken, nil) || inventory.MoveOne(b.Reach(geom.Down), taken, nil) {
		t.Errorf("below the brewing stand are %+v", taken[0].Get())
	}
	b.Slots.Set(brewReagent, p.of("glass_bottle", 1))
	if !inventory.MoveOne(b.Reach(geom.Down), taken, nil) || taken[1].Get() != p.of("glass_bottle", 1) {
		t.Error("the bottle of dragon breath is stuck")
	}
	if !inventory.MoveOne(taken, b.Reach(geom.East), nil) || !item.Equal(b.Slots.Get(0), p.potion("potion", "water")) {
		t.Errorf("a hopper fills %+v", b.Slots.All())
	}
}

func TestBrewingStand(t *testing.T) {
	p := newTest(t)
	b := NewBrewing(p.book)
	p.open(p.BrewingStand(Station{}, b))
	if b.Tick().Active {
		b.Tick()
	}
	for i, s := range []item.Stack{p.potion("potion", "water"), p.of("glass_bottle", 3), p.of("nether_wart", 2), p.of("blaze_powder", 1), p.of("gunpowder", 1)} {
		p.Inv.Set(i, s)
	}
	p.Sync()
	for i := range 4 {
		p.click(brewSlots+27+i, 0, in.QuickMove)
	}
	p.expect("bottle", 0, p.potion("potion", "water"))
	p.expect("empty bottles fill the other places", 2, p.of("glass_bottle", 1))
	p.expect("one bottle has no place", brewSlots+28, p.of("glass_bottle", 1))
	p.expect("reagent", brewReagent, p.of("nether_wart", 2))
	p.expect("fuel", brewFuel, p.of("blaze_powder", 1))
	run := func() (ticks int, last Brewed) {
		for !last.Done && ticks < 1000 {
			last = b.Tick()
			ticks++
			p.Sync()
			p.check("brewing")
		}
		return ticks, last
	}
	if n, _ := run(); n != 21 {
		t.Errorf("brewing took %d ticks", n)
	}
	p.expect("brewed", 0, p.potion("potion", "awkward"))
	p.expect("reagent is used", brewReagent, p.of("nether_wart", 1))
	if b.Bottles() != [3]bool{true, true, true} || b.fuel != 1 {
		t.Errorf("%v bottles, %d uses left", b.Bottles(), b.fuel)
	}
	b.Slots.Set(brewReagent, p.of("gunpowder", 1))
	run()
	p.expect("splash", 0, p.potion("splash_potion", "awkward"))
	b.Slots.Set(brewFuel, p.of("blaze_powder", 1))
	b.Slots.Set(brewReagent, p.of("dragon_breath", 2))
	if _, last := run(); last.Spill != p.of("glass_bottle", 1) || p.at(brewReagent) != p.of("dragon_breath", 1) {
		t.Errorf("a stack of dragon breath spills %+v", last.Spill)
	}
	p.expect("lingering", 0, p.potion("lingering_potion", "awkward"))

	b.Slots.Set(0, p.potion("potion", "water"))
	b.Slots.Set(brewReagent, p.of("nether_wart", 1))
	for range 5 {
		b.Tick()
	}
	saved := nbt.NewCompound()
	b.Write(saved)
	next, again := NewBrewing(p.book), nbt.NewCompound()
	next.Read(saved)
	next.Write(again)
	if !nbt.Equal(saved, again) || !next.Tick().Active {
		t.Errorf("%s became %s", nbt.Format(saved), nbt.Format(again))
	}
	next.Slots.Take(brewReagent, 1)
	next.Tick()
	if next.left != 0 {
		t.Error("brewing goes on without a reagent")
	}
	for next.Tick().Active {
	}
	if n := testing.AllocsPerRun(100, func() { next.Tick() }); n != 0 {
		t.Errorf("an idle brewing stand costs %v allocations", n)
	}
}

func TestAnvil(t *testing.T) {
	p := newTest(t)
	worn := 0
	p.open(p.Anvil(Station{Used: func() { worn++ }}))
	p.levels = 10
	sword := p.c.WithDamage(p.of("iron_sword", 1), 200)
	p.put(0, sword)
	p.put(1, p.of("iron_ingot", 5))
	p.Sync()
	p.check("repair")
	repaired := p.with(p.of("iron_sword", 1), p.c.Types.RepairCost, int32(1))
	p.expect("repaired", 2, p.c.WithDamage(repaired, 0))
	if p.props[0] != 4 {
		t.Errorf("a repair with four ingots costs %d", p.props[0])
	}
	p.Rename(in.Rename{Name: "Bl\x07ade\u00a7"})
	p.Sync()
	p.check("rename")
	p.expect("named", 2, p.with(repaired, p.c.Types.CustomName, "Blade"))
	p.click(2, 0, in.Pickup)
	if p.levels != 5 || worn != 1 || p.at(1).Count != 1 || !p.at(0).Empty() {
		t.Errorf("%d levels left, used %d times, inputs %+v %+v", p.levels, worn, p.at(0), p.at(1))
	}
	p.leave()

	p.open(p.Anvil(Station{}))
	p.levels = 2
	sharp := p.enchanted("iron_sword", "sharpness", 2)
	p.put(0, sharp)
	p.put(1, sharp)
	p.Sync()
	if got := p.at(2); p.book.Enchantments.Active(got, p.c.ID(enchant.Registry, "minecraft:sharpness")) != 3 || p.props[0] != 6 {
		t.Errorf("two swords give %+v for %d", got, p.props[0])
	}
	p.click(2, 0, in.Pickup)
	p.click(2, 0, in.QuickMove)
	if !p.Window().Carried.Empty() || p.at(0).Empty() {
		t.Error("a sword without the levels for it was taken")
	}
	p.creative = true
	p.click(2, 0, in.Pickup)
	if p.Window().Carried.Empty() || p.levels != 2 {
		t.Error("a creative player had to pay")
	}
	p.creative = false
	p.SetCursor(item.Stack{})

	for _, v := range []struct {
		what        string
		left, right item.Stack
		name        string
		cost        int16
		offered     bool
	}{
		{"nothing to do", p.of("iron_sword", 1), item.Stack{}, "", 0, false},
		{"smite does not fit sharpness", p.enchanted("iron_sword", "sharpness", 1), p.enchanted("enchanted_book", "smite", 1), "", 0, false},
		{"a book for a helmet", p.of("iron_helmet", 1), p.enchanted("enchanted_book", "mending", 1), "", 0, false},
		{"a book for a sword", p.of("iron_sword", 1), p.enchanted("enchanted_book", "mending", 1), "", 1, true},
		{"two books", p.enchanted("enchanted_book", "mending", 1), p.enchanted("enchanted_book", "smite", 3), "", 3, true},
		{"different items", p.of("iron_sword", 1), p.of("iron_helmet", 1), "", 0, false},
		{"too expensive", p.with(p.c.WithDamage(p.of("iron_sword", 1), 200), p.c.Types.RepairCost, int32(63)), p.of("iron_ingot", 1), "", 64, false},
		{"a name is never too expensive", p.with(p.of("iron_sword", 1), p.c.Types.RepairCost, int32(63)), item.Stack{}, "x", 39, true},
		{"a stack of stone", p.of("stone", 64), item.Stack{}, "Rock", 1, true},
	} {
		p.leave()
		p.open(p.Anvil(Station{}))
		p.put(0, v.left)
		p.put(1, v.right)
		p.Rename(in.Rename{Name: v.name})
		p.Sync()
		if p.props[0] != v.cost || p.at(2).Empty() == v.offered {
			t.Errorf("%s: %+v for %d levels", v.what, p.at(2), p.props[0])
		}
	}
}

func TestAnvilListener(t *testing.T) {
	p, j := newJudged(t)
	j.prepare = func(_ *Window, result *item.Stack, cost *int32) {
		if !result.Empty() {
			*result, *cost = p.of("emerald", 2), 3
		}
	}
	p.open(p.Anvil(Station{}))
	p.levels = 3
	p.put(0, p.of("stone", 1))
	p.Rename(in.Rename{Name: "x"})
	p.Sync()
	p.expect("replaced", 2, p.of("emerald", 2))
	p.click(2, 0, in.Pickup)
	if p.levels != 0 || p.Window().Carried != p.of("emerald", 2) || !p.at(0).Empty() {
		t.Errorf("%d levels left, carrying %+v", p.levels, p.Window().Carried)
	}
	j.prepare = func(_ *Window, result *item.Stack, cost *int32) { *result, *cost = p.of("coal", 1), 0 }
	p.SetCursor(item.Stack{})
	p.put(0, p.of("bucket", 1))
	p.Sync()
	p.click(2, 0, in.Pickup)
	if p.levels != 0 || p.Window().Carried != p.of("coal", 1) || !p.at(0).Empty() {
		t.Errorf("a free result: %d levels left, carrying %+v", p.levels, p.Window().Carried)
	}
}

func TestEnchantingTable(t *testing.T) {
	p := newTest(t)
	p.seed, p.levels = 12345, 30
	used := 0
	open := func() { p.open(p.EnchantingTable(Station{Used: func() { used++ }}, func() int32 { return 15 })) }
	open()
	p.Inv.Set(0, p.of("iron_sword", 1))
	p.Inv.Set(1, p.of("lapis_lazuli", 5))
	p.Sync()
	if p.props[0] != 0 || p.props[4] != -1 || p.props[7] != -1 {
		t.Errorf("an empty table shows %v", p.props)
	}
	p.click(29, 0, in.QuickMove)
	p.click(30, 0, in.QuickMove)
	p.expect("item", 0, p.of("iron_sword", 1))
	p.expect("lapis", 1, p.of("lapis_lazuli", 5))
	offers := [3]int16{p.props[0], p.props[1], p.props[2]}
	if offers[0] < 1 || offers[1] < offers[0] || offers[2] != 30 || p.props[3] != 12345&^0xF || p.props[6] < 0 {
		t.Errorf("the table shows %v", p.props)
	}
	p.leave()
	open()
	p.click(29, 0, in.QuickMove)
	p.click(30, 0, in.QuickMove)
	if again := [3]int16{p.props[0], p.props[1], p.props[2]}; again != offers {
		t.Errorf("another try offers %v, not %v", again, offers)
	}
	clue, level := registry.ID(p.props[6]), int32(p.props[9])
	for _, n := range []int32{-1, 3, 99} {
		p.Button(in.ContainerButton{Container: p.Window().ID(), Button: n})
		p.Sync()
	}
	if used != 0 {
		t.Error("an offer that does not exist was sold")
	}
	p.Button(in.ContainerButton{Container: p.Window().ID(), Button: 2})
	p.Sync()
	p.check("enchanted")
	if got := p.book.Enchantments.Active(p.at(0), clue); got != level || p.levels != 27 || p.at(1).Count != 2 || used != 1 || p.seed == 12345 {
		t.Errorf("the clue promised level %d, got %d, %d levels and %+v left", level, got, p.levels, p.at(1))
	}
	if p.props[0] != 0 {
		t.Error("an enchanted item can be enchanted again")
	}
	p.put(0, p.of("book", 1))
	p.Sync()
	p.Button(in.ContainerButton{Container: p.Window().ID(), Button: 2})
	p.Sync()
	if p.at(0).Item != p.of("book", 1).Item {
		t.Error("two lapis were enough for the third offer")
	}
	p.Button(in.ContainerButton{Container: p.Window().ID(), Button: 1})
	p.Sync()
	if p.at(0).Item != p.of("enchanted_book", 1).Item || len(p.book.Enchantments.Stored(p.at(0))) == 0 || !p.at(1).Empty() {
		t.Errorf("a book became %+v", p.at(0))
	}
}

func TestGrindstone(t *testing.T) {
	p := newTest(t)
	p.open(p.Grindstone(Station{}))
	named := p.with(p.enchanted("iron_sword", "sharpness", 3), p.c.Types.RepairCost, int32(7))
	p.put(0, named)
	p.Sync()
	p.expect("clean", 2, p.of("iron_sword", 1))
	p.click(2, 0, in.QuickMove)
	if p.Inv.Get(8) != p.of("iron_sword", 1) || !p.at(0).Empty() || p.reward < 9 || p.reward > 17 {
		t.Errorf("got %+v and %d experience", p.Inv.Get(8), p.reward)
	}
	p.put(0, p.c.WithDamage(p.of("iron_sword", 1), 200))
	p.put(1, p.c.WithDamage(p.of("iron_sword", 1), 150))
	p.Sync()
	p.expect("joined", 2, p.c.WithDamage(p.of("iron_sword", 1), 250-50-100-12))
	p.put(1, p.of("iron_helmet", 1))
	p.Sync()
	p.expect("two kinds", 2, item.Stack{})
	cursed := p.enchanted("iron_helmet", "binding_curse", 1)
	p.put(0, cursed)
	p.put(1, item.Stack{})
	p.Sync()
	p.expect("curses stay", 2, p.with(cursed, p.c.Types.RepairCost, int32(1)))
	p.put(0, p.enchanted("enchanted_book", "smite", 1))
	p.Sync()
	p.expect("a plain book", 2, p.of("book", 1))
	p.put(0, p.of("iron_sword", 1))
	p.Sync()
	p.expect("nothing to remove", 2, item.Stack{})
	p.SetCursor(p.of("stone", 1))
	p.Sync()
	p.click(1, 0, in.Pickup)
	p.expect("stone is not grindable", 1, item.Stack{})
}

func TestSmithingTable(t *testing.T) {
	p := newTest(t)
	p.open(p.SmithingTable(Station{}))
	sharp := p.c.WithDamage(p.enchanted("iron_sword", "sharpness", 1), 7)
	for i, s := range []item.Stack{p.of("netherite_ingot", 2), sharp, p.of("netherite_upgrade_smithing_template", 3), p.of("stone", 1)} {
		p.Inv.Set(i, s)
	}
	p.Sync()
	for i := range 4 {
		p.click(31+i, 0, in.QuickMove)
	}
	p.expect("template", 0, p.of("netherite_upgrade_smithing_template", 3))
	p.expect("base", 1, sharp)
	p.expect("addition", 2, p.of("netherite_ingot", 2))
	want := p.c.WithDamage(p.enchanted("netherite_sword", "sharpness", 1), 7)
	p.expect("forged", 3, want)
	if p.props[0] != 0 {
		t.Error("a good recipe is shown as wrong")
	}
	p.click(3, 0, in.Pickup)
	if !item.Equal(p.Window().Carried, want) || p.at(0).Count != 2 || !p.at(1).Empty() || p.at(2).Count != 1 {
		t.Errorf("got %+v", p.Window().Carried)
	}
	p.click(1, 0, in.Pickup)
	if p.Window().Carried.Empty() {
		t.Error("a netherite sword was accepted as base")
	}
}

func TestStonecutter(t *testing.T) {
	p := newTest(t)
	p.open(p.Stonecutter(Station{}))
	choose := func(n int32) {
		p.Button(in.ContainerButton{Container: p.Window().ID(), Button: n})
		p.Sync()
		p.check("choose")
	}
	p.put(0, p.of("stone", 5))
	p.Sync()
	p.expect("nothing chosen", 1, item.Stack{})
	if p.props[0] != -1 {
		t.Errorf("choice %d", p.props[0])
	}
	choose(0)
	first := p.at(1)
	choose(1)
	second := p.at(1)
	if first.Empty() || second.Empty() || first == second || p.props[0] != 1 {
		t.Errorf("the choices are %+v and %+v", first, second)
	}
	choose(7)
	p.expect("no such choice", 1, second)
	p.click(1, 0, in.Pickup)
	if p.Window().Carried != second || p.at(0).Count != 4 {
		t.Errorf("cut %+v", p.Window().Carried)
	}
	p.expect("the choice stays", 1, second)
	p.click(1, 0, in.QuickMove)
	if !p.at(0).Empty() || p.Inv.Get(8).Count != 4*second.Count {
		t.Errorf("a shift click left %+v and made %+v", p.at(0), p.Inv.Get(8))
	}
	p.put(0, p.of("stone", 1))
	p.Sync()
	p.expect("a new item, a new choice", 1, item.Stack{})
	p.put(0, p.of("coal", 1))
	choose(0)
	p.expect("coal cannot be cut", 1, item.Stack{})
}

// Measured with 96 seeds and 14 kinds of items at official servers, whose offers and results are the same in all versions.
func TestSeedsGiveTheOffersOfTheGame(t *testing.T) {
	eachVersion(t, func(p *tester, _ *registry.Data) {
		for _, c := range []struct {
			seed, shelves int32
			item          string
			costs, levels [3]int16
			hints         [3]string
			button        int32
			gets          []any
		}{
			{0, 15, "iron_sword", [3]int16{8, 13, 30}, [3]int16{2, 2, 3}, [3]string{"unbreaking", "smite", "looting"}, 0, []any{"smite", 2, "unbreaking", 2}},
			{1, 15, "book", [3]int16{4, 12, 30}, [3]int16{1, 2, 2}, [3]string{"protection", "power", "thorns"}, 0, []any{"protection", 1}},
			{-1, 15, "diamond_pickaxe", [3]int16{5, 11, 30}, [3]int16{1, 2, 3}, [3]string{"unbreaking", "unbreaking", "unbreaking"}, 1, []any{"efficiency", 2, "unbreaking", 2}},
			{-1, 0, "diamond_pickaxe", [3]int16{1, 0, 6}, [3]int16{1, -1, 1}, [3]string{"unbreaking", "", "efficiency"}, 2, []any{"efficiency", 1, "unbreaking", 1}},
		} {
			p.seed, p.creative = c.seed, true
			p.open(p.EnchantingTable(Station{}, func() int32 { return c.shelves }))
			p.put(0, p.of(c.item, 1))
			p.Sync()
			what := fmt.Sprintf("%s with %d shelves and seed %d", c.item, c.shelves, c.seed)
			for i := range int16(3) {
				hint := strings.TrimPrefix(string(p.c.Name(enchant.Registry, registry.ID(p.props[4+i]))), "minecraft:")
				if p.props[i] != c.costs[i] || hint != c.hints[i] || p.props[7+i] != c.levels[i] {
					t.Errorf("%s: button %d costs %d and shows %q %d, want %d, %q %d", what, i, p.props[i], hint, p.props[7+i], c.costs[i], c.hints[i], c.levels[i])
				}
			}
			p.Button(in.ContainerButton{Container: p.Window().ID(), Button: c.button})
			p.Sync()
			result := c.item
			if result == "book" {
				result = "enchanted_book"
			}
			p.expect(what, 0, p.enchanted(result, c.gets...))
			p.leave()
		}
	})
}

func TestLoom(t *testing.T) {
	p := newTest(t)
	p.open(p.Loom(Station{}))
	choose := func(n int32) {
		p.Button(in.ContainerButton{Container: p.Window().ID(), Button: n})
		p.Sync()
		p.check("choose")
	}
	p.Inv.Set(0, p.of("white_banner", 9))
	p.Inv.Set(1, p.of("red_dye", 9))
	p.Inv.Set(2, p.of("creeper_banner_pattern", 1))
	p.Sync()
	p.click(31, 0, in.QuickMove)
	p.click(32, 0, in.QuickMove)
	p.expect("nothing chosen", 3, item.Stack{})
	choose(1)
	layer := func(names ...string) item.Stack {
		l := &nbt.List{}
		for _, name := range names {
			l.Append(compound("pattern", "minecraft:"+name, "color", "red"))
		}
		return p.with(p.of("white_banner", 1), p.c.Types.BannerPatterns, l)
	}
	p.expect("stripe", 3, layer("stripe_top"))
	p.click(3, 0, in.Pickup)
	if p.at(0).Count != 8 || p.at(1).Count != 8 {
		t.Errorf("inputs %+v %+v", p.at(0), p.at(1))
	}
	p.expect("the choice stays", 3, layer("stripe_top"))
	p.click(33, 0, in.QuickMove)
	p.expect("the only pattern of an item is chosen", 3, layer("creeper"))
	p.expect("the pattern item", 2, p.of("creeper_banner_pattern", 1))
	p.put(0, layer("cross", "cross", "cross", "cross", "cross"))
	p.Sync()
	p.expect("six layers", 3, layer("cross", "cross", "cross", "cross", "cross", "creeper"))
	p.put(0, layer("cross", "cross", "cross", "cross", "cross", "cross"))
	p.Sync()
	p.expect("seven layers", 3, item.Stack{})
	for _, odd := range []any{nbt.NewList(nbt.String, "cross"), item.Opaque{1, 2}, int32(1)} {
		p.put(0, p.with(p.of("white_banner", 1), p.c.Types.BannerPatterns, odd))
		p.Sync()
		p.expect("layers that cannot be read", 3, item.Stack{})
	}
}

// What windows tell about choices when they open, and when something is put in.
func TestNumbersOfNewWindows(t *testing.T) {
	none := []int16{0, 0, 0, 0, -1, -1, -1, -1, -1, -1}
	for _, x := range []struct {
		what, puts  string
		opens       func(p *tester) *Window
		first, then []int16
		counts      int32
	}{
		{"stonecutter", "stone", func(p *tester) *Window { return p.Stonecutter(Station{}) }, []int16{0}, []int16{-1}, -1},
		{"loom", "white_banner", func(p *tester) *Window { return p.Loom(Station{}) }, []int16{0}, []int16{-1}, -1},
		{"enchanting table", "coal", func(p *tester) *Window { return p.EnchantingTable(Station{}, func() int32 { return 0 }) }, none, nil, 0},
	} {
		p := newTest(t)
		told := func() (list []int16) {
			for _, m := range p.sent {
				if m, ok := m.(*out.ContainerProperty); ok {
					list = append(list, m.Value)
				}
			}
			p.sent = nil
			return list
		}
		p.open(x.opens(p))
		p.Sync()
		if got := told(); !slices.Equal(got, x.first) {
			t.Errorf("%s opens with %v, want %v", x.what, got, x.first)
		}
		if got := p.Window().Numbers()[0]; got != x.counts {
			t.Errorf("plugins see %d in a new %s, want %d", got, x.what, x.counts)
		}
		p.put(0, p.of(x.puts, 1))
		p.Sync()
		p.Sync()
		if got := told(); !slices.Equal(got, x.then) {
			t.Errorf("%s with %s tells %v, want %v", x.what, x.puts, got, x.then)
		}
	}
}

func TestBeacon(t *testing.T) {
	p := newTest(t)
	b := &Beacon{Levels: 1, Primary: registry.None, Secondary: registry.None}
	used := 0
	p.open(p.Beacon(Station{Used: func() { used++ }}, b))
	p.Inv.Set(0, p.of("emerald", 1))
	p.Inv.Set(1, p.of("coal", 1))
	p.Sync()
	p.click(28, 0, in.QuickMove)
	p.click(29, 0, in.QuickMove)
	p.expect("payment", 0, p.of("emerald", 1))
	effect := func(name string) registry.ID {
		if name == "" {
			return registry.None
		}
		return p.c.ID("minecraft:mob_effect", key.MC(name))
	}
	for _, v := range []struct {
		levels             int32
		primary, secondary string
		ok                 bool
	}{
		{1, "resistance", "", false}, {1, "wither", "", false}, {1, "speed", "speed", false}, {1, "speed", "", true}, {2, "jump_boost", "", true},
		{3, "strength", "", true}, {3, "strength", "regeneration", false}, {4, "haste", "regeneration", true}, {4, "haste", "haste", true},
		{4, "haste", "speed", false}, {4, "regeneration", "", false},
	} {
		b.Levels = v.levels
		before := used
		p.put(0, p.of("iron_ingot", 1))
		p.ChooseEffects(in.Beacon{Primary: effect(v.primary), Secondary: effect(v.secondary)})
		p.Sync()
		p.check("effects")
		if ok := used > before; ok != v.ok || ok != p.at(0).Empty() || ok && (b.Primary != effect(v.primary) || p.props[1] != int16(b.Primary)+1) {
			t.Errorf("%+v: accepted %v, %+v", v, ok, b)
		}
	}
	before := used
	p.put(0, item.Stack{})
	p.ChooseEffects(in.Beacon{Primary: effect("speed"), Secondary: registry.None})
	p.Sync()
	if used != before {
		t.Error("effects without a payment")
	}
}

func TestMerchant(t *testing.T) {
	p := newTest(t)
	traded := 0
	trader := &Trader{Level: 2, Villager: true, Traded: func(*item.Offer, bool) { traded++ }, Offers: []item.Offer{
		{First: p.of("emerald", 2), Result: p.of("bread", 1), MaxUses: 3, Demand: 1, PriceFactor: 0.5},
		{First: p.of("emerald", 1), Second: p.of("book", 1), Result: p.of("map", 1), MaxUses: 100},
	}}
	p.open(p.Merchant(Station{}, trader))
	if count[*out.Offers](p) != 1 {
		t.Fatal("the client got no offers")
	}
	p.Inv.Set(0, p.of("emerald", 20))
	p.Inv.Set(1, p.of("book", 2))
	p.Sync()
	p.ChooseOffer(in.Trade{Index: 0})
	p.Sync()
	p.check("first offer")
	p.expect("payment", 0, p.of("emerald", 20))
	p.expect("bread", 2, p.of("bread", 1))
	p.click(2, 0, in.Pickup)
	if traded != 1 || p.at(0).Count != 17 || trader.Offers[0].Uses != 1 {
		t.Errorf("bread cost %d emeralds, %d trades", 20-p.at(0).Count, traded)
	}
	p.click(2, 0, in.QuickMove)
	if traded != 3 || p.at(0).Count != 11 || p.Inv.Get(8).Count != 2 {
		t.Errorf("%d trades, %+v left", traded, p.at(0))
	}
	p.expect("sold out", 2, item.Stack{})
	before := count[*out.Offers](p)
	trader.Changed()
	if n := count[*out.Offers](p) - before; n != 1 {
		t.Errorf("the client got the changed offers %d times", n)
	}
	p.ChooseOffer(in.Trade{Index: 1})
	p.Sync()
	p.check("second offer")
	p.expect("second payment", 1, p.of("book", 2))
	p.expect("map", 2, p.of("map", 1))
	p.put(0, p.of("book", 1))
	p.put(1, p.of("emerald", 1))
	p.Sync()
	p.expect("payment the other way round", 2, p.of("map", 1))
	p.click(2, 0, in.QuickMove)
	if traded != 4 || !p.at(0).Empty() || !p.at(1).Empty() {
		t.Errorf("%d trades, %+v and %+v left", traded, p.at(0), p.at(1))
	}
	for _, n := range []int32{-1, 2, 1 << 30} {
		p.ChooseOffer(in.Trade{Index: n})
		p.Sync()
		p.check("no such offer")
	}
	p.leave()
	p.open(p.Merchant(Station{}, trader))
	p.Inv.Clear()
	p.Inv.Set(9, p.of("emerald", 5))
	p.Inv.Set(10, p.with(p.of("emerald", 2), p.c.Types.CustomName, "Gem"))
	p.Inv.Set(11, p.of("emerald", 6))
	p.Sync()
	p.ChooseOffer(in.Trade{Index: 1})
	p.Sync()
	p.expect("a payment from several stacks", 0, p.of("emerald", 11))
	p.SetCursor(p.of("emerald", 1))
	p.Sync()
	p.click(1, 0, in.PickupAll)
	p.expect("a double click collects nothing", 0, p.of("emerald", 11))
	p.sent = nil
	p.ResendOffers()
	if m := p.sent[0].(*out.Offers); m.List[0].Uses != 3 || m.Container != p.Window().ID() {
		t.Errorf("the client heard of %+v", m)
	}
}

func TestStorageRules(t *testing.T) {
	d := testData()
	shulker := d.ID("minecraft:item", "minecraft:shulker_box")
	d.Blocks = []registry.Block{{Class: "ShulkerBoxBlock", Item: shulker}}
	d.Items[shulker].Block = 0
	p := newTester(t, newBook(t, d), nil)
	p.open(p.ShulkerBox(Station{}, inventory.New(p.c, 27)))
	p.Inv.Set(0, p.of("shulker_box", 1))
	p.Inv.Set(1, p.of("coal", 1))
	p.Sync()
	p.click(54, 0, in.QuickMove)
	p.click(55, 0, in.QuickMove)
	p.click(1, 0, in.Swap)
	if !p.at(1).Empty() || p.at(0) != p.of("coal", 1) || p.Inv.Get(0) != p.of("shulker_box", 1) {
		t.Errorf("the box holds %+v and %+v", p.at(0), p.at(1))
	}
	p.leave()
	hopper := inventory.New(p.c, 5)
	p.open(p.Hopper(Station{}, hopper))
	p.click(32, 0, in.QuickMove)
	if hopper.Get(0) != p.of("shulker_box", 1) {
		t.Errorf("the hopper has %+v", hopper.All())
	}
}

// The numbers are those of the game: eight items for one coal, twenty brews for one powder, and the prices of an anvil.
func TestPackStations(t *testing.T) {
	eachVersion(t, func(p *tester, _ *registry.Data) {
		t := p.t
		for _, v := range []struct {
			at    recipe.Station
			ticks int
		}{{recipe.Furnace, 200}, {recipe.BlastFurnace, 100}} {
			f := NewFurnace(p.book, v.at)
			f.Slots.Set(furnaceInput, p.of("raw_iron", 10))
			f.Slots.Set(furnaceFuel, p.of("coal", 1))
			for i := range 8 * v.ticks {
				if f.Tick(); i == v.ticks-2 && !f.Slots.Get(furnaceResult).Empty() || i == v.ticks-1 && f.Slots.Get(furnaceResult).Empty() {
					t.Errorf("station %d does not take %d ticks", v.at, v.ticks)
				}
			}
			if f.Slots.Get(furnaceResult) != p.of("iron_ingot", 8) {
				t.Errorf("station %d made %+v with one coal", v.at, f.Slots.Get(furnaceResult))
			}
			f.Tick()
			if f.Burning() {
				t.Errorf("station %d burns after %d ticks", v.at, 8*v.ticks)
			}
			if xp := f.Experience(p.rand); xp < 5 || xp > 6 {
				t.Errorf("8 iron ingots are worth %d", xp)
			}
		}

		b := NewBrewing(p.book)
		for i := range bottles {
			b.Slots.Set(i, p.potion("potion", "water"))
		}
		for step, v := range []struct{ reagent, bottle, potion string }{
			{"nether_wart", "potion", "awkward"}, {"spider_eye", "potion", "poison"}, {"redstone", "potion", "long_poison"},
			{"fermented_spider_eye", "potion", "long_harming"}, {"gunpowder", "splash_potion", "harming"}, {"dragon_breath", "lingering_potion", "harming"},
		} {
			if step == 0 {
				b.Slots.Set(brewFuel, p.of("blaze_powder", 1))
			}
			if v.potion == "long_harming" {
				v.potion = "harming"
			}
			b.Slots.Set(brewReagent, p.of(v.reagent, 1))
			ticks := 0
			for !b.Tick().Done && ticks < 1000 {
				ticks++
			}
			if ticks != brewTicks || !item.Equal(b.Slots.Get(2), p.potion(v.bottle, v.potion)) {
				t.Errorf("%s made %+v after %d ticks", v.reagent, b.Slots.Get(2), ticks)
			}
		}
		rest := item.Stack{}
		if p.c.Data.Version.Protocol >= lastLeaves {
			rest = p.of("glass_bottle", 1)
		}
		if b.fuel != 14 || b.Slots.Get(brewReagent) != rest {
			t.Errorf("%d brews left, reagent %+v", b.fuel, b.Slots.Get(brewReagent))
		}

		p.levels = 100
		for _, v := range []struct {
			what        string
			left, right item.Stack
			cost        int16
		}{
			{"mending", p.of("diamond_sword", 1), p.enchanted("enchanted_book", "mending", 1), 2},
			{"unbreaking 3", p.of("diamond_sword", 1), p.enchanted("enchanted_book", "unbreaking", 3), 3},
			{"sharpness 4 and 4", p.enchanted("diamond_sword", "sharpness", 4), p.enchanted("diamond_sword", "sharpness", 4), 5},
			{"two diamonds", p.c.WithDamage(p.of("diamond_sword", 1), 700), p.of("diamond", 2), 2},
			{"thorns 3", p.of("diamond_chestplate", 1), p.enchanted("enchanted_book", "thorns", 3), 12},
			{"thorns 3 from a chestplate", p.of("diamond_chestplate", 1), p.enchanted("diamond_chestplate", "thorns", 3), 24},
		} {
			p.open(p.Anvil(Station{}))
			p.put(0, v.left)
			p.put(1, v.right)
			p.Sync()
			if p.at(2).Empty() || p.props[0] != v.cost {
				t.Errorf("%s: %+v for %d levels, want %d", v.what, p.at(2), p.props[0], v.cost)
			}
			p.leave()
		}

		p.open(p.Loom(Station{}))
		p.put(0, p.of("white_banner", 1))
		p.put(1, p.of("light_blue_dye", 1))
		p.Sync()
		p.Button(in.ContainerButton{Container: p.Window().ID(), Button: 3})
		p.Sync()
		v, _ := p.c.Get(p.at(3), p.c.Types.BannerPatterns)
		if l, _ := v.(*nbt.List); l.Len() != 1 {
			t.Errorf("the loom made %+v", p.at(3))
		} else if color, _ := l.Items[0].(*nbt.Compound).String("color"); color != "light_blue" {
			t.Errorf("the banner has the colour %q", color)
		}
		if n := len(p.c.Data.Tags[patternRegistry]["minecraft:no_item_required"]); n < 30 {
			t.Errorf("%d patterns without an item", n)
		}
	})
}

// Measured: looms number the patterns as the files of a tag list them, and as an item names them itself.
func TestLoomsShowPatternsInTheirOrder(t *testing.T) {
	layers := func(p *tester) (names []string) {
		v, _ := p.c.Get(p.at(3), p.c.Types.BannerPatterns)
		for i := range item.Length(v) {
			name, _ := item.Element(v, i).(*nbt.Compound).String("pattern")
			names = append(names, strings.TrimPrefix(name, "minecraft:"))
		}
		return names
	}
	check := func(p *tester, pattern item.Stack, buttons map[int32]string) {
		p.t.Helper()
		for n, want := range buttons {
			p.open(p.Loom(Station{}))
			p.put(0, p.of("white_banner", 1))
			p.put(1, p.of("red_dye", 1))
			p.put(2, pattern)
			p.Sync()
			p.Button(in.ContainerButton{Container: p.Window().ID(), Button: n})
			p.Sync()
			if got := layers(p); !slices.Equal(got, []string{want}) {
				p.t.Errorf("button %d gives %q, want %q", n, got, want)
			}
			p.leave()
		}
	}
	d := testData()
	id := func(name key.Key) registry.ID { return d.ID(patternRegistry, name) }
	d.Tags[patternRegistry]["x:some"] = []registry.ID{id("minecraft:base"), id("minecraft:cross"), id("minecraft:stripe_top")}
	d.Renew(&registry.Fresh{Order: map[key.Key]map[key.Key][]registry.ID{patternRegistry: {"x:some": {id("minecraft:cross"), id("minecraft:stripe_top"), id("minecraft:base")}}}})
	p := newTester(t, newBook(t, d), nil)
	provides := func(v any) item.Stack {
		return p.with(p.of("creeper_banner_pattern", 1), p.c.Types.ProvidesBannerPatterns, v)
	}
	check(p, provides("#x:some"), map[int32]string{0: "cross", 1: "stripe_top", 2: "base"})
	check(p, provides(nbt.NewList(nbt.String, "stripe_top", "minecraft:base", "stripe_top", "cross")), map[int32]string{0: "stripe_top", 1: "base", 2: "cross"})
	eachVersion(t, func(p *tester, _ *registry.Data) {
		check(p, item.Stack{}, map[int32]string{0: "square_bottom_left", 1: "square_bottom_right", 5: "stripe_top", 13: "cross", 23: "circle", 31: "gradient_up"})
	})
}

// TestAnvilsUseUpWhatPluginsCombine: the game knows nothing to make of the two items, but a plugin does, and does not say what that takes.
func TestAnvilsUseUpWhatPluginsCombine(t *testing.T) {
	p, j := newJudged(t)
	p.levels = 30
	for _, c := range []struct {
		materials, left int32
	}{{0, 0}, {2, 3}} {
		j.prepare = func(_ *Window, result *item.Stack, cost *int32) {
			if p.at(1) != (item.Stack{}) {
				*result, *cost = p.of("netherite_sword", 1), 5
			}
		}
		j.limits = func(r *Repair) { r.Materials = c.materials }
		p.open(p.Anvil(Station{}))
		p.put(0, p.of("iron_sword", 1))
		p.put(1, p.of("emerald", 5))
		p.Sync()
		p.click(2, 0, in.Pickup)
		if p.Window().Carried != p.of("netherite_sword", 1) || !p.at(0).Empty() || p.at(1).Count != c.left {
			t.Errorf("with %d materials the anvil gives %+v and keeps %+v and %+v", c.materials, p.Window().Carried, p.at(0), p.at(1))
		}
		p.SetCursor(item.Stack{})
		p.leave()
	}
	j.prepare, j.limits = nil, nil
	p.open(p.Anvil(Station{}))
	p.put(0, p.of("iron_sword", 1))
	p.put(1, p.of("iron_sword", 1))
	p.Rename(in.Rename{Name: "x"})
	p.Sync()
	p.click(2, 0, in.Pickup)
	if p.Window().Carried.Empty() || p.at(1).Count != 1 {
		t.Errorf("a new name takes the second item: carrying %+v, left %+v", p.Window().Carried, p.at(1))
	}
}

// Measured: before 26.3 nothing stays of the last dragon's breath, while all others leave their bottles.
func TestTheLastBreathLeavesABottle(t *testing.T) {
	for protocol, left := range map[int32]int32{774: 0, 776: 0, 777: 1, 779: 1} {
		d := testData()
		d.Version.Protocol = protocol
		p := newTester(t, newBook(t, d), nil)
		b := NewBrewing(p.book)
		b.Slots.Set(brewFuel, p.of("blaze_powder", 1))
		b.Slots.Set(brewReagent, p.of("dragon_breath", 2))
		for _, want := range [...]struct{ spill, slot item.Stack }{{p.of("glass_bottle", 1), p.of("dragon_breath", 1)}, {item.Stack{}, p.of("glass_bottle", left)}} {
			b.Slots.Set(0, p.potion("splash_potion", "awkward"))
			var spill item.Stack
			for range brewTicks + 2 {
				if out := b.Tick(); !out.Spill.Empty() {
					spill = out.Spill
				}
			}
			if got := b.Slots.Get(brewReagent); spill != want.spill || got.Count != want.slot.Count || !got.Empty() && got != want.slot {
				t.Errorf("protocol %d: %+v falls out, %+v stays", protocol, spill, got)
			}
		}
	}
}
