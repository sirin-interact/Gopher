package container

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func (p *tester) chest(st Station) (*inventory.Inventory, *Window) {
	p.t.Helper()
	v := inventory.New(p.c, 27)
	w, err := p.Chest(st, v)
	if err != nil {
		p.t.Fatal(err)
	}
	return v, w
}

func count[T out.Message](p *tester) (n int) {
	for _, m := range p.sent {
		if _, ok := m.(T); ok {
			n++
		}
	}
	return n
}

func TestOwnWindow(t *testing.T) {
	p := newTest(t)
	p.Inv.Set(0, p.of("coal", 3))
	p.Inv.Set(1, p.of("stick", 5))
	p.Inv.Set(2, p.of("iron_helmet", 1))
	p.Inv.Set(3, p.of("shield", 1))
	p.Sync()
	p.check("sync")
	p.click(38, 0, in.QuickMove)
	p.expect("helmet", ownArmor, p.of("iron_helmet", 1))
	p.click(39, 0, in.QuickMove)
	p.expect("shield", ownOff, p.of("shield", 1))
	p.click(36, 0, in.Pickup)
	p.click(1, 0, in.Pickup)
	p.click(37, 0, in.Pickup)
	p.click(3, 0, in.Pickup)
	p.expect("torches", ownResult, p.of("torch", 4))
	p.click(0, 0, in.Pickup)
	p.click(0, 0, in.Pickup)
	if !item.Equal(p.Window().Carried, p.of("torch", 8)) || p.at(1).Count != 1 || p.at(3).Count != 3 {
		t.Errorf("crafted %+v from %+v and %+v", p.Window().Carried, p.at(1), p.at(3))
	}
	p.leave()
	if !p.at(1).Empty() || !p.Window().Carried.Empty() || p.Inv.Get(0).Item != p.of("coal", 1).Item && p.Inv.Get(0).Item != p.of("torch", 1).Item {
		t.Errorf("closing left %+v in the grid", p.at(1))
	}
	total := 0
	for _, s := range p.Inv.All() {
		total += int(s.Count) * worth[string(p.c.Name("minecraft:item", s.Item))[len("minecraft:"):]]
	}
	if want := 3*7 + 5 + 8 + 7; total != want || len(p.dropped) > 0 {
		t.Errorf("the inventory is worth %d, want %d", total, want)
	}
}

func TestCursedArmorStays(t *testing.T) {
	p := newTest(t)
	cursed := p.with(p.of("iron_helmet", 1), p.c.Types.Enchantments, nbt.NewCompound().Put("minecraft:binding_curse", int32(1)))
	p.Inv.Set(inventory.Head, cursed)
	p.Sync()
	p.click(ownArmor, 0, in.Pickup)
	p.click(ownArmor, 0, in.QuickMove)
	p.click(ownArmor, 1, in.Throw)
	p.expect("cursed helmet", ownArmor, cursed)
	p.creative = true
	p.click(ownArmor, 0, in.Pickup)
	if !item.Equal(p.Window().Carried, cursed) {
		t.Error("a creative player could not take the helmet off")
	}
}

func TestChestIsShared(t *testing.T) {
	b := newBook(t, testData())
	one, two := newTester(t, b, nil), newTester(t, b, nil)
	v := inventory.New(b.Items, 27)
	for _, p := range []*tester{one, two} {
		w, err := p.Chest(Station{}, v)
		if err != nil {
			t.Fatal(err)
		}
		p.open(w)
	}
	v.Set(0, one.of("emerald", 10))
	one.Sync()
	two.Sync()
	one.click(0, 0, in.QuickMove)
	two.click(0, 0, in.QuickMove) // it still sees the emeralds
	two.check("second player")
	if one.Inv.Get(8).Count != 10 || !two.Inv.Get(8).Empty() || !v.Get(0).Empty() {
		t.Errorf("the players have %+v and %+v", one.Inv.Get(8), two.Inv.Get(8))
	}
	left := v.Retire()
	one.Sync()
	if one.Window().ID() != 0 || len(left) != 0 || count[*out.CloseScreen](one) != 1 {
		t.Error("the window of a broken chest stayed open")
	}
	two.Click(in.Click{Container: two.Window().ID(), State: two.state, Slot: 0})
	if two.Window().ID() != 0 {
		t.Error("a click in a broken chest was accepted")
	}
	if _, err := one.Chest(Station{}, inventory.New(b.Items, 10)); err == nil {
		t.Error("a chest with ten slots was opened")
	}
}

