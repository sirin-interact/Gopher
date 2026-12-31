package entities

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestTradesMakeCheaper(t *testing.T) {
	inGossipLabs(t, func(t *testing.T, b *lab, _ *int64) {
		shop := &testShop{}
		b.env.Shops = shop
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		e, x := b.gossiper(0.5, 0.5)
		stays, told := b.data.Version.Protocol >= pricesStay, 0
		b.Interact(p, e, Touch{})
		x.Trader.Changed = func() { told++ }
		for range 3 {
			shop.trader.Traded(&x.Trader.Offers[0], true)
			shop.trader.Traded(&x.Trader.Offers[0], true) // of the same tick
			b.pass(1)
		}
		equal(t, "reputation", x.reputation(p.UUID), int32(6))
		price := map[bool]int32{true: -1, false: 0}
		equal(t, "while it trades", [2]int32{x.Trader.Offers[0].Discount, int32(told)}, [2]int32{price[stays], -3 * price[stays]})
		if o := &x.Trader.Offers[0]; stays {
			o.Extra = nbt.NewCompound().Put(HeroNote, int32(3))
			shop.trader.Traded(o, true)
			b.pass(1)
			equal(t, "for a hero", o.Discount, int32(-4))
			o.Discount, o.Extra = -1, nil
		}
		b.EndTrade(p, e)
		equal(t, "afterwards", x.Trader.Offers[0].Discount, price[stays])
		b.Interact(p, e, Touch{})
		equal(t, "the next time", x.Trader.Offers[0].Discount, int32(-1))
		b.EndTrade(p, e)
		equal(t, "after the next time", x.Trader.Offers[0].Discount, price[stays])
		x.Trader.Offers[0].Discount, x.Trader.Offers[0].Extra = -4, nbt.NewCompound().PutBool(FixedPrice, true)
		b.Interact(p, e, Touch{})
		b.EndTrade(p, e)
		equal(t, "a price that a plugin has fixed", x.Trader.Offers[0].Discount, int32(-4))
	})
}

func TestCureMakesCheaper(t *testing.T) {
	inGossipLabs(t, func(t *testing.T, b *lab, _ *int64) {
		p, _ := b.join("Anna", 0.5, 64, 9.5)
		b.env.Shops = &testShop{}
		for range 2 { // a second cure changes nothing
			e, m := b.put("zombie_villager", 0.5, 64, 0.5)
			x := m.Nature.(*deadVillager)
			x.Left, x.By = 1, p.UUID
			b.pass(3)
			equal(t, "is still a zombie", alive(e), false)
		}
		e := b.of("villager")[0]
		x := e.Logic.(*Mob).Nature.(*Villager)
		equal(t, "reputation", x.reputation(p.UUID), int32(125))
		b.SetJob(e, b.data.ID(professions, "minecraft:farmer"), 5)
		b.SetOffers(e, []item.Offer{{First: b.stack("emerald", 40), Result: b.stack("bread", 1), MaxUses: 99, PriceFactor: 0.05}})
		p.Body.Pos = e.Body.Pos
		equal(t, "opens", b.Interact(p, e, Touch{}), true)
		equal(t, "discount", x.Trader.Offers[0].Discount, int32(-6))
	})
}

// TestPricesAfterBlows has prices of the official server for factors of 0.05 and 0.2.
func TestPricesAfterBlows(t *testing.T) {
	inGossipLabs(t, func(t *testing.T, b *lab, _ *int64) {
		_, x := b.gossiper(0.5, 0.5)
		x.Trader.Offers = append(x.Trader.Offers, x.Trader.Offers[0])
		x.Trader.Offers[1].PriceFactor = 0.05
		id := entity.UUID{1}
		for known, want := range map[int32][2]int32{-20: {4, 1}, -25: {5, 2}, -40: {8, 2}, -60: {12, 3}, -125: {25, 7}, 100: {-20, -5}} {
			x.rumors, x.Trader.Offers[0].Discount, x.Trader.Offers[1].Discount = nil, 0, 0
			if known > 0 {
				x.notes(id, hasCured, known/5)
			} else {
				x.notes(id, hasHurt, -known)
			}
			equal(t, "reputation", x.reputation(id), known)
			b.haggle(x, id)
			equal(t, "prices", [2]int32{x.Trader.Offers[0].Discount, x.Trader.Offers[1].Discount}, want)
		}
	})
}

