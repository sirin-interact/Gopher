package plugapi

import (
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// tables have an event of their own for the click that takes what they make, by their menu with the slot of that.
var makers = map[key.Key]int{"minecraft:smithing": 3, "minecraft:cartography_table": 2}

// takes asks before a click takes what a table has made. It is false for asked when the click is about anything else.
func (w windows) takes(x *peer, v *container.Window, c inventory.Click, click Click, a inventory.Action, hotbar int8) (ok, asked bool) {
	if slot, makes := makers[v.Kind]; !makes || c.Slot != slot || v.Slots[slot].Get().Empty() || !w.bus.Wants(event.KindTakeMade) {
		return true, false
	}
	e := event.TakeMade{P: x.id, View: v.ID(), Raw: int16(c.Slot), Click: uint8(click), Action: uint8(a), Hotbar: hotbar}
	w.bus.Fire(&e)
	return !e.Cancelled, true
}

func (w windows) Crafted(_ *container.Window, it item.Stack) {
	if x := w.peer(); x != nil && w.bus.Wants(event.KindItemCrafted) {
		w.bus.Fire(&event.ItemCrafted{P: x.id, It: it})
	}
}

func (w windows) Choosing(v *container.Window, choice *key.Key) bool {
	x := w.peer()
	if x == nil || !w.bus.Wants(event.KindWindowChoice) {
		return true
	}
	e := event.WindowChoice{P: x.id, View: v.ID(), Choice: string(*choice)}
	w.bus.Fire(&e)
	*choice = key.Key(e.Choice)
	return !e.Cancelled
}

func (w windows) Tuning(v *container.Window, primary, secondary *registry.ID, pays *bool) bool {
	x := w.peer()
	if x == nil || v.Station.At == nil || !w.bus.Wants(event.KindBeaconChoice) {
		return true
	}
	e := event.BeaconChoice{P: x.id, Block: *v.Station.At, Primary: int32(*primary), Secondary: int32(*secondary), Uses: *pays}
	w.bus.Fire(&e)
	*primary, *secondary, *pays = registry.ID(e.Primary), registry.ID(e.Secondary), e.Uses
	return !e.Cancelled
}

func (w windows) Emptying(v *container.Window, it item.Stack, points *int32) {
	x := w.peer()
	if x == nil || v.Station.At == nil || !w.bus.Wants(event.KindFurnaceExtract) {
		return
	}
	e := event.FurnaceExtract{P: x.id, Block: *v.Station.At, It: it, XP: *points}
	w.bus.Fire(&e)
	*points = e.XP
}

func (w windows) Scrolled(v *container.Window, slot, was, now int) {
	if x := w.peer(); x != nil && w.bus.Wants(event.KindBundleChoice) {
		w.bus.Fire(&event.BundleChoice{P: x.id, View: v.ID(), Raw: int32(slot), It: v.Slots[slot].Get(), Was: int32(was), Now: int32(now)})
	}
}

func (w windows) Selecting(v *container.Window, offer int) bool {
	x := w.peer()
	if x == nil || !w.bus.Wants(event.KindTradeSelect) {
		return true
	}
	e := event.TradeSelect{P: x.id, View: v.ID(), Index: int32(offer)}
	w.bus.Fire(&e)
	return !e.Cancelled
}

func (w windows) Quoting(v *container.Window, offer int, gives item.Stack) {
	if x := w.peer(); x != nil && w.bus.Wants(event.KindTradeQuote) {
		w.bus.Fire(&event.TradeQuote{P: x.id, View: v.ID(), Offer: int32(offer), Gives: gives})
	}
}

func (w windows) Trading(_ *container.Window, d *container.Deal) bool {
	x := w.peer()
	if x == nil || !w.bus.Wants(event.KindTradeDone) {
		return true
	}
	before := w.game.Entities.WriteOffers([]item.Offer{*d.Offer})
	e := event.TradeDone{P: x.id, ID: d.Trader.ID, Index: int32(d.Index), Offer: before, Gives: d.Gives, Uses: d.Uses}
	w.bus.Fire(&e)
	d.Gives, d.Uses = e.Gives, e.Uses
	if now, ok := e.Offer.(*nbt.Compound); ok && now != before {
		if offers, _ := w.game.Entities.ReadOffers(now); len(offers) == 1 {
			d.Offer = &offers[0]
		}
	}
	return !e.Cancelled
}

// Worn asks before an anvil wears off. to is air for one that breaks.
func (a *API) Worn(p *entities.Player, v *container.Window, s registry.State, to *registry.State) bool {
	if !a.bus.Wants(event.KindAnvilWear) {
		return true
	}
	e := event.AnvilWear{P: idOf(p.Entity), View: v.ID(), S: s, To: *to}
	a.bus.Fire(&e)
	*to = e.To
	return !e.Cancelled
}

// Carrying tells that something else lies in a place of an inventory. slot is where the open window shows it.
func (f Feats) Carrying(p *entities.Player, slot int, was, now item.Stack) bool {
	if !f.api.bus.Wants(event.KindSlotChange) {
		return true
	}
	e := event.SlotChange{P: idOf(p.Entity), Raw: int32(slot), Was: was, Now: now, Counts: true}
	f.api.bus.Fire(&e)
	return e.Counts
}