func TestWrongClaimsAreCorrected(t *testing.T) {
	p := newTest(t)
	v, w := p.chest(Station{})
	named := p.with(p.of("stone", 5), p.c.Types.CustomName, "Rock")
	odd := p.with(p.of("stone", 5), p.c.Types.Lore, item.Opaque{1, 2, 3})
	for i, s := range []item.Stack{named, odd, p.of("coal", 1)} {
		v.Set(i, s)
	}
	p.open(w)
	send := func(m in.Click) []out.Message {
		p.sent = nil
		m.Container, m.State = w.ID(), p.state
		p.Click(m)
		p.Sync()
		return p.sent
	}
	nowhere := in.Click{Slot: inventory.Outside}
	right := nowhere
	right.Changed = map[int16]in.Claim{0: p.claim(named), 2: p.claim(p.of("coal", 1))}
	if got := send(right); len(got) != 0 {
		t.Errorf("right claims were answered with %d messages", len(got))
	}
	unsure := nowhere
	unsure.Changed = map[int16]in.Claim{1: p.claim(odd)}
	if got := send(unsure); len(got) != 1 || got[0].(*out.Slot).Slot != 1 || !item.Equal(got[0].(*out.Slot).Item, odd) {
		t.Errorf("a slot that cannot be checked was answered with %+v", got)
	}
	wrong := nowhere
	wrong.Changed = map[int16]in.Claim{0: p.claim(p.of("stone", 5)), 2: p.claim(p.of("coal", 64)), 3: p.claim(p.of("emerald", 64)), 400: {}, -3: {}}
	wrong.Carried = p.claim(p.of("emerald", 1))
	if got := send(wrong); len(got) != 4 {
		t.Errorf("three wrong slots and a wrong cursor were answered with %d messages", len(got))
	}
	p.sent = nil
	for range 1000 {
		p.Click(in.Click{Container: w.ID(), State: p.state - 1, Slot: inventory.Outside})
		p.Click(in.Click{Container: w.ID() + 1})
	}
	p.Sync()
	if count[*out.Contents](p) != 1 || len(p.sent) != 1 {
		t.Errorf("clicks with an old state were answered with %d messages, not with the whole window", len(p.sent))
	}
	p.sent = nil
	p.show(40, p.of("emerald", 3))
	p.Click(in.Click{Container: w.ID() + 1, State: p.state, Slot: 2})
	p.Sync()
	if v.Get(2).Empty() {
		t.Error("a click for another window did something")
	}
	p.check("another window")
	for range 2 {
		p.inv[inventory.Offhand] = p.of("emerald", 1)
		p.click(2, inventory.Offhand, in.Swap)
		if p.inv[inventory.Offhand] != p.Inv.Get(inventory.Offhand) {
			t.Error("the client shows the wrong thing in the other hand")
		}
	}
	p.spectator = true
	p.Click(in.Click{Container: w.ID(), State: p.state, Slot: 2})
	p.Sync()
	if v.Get(2).Empty() || count[*out.Contents](p) < 2 {
		t.Error("a spectator moved an item")
	}
}

func TestSyncIsQuiet(t *testing.T) {
	p := newTest(t)
	v, w := p.chest(Station{})
	v.Set(5, p.of("coal", 5))
	p.open(w)
	p.sent = nil
	if n := testing.AllocsPerRun(100, p.Sync); n != 0 || len(p.sent) != 0 {
		t.Errorf("an idle window costs %v allocations and %d messages", n, len(p.sent))
	}
	v.Set(5, p.of("coal", 6))
	if p.Rest(); len(p.sent) != 0 {
		t.Errorf("%d messages while changes may wait", len(p.sent))
	}
	if p.Sync(); len(p.sent) != 1 {
		t.Errorf("%d messages after that", len(p.sent))
	}
	for i := range 300 {
		p.leave()
		_, w = p.chest(Station{})
		p.open(w)
		if id := w.ID(); id < 1 || id > maxWindowID {
			t.Fatalf("window %d has the number %d", i, id)
		}
	}
}

