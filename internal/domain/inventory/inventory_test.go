package inventory

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func newCatalog(t testing.TB) *item.Catalog {
	t.Helper()
	bundle := map[string]any{"bundle_contents": &nbt.List{}}
	c, err := item.NewCatalog(itemtest.Data(
		itemtest.Spec{Name: "stone"}, itemtest.Spec{Name: "dirt"}, itemtest.Spec{Name: "pearl", Stack: 16}, itemtest.Spec{Name: "sword", Durability: 100},
		itemtest.Spec{Name: "bundle", Stack: 1, Components: bundle}, itemtest.Spec{Name: "helmet", Durability: 50},
	))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func of(c *item.Catalog, name string, n int32) item.Stack {
	id := c.Item(key.MC(name))
	if id == registry.None {
		panic("no item " + name)
	}
	return item.Stack{Item: id, Count: n}
}

type bench struct {
	*Menu
	chest   *Inventory
	dropped []item.Stack
}

// chestMenu is a chest of three slots followed by a player inventory of 36.
func chestMenu(c *item.Catalog) *bench {
	b := &bench{Menu: &Menu{Items: c, Player: New(c, PlayerSize)}, chest: New(c, 3)}
	for i := range b.chest.Len() {
		b.Slots = append(b.Slots, Slot{Inv: b.chest, Index: i})
	}
	for i := range MainSize {
		b.Slots = append(b.Slots, Slot{Inv: b.Player, Index: (i + HotbarSize) % MainSize})
	}
	b.Route = func(at int, _ item.Stack) []Range {
		if at < 3 {
			return []Range{{3, 39, true}}
		}
		return []Range{{0, 3, false}}
	}
	b.Drop = func(s item.Stack) { b.dropped = append(b.dropped, s) }
	return b
}

// closed does to the cursor what the end of the window does.
func (b *bench) closed() { b.give(b.Carried.Split(b.Carried.Count)) }

func (b *bench) expect(t *testing.T, what string, carried item.Stack, chest ...item.Stack) {
	t.Helper()
	if !item.Equal(b.Carried, carried) {
		t.Errorf("%s: cursor %+v, want %+v", what, b.Carried, carried)
	}
	for i, want := range chest {
		if got := b.chest.Get(i); !item.Equal(got, want) {
			t.Errorf("%s: slot %d has %+v, want %+v", what, i, got, want)
		}
	}
}

func TestPickup(t *testing.T) {
	c := newCatalog(t)
	b := chestMenu(c)
	stone, none := func(n int32) item.Stack { return of(c, "stone", n) }, item.Stack{}
	b.chest.Set(0, stone(33))
	b.Click(Click{Slot: 0, Button: 1})
	b.expect(t, "right click takes the larger half", stone(17), stone(16))
	b.Click(Click{Slot: 1, Button: 1})
	b.expect(t, "right click puts one", stone(16), stone(16), stone(1))
	b.Click(Click{Slot: 1})
	b.expect(t, "left click puts all", none, stone(16), stone(17))
	b.Click(Click{Slot: 0})
	b.expect(t, "left click takes all", stone(16), none, stone(17))
	b.chest.Set(2, of(c, "dirt", 5))
	b.Click(Click{Slot: 2})
	b.expect(t, "left click on something else swaps", of(c, "dirt", 5), none, stone(17), stone(16))
	b.Click(Click{Slot: Outside, Button: 1})
	b.Click(Click{Slot: Outside})
	if len(b.dropped) != 2 || b.dropped[0].Count != 1 || b.dropped[1].Count != 4 || !b.Carried.Empty() {
		t.Errorf("dropped %+v", b.dropped)
	}
	b.chest.Set(0, stone(60))
	b.Click(Click{Slot: 1})
	b.Click(Click{Slot: 0})
	b.expect(t, "a full slot leaves the rest on the cursor", stone(13), stone(64), none)
	b.Carried = stone(100)
	b.Click(Click{Slot: 0, Button: 1})
	b.expect(t, "a full slot takes nothing of too many", stone(100), stone(64))
}

func TestQuickMove(t *testing.T) {
	c := newCatalog(t)
	b := chestMenu(c)
	b.Player.Set(8, of(c, "stone", 60))
	b.chest.Set(0, of(c, "stone", 10))
	b.Click(Click{Slot: 0, Mode: QuickMove})
	if b.Player.Get(8).Count != 64 || b.Player.Get(7).Count != 6 || !b.chest.Get(0).Empty() {
		t.Errorf("hotbar has %+v", b.Player.All()[:9])
	}
	b.Click(Click{Slot: 38, Mode: QuickMove})
	b.expect(t, "back into the chest", item.Stack{}, of(c, "stone", 64))
}

func TestSwap(t *testing.T) {
	c := newCatalog(t)
	b := chestMenu(c)
	b.chest.Set(0, of(c, "stone", 10))
	b.Player.Set(4, of(c, "dirt", 3))
	b.Click(Click{Slot: 0, Button: 4, Mode: Swap})
	b.expect(t, "number key", item.Stack{}, of(c, "dirt", 3))
	b.Click(Click{Slot: 0, Button: offhandButton, Mode: Swap})
	if b.Player.Get(4) != of(c, "stone", 10) || b.Player.Get(Offhand) != of(c, "dirt", 3) || !b.chest.Get(0).Empty() {
		t.Errorf("inventory %+v", b.Player.All())
	}
	b.Slots[0].Max = 2
	b.Click(Click{Slot: 0, Button: 4, Mode: Swap})
	b.expect(t, "a small slot takes its share", item.Stack{}, of(c, "stone", 2))
	if b.Player.Get(4).Count != 8 {
		t.Errorf("%+v stays in the hotbar", b.Player.Get(4))
	}
	b.Click(Click{Slot: 0, Button: 9, Mode: Swap})
	b.Click(Click{Slot: 0, Button: -1, Mode: Swap})
	b.expect(t, "unknown keys", item.Stack{}, of(c, "stone", 2))
	b.Click(Click{Slot: 34, Button: 4, Mode: Swap})
	if b.Player.Get(4).Count != 8 {
		t.Error("a slot swapped with itself lost its item")
	}
}

func dragOver(m *Menu, kind int, creative bool, slots ...int) {
	m.Click(Click{Slot: Outside, Button: kind << 2, Mode: Drag, Creative: creative})
	for _, s := range slots {
		m.Click(Click{Slot: s, Button: kind<<2 | 1, Mode: Drag, Creative: creative})
	}
	m.Click(Click{Slot: Outside, Button: kind<<2 | 2, Mode: Drag, Creative: creative})
}

func TestDrag(t *testing.T) {
	c := newCatalog(t)
	b := chestMenu(c)
	stone := func(n int32) item.Stack { return of(c, "stone", n) }
	b.Carried = stone(10)
	dragOver(b.Menu, dragSplit, false, 0, 1, 2, 2)
	b.expect(t, "left drag", stone(1), stone(3), stone(3), stone(3))
	b.Carried = stone(64)
	b.chest.Set(1, stone(62))
	dragOver(b.Menu, dragSplit, false, 0, 1)
	b.expect(t, "a nearly full slot", stone(30), stone(35), stone(64))
	dragOver(b.Menu, dragOneEach, false, 0, 2)
	b.expect(t, "right drag", stone(28), stone(36), stone(64), stone(4))
	dragOver(b.Menu, dragOneEach, false, 2)
	b.expect(t, "a drag over one slot is a click", stone(27), stone(36), stone(64), stone(5))
	b.Carried = stone(1)
	dragOver(b.Menu, dragSplit, false, 0, 2)
	b.expect(t, "fewer items than slots", item.Stack{}, stone(37), stone(64), stone(5))
	b.Carried = of(c, "dirt", 1)
	dragOver(b.Menu, dragClone, false, 0, 2)
	b.expect(t, "clone without creative mode", of(c, "dirt", 1), stone(37), stone(64), stone(5))
	b.Click(Click{Slot: Outside, Button: 0, Mode: Drag})
	b.Click(Click{Slot: 0})
	b.expect(t, "another click ends a drag", of(c, "dirt", 1), stone(37))
	b.chest.Clear()
	dragOver(b.Menu, dragClone, true, 0, 2)
	b.expect(t, "clone", item.Stack{}, of(c, "dirt", 64), item.Stack{}, of(c, "dirt", 64))
	b.chest.Clear()
	b.Carried = of(c, "dirt", 1)
	b.Click(Click{Slot: Outside, Button: dragClone << 2, Mode: Drag, Creative: true})
	b.Click(Click{Slot: 0, Button: dragClone<<2 | 1, Mode: Drag, Creative: true})
	b.Click(Click{Slot: 2, Button: dragClone<<2 | 1, Mode: Drag, Creative: true})
	b.Click(Click{Slot: Outside, Button: dragClone<<2 | 2, Mode: Drag})
	b.expect(t, "creative mode ends during a drag", of(c, "dirt", 1), item.Stack{}, item.Stack{}, item.Stack{})
}

func TestCollectAndThrow(t *testing.T) {
	c := newCatalog(t)
	b := chestMenu(c)
	stone := func(n int32) item.Stack { return of(c, "stone", n) }
	b.chest.Set(0, stone(64))
	b.chest.Set(1, stone(20))
	b.Player.Set(20, stone(30))
	b.Carried = stone(5)
	b.Click(Click{Slot: 2, Mode: PickupAll})
	b.expect(t, "partial stacks come first", stone(64), stone(55), item.Stack{})
	if !b.Player.Get(20).Empty() {
		t.Errorf("left %+v", b.Player.Get(20))
	}
	b.Click(Click{Slot: 1})
	b.Click(Click{Slot: 1, Mode: Throw})
	b.Click(Click{Slot: 1, Button: 1, Mode: Throw})
	if len(b.dropped) != 2 || b.dropped[0].Count != 1 || b.dropped[1].Count != 63 {
		t.Errorf("threw %+v", b.dropped)
	}
	b.Click(Click{Slot: 0, Mode: Clone})
	b.expect(t, "clone needs creative mode", item.Stack{}, stone(55))
	b.Click(Click{Slot: 0, Mode: Clone, Creative: true})
	b.expect(t, "clone", stone(64), stone(55))
}

// Whoever may not drop something gets it back, maybe into the same slot.
func TestThrowOnceWhenItComesBack(t *testing.T) {
	c := newCatalog(t)
	b := chestMenu(c)
	stone := of(c, "stone", 5)
	b.Player.Set(0, stone)
	thrown := 0
	b.Drop = func(s item.Stack) {
		if thrown++; thrown < 9 {
			b.Player.Set(0, s)
		}
	}
	b.Click(Click{Slot: 30, Button: 1, Mode: Throw})
	if got := b.Player.Get(0); thrown != 1 || got != stone {
		t.Errorf("thrown %d times, left %+v", thrown, got)
	}
}

func TestBundleClicks(t *testing.T) {
	c := newCatalog(t)
	b := chestMenu(c)
	filled := func(stacks ...item.Stack) item.Stack {
		return c.WithNested(of(c, "bundle", 1), c.Types.BundleContents, stacks)
	}
	stone, pearl := func(n int32) item.Stack { return of(c, "stone", n) }, func(n int32) item.Stack { return of(c, "pearl", n) }
	b.chest.Set(0, stone(40))
	b.chest.Set(1, pearl(16))
	b.Carried = filled()
	b.Click(Click{Slot: 0})
	b.expect(t, "pack stone", filled(stone(40)), item.Stack{})
	b.Click(Click{Slot: 1})
	b.expect(t, "pack what fits", filled(pearl(6), stone(40)), item.Stack{}, pearl(10))
	b.Click(Click{Slot: 0, Button: 1})
	b.expect(t, "unpack", filled(stone(40)), pearl(6))
	b.Click(Click{Slot: 2, Button: 1})
	b.expect(t, "unpack more", filled(), pearl(6), pearl(10), stone(40))
	b.Click(Click{Slot: 1, Button: 1})
	b.expect(t, "a right click on an item swaps", pearl(10), pearl(6), filled())
	b.Click(Click{Slot: 1})
	b.expect(t, "put into the bundle in a slot", item.Stack{}, pearl(6), filled(pearl(10)))
	b.Click(Click{Slot: 1, Button: 1})
	b.expect(t, "take from the bundle in a slot", pearl(10), pearl(6), filled())
	b.chest.Set(0, filled())
	b.chest.Set(1, filled())
	b.Carried = filled(stone(8))
	b.Click(Click{Slot: 0})
	b.Click(Click{Slot: 1})
	b.expect(t, "bundles in a bundle do not stack", filled(filled(), filled(), stone(8)), item.Stack{}, item.Stack{})
	b.chest.Set(0, pearl(6))
	b.Carried = item.Stack{}
	b.chest.Set(1, filled(stone(1)))
	b.Click(Click{Slot: 1})
	b.expect(t, "a left click takes the bundle", filled(stone(1)), pearl(6), item.Stack{})
	b.chest.Set(1, c.With(of(c, "bundle", 2), c.Types.MaxStackSize, int32(4)))
	b.Carried = stone(3)
	b.Click(Click{Slot: 1})
	if !item.Equal(b.chest.Get(1), stone(3)) || b.Carried.Count != 2 {
		t.Errorf("a stack of bundles was filled: %+v and %+v", b.chest.Get(1), b.Carried)
	}
	b.chest.Limit(4)
	b.chest.Set(0, item.Stack{})
	b.Carried = filled(stone(10))
	b.Click(Click{Slot: 0, Button: 1})
	b.expect(t, "unpack into a small slot", filled(stone(6)), stone(4))
}

// A plugin can close the window as soon as a slot changes. Then the player gets what is on the cursor.
func TestCursorIsGivenBackWhileASlotChanges(t *testing.T) {
	c := newCatalog(t)
	stone, dirt := of(c, "stone", 10), of(c, "dirt", 3)
	bundle := c.WithNested(of(c, "bundle", 1), c.Types.BundleContents, []item.Stack{stone})
	click := func(c Click) func(*Menu) { return func(m *Menu) { m.Click(c) } }
	for what, v := range map[string]struct {
		cursor, slot item.Stack
		limit        int32 // of the chest
		do           func(*Menu)
	}{
		"left click":                  {stone, item.Stack{}, 0, click(Click{Slot: 0})},
		"right click":                 {stone, item.Stack{}, 0, click(Click{Slot: 0, Button: 1})},
		"exchange":                    {stone, dirt, 0, click(Click{Slot: 0})},
		"drag":                        {stone, item.Stack{}, 0, func(m *Menu) { dragOver(m, dragSplit, false, 0, 1) }},
		"unpacking":                   {bundle, item.Stack{}, 0, click(Click{Slot: 0, Button: 1})},
		"unpacking into a small slot": {bundle, item.Stack{}, 4, click(Click{Slot: 0, Button: 1})},
	} {
		b := chestMenu(c)
		b.chest.Limit(v.limit)
		b.Carried = v.cursor
		b.chest.Set(0, v.slot)
		want, got := map[string]int{}, map[string]int{}
		census(c, want, 1, v.cursor, v.slot)
		b.chest.Watch(func(i int) {
			if !b.chest.Get(i).Empty() {
				b.closed()
			}
		})
		v.do(b.Menu)
		census(c, got, 1, append(append(b.chest.All(), b.Player.All()...), b.Carried)...)
		if !maps.Equal(got, want) {
			t.Errorf("%s: %v became %v", what, want, got)
		}
	}
}

func TestCursorIsSetDuringADrag(t *testing.T) {
	c := newCatalog(t)
	b := chestMenu(c)
	b.Carried = of(c, "stone", 10)
	b.chest.Watch(func(int) { b.Carried = of(c, "dirt", 3) })
	dragOver(b.Menu, dragOneEach, false, 0, 1)
	b.expect(t, "drag", of(c, "dirt", 3), of(c, "stone", 1), of(c, "stone", 1))
	if got := b.Player.Get(0); got != of(c, "stone", 8) {
		t.Errorf("the player gets %+v back", got)
	}
}

func TestCursorIsSetDuringAClick(t *testing.T) {
	c := newCatalog(t)
	gift, dirt := of(c, "stone", 7), of(c, "dirt", 3)
	for what, cursor := range map[string]item.Stack{"pick up": {}, "exchange": of(c, "stone", 10)} {
		b := chestMenu(c)
		b.Carried = cursor
		b.chest.Set(0, dirt)
		b.chest.Watch(func(int) {
			if b.Carried.Empty() {
				b.Carried = gift
			}
		})
		b.Click(Click{Slot: 0})
		b.expect(t, what, gift, cursor)
		if got := b.Player.Get(0); got != dirt {
			t.Errorf("%s: the player gets %+v", what, got)
		}
	}
}

// Whoever hears of one slot finds the other changed as well, and may empty both.
func TestExchange(t *testing.T) {
	c := newCatalog(t)
	a, b := New(c, 1), New(c, 2)
	a.Set(0, of(c, "stone", 5))
	b.Set(1, of(c, "pearl", 3))
	var out []item.Stack
	a.Watch(func(int) { out = append(b.Retire(), a.Retire()...) })
	Exchange(a, 0, b, 1)
	if len(out) != 2 || out[0] != of(c, "stone", 5) || out[1] != of(c, "pearl", 3) || !a.Get(0).Empty() || !b.Get(1).Empty() {
		t.Errorf("%+v came out, %+v and %+v are left", out, a.Get(0), b.Get(1))
	}
}

func TestMoveOne(t *testing.T) {
	c := newCatalog(t)
	stone, dirt := of(c, "stone", 1), of(c, "dirt", 1)
	from, to := New(c, 2), New(c, 1)
	from.Set(1, stone.WithCount(5))
	move := func(allow func(item.Stack) (item.Stack, bool)) bool {
		return MoveOne(Slots(nil, from), Slots(nil, to), allow)
	}
	if !move(nil) || from.Get(1).Count != 4 || to.Get(0) != stone {
		t.Errorf("moved to %+v, %+v left", to.Get(0), from.Get(1))
	}
	if move(func(s item.Stack) (item.Stack, bool) { return s, false }) || to.Get(0).Count != 1 {
		t.Error("a forbidden item moved")
	}
	if move(func(item.Stack) (item.Stack, bool) { return dirt, true }) || from.Get(1).Count != 4 {
		t.Error("an item left although nothing could arrive")
	}
	to.Clear()
	if !move(func(item.Stack) (item.Stack, bool) { return dirt, true }) || from.Get(1).Count != 3 || to.Get(0) != dirt {
		t.Errorf("replaced by %+v, %+v left", to.Get(0), from.Get(1))
	}
	to.Clear()
	if move(func(s item.Stack) (item.Stack, bool) { from.Set(1, dirt); return s, true }) || from.Get(1) != dirt || !to.Get(0).Empty() {
		t.Errorf("a slot that changed gave %+v and keeps %+v", to.Get(0), from.Get(1))
	}
}

// census counts every item, also inside bundles, by what it is.
func census(c *item.Catalog, counts map[string]int, times int, stacks ...item.Stack) {
	for _, s := range stacks {
		if s.Empty() {
			continue
		}
		inner, ok := c.Nested(s, c.Types.BundleContents)
		if ok {
			census(c, counts, times*int(s.Count), inner...)
			s = c.WithNested(s, c.Types.BundleContents, nil)
		}
		counts[fmt.Sprint(s.Item, nbt.Format(c.EncodePatch(s.Patch)))] += times * int(s.Count)
	}
}

// press turns the first item of its input into two of another kind.
type press struct {
	in      *Inventory
	out     item.Stack
	pressed *int
}

func (p press) Offer() item.Stack {
	if p.in.Get(0).Empty() {
		return item.Stack{}
	}
	return p.out
}

func (p press) Take() item.Stack {
	if p.in.Take(0, 1).Empty() {
		return item.Stack{}
	}
	*p.pressed++
	return p.out
}

// oddMenu has every kind of slot: plain, limited, picky, locked, double and computed ones.
func oddMenu(c *item.Catalog, pressed *int) (*bench, []*Inventory) {
	b := chestMenu(c)
	small, picky, locked, input := New(c, 2), New(c, 2), New(c, 1), New(c, 1)
	small.Limit(5)
	helmet := of(c, "helmet", 1).Item
	never := func() bool { return true }
	b.Slots = append(b.Slots,
		Slot{Inv: small}, Slot{Inv: small, Index: 1, Max: 3},
		Slot{Inv: picky, Max: 1, Accept: func(s item.Stack) bool { return s.Item == helmet }},
		Slot{Inv: picky, Index: 1, Accept: func(item.Stack) bool { return false }},
		Slot{Inv: locked, Locked: never},
		Slot{Inv: b.chest, Index: 1}, Slot{Inv: b.Player, Index: Offhand},
		Slot{Inv: input, Accept: func(s item.Stack) bool { return s.Item == of(c, "dirt", 1).Item }},
		Slot{Output: press{input, of(c, "pearl", 2), pressed}},
	)
	last := len(b.Slots)
	b.Route = func(at int, _ item.Stack) []Range {
		switch {
		case at < 3:
			return []Range{{3, 39, true}, {39, last, false}}
		case at < 39:
			return []Range{{39, last, false}, {0, 3, false}, {3, 39, false}}
		}
		return []Range{{0, 39, at%2 == 0}}
	}
	return b, []*Inventory{b.chest, b.Player, small, picky, locked, input}
}

func fill(c *item.Catalog, r *rand.Rand, invs []*Inventory) {
	kinds := []item.Stack{
		of(c, "stone", 1), of(c, "dirt", 1), of(c, "pearl", 1), of(c, "sword", 1), of(c, "helmet", 1), of(c, "bundle", 1),
		c.WithDamage(of(c, "sword", 1), 3), c.With(of(c, "stone", 1), c.Types.CustomName, "Rock"),
		c.WithNested(of(c, "bundle", 1), c.Types.BundleContents, []item.Stack{of(c, "dirt", 7), of(c, "helmet", 1)}),
		c.With(of(c, "bundle", 1), c.Types.MaxStackSize, int32(8)),
	}
	for _, v := range invs {
		for i := range v.Len() {
			if s := kinds[r.IntN(len(kinds))]; r.IntN(3) > 0 {
				v.Set(i, s.WithCount(1+int32(r.IntN(int(c.StackSize(s))))))
			}
		}
	}
}

func clickAtRandom(r *rand.Rand, slots int) Click {
	at := r.IntN(slots+2) - 1
	if at == slots {
		at = Outside
	}
	click := Click{Slot: at, Mode: Mode(r.IntN(8)), Button: r.IntN(3)}
	switch click.Mode {
	case Swap:
		click.Button = r.IntN(42) - 1
	case Drag:
		click.Button = r.IntN(12)
	}
	return click
}

func checkedClicks(t *testing.T, seed uint64, next func(slots int) (Click, bool)) {
	t.Helper()
	c := newCatalog(t)
	pressed := 0
	b, invs := oddMenu(c, &pressed)
	r := rand.New(rand.NewPCG(seed, 1))
	fill(c, r, invs)
	invs[len(invs)-1].Set(0, of(c, "dirt", 64))
	for _, v := range invs {
		v.Watch(func(int) {
			if seed%2 == 1 && r.IntN(4) == 0 {
				b.closed()
			}
		})
	}
	count := func() map[string]int {
		counts := map[string]int{}
		for _, v := range invs {
			census(c, counts, 1, v.slots...)
		}
		census(c, counts, 1, b.dropped...)
		census(c, counts, 1, b.Carried)
		return counts
	}
	before := count()
	for n := 0; ; n++ {
		click, ok := next(len(b.Slots))
		if !ok {
			break
		}
		state := fmt.Sprintf("cursor %+v", b.Carried)
		b.Click(click)
		if n%64 != 0 && testing.Short() {
			continue
		}
		after, want := count(), maps.Clone(before)
		want[fmt.Sprint(of(c, "dirt", 1).Item, "{}")] -= pressed
		want[fmt.Sprint(of(c, "pearl", 1).Item, "{}")] += 2 * pressed
		maps.DeleteFunc(want, func(_ string, n int) bool { return n == 0 })
		if !maps.Equal(after, want) {
			t.Fatalf("click %d %+v (%s) changed the items:\n%v\n%v", n, click, state, want, after)
		}
		for _, v := range invs {
			for i, s := range v.slots {
				if s.Count < 0 || s.Empty() && s != (item.Stack{}) {
					t.Fatalf("click %d %+v left %+v in slot %d", n, click, s, i)
				}
			}
		}
		if len(b.dropped) > 64 {
			for _, s := range b.dropped {
				b.Player.Add(s, 0, MainSize)
			}
			b.dropped, before, pressed = nil, nil, 0
			before = count()
		}
	}
}

func TestRandomClicksKeepItems(t *testing.T) {
	for seed := range uint64(40) {
		r := rand.New(rand.NewPCG(seed, 2))
		n := 2000
		checkedClicks(t, seed, func(slots int) (Click, bool) {
			n--
			return clickAtRandom(r, slots), n >= 0
		})
	}
}

func FuzzClicks(f *testing.F) {
	f.Add(uint64(1), []byte{1, 0, 0, 2, 0, 0, 3, 1, 1, 44, 0, 1})
	f.Fuzz(func(t *testing.T, seed uint64, data []byte) {
		checkedClicks(t, seed%64, func(slots int) (Click, bool) {
			if len(data) < 3 {
				return Click{}, false
			}
			click := Click{Slot: int(data[0]), Button: int(int8(data[1])), Mode: Mode(data[2] % 8)}
			if click.Slot >= slots {
				click.Slot = Outside
			}
			data = data[3:]
			return click, true
		})
	})
}

func TestStrangeClicksChangeNothing(t *testing.T) {
	c := newCatalog(t)
	b := chestMenu(c)
	b.chest.Set(0, of(c, "stone", 9))
	b.Carried = of(c, "dirt", 2)
	rev := b.chest.Rev()
	for _, click := range []Click{
		{Slot: 0, Button: 2}, {Slot: 0, Button: -1}, {Slot: 500}, {Slot: -2}, {Slot: -1}, {Slot: -1, Mode: QuickMove}, {Slot: -1, Mode: Throw},
		{Slot: -1, Mode: PickupAll}, {Slot: 0, Mode: 9}, {Slot: 0, Mode: Drag, Button: 3}, {Slot: 0, Mode: Drag, Button: 12}, {Slot: 0, Mode: Drag, Button: -3},
	} {
		b.Click(click)
	}
	if b.chest.Rev() != rev || b.Carried != of(c, "dirt", 2) || len(b.dropped) > 0 {
		t.Error("a strange click moved something")
	}
}

func TestClickAllocations(t *testing.T) {
	c := newCatalog(t)
	b := chestMenu(c)
	routes := []Range{{3, 39, true}}
	back := []Range{{0, 3, false}}
	b.Route = func(at int, _ item.Stack) []Range {
		if at < 3 {
			return routes
		}
		return back
	}
	b.chest.Set(0, of(c, "stone", 40))
	n := testing.AllocsPerRun(200, func() {
		b.Click(Click{Slot: 0})
		b.Click(Click{Slot: 1})
		b.Click(Click{Slot: 1, Mode: QuickMove})
		b.Click(Click{Slot: 38, Mode: QuickMove})
		dragOver(b.Menu, dragSplit, false, 0, 1, 2)
	})
	if n != 0 || b.chest.Get(0).Count != 40 {
		t.Errorf("%v allocations, %+v", n, b.chest.Get(0))
	}
}

func BenchmarkClick(b *testing.B) {
	c := newCatalog(b)
	m := chestMenu(c)
	m.chest.Set(0, of(c, "stone", 40))
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		m.Click(Click{Slot: i & 1})
		m.Click(Click{Slot: ^i & 1})
	}
}

