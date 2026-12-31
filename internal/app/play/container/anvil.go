package container

import (
	"math"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	maxItemName  = 50 // UTF-16 units
	tooExpensive = 40 // levels
	joinCost     = 2
	joinBonus    = 12 // percent of the full durability
	repairParts  = 4  // materials for a full repair
)

// anvil offers only what the last refresh worked out, because a listener may have changed it.
type anvil struct {
	Repair
	screen *Screen
	window *Window
	in     *inventory.Inventory
	name   string
	naming bool // is all that it does, so that the second item stays
	rev    uint64
	ready  bool
}

func (a *anvil) Offer() item.Stack {
	if !a.ready || a.rev != a.in.Rev() {
		return item.Stack{}
	}
	return a.Made
}

func (a *anvil) Take() item.Stack {
	made := a.Offer()
	if made.Empty() {
		return made
	}
	a.ready = false
	a.in.Take(0, math.MaxInt32)
	if a.Materials > 0 {
		a.in.Take(1, a.Materials)
	} else if !a.naming { // only a listener has made something of both
		a.in.Take(1, math.MaxInt32)
	}
	if !a.screen.player.Creative() {
		a.screen.player.AddLevels(-a.Cost)
	}
	a.window.used()
	return made
}

func (a *anvil) unaffordable() bool {
	p := a.screen.player
	return a.Cost < 0 || !p.Creative() && p.Levels() < a.Cost
}

func (a *anvil) refresh() {
	if a.ready && a.rev == a.in.Rev() {
		return
	}
	a.naming = false
	a.Made, a.Cost, a.Materials = a.combine(a.in.Get(0), a.in.Get(1))
	a.rev, a.ready = a.in.Rev(), true
	if l := a.screen.listener; l != nil {
		l.Preparing(a.window, &a.Repair)
	}
	a.window.seen.pending = true
}

func (a *anvil) rename(name string) {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7F || r == '§' {
			return -1
		}
		return r
	}, name)
	if text.Units(name) <= maxItemName && name != a.name {
		a.name, a.ready = name, false
	}
}

// chosen is the name to give. The one that an item has already may be longer than what players can enter.
func (a *anvil) chosen() string {
	if current, _ := a.screen.book.Items.PlainName(a.in.Get(0)); current == a.name {
		return current
	}
	return a.screen.Books.Texts.ShortName(a.name)
}

func (a *anvil) combine(left, right item.Stack) (made item.Stack, cost, materials int32) {
	c, table := a.screen.book.Items, a.screen.book.Enchantments
	if left.Empty() || !table.Holds(left) {
		return item.Stack{}, 0, 0
	}
	out, fee, materials := left, int32(0), right.Count
	if !right.Empty() {
		var ok bool
		if out, fee, materials, ok = a.join(left, right); !ok {
			return item.Stack{}, 0, 0
		}
	}
	naming := int32(0)
	out, naming = a.renamed(left, out)
	fee += naming
	if fee <= 0 {
		return item.Stack{}, 0, 0
	}
	penalty := c.Int(left, c.Types.RepairCost)
	cost = int32(min(int64(penalty)+int64(c.Int(right, c.Types.RepairCost))+int64(fee), math.MaxInt32))
	if fee == naming {
		cost, materials, a.naming = min(cost, a.Most-1), 0, true
	}
	if cost >= a.Most && !a.screen.player.Creative() {
		return item.Stack{}, cost, 0
	}
	penalty = max(penalty, c.Int(right, c.Types.RepairCost))
	if fee != naming {
		penalty = enchant.PriorWork(penalty)
	}
	return c.With(out, c.Types.RepairCost, penalty), cost, materials
}

// join repairs left with a material, or merges the durability and enchantments of right into it.
func (a *anvil) join(left, right item.Stack) (out item.Stack, fee, materials int32, ok bool) {
	c := a.screen.book.Items
	out = left
	if c.Damageable(left) && a.repairs(left, right) {
		full, damage := c.MaxDamage(left), c.Damage(left)
		for damage > 0 && materials < right.Count {
			damage -= min(damage, max(full/repairParts, 1))
			materials++
		}
		return c.WithDamage(out, damage), materials, materials, materials > 0
	}
	book := c.Has(right, c.Types.StoredEnchantments)
	if !book && (right.Item != left.Item || !c.Damageable(left)) {
		return left, 0, 0, false
	}
	if !book {
		full := c.MaxDamage(left)
		health := full - c.Damage(left) + c.MaxDamage(right) - c.Damage(right) + full*joinBonus/100
		if damage := max(full-health, 0); damage < c.Damage(left) {
			out, fee = c.WithDamage(out, damage), joinCost
		}
	}
	out, price, ok := a.merge(left, right, out, book)
	return out, fee + price, right.Count, ok
}

