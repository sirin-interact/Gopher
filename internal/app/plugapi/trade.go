package plugapi

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	// firstMerchant is the number of the first merchant that belongs to a plugin. The next ones are below it.
	firstMerchant int32 = -10
	mostOffers          = 1024
)

// trader finds a merchant. One of a plugin exists from the first time that somebody asks for it.
func (a *API) trader(id int32) (*container.Trader, error) {
	if id > firstMerchant {
		e, err := a.entity(id)
		if err != nil {
			return nil, err
		}
		if t := a.game.Entities.Trader(e); t != nil {
			return t, nil
		}
		return nil, fmt.Errorf("%w: %s does not trade", ErrState, a.data.Entities[e.Type].Key)
	}
	t := a.merchants[id]
	if t == nil {
		t = &container.Trader{ID: id}
		a.merchants[id] = t
	}
	return t, nil
}

func (o ops) TradeOffers(id int32) (any, error) {
	t, err := o.api.trader(id)
	if err != nil {
		return nil, err
	}
	return o.api.game.Entities.WriteOffers(t.Offers), nil
}

// TradeSetOffers refuses all offers when one is broken. Customers see the new ones at once.
func (o ops) TradeSetOffers(id int32, form any) error {
	a := o.api
	t, err := a.trader(id)
	if err != nil {
		return err
	}
	c, _ := form.(*nbt.Compound)
	offers, broken := a.game.Entities.ReadOffers(c)
	if len(broken) > 0 {
		return fmt.Errorf("%w: an offer without a price or a result", ErrArgument)
	}
	if len(offers) > mostOffers {
		return fmt.Errorf("%w: %d offers", ErrArgument, len(offers))
	}
	if id > firstMerchant {
		e, err := a.entity(id)
		if err != nil {
			return err
		}
		a.game.Entities.SetOffers(e, offers)
	} else {
		t.Offers = offers
	}
	for _, s := range a.game.Sessions.Players() {
		if screen := a.game.Screen(bodyOf(s)); screen != nil {
			if seen, _ := screen.Trading(); seen == t {
				screen.ResendOffers()
			}
		}
	}
	return nil
}

func (o ops) TradeOpen(id, merchant int32, title text.Text) (int32, error) {
	a := o.api
	p, _, err := a.player(id)
	if err != nil {
		return noView, err
	}
	if p.Dead() {
		return noView, fmt.Errorf("%w: %s is dead", ErrState, p.Name)
	}
	t, err := a.trader(merchant)
	if err != nil {
		return noView, err
	}
	screen := a.game.Screen(p)
	if merchant > firstMerchant {
		e, err := a.entity(merchant)
		if err != nil {
			return noView, err
		}
		if !a.game.Entities.Trade(p, e) {
			return noView, nil
		}
		return screen.Window().ID(), nil
	}
	w := screen.Merchant(container.Station{}, t)
	if !screen.Open(w, title) || screen.Window() != w {
		a.forgetWindow(w)
		return noView, nil
	}
	return w.ID(), nil
}

func (o ops) TradeSeen(id int32) (*Trading, error) {
	p, _, err := o.api.player(id)
	if err != nil {
		return nil, err
	}
	t, chosen := o.api.game.Screen(p).Trading()
	if t == nil {
		return nil, nil
	}
	return &Trading{ID: t.ID, Chosen: int32(chosen)}, nil
}

// TradeCustomers finds everybody who has the window of a merchant open.
func (o ops) TradeCustomers(id int32) (list []int32, err error) {
	for _, s := range o.api.game.Sessions.Players() {
		p := bodyOf(s)
		if screen := o.api.game.Screen(p); screen != nil {
			if t, _ := screen.Trading(); t != nil && t.ID == id {
				list = append(list, idOf(p.Entity))
			}
		}
	}
	return list, nil
}

// TradeFree forgets a merchant of a plugin. A window that shows it goes on.
func (v voice) TradeFree(id int32) error {
	free := func() { delete(v.api.merchants, id) }
	if v.distant {
		v.api.later(free)
	} else {
		free()
	}
	return nil
}
