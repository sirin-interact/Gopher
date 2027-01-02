package container

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	bottles      = 3
	brewReagent  = 3
	brewFuel     = 4
	brewSlots    = 5
	brewTicks    = 400
	usualBrewing = 20 // bottles of one blaze powder
)

// Brewing is the state of one brewing stand.
type Brewing struct {
	Slots    *inventory.Inventory
	Listener Worker // may be nil
	Meter    Meter  // may be nil

	book         *recipe.Book
	fuel, full   int32 // uses left and of a fresh fuel
	left, needed int32 // ticks
	speed        float32
	reagent      registry.ID // that is being brewed
	idle         uint64      // revision of the slots with which nothing can happen
	checked      uint64      // revision for which can holds
	can          bool
	recipes      uint64              // revision of the book for which idle and can hold
	reach        [3][]inventory.Slot // up, down, sides
}

// Brewed is what happened in one tick of a brewing stand.
type Brewed struct {
	Active, Done bool
	Spill        item.Stack // an empty reagent bottle without a place
	Empty        item.Stack // what a fuel was in, without a place
}

func NewBrewing(r *recipe.Book) *Brewing {
	b := &Brewing{Slots: inventory.New(r.Items, brewSlots), book: r, needed: brewTicks, full: usualBrewing, speed: 1, reagent: registry.None}
	all, bottle := b.slots(), r.Items.Item("minecraft:glass_bottle")
	all[brewReagent].Locked = func() bool { return b.Slots.Get(brewReagent).Item != bottle }
	b.reach = [...][]inventory.Slot{all[brewReagent:brewFuel], all[:brewFuel], append(all[:bottles:bottles], all[brewFuel])}
	return b
}

func (b *Brewing) Tick() Brewed {
	if rev := b.book.Rev(); b.recipes != rev {
		b.recipes, b.idle, b.checked = rev, 0, 0
	}
	if b.left == 0 && b.idle == b.Slots.Rev() {
		return Brewed{}
	}
	out := Brewed{Active: true}
	if b.fuel <= 0 {
		if fuel, ok := b.fresh(b.Slots.Get(brewFuel)); ok {
			have, uses := b.Slots.Get(brewFuel), true
			if b.Listener != nil {
				fuel.Uses, uses, ok = b.Listener.Fueling(have, fuel.Uses)
			}
			if !ok || !item.Equal(b.Slots.Get(brewFuel), have) {
				return out
			}
			b.fuel, b.full, b.speed = fuel.Uses, fuel.Uses, fuel.Speed
			if uses {
				used := b.Slots.Take(brewFuel, 1)
				out.Empty = b.Slots.Put(brewFuel, remainder(b.book.Items, used))
			}
		}
	}
	reagent, can := b.Slots.Get(brewReagent), b.brewable()
	switch {
	case b.left > 0:
		b.left--
		if !can || reagent.Item != b.reagent {
			b.left = 0
		} else if b.left == 0 {
			out.Spill, out.Done = b.finish(reagent)
		}
	case can && b.fuel > 0:
		b.fuel--
		b.needed = brewTicks
		if b.speed > 0 {
			b.needed = int32(math.Ceil(float64(brewTicks / b.speed)))
		}
		b.left = b.needed
		if b.Listener != nil { // which may also change needed, of which left is a share
			ticks := max(b.Listener.Mixing(reagent, b.needed), 1)
			b.left, b.needed = ticks, max(b.needed, 1)
		}
		b.reagent = reagent.Item
	default:
		if b.fuel > 0 || !b.book.Heats(b.Slots.Get(brewFuel)) {
			b.idle = b.Slots.Rev()
		}
	}
	return out
}

// fresh tells what a new fuel is worth. It is false for what is none.
func (b *Brewing) fresh(s item.Stack) (registry.BrewingFuel, bool) {
	if b.Meter != nil {
		if uses, speed, ok := b.Meter(s); ok {
			return registry.BrewingFuel{Item: s.Item, Uses: uses, Speed: speed}, true
		}
	}
	return b.book.BrewingFuel(s)
}

func (b *Brewing) brewable() bool {
	if rev := b.Slots.Rev(); b.checked != rev {
		b.checked, b.can = rev, false
		for i := range bottles {
			if _, ok := b.book.Brew(b.Slots.Get(i), b.Slots.Get(brewReagent)); ok {
				b.can = true
			}
		}
	}
	return b.can
}

// lastLeaves is the first protocol, that of 26.3, in which the last dragon's breath of a stack leaves its bottle behind.
const lastLeaves = 777

