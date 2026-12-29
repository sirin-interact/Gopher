package container

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestCrafterFinishesWhatItMakes(t *testing.T) {
	p := newTest(t)
	p.book.Finish = func(s item.Stack) item.Stack { return s.WithCount(7) }
	c := NewCrafter(p.book)
	for _, i := range []int{0, 3} {
		c.Slots.Set(i, p.of("oak_planks", 1))
	}
	if out := craft(c); len(out) != 1 || !item.Equal(out[0], p.of("stick", 7)) {
		t.Errorf("the crafter makes %+v", out)
	}
}

func TestCrafter(t *testing.T) {
	p := newTest(t)
	c := NewCrafter(p.book)
	p.open(p.Crafter(Station{}, c))
	plank := []inventory.Slot{{Inv: inventory.New(p.c, 1)}}
	feed := func(n int) {
		for range n {
			plank[0].Inv.Set(0, p.of("oak_planks", 1))
			inventory.MoveOne(plank, c.Reach(geom.North), nil)
		}
	}
	for i := range int32(crafterSlots) {
		if i != 1 && i != 4 {
			p.toggle(i, false)
		}
	}
	p.Sync()
	p.check("toggles")
	feed(5)
	p.Sync()
	p.expect("the first slot", 1, p.of("oak_planks", 3))
	p.expect("the second slot", 4, p.of("oak_planks", 2))
	p.expect("the preview", 45, p.of("stick", 4))
	if c.Signal() != 9 || p.props[0] != 1 || p.props[1] != 0 {
		t.Errorf("signal %d, numbers %v", c.Signal(), p.props)
	}
	for _, mode := range []in.ClickMode{in.Pickup, in.QuickMove, in.Swap, in.Throw} {
		if p.click(45, 0, mode); !p.Window().Carried.Empty() || c.Slots.Get(1).Count != 3 || len(p.dropped) > 0 {
			t.Errorf("mode %d takes the preview", mode)
		}
	}
	p.toggle(1, false)
	p.Sync()
	if p.check("a full slot"); c.Off(1) {
		t.Error("a slot with items was turned off")
	}
	c.Slots.Set(0, p.of("coal", 1)) // as a plugin does
	p.Sync()
	if p.check("a plugin fills a slot that is off"); c.Off(0) {
		t.Error("a slot with an item is off")
	}
	c.Slots.Set(0, item.Stack{})
	p.toggle(0, false)
	saved := nbt.NewCompound()
	c.Power(true)
	c.Write(saved)
	again := NewCrafter(p.book)
	again.Read(saved)
	if again.shut != c.shut || !again.powered || !item.Equal(again.Slots.Get(1), c.Slots.Get(1)) {
		t.Errorf("%s was read as %+v", nbt.Format(saved), again)
	}
	for n := range 3 {
		out := craft(c)
		if n < 2 && (len(out) != 1 || out[0] != p.of("stick", 4) || !c.Crafting()) || n == 2 && len(out) != 0 {
			t.Errorf("craft %d gives %+v", n, out)
		}
	}
	c.shut = [crafterSlots]bool{}
	c.Slots.Clear()
	c.Slots.Set(0, p.of("milk_bucket", 1))
	c.Slots.Set(1, p.of("oak_planks", 1))
	if out := craft(c); len(out) != 2 || out[0] != p.of("cake", 1) || out[1] != p.of("bucket", 1) || c.Signal() != 0 {
		t.Errorf("a cake comes with %+v, signal %d", out, c.Signal())
	}
	c.Slots.Set(0, p.with(p.of("milk_bucket", 3), p.c.Types.MaxStackSize, int32(16)))
	c.Slots.Set(1, p.of("oak_planks", 3))
	if out := craft(c); len(out) != 2 || out[1] != p.of("bucket", 1) || c.Slots.Get(0).Count != 2 {
		t.Errorf("one of three buckets of milk leaves %+v", out)
	}
}