// TestDiscountsDoNotGrow: a customer who becomes a spectator goes on trading, and one who is gone takes the discount along.
func TestDiscountsDoNotGrow(t *testing.T) {
	inGossipLabs(t, func(t *testing.T, b *lab, _ *int64) {
		b.env.Shops = &testShop{}
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		q, _ := b.join("Bela", 1.5, 64, 2.5)
		e, x := b.gossiper(0.5, 0.5)
		x.notes(p.UUID, hasCured, 20)
		b.Interact(p, e, Touch{})
		p.Mode = Spectator
		b.pass(2)
		equal(t, "price for a spectator", x.Trader.Offers[0].Discount, int32(-20))
		equal(t, "still trades", [2]bool{b.Serves(p, e), b.Interact(q, e, Touch{})}, [2]bool{true, false})
		b.Leave(p)
		b.pass(2)
		b.Interact(q, e, Touch{})
		equal(t, "price for somebody else", x.Trader.Offers[0].Discount, int32(0))
	})
}

// TestPricesOfAReputation has one customer after another, and a hero of the village.
func TestPricesOfAReputation(t *testing.T) {
	inGossipLabs(t, func(t *testing.T, b *lab, _ *int64) {
		b.env.Shops = &testShop{}
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		e, x := b.gossiper(0.5, 0.5)
		x.Trader.Offers = append(x.Trader.Offers, item.Offer{First: b.stack("emerald", 40), Result: b.stack("bread", 1), MaxUses: 99, PriceFactor: 0.05})
		b.pass(1)
		for _, c := range []struct {
			knows []rumor
			known int32
			costs [2]int32
			hero  int32
		}{
			{[]rumor{{kind: hasHurt, value: 100}}, -100, [2]int32{30, 45}, 0},
			{[]rumor{{kind: hasKilled, value: 20}}, -100, [2]int32{30, 45}, 0},
			{nil, 0, [2]int32{10, 40}, 0},
			{[]rumor{{kind: hasHelped, value: 25}}, 25, [2]int32{5, 39}, 0},
			{[]rumor{{kind: hasHelped, value: 25}, {kind: hasCured, value: 20}}, 125, [2]int32{1, 34}, 0},
			{[]rumor{{kind: hasHelped, value: 25}}, 25, [2]int32{2, 36}, 3},
			{[]rumor{{kind: hasHurt, value: 25}}, -25, [2]int32{12, 39}, 3},
		} {
			x.rumors = nil
			for _, r := range c.knows {
				x.notes(p.UUID, r.kind, r.value)
			}
			equal(t, "reputation", b.Reputation(e, p.UUID), c.known)
			for i := range x.Trader.Offers {
				o := &x.Trader.Offers[i]
				if o.Discount, o.Extra = -c.hero, nil; c.hero > 0 {
					o.Extra = nbt.NewCompound().Put(HeroNote, c.hero)
				}
			}
			b.Interact(p, e, Touch{})
			equal(t, fmt.Sprintf("costs of %d with %d less for a hero", c.known, c.hero), [2]int32{x.Trader.Offers[0].Price(b.env.Items.(*item.Catalog)).Count, x.Trader.Offers[1].Price(b.env.Items.(*item.Catalog)).Count}, c.costs)
			b.EndTrade(p, e)
		}
	})
}

// TestBlowsDuringATrade has the numbers of the official server, on which the window shows the new price at once from 26.3 on.
func TestBlowsDuringATrade(t *testing.T) {
	inGossipLabs(t, func(t *testing.T, b *lab, _ *int64) {
		shop, told := &testShop{}, 0
		b.env.Shops = shop
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		q, _ := b.join("Bela", 1.5, 64, 2.5)
		e, x := b.gossiper(0.5, 0.5)
		b.pass(1)
		b.Interact(p, e, Touch{})
		x.Trader.Changed = func() { told++ }
		o, stays := &x.Trader.Offers[0], b.data.Version.Protocol >= pricesStay
		later := func(now, before int32) int32 {
			if stays {
				return now
			}
			return before
		}
		b.beats(e, p.Entity, 1)
		equal(t, "after a blow of the customer", [2]int32{o.Discount, int32(told)}, [2]int32{later(5, 0), later(1, 0)})
		b.beats(e, q.Entity, 1)
		equal(t, "after a blow of somebody else", o.Discount, later(5, 0))
		equal(t, "still trades", b.Serves(p, e), true)
		shop.trader.Traded(o, true)
		b.pass(1)
		equal(t, "after a trade", [2]int32{o.Discount, b.Reputation(e, p.UUID)}, [2]int32{later(5, 0), -23})
		b.EndTrade(p, e)
		equal(t, "after the window is closed", o.Discount, later(5, 0))
		b.Interact(p, e, Touch{})
		equal(t, "in the next window", o.Discount, int32(5))
		b.EndTrade(p, e)
		b.Interact(q, e, Touch{})
		equal(t, "for the other one", o.Discount, int32(5))
	})
}