func (b *Brewing) finish(reagent item.Stack) (spill item.Stack, done bool) {
	var made [bottles]item.Stack
	for i := range made {
		made[i] = b.Slots.Get(i)
		if x, ok := b.book.Brew(made[i], reagent); ok {
			made[i] = x
		}
	}
	if b.Listener != nil {
		list, before := made, b.Slots.All() // of its own, so that made stays off the heap without a listener
		if !b.Listener.Brewing(list[:], b.fuel) || !b.Slots.Holds(before) {
			return item.Stack{}, false
		}
		made = list
	}
	used := reagent.Split(1)
	if spill = remainder(b.book.Items, used); reagent.Empty() {
		if b.book.Items.Data.Version.Protocol >= lastLeaves {
			reagent = spill
		}
		spill = item.Stack{}
	}
	b.Slots.Replace(made[0], made[1], made[2], reagent) // at once, or a listener could take a bottle that is about to be brewed
	return spill, true
}

// Bottles tells which of the three places hold a bottle.
func (b *Brewing) Bottles() (has [bottles]bool) {
	for i := range has {
		has[i] = !b.Slots.Get(i).Empty()
	}
	return has
}

func (b *Brewing) slots() []inventory.Slot {
	all := inventory.Slots(b.book.Bottle, b.Slots)
	for i := range bottles {
		all[i].Max = 1
	}
	all[brewReagent].Accept, all[brewFuel].Accept = b.book.Reagent, b.book.Heats
	return all
}

// Reach returns the slots hoppers use through a face.
func (b *Brewing) Reach(face geom.Face) []inventory.Slot { return byFace(b.reach, face) }

// Read takes over the saved state.
func (b *Brewing) Read(c *nbt.Compound) {
	items, _ := c.List("Items")
	b.Slots.Read(items)
	b.reagent = registry.None
	if s := b.Slots.Get(brewReagent); !s.Empty() {
		b.reagent = s.Item
	}
	b.left, b.needed = counter(c, "BrewTime", 0), counter(c, "total_brew_time", brewTicks)
	b.fuel, b.full = counter(c, "Fuel", 0), counter(c, "total_fuel", usualBrewing)
	b.speed = savedSpeed(c)
}

// Write adds the saved state to c.
func (b *Brewing) Write(c *nbt.Compound) {
	c.Put("Items", b.Slots.Write())
	c.Put("BrewTime", savedNumber(b.book.Items)(b.left))
	if b.book.Items.Data.Version.Protocol < fuelHasSpeed {
		c.Put("Fuel", int8(b.fuel))
		return
	}
	c.Put("total_brew_time", b.needed).Put("Fuel", b.fuel).Put("total_fuel", b.full).Put("speed_multiplier", b.speed)
}

// anyPotion is the first protocol in which potions without a name count as brewed, too.
const anyPotion = 777

func (s *Screen) brewed(x item.Stack) bool {
	_, contents := s.book.Items.Get(x, s.book.Items.Types.PotionContents)
	return contents && s.book.Items.Data.Version.Protocol >= anyPotion || s.book.Potion(x) != ""
}

// share returns what is left of the usual time, the only one that older clients know.
func (b *Brewing) share() int16 {
	whole := float64(b.needed)
	if whole <= 0 { // a saved world may say so
		whole = brewTicks
	}
	return int16(min(math.Ceil(float64(b.left)*brewTicks/whole), math.MaxInt16))
}

// BrewingStand returns the window of a brewing stand.
func (s *Screen) BrewingStand(st Station, b *Brewing) *Window {
	w := newWindow(s, "brewing_stand", st)
	slots := b.slots()
	for i := range bottles {
		slots[i].Taken = func(x item.Stack) {
			if s.hooks.Brewed != nil && s.brewed(x) {
				s.hooks.Brewed(x)
			}
		}
	}
	w.add(slots...)
	w.addPlayer()
	w.Route = func(at int, x item.Stack) []inventory.Range {
		switch {
		case at < brewSlots:
			return w.toPlayer(true)
		case s.book.Heats(x):
			return w.to(slotAt(brewFuel), slotAt(brewReagent))
		case s.book.Reagent(x):
			return w.to(slotAt(brewReagent))
		case s.book.Bottle(x):
			return w.to(inventory.Range{Last: bottles})
		}
		return w.to(w.otherRow(at))
	}
	fourNumbers := s.book.Items.Data.Version.Protocol >= fuelHasSpeed
	w.props = func(p *properties) {
		if fourNumbers {
			p.add(int16(b.left), int16(b.fuel), int16(b.needed), int16(b.full))
			return
		}
		p.add(b.share(), int16(b.fuel))
	}
	w.numbers = func() []int32 { return []int32{b.left, b.fuel, b.needed, b.full} }
	w.tune = func(what int, v int32) bool { return tuned(b.Slots, what, v, &b.left, &b.fuel, &b.needed, &b.full) }
	return w
}
