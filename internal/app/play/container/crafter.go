package container

import (
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
)

const (
	crafterWidth = 3
	crafterSlots = crafterWidth * crafterWidth
	craftTicks   = 6 // for which the block shows that it has worked
)

// Crafter is the state of one crafter.
type Crafter struct {
	Slots *inventory.Inventory

	book    *recipe.Book
	shut    [crafterSlots]bool // slots that players have turned off
	powered bool
	left    int32 // ticks
	reach   []inventory.Slot
	recipe  key.Key // of the last craft
	of      []item.Stack
}

func NewCrafter(b *recipe.Book) *Crafter {
	c := &Crafter{Slots: inventory.New(b.Items, crafterSlots), book: b}
	c.reach = inventory.Slots(nil, c.Slots)
	for i := range c.reach {
		c.reach[i].Accept = func(x item.Stack) bool { return c.next(x) == i }
	}
	return c
}

// Off reports whether a slot takes nothing. Whatever puts an item there all the same turns it on.
func (c *Crafter) Off(i int) bool {
	c.shut[i] = c.shut[i] && c.Slots.Get(i).Empty()
	return c.shut[i]
}

// next returns the slot that gets one more item from a hopper, or -1: the first empty one, else the smallest stack.
func (c *Crafter) next(x item.Stack) int {
	best := -1
	for i := range crafterSlots {
		switch have := c.Slots.Get(i); {
		case c.Off(i):
		case have.Empty():
			return i
		case item.Same(have, x) && have.Count < c.Slots.Size(x) && (best < 0 || have.Count < c.Slots.Get(best).Count):
			best = i
		}
	}
	return best
}

// Craft uses up one item of every slot and returns what comes out, the result first, or nothing without a recipe. ask may
// change the result, or refuse, and then ok is false.
func (c *Crafter) Craft(ask func(recipe key.Key, made *item.Stack) bool) (list []item.Stack, ok bool) {
	of := c.Slots.All()
	grid := recipe.NewGrid(crafterWidth, of)
	made, fits := c.book.Craft(&grid)
	if !fits || made.Item.Empty() {
		return nil, true
	}
	rev := c.Slots.Rev()
	if !ask(made.Recipe.Name, &made.Item) || c.Slots.Rev() != rev {
		return nil, false
	}
	if made.Item.Empty() {
		return nil, true
	}
	left := c.book.Leftovers(made.Recipe, &grid)
	taken, whole := []item.Stack(nil), true
	out := []item.Stack{made.Item}
	for i, want := range grid.Cells[:grid.Width*grid.Height] {
		if want.Empty() {
			continue
		}
		got := c.Slots.Take(grid.Origin(i), 1)
		whole = whole && item.Same(got, want)
		if !got.Empty() {
			taken = append(taken, got)
		}
		if !left[i].Empty() {
			out = append(out, left[i])
		}
	}
	c.left, c.recipe, c.of = craftTicks, made.Recipe.Name, of
	if !whole { // a listener changed the slots while they were emptied
		return taken, true
	}
	if c.book.Finish != nil {
		out[0] = c.book.Finish(made.Item)
	}
	return out, true
}

// Tick reports whether there was anything to do.
func (c *Crafter) Tick() bool {
	for i := range crafterSlots {
		c.Off(i) // so that an item turns its slot on before somebody takes it out again
	}
	busy := c.left > 0
	c.left = max(c.left-1, 0)
	return busy
}

func (c *Crafter) Crafting() bool { return c.left > 0 }

// Crafted returns the recipe of the last craft, and all stacks as they were before it.
func (c *Crafter) Crafted() (recipe key.Key, of []item.Stack) { return c.recipe, c.of }

// Power tells the crafter whether it has a redstone signal, which its window shows.
func (c *Crafter) Power(on bool) { c.powered = on }

// Signal is what a comparator reads: how many slots are filled or turned off.
func (c *Crafter) Signal() (n int) {
	for i := range crafterSlots {
		if c.Off(i) || !c.Slots.Get(i).Empty() {
			n++
		}
	}
	return n
}

// Reach returns the slots hoppers use, the same through every face.
func (c *Crafter) Reach(geom.Face) []inventory.Slot { return c.reach }

// Read takes over the saved state.
func (c *Crafter) Read(saved *nbt.Compound) {
	items, _ := saved.List("Items")
	c.Slots.Read(items)
	c.shut = [crafterSlots]bool{}
	v, _ := saved.Get("disabled_slots")
	off, _ := v.([]int32)
	for _, i := range off {
		if i >= 0 && i < crafterSlots {
			c.shut[i] = true
		}
	}
	c.powered = counter(saved, "triggered", 0) > 0
	c.left = min(counter(saved, "crafting_ticks_remaining", 0), craftTicks)
}

// Write adds the saved state to into.
func (c *Crafter) Write(into *nbt.Compound) {
	off := []int32{}
	for i := range crafterSlots {
		if c.Off(i) {
			off = append(off, int32(i))
		}
	}
	into.Put("Items", c.Slots.Write()).Put("disabled_slots", off)
	into.Put("triggered", int32(flag(c.powered))).Put("crafting_ticks_remaining", c.left)
}

// shown is an output that nobody can take.
type shown struct{ *computed }

func (shown) Take() item.Stack { return item.Stack{} }

// Crafter returns the window of a crafter.
func (s *Screen) Crafter(st Station, c *Crafter) *Window {
	w := newWindow(s, "crafter_3x3", st)
	for i := range crafterSlots {
		w.add(inventory.Slot{Inv: c.Slots, Index: i, Accept: func(item.Stack) bool { return !c.Off(i) }})
	}
	w.addPlayer()
	w.add(inventory.Slot{Locked: always, Output: shown{&computed{in: c.Slots, work: func() item.Stack {
		grid := recipe.NewGrid(crafterWidth, c.Slots.All())
		made, _ := c.book.Craft(&grid)
		return made.Item
	}}}})
	w.Route = func(at int, _ item.Stack) []inventory.Range {
		if at < crafterSlots {
			return w.toPlayer(true)
		}
		return w.to(inventory.Range{Last: crafterSlots})
	}
	w.props = func(p *properties) {
		for i := range crafterSlots {
			p.add(flag(c.Off(i)))
		}
		p.add(flag(c.powered))
	}
	w.toggle = func(i int, on bool) {
		if c.Slots.Get(i).Empty() && c.Off(i) == on {
			c.shut[i] = !on
			c.Slots.Set(i, item.Stack{}) // so that whoever watches the slots hears of it
		}
	}
	w.tune = func(what int, v int32) bool {
		if what >= crafterSlots {
			return false
		}
		w.toggle(what, v == 0)
		return true
	}
	return w
}