func TestDescribe(t *testing.T) {
	c := newCatalog(t)
	b := chestMenu(c)
	b.chest.Set(0, of(c, "stone", 60))
	b.chest.Set(1, of(c, "dirt", 3))
	b.Player.Set(0, of(c, "pearl", 2))
	bundle := c.WithNested(of(c, "bundle", 1), c.Types.BundleContents, []item.Stack{of(c, "stone", 30)})
	for _, v := range []struct {
		cursor item.Stack
		click  Click
		want   Action
	}{
		{item.Stack{}, Click{Slot: 0}, PickupEverything},
		{item.Stack{}, Click{Slot: 0, Button: 1}, PickupHalf},
		{item.Stack{}, Click{Slot: 2}, Nothing},
		{of(c, "stone", 10), Click{Slot: 0}, PlaceSome},
		{of(c, "stone", 10), Click{Slot: 2}, PlaceAll},
		{of(c, "stone", 10), Click{Slot: 2, Button: 1}, PlaceOne},
		{of(c, "stone", 10), Click{Slot: 1}, SwapWithCursor},
		{of(c, "stone", 10), Click{Slot: Outside}, DropCursor},
		{of(c, "stone", 10), Click{Slot: Outside, Button: 1}, DropOneOfCursor},
		{of(c, "stone", 10), Click{Slot: 2, Mode: PickupAll}, CollectToCursor},
		{item.Stack{}, Click{Slot: 0, Mode: QuickMove}, MoveToOther},
		{item.Stack{}, Click{Slot: 0, Mode: Swap}, HotbarSwap},
		{item.Stack{}, Click{Slot: 2, Button: 5, Mode: Swap}, Nothing},
		{item.Stack{}, Click{Slot: 0, Mode: Throw}, DropOneOfSlot},
		{item.Stack{}, Click{Slot: 0, Mode: Throw, Button: 1}, DropSlot},
		{item.Stack{}, Click{Slot: 0, Mode: Clone}, Nothing},
		{item.Stack{}, Click{Slot: 0, Mode: Clone, Creative: true}, CloneStack},
		{item.Stack{}, Click{Slot: 99}, Nothing},
		{bundle, Click{Slot: 0}, PickupSomeIntoBundle},
		{bundle, Click{Slot: 1}, PickupAllIntoBundle},
		{bundle, Click{Slot: 2, Button: 1}, PlaceFromBundle},
	} {
		b.Carried = v.cursor
		if got := b.Describe(v.click); got != v.want {
			t.Errorf("cursor %+v, %+v: action %d, want %d", v.cursor, v.click, got, v.want)
		}
	}
	// A click that promises nothing must do nothing, and the other way round.
	r := rand.New(rand.NewPCG(5, 5))
	pressed := 0
	m, invs := oddMenu(c, &pressed)
	for range 200 {
		fill(c, r, invs)
		m.Carried = of(c, "stone", 1+int32(r.IntN(64)))
		if r.IntN(2) == 0 {
			m.Carried = item.Stack{}
		}
		click := clickAtRandom(r, len(m.Slots))
		if click.Mode == Drag || click.Mode > PickupAll || click.Mode == Clone || click.Mode == QuickMove || click.Mode == PickupAll || click.Button > 1 && click.Mode != Swap {
			continue
		}
		before := pressed + len(m.dropped)
		cursor, revs := m.Carried, uint64(0)
		for _, v := range invs {
			revs += v.Rev()
		}
		action := m.Describe(click)
		m.Click(click)
		after := pressed + len(m.dropped)
		for _, v := range invs {
			revs -= v.Rev()
		}
		if changed := after != before || revs != 0 || !item.Equal(cursor, m.Carried); changed != (action != Nothing) {
			t.Fatalf("%+v with cursor %+v on %+v was announced as %d, changed: %v", click, cursor, m.Slots[max(click.Slot, 0)].Get(), action, changed)
		}
	}
}

func TestSavedInventory(t *testing.T) {
	c := newCatalog(t)
	entry := func(slot int8, id string, count int32) *nbt.Compound {
		return nbt.NewCompound().Put("Slot", slot).Put("id", id).Put("count", count)
	}
	v := New(c, 3)
	v.Set(1, of(c, "pearl", 3))
	saved := nbt.NewList(nbt.CompoundKind, entry(0, "stone", 5), entry(2, "minecraft:from_the_future", 1), entry(1, "dirt", 7), entry(1, "sword", 1), entry(-20, "dirt", 1))
	v.Read(saved)
	if v.Get(0) != of(c, "stone", 5) || v.Get(1) != of(c, "dirt", 7) || !v.Get(2).Empty() {
		t.Errorf("read %+v", v.All())
	}
	again := New(c, 3)
	again.Read(v.Write())
	if written := again.Write(); written.Len() != 5 || !nbt.Equal(written, v.Write()) {
		t.Errorf("entries that cannot be used are lost: %s", nbt.Format(written))
	}
	v.Read(nil)
	if v.Write().Len() != 0 {
		t.Errorf("reading nothing leaves %s", nbt.Format(v.Write()))
	}
}
