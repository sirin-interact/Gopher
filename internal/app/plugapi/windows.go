package plugapi

import (
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Windows returns what tells the plugins about the windows of a player. Hand it to the screen of that player.
func (a *API) Windows(p *entities.Player) container.Listener { return windows{a, p} }

type windows struct {
	*API
	p *entities.Player
}

// peer returns nil for a player who is not in the game yet or no longer.
func (w windows) peer() *peer { return w.peers.find(int32(w.p.ID)) }

func (w windows) Opening(v *container.Window, title *text.Text) bool {
	x := w.peer()
	if x == nil {
		return true
	}
	outer := x.opening
	x.opening, x.title = v, *title
	defer func() { x.opening = outer }()
	if !w.bus.Wants(event.KindInventoryOpen) {
		return true
	}
	e := event.InventoryOpen{P: x.id, View: x.nextView(), Title: title}
	w.bus.Fire(&e)
	if e.Title != nil {
		*title, x.title = *e.Title, *e.Title
	}
	return !e.Cancelled
}

const dropsAll = 1 // button of a throw

// clickOf names a click in the words of the plugin API. hotbar is -1 when no number key was pressed.
func clickOf(c inventory.Click) (click Click, hotbar int8) {
	second := c.Button == 1
	pick := func(first, other Click) Click {
		if second {
			return other
		}
		return first
	}
	switch c.Mode {
	case inventory.Pickup:
		return pick(ClickLeft, ClickRight), -1
	case inventory.QuickMove:
		return pick(ClickShiftLeft, ClickShiftRight), -1
	case inventory.Swap:
		if c.Button == inventory.Offhand {
			return ClickSwapOffhand, -1
		}
		return ClickNumberKey, int8(c.Button)
	case inventory.Clone:
		return ClickMiddle, -1
	case inventory.Throw:
		if c.Slot == inventory.Outside {
			return pick(ClickLeft, ClickRight), -1
		}
		if c.Button == dropsAll {
			return ClickControlDrop, -1
		}
		return ClickDrop, -1
	case inventory.PickupAll:
		return ClickDoubleClick, -1
	}
	return ClickUnknown, -1
}

func (w windows) Clicking(v *container.Window, c inventory.Click, a inventory.Action) bool {
	x := w.peer()
	if x == nil {
		return true
	}
	click, hotbar := clickOf(c)
	if made, ok := v.Recipe(); ok && c.Slot == 0 && w.bus.Wants(event.KindCraftItem) {
		e := event.CraftItem{P: x.id, View: v.ID(), Recipe: string(made.Recipe.Name), Result: made.Item, Click: uint8(click), Action: uint8(a), Hotbar: hotbar}
		w.bus.Fire(&e)
		return !e.Cancelled
	}
	if ok, asked := w.takes(x, v, c, click, a, hotbar); asked {
		return ok
	}
	if !w.bus.Wants(event.KindInventoryClick) {
		return true
	}
	e := event.InventoryClick{P: x.id, View: v.ID(), Raw: int16(c.Slot), Click: uint8(click), Action: uint8(a), Hotbar: hotbar, Cursor: v.Carried,
		Result: uint8(ResultDefault)}
	if c.Slot >= 0 && c.Slot < len(v.Slots) {
		e.Current = v.Slots[c.Slot].Get()
	}
	w.bus.Fire(&e)
	return !e.Cancelled && e.Result != uint8(ResultDeny)
}

func (w windows) Dragging(v *container.Window, d *inventory.Spread) bool {
	x := w.peer()
	if x == nil || !w.bus.Wants(event.KindInventoryDrag) {
		return true
	}
	kind := DragEven
	if d.One {
		kind = DragSingle
	}
	e := event.InventoryDrag{P: x.id, View: v.ID(), Kind_: uint8(kind), Slots: make([]int16, len(d.Slots)), Items: d.Items, Old: v.Carried, Cursor: d.Left}
	for i, slot := range d.Slots {
		e.Slots[i] = int16(slot)
	}
	w.bus.Fire(&e)
	d.Left = e.Cursor
	return !e.Cancelled
}

func (w windows) Preparing(v *container.Window, r *container.Repair) {
	x := w.peer()
	if x == nil || !w.bus.Wants(event.KindPrepareAnvil) {
		return
	}
	e := event.PrepareAnvil{P: x.id, View: v.ID(), Result: r.Made, Cost: r.Cost, Materials: r.Materials, Most: r.Most, Beyond: r.Beyond}
	w.bus.Fire(&e)
	r.Made, r.Cost, r.Materials, r.Most, r.Beyond = e.Result, e.Cost, e.Materials, e.Most, e.Beyond
}

func (w windows) Making(v *container.Window, result *item.Stack, repairs bool) {
	x := w.peer()
	if x == nil || !w.bus.Wants(event.KindPrepareResult) {
		return
	}
	before := *result
	e := event.PrepareResult{P: x.id, View: v.ID(), Result: before, Repair: repairs}
	w.bus.Fire(&e)
	// A handler may have put something into the inventory instead, and then it is there already.
	if !item.Equal(e.Result, before) {
		*result = e.Result
	}
}

func (w windows) enchant(v *container.Window, x item.Stack) event.Enchant {
	return event.Enchant{View: v.ID(), Block: blockOf(v), It: x}
}

func blockOf(v *container.Window) geom.BlockPos {
	if v.Station.At != nil {
		return *v.Station.At
	}
	return noBlock
}

func (w windows) Offering(v *container.Window, x item.Stack, shelves int32, offers []container.Offer) bool {
	p := w.peer()
	if p == nil || !w.bus.Wants(event.KindEnchant) {
		return true
	}
	e := w.enchant(v, x)
	e.P, e.Button, e.Bonus = p.id, -1, shelves
	for _, o := range offers {
		e.Offers = append(e.Offers, EnchantOffer{Enchant: int32(o.ID), Level: o.Level.Level, Cost: o.Cost})
	}
	w.bus.Fire(&e)
	for i := range offers {
		offers[i] = container.Offer{Level: enchant.Level{ID: registry.None, Level: -1}}
		if i < len(e.Offers) && e.Offers[i].Cost > 0 {
			offers[i] = container.Offer{Level: enchant.Level{ID: registry.ID(e.Offers[i].Enchant), Level: e.Offers[i].Level}, Cost: e.Offers[i].Cost}
		}
	}
	return !e.Cancelled
}

func (w windows) Enchanting(v *container.Window, x item.Stack, button int32, cost *int32, gives *[]enchant.Level) bool {
	p := w.peer()
	if p == nil || !w.bus.Wants(event.KindEnchant) {
		return true
	}
	e := w.enchant(v, x)
	e.P, e.Button, e.Cost = p.id, int8(button), *cost
	for _, o := range *gives {
		e.Offers = append(e.Offers, EnchantOffer{Enchant: int32(o.ID), Level: o.Level})
	}
	w.bus.Fire(&e)
	*cost, *gives = e.Cost, nil
	for _, o := range e.Offers {
		*gives = append(*gives, enchant.Level{ID: registry.ID(o.Enchant), Level: o.Level})
	}
	return !e.Cancelled
}

func (w windows) Closed(v *container.Window, why container.Reason) {
	x := w.peer()
	if x == nil {
		return
	}
	if w.bus.Wants(event.KindInventoryClose) {
		w.bus.Fire(&event.InventoryClose{P: x.id, View: v.ID(), Reason: string(why)})
	}
	if v.Kind != "" {
		x.lastView = v.ID()
		w.forgetWindow(v)
	}
}