func TestClientHadClosedTheWindow(t *testing.T) {
	p, j := newJudged(t)
	open := func(w *Window) {
		p.leave()
		p.Inv.Clear()
		p.Inv.Set(5, p.of("coal", 2))
		p.Sync()
		p.open(w)
		p.sent = nil
	}
	// told is how many slots the client heard of beyond the end of the window.
	told := func(what string, want int) {
		t.Helper()
		n := 0
		for _, m := range p.sent {
			if m, ok := m.(*out.Slot); ok && m.Container == 0 {
				n++
			}
		}
		if n != want || count[*out.Contents](p) > 0 {
			t.Errorf("%s: %d slots and %d whole windows were sent, want %d slots", what, n, count[*out.Contents](p), want)
		}
	}
	chest := func() *Window { _, w := p.chest(Station{}); return w }
	give := func() { p.Inv.Set(20, p.of("stick", 3)); p.Sync() }

	open(chest())
	p.leaveDuring(give)
	told("an item from a plugin", 1)
	open(chest())
	p.leaveDuring(func() { give(); p.Close(ByPlugin); p.Sync() })
	told("a window that both closed", 1)
	open(chest())
	p.leaveDuring(func() { p.SetCursor(p.of("stick", 1)); p.Sync() })
	told("an item on the cursor", 1)
	open(chest())
	give()
	p.click(inventory.Outside, 0, in.Pickup) // tells that the item has arrived
	p.leave()
	told("an item that has arrived", 0)
	open(chest())
	p.leave()
	told("nothing", 0)

	open(chest())
	j.clicking = func(*Window, inventory.Click, inventory.Action) bool { return false }
	at := p.Window().places[5]
	p.show(at, item.Stack{})
	m := in.Click{Container: p.Window().ID(), State: p.state, Slot: int16(at), Changed: map[int16]in.Claim{int16(at): {}}, Carried: p.claim(p.of("coal", 2))}
	p.leaveDuring(func() { p.Click(m); p.Sync() })
	told("a click that a plugin has forbidden", 1)

	open(chest())
	p.leave()
	p.Inv.Set(20, p.of("stick", 3))
	if !p.Open(chest(), text.Plain("x")) {
		t.Fatal("the window was refused")
	}
	p.closeClient()
	p.inv[20], p.sent = item.Stack{}, nil
	p.leave()
	told("an item that came with the window", 1)
}

func TestCreativeSlots(t *testing.T) {
	p := newTest(t)
	p.Screen.Creative(in.CreativeSlot{Slot: 36, Item: p.of("coal", 5)})
	p.expect("survival", 36, item.Stack{})
	p.creative = true
	p.Screen.Creative(in.CreativeSlot{Slot: 36, Item: p.of("coal", 5)})
	p.Screen.Creative(in.CreativeSlot{Slot: 37, Item: p.of("coal", 65)})
	p.Screen.Creative(in.CreativeSlot{Slot: 0, Item: p.of("coal", 5)})
	p.Screen.Creative(in.CreativeSlot{Slot: 46, Item: p.of("coal", 5)})
	p.Screen.Creative(in.CreativeSlot{Slot: 38, Item: item.Stack{Item: 0, Count: 5}})
	p.Screen.Creative(in.CreativeSlot{Slot: 39, Item: item.Stack{Item: 9999, Count: 5}})
	if all := p.Inv.All(); !item.Equal(all[0], p.of("coal", 5)) || !all[1].Empty() || !all[2].Empty() || !all[3].Empty() {
		t.Errorf("the hotbar has %+v", all[:4])
	}
	p.Screen.Creative(in.CreativeSlot{Slot: 36})
	p.expect("cleared", 36, item.Stack{})
	for range 200 {
		p.Screen.Creative(in.CreativeSlot{Slot: -1, Item: p.of("coal", 1)})
	}
	if len(p.dropped) != creativeDrops {
		t.Errorf("%d items were thrown at once", len(p.dropped))
	}
}

