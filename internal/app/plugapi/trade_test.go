package plugapi

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func (r *rig) offers(prices ...int32) *nbt.Compound {
	list := nbt.NewList(nbt.CompoundKind)
	for _, n := range prices {
		list.Append(nbt.NewCompound().Put("buy", r.items.Encode(r.stones(n))).Put("sell", r.items.Encode(r.stones(1))).Put("maxUses", int32(3)))
	}
	return nbt.NewCompound().Put("Recipes", list)
}

func TestMerchantsOfPlugins(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	core := r.api.Core()
	const shop = firstMerchant - 1
	r.do(func() {
		if err := core.TradeSetOffers(shop, r.offers(2, 4)); err != nil {
			t.Fatal(err)
		}
		if seen, err := core.TradeSeen(c.id); seen != nil || err != nil {
			t.Errorf("without a window: %+v, %v", seen, err)
		}
		customers := func(want ...int32) {
			t.Helper()
			if got, err := core.TradeCustomers(shop); err != nil || !slices.Equal(got, want) {
				t.Errorf("customers %v, %v, want %v", got, err, want)
			}
		}
		customers()
		number, err := core.TradeOpen(c.id, shop, text.Plain("Shop"))
		if err != nil || number <= 0 {
			t.Fatalf("open: %d, %v", number, err)
		}
		if m := last[*out.Offers](c); m.Container != number || len(m.List) != 2 || m.List[1].First.Count != 4 {
			t.Errorf("the client sees %+v", m)
		}
		if info, _ := core.ViewInfo(c.id); info.View != number {
			t.Errorf("view %+v", info)
		} else if top, _ := core.InvInfo(info.Top); top.Kind != "MERCHANT" || top.Size != 3 {
			t.Errorf("above: %+v", top)
		}
		r.people[r.sessions.ByName("Steve").Body().ID].screen.ChooseOffer(in.Trade{Index: 1})
		if seen, _ := core.TradeSeen(c.id); seen == nil || *seen != (Trading{ID: shop, Chosen: 1}) {
			t.Errorf("trades with %+v", seen)
		}
		customers(c.id)
		if err := core.TradeSetOffers(shop, r.offers(5)); err != nil {
			t.Error(err)
		}
		if m := last[*out.Offers](c); len(m.List) != 1 || m.List[0].First.Count != 5 {
			t.Errorf("a customer sees %+v", m)
		}
		free := r.offers(1)
		list, _ := free.List("Recipes")
		list.Items[0].(*nbt.Compound).Delete("buy")
		r.wantErr("an offer without a price", core.TradeSetOffers(shop, free), ErrArgument)
		if kept, _ := core.TradeOffers(shop); !hasOffers(kept, 1) {
			t.Errorf("offers %v", kept)
		}
		r.wantErr("a player as a merchant", core.TradeSetOffers(c.id, r.offers(1)), ErrState)
		_, err = core.TradeOpen(c.id, 999, text.Plain(""))
		r.wantErr("somebody who is gone", err, ErrGone)
		if err := core.TradeFree(shop); err != nil || len(r.api.merchants) != 0 {
			t.Errorf("%d merchants, %v", len(r.api.merchants), err)
		}
	})
}

func hasOffers(form any, n int) bool {
	c, _ := form.(*nbt.Compound)
	list, _ := c.List("Recipes")
	return list.Len() == n
}

func TestOffersOfVillagers(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	core := r.api.Core()
	r.do(func() {
		id, err := core.WorldSpawn(Loc{X: 8.5, Z: 9.5}, int32(r.data.ID("minecraft:entity_type", "minecraft:villager")), nbt.NewCompound(), "CUSTOM")
		if err != nil {
			t.Fatal(err)
		}
		if number, err := core.TradeOpen(c.id, id, text.Plain("")); number != noView || err != nil {
			t.Errorf("a villager without a job opens window %d, %v", number, err)
		}
		if err := core.TradeSetOffers(id, r.offers(7)); err != nil {
			t.Fatal(err)
		}
		if kept, _ := core.TradeOffers(id); !hasOffers(kept, 1) {
			t.Errorf("offers %v", kept)
		}
	})
}
