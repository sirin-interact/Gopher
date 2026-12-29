package container

import (
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
)

// Slots of the window every player has.
const (
	ownResult = 0
	ownArmor  = 5
	ownMain   = 9
	ownOff    = 45
)

// computed is an output that is worked out again whenever an input has changed.
type computed struct {
	in    *inventory.Inventory
	work  func() item.Stack
	use   func() // uses up what the last work was based on
	rev   uint64
	valid bool
	made  item.Stack
	told  func(made *item.Stack) // may change what is offered; may be nil
	// finish completes what somebody takes; may be nil
	finish func(item.Stack) item.Stack
	count  func(item.Stack) // of what counts as crafted; may be nil
}

func (c *computed) Offer() item.Stack {
	if rev := c.in.Rev(); !c.valid || c.rev != rev {
		c.made, c.rev, c.valid = c.work(), rev, true
		if c.told != nil {
			c.told(&c.made)
		}
	}
	return c.made
}

func (c *computed) Take() item.Stack {
	made := c.Offer()
	if !made.Empty() {
		c.valid = false
		c.use()
		if c.finish != nil {
			made = c.finish(made)
		}
		if c.count != nil {
			c.count(made)
		}
	}
	return made
}

type crafting struct {
	computed
	screen *Screen
	width  int
	grid   recipe.Grid
	entry  *recipe.Entry
}

func (c *crafting) craft() item.Stack {
	var cells [9]item.Stack
	n := c.in.Len()
	for i := range n {
		cells[i] = c.in.Get(i)
	}
	c.grid = recipe.NewGrid(c.width, cells[:n])
	made, _ := c.screen.book.CraftIf(&c.grid, c.screen.hooks.May)
	c.entry = made.Recipe
	return made.Item
}

func blank(v *inventory.Inventory) bool {
	for i := range v.Len() {
		if !v.Get(i).Empty() {
			return false
		}
	}
	return true
}

func (c *crafting) consume() {
	if c.entry == nil { // only a listener has made something of it
		for i := range c.in.Len() {
			c.in.Take(i, 1)
		}
		return
	}
	grid, name := c.grid, c.entry.Name
	left := c.screen.book.Leftovers(c.entry, &grid)
	cells := grid.Width * grid.Height
	used := make([]item.Stack, cells)
	for i := range cells {
		used[i] = c.in.Take(grid.Origin(i), 1)
	}
	// Giving can drop an item, and a listener may close the window then. By now everything is paid for.
	for i := range cells {
		c.screen.Give(c.in.Put(grid.Origin(i), left[i]))
	}
	c.screen.crafted(name, used)
}

// Recipe returns what the crafting grid of the window makes now.
func (w *Window) Recipe() (recipe.Crafted, bool) {
	if w.crafts == nil || w.crafts.Offer().Empty() || w.crafts.entry == nil {
		return recipe.Crafted{}, false
	}
	return recipe.Crafted{Recipe: w.crafts.entry, Item: w.crafts.made}, true
}

func (s *Screen) craftingWindow(kind string, st Station, width int) *Window {
	w := newWindow(s, kind, st)
	c := &crafting{screen: s, width: width}
	c.work, c.use, c.count = c.craft, c.consume, s.countMade
	c.finish = func(x item.Stack) item.Stack {
		if s.book.Finish != nil {
			x = s.book.Finish(x)
		}
		if s.listener != nil {
			s.listener.Crafted(w, x)
		}
		return x
	}
	c.told = func(made *item.Stack) {
		if s.listener != nil && !blank(c.in) {
			s.listener.Making(w, made, c.entry != nil && c.entry.Name == "minecraft:repair_item")
		}
	}
	w.crafts = c
	w.add(inventory.Slot{Output: c})
	c.in = w.addLoose(make([]inventory.Slot, width*width)...)
	return w
}

// CraftingTable returns the window of a crafting table.
func (s *Screen) CraftingTable(st Station) *Window {
	w := s.craftingWindow("crafting", st, 3)
	w.addPlayer()
	grid := inventory.Range{First: 1, Last: 10}
	w.Route = func(at int, _ item.Stack) []inventory.Range {
		if at < grid.Last {
			return w.toPlayer(at == 0)
		}
		return w.to(grid, w.otherRow(at))
	}
	return w
}

var armor = [...]struct {
	place int
	name  string
}{{inventory.Head, "head"}, {inventory.Chest, "chest"}, {inventory.Legs, "legs"}, {inventory.Feet, "feet"}}

func (s *Screen) ownWindow() *Window {
	w := s.craftingWindow("", Station{}, 2)
	items := s.book.Items
	for _, a := range armor {
		w.add(inventory.Slot{
			Inv: s.Inv, Index: a.place, Max: 1,
			Accept: func(x item.Stack) bool { return items.EquipmentSlot(x) == a.name },
			Locked: func() bool {
				return !s.player.Creative() && s.book.Enchantments.Affects(s.Inv.Get(a.place), "minecraft:prevent_armor_change")
			},
		})
	}
	w.addPlayer()
	w.add(inventory.Slot{Inv: s.Inv, Index: inventory.Offhand})
	w.Route = func(at int, x item.Stack) []inventory.Range {
		if at < ownMain {
			return w.toPlayer(at == ownResult)
		}
		slot := items.EquipmentSlot(x)
		for i, a := range armor {
			if slot == a.name && w.Slots[ownArmor+i].Get().Empty() {
				return w.to(slotAt(ownArmor + i))
			}
		}
		switch {
		case slot == "offhand" && w.Slots[ownOff].Get().Empty():
			return w.to(slotAt(ownOff))
		case at == ownOff:
			return w.toPlayer(false)
		}
		return w.to(w.otherRow(at))
	}
	return w
}