func TestHands(t *testing.T) {
	p := newTest(t)
	p.held = 2
	p.Inv.Set(2, p.of("torch", 5))
	p.Sync()
	p.sent = nil
	p.show(38, p.of("torch", 4))
	p.DropHeld(false)
	p.Sync()
	p.check("drop one")
	if len(p.sent) != 0 || len(p.dropped) != 1 || p.dropped[0].Count != 1 {
		t.Errorf("dropped %+v with %d messages", p.dropped, len(p.sent))
	}
	p.SwapHands()
	p.Sync()
	p.check("swap")
	p.expect("other hand", ownOff, p.of("torch", 4))
	p.SwapHands()
	p.show(38, item.Stack{})
	p.DropHeld(true)
	p.DropHeld(true)
	p.Sync()
	p.check("drop all")
	if len(p.dropped) != 2 || p.dropped[1].Count != 4 {
		t.Errorf("dropped %+v", p.dropped)
	}
}

// judge is a listener whose answers a test chooses.
type judge struct {
	chooser
	opening  func(*Window) bool
	clicking func(*Window, inventory.Click, inventory.Action) bool
	dragging func(*Window, *inventory.Spread) bool
	prepare  func(*Window, *item.Stack, *int32)
	limits   func(*Repair)
	closed   func(*Window, Reason)
	turning  func(old int32, page *int32) bool
	removing func() bool
}

func (j *judge) Opening(w *Window, title *text.Text) bool {
	*title = text.Plain("changed")
	return j.opening == nil || j.opening(w)
}

func (j *judge) Clicking(w *Window, c inventory.Click, a inventory.Action) bool {
	return j.clicking == nil || j.clicking(w, c, a)
}

func (j *judge) Dragging(w *Window, d *inventory.Spread) bool {
	return j.dragging == nil || j.dragging(w, d)
}

func (j *judge) Preparing(w *Window, x *Repair) {
	if j.prepare != nil {
		j.prepare(w, &x.Made, &x.Cost)
	}
	if j.limits != nil {
		j.limits(x)
	}
}

func (j *judge) Closed(w *Window, why Reason) {
	if j.closed != nil {
		j.closed(w, why)
	}
}

func newJudged(t *testing.T) (*tester, *judge) {
	j := &judge{}
	return newTester(t, newBook(t, testData()), j), j
}

// While a window opens, the cursor is still that of the player's own window.
func TestCursorSetByAnOpeningWindowIsKept(t *testing.T) {
	for _, why := range []Reason{Disconnected, Died, ByPlugin} {
		p, j := newJudged(t)
		_, w := p.chest(Station{})
		j.opening = func(*Window) bool { p.SetCursor(p.of("stone", 7)); return true }
		p.open(w)
		if p.Close(why); !item.Equal(p.Inv.Get(0), p.of("stone", 7)) || !p.Window().Carried.Empty() {
			t.Errorf("after reason %v the player has %+v and %+v on the cursor", why, p.Inv.Get(0), p.Window().Carried)
		}
	}
}

// TestClosedForAnyReason: a plugin may name the end of the connection while it closes a window of somebody who stays.
func TestClosedForAnyReason(t *testing.T) {
	p := newTest(t)
	_, w := p.chest(Station{})
	p.open(w)
	p.Close(Disconnected)
	if rest := p.Inv.Give(p.of("stone", 7), p.Held()); !rest.Empty() {
		t.Errorf("who stays cannot take %+v", rest)
	}
	_, w = p.chest(Station{})
	if p.open(w); p.Window() != w {
		t.Error("who stays cannot open a window")
	}
	p.Leave()
	if rest := p.Inv.Give(p.of("stone", 7), p.Held()); !item.Equal(rest, p.of("stone", 7)) {
		t.Errorf("who has left takes some of it, and %+v is left", rest)
	}
}