func (a *anvil) repairs(s, material item.Stack) bool {
	c := a.screen.book.Items
	v, _ := c.Get(s, c.Types.Repairable)
	set, _ := v.(*nbt.Compound)
	names, ok := set.Get("items")
	if !ok {
		return false
	}
	ids, err := c.Set("minecraft:item", names)
	if err != nil {
		return false
	}
	for _, id := range ids {
		if id == material.Item {
			return true
		}
	}
	return false
}

// merge puts the enchantments of right on out. It fails when none of them fits.
func (a *anvil) merge(left, right, out item.Stack, book bool) (item.Stack, int32, bool) {
	c, table := a.screen.book.Items, a.screen.book.Enchantments
	levels := table.On(left)
	price, fits, misfits := int32(0), false, false
	for _, add := range table.On(right) {
		e := table.Get(add.ID)
		allowed := table.Fits(add.ID, left) || a.screen.player.Creative() || c.Has(left, c.Types.StoredEnchantments)
		for _, l := range levels {
			switch {
			case l.ID == add.ID && l.Level == add.Level:
				add.Level++
			case l.ID == add.ID:
				add.Level = max(add.Level, l.Level)
			case !table.Compatible(l.ID, add.ID):
				allowed = false
				price++
			}
		}
		if !allowed {
			misfits = true
			continue
		}
		fits = true
		if !a.Beyond {
			add.Level = min(add.Level, e.Levels)
		}
		each := e.AnvilCost
		if book {
			each = max(each/2, 1)
		}
		levels = set(levels, add)
		price += each * add.Level
		if left.Count > 1 {
			price = tooExpensive
		}
	}
	return table.With(out, levels), price, fits || !misfits
}

func set(levels []enchant.Level, l enchant.Level) []enchant.Level {
	for i := range levels {
		if levels[i].ID == l.ID {
			levels[i] = l
			return levels
		}
	}
	return append(levels, l)
}

// renamed gives out the chosen name and returns what that costs.
func (a *anvil) renamed(left, out item.Stack) (item.Stack, int32) {
	c, name := a.screen.book.Items, a.chosen()
	if name != a.name { // the client shows the whole name
		a.window.seen.wrong[2] = true
	}
	current, named := c.PlainName(left)
	switch blank := strings.TrimSpace(name) == ""; {
	case !blank && !(named && current == name):
		return c.With(out, c.Types.CustomName, name), 1
	case blank && named:
		return c.Without(out, c.Types.CustomName), 1
	}
	return out, 0
}

// Anvil returns the window of an anvil. Station.Used is the moment to wear it down.
func (s *Screen) Anvil(st Station) *Window {
	w := newWindow(s, "anvil", st)
	a := &anvil{screen: s, window: w, ready: true, Repair: Repair{Limits: Limits{Most: tooExpensive}}}
	a.in = w.addLoose(inventory.Slot{}, inventory.Slot{})
	w.add(inventory.Slot{Output: a, Locked: a.unaffordable})
	w.addPlayer()
	w.Route = w.joining(2)
	w.refresh, w.rename, w.named = a.refresh, a.rename, a.chosen
	w.props = func(p *properties) { p.add(int16(min(a.Cost, math.MaxInt16))) }
	w.numbers = func() []int32 {
		beyond := int32(0)
		if a.Beyond {
			beyond = 1
		}
		return []int32{a.Cost, a.Materials, a.Most, beyond}
	}
	w.tune = func(what int, v int32) bool {
		switch what {
		case 0:
			a.Cost = v
		case 1:
			a.Materials = v
		case 2:
			a.Most = v
		case 3:
			a.Beyond = v != 0
		default:
			return false
		}
		return true
	}
	return w
}

// joining is the way of items in a window with some inputs followed by one output.
func (w *Window) joining(result int) func(int, item.Stack) []inventory.Range {
	return func(at int, _ item.Stack) []inventory.Range {
		if at <= result {
			return w.toPlayer(at == result)
		}
		return w.to(inventory.Range{Last: result})
	}
}