func TestCrafterWindow(t *testing.T) {
	const hotbar = crafterSlots + inventory.MainSize - inventory.HotbarSize
	p := newTest(t)
	c, changes := NewCrafter(p.book), 0
	p.open(p.Crafter(Station{}, c))
	c.Slots.Watch(func(int) { changes++ })
	p.toggle(0, false)
	p.toggle(1, false)
	p.toggle(1, true)
	c.Power(true)
	p.Sync()
	p.check("power")
	if changes != 3 || len(p.props) != 10 || p.props[0] != 1 || p.props[1] != 0 || p.props[9] != 1 {
		t.Errorf("after %d changes the client shows %v", changes, p.props)
	}
	coal := p.of("coal", 2)
	p.Inv.Set(0, coal)
	p.Sync()
	p.click(hotbar, 0, in.Pickup)
	if p.click(0, 0, in.Pickup); !item.Equal(p.Window().Carried, coal) || !c.Off(0) {
		t.Errorf("a slot that is off takes coal, the cursor has %+v", p.Window().Carried)
	}
	p.click(hotbar, 0, in.Pickup)
	p.click(hotbar, 0, in.QuickMove)
	p.expect("shift-click into the crafter", 1, coal)
	p.click(1, 0, in.QuickMove)
	p.expect("shift-click out of the crafter", 1, item.Stack{})
	p.leave()
	c.Slots.Set(0, coal) // as a plugin does
	c.Tick()
	if c.Slots.Take(0, 2); c.Off(0) {
		t.Error("a slot is off again after an item was in it")
	}
}

// Numbers that are still on their way to a client when it toggles a slot replace what it shows.
func TestLateToggleIsAnswered(t *testing.T) {
	b := newBook(t, testData())
	anna, ben, c := newTester(t, b, nil), newTester(t, b, nil), NewCrafter(b)
	for _, p := range []*tester{anna, ben} {
		p.open(p.Crafter(Station{}, c))
	}
	for _, on := range []bool{false, true} {
		ben.toggle(0, on)
		ben.Sync()
		anna.Sync()
	}
	anna.Toggle(in.ToggleSlot{Slot: 0, Container: anna.Window().ID()})
	for _, p := range []*tester{anna, ben} {
		p.Sync()
		p.check("a late toggle")
	}
	if !c.Off(0) {
		t.Error("the late toggle was lost")
	}
}

// Clients and saved chunks can name any slot.
func TestCrafterIgnoresSlotsItDoesNotHave(t *testing.T) {
	p := newTest(t)
	c := NewCrafter(p.book)
	p.open(p.Crafter(Station{}, c))
	c.Slots.Watch(func(i int) { t.Errorf("slot %d changed", i) })
	id := p.Window().ID()
	for _, slot := range []int32{-1, crafterSlots, 15, 16, 45, 46, 1 << 30, -1 << 31} {
		p.Toggle(in.ToggleSlot{Slot: slot, Container: id})
	}
	p.Toggle(in.ToggleSlot{Slot: 0, Container: id + 1})
	p.spectator = true
	p.toggle(1, false)
	p.Sync()
	p.check("toggles that do nothing")
	if c.Signal() != 0 {
		t.Errorf("%d slots are off", c.Signal())
	}
	again := NewCrafter(p.book)
	again.Read(compound("disabled_slots", []int32{-1, 2, crafterSlots, 1 << 30}, "crafting_ticks_remaining", int32(100)))
	if !again.Off(2) || again.Signal() != 1 || again.left != craftTicks {
		t.Errorf("%d slots are off after reading, %d ticks are left", again.Signal(), again.left)
	}
}

// craft lets a crafter work without anybody to ask.
func craft(c *Crafter) []item.Stack {
	made, _ := c.Craft(func(key.Key, *item.Stack) bool { return true })
	return made
}

func TestAskedCrafter(t *testing.T) {
	p := newTest(t)
	c := NewCrafter(p.book)
	c.Slots.Set(0, p.of("oak_planks", 2))
	c.Slots.Set(3, p.of("oak_planks", 2))
	left := func() int32 { return c.Slots.Get(0).Count + c.Slots.Get(3).Count }
	if made, ok := c.Craft(func(name key.Key, made *item.Stack) bool {
		return name != "minecraft:stick" || made.Item != p.of("stick", 1).Item
	}); ok || made != nil || left() != 4 {
		t.Errorf("a refused craft made %v and left %d", made, left())
	}
	if made, ok := c.Craft(func(key.Key, *item.Stack) bool { c.Slots.Set(0, p.of("oak_planks", 1)); return true }); ok || made != nil || left() != 3 {
		t.Errorf("a craft with other ingredients made %v and left %d", made, left())
	}
	if made, ok := c.Craft(func(_ key.Key, made *item.Stack) bool { *made = item.Stack{}; return true }); !ok || made != nil || left() != 3 {
		t.Errorf("a craft of nothing made %v and left %d", made, left())
	}
	if made, _ := c.Craft(func(_ key.Key, made *item.Stack) bool { *made = p.of("coal", 5); return true }); len(made) != 1 || !item.Equal(made[0], p.of("coal", 5)) || left() != 1 {
		t.Errorf("a changed craft made %v and left %d", made, left())
	}
}