func TestListenerForbids(t *testing.T) {
	p, j := newJudged(t)
	v, w := p.chest(Station{})
	v.Set(0, p.of("coal", 9))
	p.open(w)
	if m, ok := p.sent[len(p.sent)-2].(*out.OpenScreen); !ok || m.Title.Value != "changed" || p.c.Name("minecraft:menu", m.Menu) != "minecraft:generic_9x3" {
		t.Errorf("opened with %+v", p.sent)
	}
	var seen []inventory.Action
	j.clicking = func(_ *Window, _ inventory.Click, a inventory.Action) bool { seen = append(seen, a); return false }
	j.dragging = func(_ *Window, d *inventory.Spread) bool {
		if len(d.Slots) != 2 || d.Slots[1] != 5 || !item.Equal(d.Items[1], p.of("stick", 5)) || !item.Equal(d.Left, p.of("stick", 1)) {
			t.Errorf("the drag does %+v", d)
		}
		return false
	}
	p.click(0, 0, in.Pickup)
	p.click(0, 0, in.QuickMove)
	p.SetCursor(p.of("stick", 11))
	p.Sync()
	for _, c := range []struct{ slot, button int }{{inventory.Outside, 0}, {4, 1}, {5, 1}, {inventory.Outside, 2}} {
		p.click(c.slot, c.button, in.QuickCraft)
	}
	for _, c := range []struct{ slot, button int }{{inventory.Outside, 4}, {4, 5}, {inventory.Outside, 6}} {
		p.click(c.slot, c.button, in.QuickCraft)
	}
	for _, slot := range []int{len(w.Slots), math.MaxInt16, -2, math.MinInt16} {
		p.click(slot, 0, in.Pickup)
	}
	if want := []inventory.Action{inventory.PickupEverything, inventory.MoveToOther, inventory.PlaceOne}; len(seen) != 3 || seen[0] != want[0] || seen[1] != want[1] || seen[2] != want[2] {
		t.Errorf("heard of %v", seen)
	}
	p.expect("forbidden", 0, p.of("coal", 9))
	if !v.Get(4).Empty() || p.Window().Carried.Count != 11 {
		t.Error("a forbidden drag moved something")
	}
	j.dragging = func(_ *Window, d *inventory.Spread) bool { d.Left = p.of("coal", 2); return true }
	for _, c := range []struct{ slot, button int }{{inventory.Outside, 0}, {4, 1}, {5, 1}, {inventory.Outside, 2}} {
		p.click(c.slot, c.button, in.QuickCraft)
	}
	if v.Get(4) != p.of("stick", 5) || p.Window().Carried != p.of("coal", 2) {
		t.Errorf("the drag left %+v, not what the listener wants", p.Window().Carried)
	}
	v.Clear()
	p.SetCursor(p.of("stick", 11))
	j.opening = func(*Window) bool { return false }
	table := p.CraftingTable(Station{})
	told := count[*out.CloseScreen](p)
	if p.Open(table, text.Plain("x")) || p.Window().ID() != 0 || count[*out.CloseScreen](p) != told+1 {
		t.Error("a refused window is open, or the client still shows the one before")
	}
	if p.Inv.Get(0).Count != 11 {
		t.Errorf("the cursor was lost: %+v", p.Inv.All()[:3])
	}
}

func TestListenerChangesWindows(t *testing.T) {
	p, j := newJudged(t)
	v, w := p.chest(Station{})
	v.Set(0, p.of("coal", 9))
	p.open(w)
	var reasons []Reason
	j.closed = func(_ *Window, why Reason) {
		reasons = append(reasons, why)
		p.Close(ByPlugin)
		_, other := p.chest(Station{})
		if p.Open(other, text.Plain("x")) {
			t.Error("a window was opened while another one closed")
		}
	}
	closed := 0
	other, second := p.chest(Station{Closed: func() { closed++ }})
	j.clicking = func(*Window, inventory.Click, inventory.Action) bool {
		p.Open(second, text.Plain("x"))
		return true
	}
	p.click(0, 0, in.Pickup)
	if p.Window() != second || v.Get(0).Count != 9 || !p.Window().Carried.Empty() {
		t.Error("a click went to a window that was closed")
	}
	if count[*out.CloseScreen](p) != 0 {
		t.Error("the client closes its screen before the next window, which moves the pointer")
	}
	other.Set(0, p.of("coal", 1))
	p.Sync()
	p.check("second window")
	p.Close(ByPlugin)
	p.Sync()
	p.check("closed")
	if len(reasons) != 2 || reasons[0] != Replaced || reasons[1] != ByPlugin || closed != 1 {
		t.Errorf("closed for %v, the station heard it %d times", reasons, closed)
	}
}

