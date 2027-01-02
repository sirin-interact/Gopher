package container

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const enchantOffers = 3

// enchanting rolls the offers of a table from the seed of the player, so that they stay the same until one is taken.
type enchanting struct {
	screen  *Screen
	window  *Window
	in      *inventory.Inventory // the item and the lapis lazuli
	shelves func() int32
	costs   [enchantOffers]int32
	clues   [enchantOffers]enchant.Level
	told    [enchantOffers]Offer // to the listener
	rev     uint64
	ready   bool
}

func (e *enchanting) refresh() {
	if e.ready && e.rev == e.in.Rev() {
		return
	}
	e.rev, e.ready = e.in.Rev(), true
	e.costs = [enchantOffers]int32{}
	e.forget()
	x, table := e.in.Get(0), e.screen.book.Enchantments
	if table.Enchantable(x) <= 0 || !table.Holds(x) || len(table.On(x)) > 0 {
		return
	}
	shelves := e.shelves()
	e.costs = table.Offers(enchant.NewSeeded(int64(e.screen.player.EnchantSeed())), shelves, x)
	for i, cost := range e.costs {
		if cost <= 0 {
			continue
		}
		if list, r := e.roll(i, x); len(list) > 0 {
			e.clues[i] = list[r.IntN(len(list))]
		}
	}
	if l := e.screen.listener; l != nil {
		for i := range e.told {
			e.told[i] = Offer{e.clues[i], e.costs[i]}
		}
		allowed := l.Offering(e.window, x, shelves, e.told[:])
		for i, o := range e.told {
			if !allowed || o.Cost <= 0 {
				o = Offer{Level: enchant.Level{ID: registry.None, Level: -1}}
			}
			e.clues[i], e.costs[i] = o.Level, o.Cost
		}
		e.window.seen.pending = true
	}
}

// forget leaves the table without hints at what it gives.
func (e *enchanting) forget() {
	for i := range e.clues {
		e.clues[i] = enchant.Level{ID: registry.None, Level: -1}
	}
}

func (e *enchanting) roll(offer int, x item.Stack) ([]enchant.Level, *enchant.Seeded) {
	c, table := e.screen.book.Items, e.screen.book.Enchantments
	r := enchant.NewSeeded(int64(e.screen.player.EnchantSeed() + int32(offer)))
	list := table.Select(r, x, e.costs[offer], c.Data.InOrder(enchant.Registry, "minecraft:in_enchanting_table"))
	if x.Item == c.Item("minecraft:book") && len(list) > 1 {
		at := r.IntN(len(list))
		list = slices.Delete(list, at, at+1)
	}
	return list, r
}

func (e *enchanting) take(n int32) {
	if n < 0 || n >= enchantOffers {
		return
	}
	e.refresh()
	p, x := e.screen.player, e.in.Get(0)
	cost, price := e.costs[n], n+1
	if x.Empty() || cost <= 0 || !p.Creative() && (e.in.Get(1).Count < price || p.Levels() < max(price, cost)) {
		return
	}
	list, _ := e.roll(int(n), x)
	if l := e.screen.listener; l != nil {
		// What a plugin has offered is not what the seed gives.
		if hint := e.clues[n]; hint.ID != registry.None && !slices.Contains(list, hint) {
			list = append(slices.DeleteFunc(list, func(o enchant.Level) bool { return o.ID == hint.ID }), hint)
		}
		if !l.Enchanting(e.window, x, n, &cost, &list) || e.in.Get(0) != x || !p.Creative() && (e.in.Get(1).Count < price || p.Levels() < cost) {
			return
		}
	}
	if len(list) == 0 {
		return
	}
	if !p.Creative() {
		e.in.Take(1, price)
	}
	made := e.screen.book.Enchantments.Enchant(x, list)
	e.in.Set(0, made)
	e.ready = false
	p.SetEnchantSeed(int32(uint32(p.Rand().IntN(math.MaxUint32 + 1))))
	p.AddLevels(-min(price, p.Levels()))
	e.window.used()
	e.screen.count(feat.Custom, "minecraft:enchant_item", 1)
	if tell := e.screen.hooks.Enchanted; tell != nil {
		tell(made, price)
	}
}

// EnchantingTable returns the window of an enchanting table. shelves counts the bookshelves around it.
func (s *Screen) EnchantingTable(st Station, shelves func() int32) *Window {
	w := newWindow(s, "enchantment", st)
	e := &enchanting{screen: s, window: w, shelves: shelves}
	e.forget()
	lapis := s.book.Items.Item("minecraft:lapis_lazuli")
	e.in = w.addLoose(inventory.Slot{Max: 1}, inventory.Slot{Accept: func(x item.Stack) bool { return x.Item == lapis }})
	w.addPlayer()
	w.Route = func(at int, x item.Stack) []inventory.Range {
		switch {
		case at <= 1:
			return w.toPlayer(true)
		case x.Item == lapis:
			return w.to(slotAt(1))
		case e.in.Get(0).Empty():
			return w.to(slotAt(0))
		}
		return nil
	}
	w.refresh, w.button = e.refresh, e.take
	w.numbers = func() []int32 {
		e.refresh()
		return []int32{
			e.costs[0], e.costs[1], e.costs[2], s.player.EnchantSeed(), int32(e.clues[0].ID), int32(e.clues[1].ID), int32(e.clues[2].ID),
			e.clues[0].Level, e.clues[1].Level, e.clues[2].Level,
		}
	}
	w.tune = func(what int, v int32) bool {
		e.refresh()
		switch {
		case what < enchantOffers:
			e.costs[what] = v
		case what == enchantOffers:
			s.player.SetEnchantSeed(v)
			e.ready = false
		case what < 1+2*enchantOffers:
			e.clues[what-1-enchantOffers].ID = registry.ID(v)
		case what < 1+3*enchantOffers:
			e.clues[what-1-2*enchantOffers].Level = v
		default:
			return false
		}
		return true
	}
	w.props = func(p *properties) {
		for _, cost := range e.costs {
			p.add(int16(cost))
		}
		p.add(int16(s.player.EnchantSeed() &^ 0xF))
		for _, clue := range e.clues {
			p.add(int16(clue.ID))
		}
		for _, clue := range e.clues {
			p.add(int16(clue.Level))
		}
	}
	return w
}
