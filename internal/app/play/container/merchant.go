package container

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// Trader is what a villager or wandering trader offers. It serves one customer at a time.
type Trader struct {
	ID        int32 // by which plugins know it: that of an entity, or their own
	Offers    []item.Offer
	Level, XP int32
	Villager  bool // has levels and restocks
	// Traded is told about every trade, after it was paid. Rewards and experience are up to the villager; gives says whether the player gets any.
	Traded func(o *item.Offer, gives bool)
	// Changed tells the customer about offers that are not what they were. The window sets it.
	Changed func()
}

type trading struct {
	trader *Trader
	items  *item.Catalog
	chosen int

	offer  *item.Offer // that the inputs pay for now
	deal   Deal        // about it, once the listener has agreed
	price  item.Stack
	payer  int // slot of the first item
	second item.Stack
}

func (t *trading) find(in *inventory.Inventory) item.Stack {
	t.offer = nil
	for payer := range 2 {
		first, second := in.Get(payer), in.Get(1-payer)
		if o := t.match(first, second); o != nil && !o.SoldOut() {
			t.offer, t.price, t.payer, t.second = o, o.Price(t.items), payer, o.Second
			return o.Result
		}
	}
	return item.Stack{}
}

// quoted returns the number of the offer that the inputs are meant for, also when it is sold out, or -1.
func (t *trading) quoted(in *inventory.Inventory) int {
	o := t.offer
	for payer := 0; payer < 2 && o == nil; payer++ {
		o = t.match(in.Get(payer), in.Get(1-payer))
	}
	if o == nil {
		return -1
	}
	return t.trader.index(o)
}

func (t *trading) match(first, second item.Stack) *item.Offer {
	offers := t.trader.Offers
	if t.chosen > 0 && t.chosen < len(offers) {
		if o := &offers[t.chosen]; o.Pays(t.items, first, second) {
			return o
		}
		return nil
	}
	for i := range offers {
		if offers[i].Pays(t.items, first, second) {
			return &offers[i]
		}
	}
	return nil
}

func (t *trading) pay(in *inventory.Inventory) {
	d := t.deal
	in.Take(t.payer, t.price.Count)
	in.Take(1-t.payer, t.second.Count)
	if d.Uses {
		d.Offer.Uses++
	}
	if t.trader.Traded != nil {
		t.trader.Traded(d.Offer, d.Gives)
	}
}

// till is the output of a merchant, which asks the listener before every trade.
type till struct {
	*computed
	screen *Screen
	window *Window
	*trading
}

func (o till) Take() item.Stack {
	made := o.Offer()
	if made.Empty() {
		return made
	}
	offer := o.offer
	deal := Deal{Trader: o.trader, Index: o.trader.index(offer), Offer: offer, Gives: offer.Rewards(), Uses: true}
	if l := o.screen.listener; l != nil {
		if !l.Trading(o.window, &deal) || !item.Equal(o.Offer(), made) {
			o.screen.Resend()
			return item.Stack{}
		}
		if deal.Offer == offer {
			deal.Offer = o.offer // the listener may have changed the offers
		}
	}
	o.deal = deal
	return o.computed.Take()
}

func (t *Trader) index(o *item.Offer) int {
	for i := range t.Offers {
		if &t.Offers[i] == o {
			return i
		}
	}
	return 0
}

// Merchant returns the window of a trader.
func (s *Screen) Merchant(st Station, trader *Trader) *Window {
	const result = 2
	w := newWindow(s, "merchant", st)
	t := &trading{trader: trader, items: s.book.Items}
	w.trading = t
	made := w.station(s, false, t.find, t.pay, inventory.Slot{}, inventory.Slot{})
	made.count = s.countMade
	made.told = func(gives *item.Stack) {
		if s.listener != nil {
			s.listener.Quoting(w, t.quoted(made.in), *gives)
		}
	}
	w.Slots[result].Output = till{made, s, w, t}
	w.addPlayer()
	w.NoCollect = true
	w.Route = func(at int, _ item.Stack) []inventory.Range {
		if at <= result {
			return w.toPlayer(at == result)
		}
		return w.to(w.otherRow(at))
	}
	w.trade = func(n int32) {
		if s.listener != nil && !s.listener.Selecting(w, int(n)) {
			s.Resend()
			return
		}
		if s.Window() != w {
			return
		}
		t.chosen = int(n)
		w.again(made)
		if n >= 0 && int(n) < len(trader.Offers) && s.returnPayment(made.in) {
			s.fillPayment(made.in, 0, trader.Offers[n].Price(s.book.Items))
			s.fillPayment(made.in, 1, trader.Offers[n].Second)
		}
	}
	w.opened = func() {
		w.again(made)
		s.player.Send(&out.Offers{
			Container: w.id, List: slices.Clone(trader.Offers), Level: trader.Level, XP: trader.XP,
			Progress: trader.Villager, Restock: trader.Villager,
		})
	}
	trader.Changed = w.opened
	return w
}

// Trading returns whose window is open and the number of the chosen offer. Without one the trader is nil.
func (s *Screen) Trading() (t *Trader, chosen int) {
	if w := s.Window(); w.trading != nil {
		return w.trading.trader, w.trading.chosen
	}
	return nil, 0
}

// ResendOffers tells the client about offers that changed while the window is open.
func (s *Screen) ResendOffers() {
	if w := s.Window(); w.opened != nil {
		w.opened()
	}
}

// returnPayment empties the inputs into the player's inventory. It is false when there is no room.
func (s *Screen) returnPayment(in *inventory.Inventory) bool {
	for slot := range in.Len() {
		rest := s.Inv.Add(in.Take(slot, math.MaxInt32), 0, inventory.MainSize)
		if in.Put(slot, rest); !rest.Empty() {
			return false
		}
	}
	return true
}

// fillPayment moves items of the kind a price asks for into an input, as many as fit.
func (s *Screen) fillPayment(in *inventory.Inventory, slot int, price item.Stack) {
	if price.Empty() {
		return
	}
	for i := range inventory.MainSize {
		place := (i + inventory.HotbarSize) % inventory.MainSize
		x, paid := s.Inv.Get(place), in.Get(slot)
		if !item.Accepts(price, x) || !paid.Empty() && !item.Same(paid, x) {
			continue
		}
		rest := in.Put(slot, s.Inv.Take(place, x.Count))
		if s.Inv.Put(place, rest); !rest.Empty() {
			return
		}
	}
}