func TestClickIsNotForTheNextWindow(t *testing.T) {
	p, j := newJudged(t)
	v, w := p.chest(Station{})
	v.Set(0, p.of("coal", 9))
	p.open(w)
	j.clicking = func(*Window, inventory.Click, inventory.Action) bool {
		p.Open(w, text.Plain("again"))
		return true
	}
	p.click(0, 0, in.QuickMove)
	if v.Get(0).Count != 9 || p.Window() != w {
		t.Errorf("a click reached the window after it was opened again: %+v", v.Get(0))
	}
}

// Dropping an item can fire an event in the middle of a click, and a plugin may close the window there.
func TestCloseDuringCraft(t *testing.T) {
	p := newTest(t)
	for i := range inventory.MainSize {
		p.Inv.Set(i, p.of("map", 64))
	}
	p.open(p.CraftingTable(Station{}))
	p.put(1, p.of("milk_bucket", 1))
	p.put(2, p.of("oak_planks", 7))
	p.Window().Slots[1].Inv.Set(0, p.with(p.of("milk_bucket", 2), p.c.Types.MaxStackSize, int32(16)))
	p.Sync()
	p.onDrop = func() { p.Close(ByPlugin) }
	p.Click(in.Click{Container: p.Window().ID(), State: p.state})
	total := map[string]int{}
	for _, s := range p.dropped {
		total[string(p.c.Name("minecraft:item", s.Item))] += int(s.Count)
	}
	if total["minecraft:bucket"] != 1 || total["minecraft:milk_bucket"] != 1 || total["minecraft:oak_planks"] != 6 || total["minecraft:cake"] != 1 {
		t.Errorf("dropped %v", total)
	}
	p.Sync()
	p.check("after the craft")
}

func TestPackMenus(t *testing.T) {
	eachVersion(t, func(p *tester, d *registry.Data) {
		t, book := p.t, p.book
		furnace, brewing := NewFurnace(book, 0), NewBrewing(book)
		v := func(n int) *inventory.Inventory { return inventory.New(p.c, n) }
		chest, err := p.Chest(Station{}, v(27), v(27))
		if err != nil {
			t.Fatal(err)
		}
		windows := []*Window{
			chest, p.Dispenser(Station{}, v(9)), p.Hopper(Station{}, v(5)), p.ShulkerBox(Station{}, v(27)), p.CraftingTable(Station{}),
			p.Furnace(Station{}, furnace), p.Furnace(Station{}, NewFurnace(book, 1)), p.Furnace(Station{}, NewFurnace(book, 2)),
			p.BrewingStand(Station{}, brewing), p.Anvil(Station{}), p.Grindstone(Station{}), p.SmithingTable(Station{}), p.Stonecutter(Station{}),
			p.Loom(Station{}), p.Beacon(Station{}, &Beacon{Primary: -1, Secondary: -1}), p.Merchant(Station{}, &Trader{}),
			p.EnchantingTable(Station{}, func() int32 { return 15 }),
			p.CartographyTable(Station{}, nil), p.Lectern(Station{}, NewLectern(p.c), always), p.Crafter(Station{}, NewCrafter(book)),
		}
		if d.ID("minecraft:menu", "minecraft:jukebox") >= 0 {
			windows = append(windows, p.Playlist(Station{}, v(27), func() int { return -1 }))
		}
		var menus struct {
			Slots   []int
			Numbers []int `json:"data_slots"`
		}
		var rows struct{ Menu, Player, Index []int }
		itemtest.Table(t, d, "menu", &menus)
		itemtest.Table(t, d, "menu_slot", &rows)
		for _, w := range windows {
			id := p.c.ID("minecraft:menu", w.Kind)
			if id < 0 {
				t.Errorf("no menu %q", w.Kind)
				continue
			}
			var now properties
			if w.props != nil {
				w.props(&now)
			}
			if len(w.Slots) != menus.Slots[id] || now.n != menus.Numbers[id] {
				t.Errorf("%s has %d slots and %d numbers, want %d and %d", w.Kind, len(w.Slots), now.n, menus.Slots[id], menus.Numbers[id])
				continue
			}
			at := 0
			for row, menu := range rows.Menu {
				if menu != int(id) {
					continue
				}
				if s := &w.Slots[at]; (s.Inv == p.Inv) != (rows.Player[row] == 1) || s.Inv == p.Inv && s.Index != rows.Index[row] {
					t.Errorf("%s: slot %d shows place %d of the wrong inventory", w.Kind, at, s.Index)
				}
				at++
			}
		}
	})
}

func (j *judge) Making(*Window, *item.Stack, bool) {}

func (j *judge) Turning(_ *Window, old int32, page *int32) bool {
	return j.turning == nil || j.turning(old, page)
}

func (j *judge) Removing(*Window) bool { return j.removing == nil || j.removing() }

func (j *judge) Offering(*Window, item.Stack, int32, []Offer) bool { return true }

func (j *judge) Enchanting(*Window, item.Stack, int32, *int32, *[]enchant.Level) bool { return true }

func TestClear(t *testing.T) {
	p := newTest(t)
	coal := p.of("coal", 1).Item
	is := func(x item.Stack) bool { return x.Item == coal }
	fill := func() {
		p.Inv.Set(0, p.of("coal", 3))
		p.Inv.Set(1, p.of("stick", 5))
		p.own.crafts.in.Set(2, p.of("coal", 4))
		p.SetCursor(p.of("coal", 5))
	}
	fill()
	for _, x := range []struct{ most, cleared, left int }{{0, 12, 12}, {8, 8, 4}, {-1, 4, 0}, {-1, 0, 0}} {
		if n := p.Clear(is, x.most); n != x.cleared {
			t.Errorf("%d of at most %d were cleared, want %d", n, x.most, x.cleared)
		}
		if n := p.Clear(is, 0); n != x.left {
			t.Errorf("%d are left, want %d", n, x.left)
		}
	}
	if p.Inv.Get(1).Count != 5 || !p.Window().Carried.Empty() {
		t.Errorf("left %+v and %+v", p.Inv.Get(1), p.Window().Carried)
	}
}

// Every record, book and map of a version works in its block.
func TestPackMachines(t *testing.T) {
	eachVersion(t, func(p *tester, d *registry.Data) {
		t, songs := p.t, 0
		for i := range d.Items {
			x := item.Stack{Item: registry.ID(i), Count: 1}
			if !p.c.Has(x, p.c.Types.JukeboxPlayable) {
				continue
			}
			songs++
			j := NewJukebox(p.c)
			j.Slots.Set(0, x)
			if begins, _ := j.Tick(); begins < 0 || j.Signal() < 1 || j.Signal() > 15 || j.length < 100 {
				t.Errorf("%s plays song %d for %d ticks, signal %d", d.Items[i].Key, begins, j.length, j.Signal())
			}
		}
		if songs < 20 {
			t.Errorf("%d records", songs)
		}
		p.open(p.CartographyTable(Station{}, &atlas{{}}))
		p.put(0, p.chart(0))
		p.put(1, p.of("paper", 1))
		p.Sync()
		p.click(2, 0, in.Pickup)
		if !item.Equal(p.Window().Carried, p.chart(1)) {
			t.Errorf("the table made %+v", p.Window().Carried)
		}
		p.leave()
		for kind, w := range map[string]*Window{"crafter": p.Crafter(Station{}, NewCrafter(p.book)), "lectern": p.Lectern(Station{}, NewLectern(p.c), nil)} {
			if p.c.ID("minecraft:menu", w.Kind) == registry.None {
				t.Errorf("no menu for a %s", kind)
			}
		}
	})
}

// The client removes the item it drops at once, so it has to hear when the slot was not what it thought.
func TestDropsAreCorrected(t *testing.T) {
	p := newTest(t)
	drop := func() {
		p.inv[0] = p.inv[0].WithCount(p.inv[0].Count - 1)
		p.DropHeld(false)
	}
	p.Inv.Set(0, p.of("stone", 5))
	p.Sync()
	p.Inv.Set(0, p.of("stone", 6))
	drop()
	p.Sync()
	p.check("a drop from a stack that has just grown")

	l := NewLectern(p.c)
	l.Slots.Set(0, p.book3())
	p.open(p.Lectern(Station{}, l, always))
	drop()
	p.Inv.Set(0, p.of("stone", 5))
	p.leave()
	p.Sync()
	p.check("a drop while a window without the player's items was open")
}
