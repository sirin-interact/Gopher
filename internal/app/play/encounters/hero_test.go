package encounters

import (
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func heroOffer(b *lab, count int32) item.Offer {
	stack := func(name key.Key, n int32) item.Stack { return item.Stack{Item: b.data.ID(itemTypes, name), Count: n} }
	return item.Offer{First: stack("minecraft:emerald", count), Result: stack("minecraft:stone", 1), MaxUses: 12, XP: 1}
}

func heroPrices(b *lab, t *container.Trader) (list []int32) {
	for i := range t.Offers {
		list = append(list, t.Offers[i].Price(b.goods.Items).Count)
	}
	return list
}

func heroMake(b *lab, p *entities.Player, level int32) {
	b.ents.ClearEffects(p.Entity, entities.ByOrder)
	if level > 0 {
		b.s.honor(p, level)
	}
}

func TestHeroIsHonored(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 0.5))
		b.s.honor(p, 3)
		x := omenOf(p, b.s.known.hero)
		if x.Level != 2 || x.Ticks != 48000 || x.Flags != entities.Icon || b.stats["Anna minecraft:raid_win"] != 1 || !slices.Equal(b.deeds, []string{"Anna minecraft:hero_of_the_village"}) {
			b.t.Errorf("%+v, statistics %v, deeds %v", x, b.stats, b.deeds)
		}
		b.restart()
		if b.people["Anna"].Effect(b.s.known.hero) != 3 {
			b.t.Error("the hero is forgotten")
		}
	})
}

// TestHeroPrices compares with the formula that is documented for them.
func TestHeroPrices(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 0.5))
		trader := &container.Trader{Villager: true}
		for count := int32(1); count <= 64; count++ {
			trader.Offers = append(trader.Offers, heroOffer(b, count))
		}
		usual := heroPrices(b, trader)
		for level := range int32(8) {
			heroMake(b, p, level)
			undo := b.s.Haggle(p, trader)
			for i, got := range heroPrices(b, trader) {
				count := float64(i + 1)
				want := max(count-max(1, math.Floor(count*(0.3+0.0625*float64(level-1)))), 1)
				if level == 0 {
					want = count
				}
				if float64(got) != want {
					b.t.Fatalf("level %d: %d instead of %v for %v", level, got, want, count)
				}
			}
			for range 2 {
				if undo(); !slices.Equal(heroPrices(b, trader), usual) || trader.Offers[13].Discount != 0 {
					b.t.Fatalf("level %d: afterwards %v", level, heroPrices(b, trader))
				}
			}
		}
		heroMake(b, p, 3)
		undo := b.s.Haggle(p, trader)
		if got := heroPrices(b, trader); got[13] != 9 || got[0] != 1 {
			b.t.Errorf("14 become %d, 1 becomes %d", got[13], got[0])
		}
		undo()
		heroMake(b, p, 200)
		undo = b.s.Haggle(p, trader)
		if got := heroPrices(b, trader); slices.Max(got) != 1 {
			b.t.Errorf("for the greatest hero %v", got)
		}
		undo()
	})
}

func TestHeroPaysTheUsualPrice(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 0.5))
		heroMake(b, p, 5)
		fixed := heroOffer(b, 20)
		fixed.Extra = nbt.NewCompound().PutBool("Paper.IgnoreDiscounts", true)
		villager := &container.Trader{Villager: true, Offers: []item.Offer{fixed, heroOffer(b, 20)}}
		trader := &container.Trader{Offers: []item.Offer{heroOffer(b, 20)}}
		undo, other := b.s.Haggle(p, villager), b.s.Haggle(p, trader)
		if got := append(heroPrices(b, villager), heroPrices(b, trader)...); !slices.Equal(got, []int32{20, 9, 20}) {
			b.t.Errorf("prices %v", got)
		}
		undo()
		other()
		if got := append(heroPrices(b, villager), heroPrices(b, trader)...); !slices.Equal(got, []int32{20, 20, 20}) {
			b.t.Errorf("prices %v afterwards", got)
		}
	})
}

func TestHeroWhileOffersChange(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 0.5))
		heroMake(b, p, 1)
		for name, c := range map[string]struct {
			change func(t *container.Trader)
			want   []int32
		}{
			"sold out": {func(t *container.Trader) { t.Offers[0].Uses = t.Offers[0].MaxUses }, []int32{10, 20}},
			"more":     {func(t *container.Trader) { t.Offers = append(t.Offers, heroOffer(b, 30)) }, []int32{10, 20, 30}},
			"fewer":    {func(t *container.Trader) { t.Offers = t.Offers[:1] }, []int32{10}},
			"none":     {func(t *container.Trader) { t.Offers = nil }, nil},
			"others":   {func(t *container.Trader) { t.Offers = []item.Offer{heroOffer(b, 7), heroOffer(b, 8)} }, []int32{7, 8}},
			"alike": {func(t *container.Trader) {
				t.Offers = []item.Offer{heroOffer(b, 9), heroOffer(b, 20)}
				t.Offers[0].Discount, t.Offers[1].Discount, t.Offers[1].First.Item = -3, -6, t.Offers[1].Result.Item
			}, []int32{6, 14}},
			"turned": {func(t *container.Trader) { slices.Reverse(t.Offers) }, []int32{20, 10}},
			"plugin": {func(t *container.Trader) { // the way of a plugin leads through a form without the note
				o := t.Offers[1]
				o.Extra, o.Uses = nbt.NewCompound(), 0
				t.Offers = []item.Offer{t.Offers[0], o}
			}, []int32{10, 20}},
			"plugin puts one in front": {func(t *container.Trader) {
				t.Offers[1].Extra = nil
				t.Offers = slices.Insert(t.Offers, 0, heroOffer(b, 5))
			}, []int32{5, 10, 20}},
			"cheap": {func(t *container.Trader) { t.Offers[1].Extra, t.Offers[1].Discount = nil, -12 }, []int32{10, 8}},
		} {
			trader := &container.Trader{Villager: true, Offers: []item.Offer{heroOffer(b, 10), heroOffer(b, 20)}}
			undo := b.s.Haggle(p, trader)
			c.change(trader)
			if undo(); !slices.Equal(heroPrices(b, trader), c.want) {
				b.t.Errorf("%s: %v instead of %v", name, heroPrices(b, trader), c.want)
			}
		}
	})
}

func TestHeroComesBack(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 0.5))
		heroMake(b, p, 1)
		trader := &container.Trader{Villager: true, Offers: []item.Offer{heroOffer(b, 10)}}
		first := b.s.Haggle(p, trader)
		first()
		second := b.s.Haggle(p, trader)
		if first(); !slices.Equal(heroPrices(b, trader), []int32{7}) {
			b.t.Errorf("the window before ends the discount: %v", heroPrices(b, trader))
		}
		if second(); !slices.Equal(heroPrices(b, trader), []int32{10}) {
			b.t.Errorf("afterwards %v", heroPrices(b, trader))
		}
	})
}

// TestHeroAfterAnother opens a window before that of somebody who went away is closed.
func TestHeroAfterAnother(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 0.5))
		heroMake(b, p, 1)
		trader := &container.Trader{Villager: true, Offers: []item.Offer{heroOffer(b, 10)}}
		first := b.s.Haggle(p, trader)
		second := b.s.Haggle(p, trader)
		if first(); !slices.Equal(heroPrices(b, trader), []int32{7}) {
			b.t.Errorf("the next hero pays %v", heroPrices(b, trader))
		}
		if second(); !slices.Equal(heroPrices(b, trader), []int32{10}) {
			b.t.Errorf("afterwards %v", heroPrices(b, trader))
		}
	})
}

func TestHeroSharesNothing(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 0.5))
		heroMake(b, p, 1)
		o := heroOffer(b, 10)
		o.Extra = nbt.NewCompound().Put("mine", int32(1))
		one, two := &container.Trader{Villager: true, Offers: []item.Offer{o}}, &container.Trader{Villager: true, Offers: []item.Offer{o}}
		undo := b.s.Haggle(p, one)
		if o.Extra.Len() != 1 || two.Offers[0].Extra.Len() != 1 {
			b.t.Error("another trader hears of the hero")
		}
		two.Offers = slices.Clone(one.Offers)
		undo()
		b.s.Haggle(b.join("Bert", at(1.5, 64, 0.5)), two)
		if one.Offers[0].Discount != 0 || two.Offers[0].Discount != 0 {
			b.t.Errorf("discounts %d and %d", one.Offers[0].Discount, two.Offers[0].Discount)
		}
	})
}

// TestHeroAfterACrash stops the server while a hero looks at the offers of a villager, more than once.
func TestHeroAfterACrash(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 0.5))
		b.s.honor(p, 3)
		villager := b.summon("villager", at(2.5, 64, 0.5), "{NoAI:1b}")
		b.ents.SetOffers(villager, []item.Offer{heroOffer(b, 14), heroOffer(b, 1)})
		for range 3 {
			trader := b.ents.Trader(b.all("villager")[0])
			undo := b.s.Haggle(b.people["Anna"], trader)
			if got := heroPrices(b, trader); !slices.Equal(got, []int32{9, 1}) || trader.Offers[0].Discount != -5 {
				b.t.Fatalf("the hero pays %v", got)
			}
			old := b.save()
			undo()
			b.boot(old)
		}
		trader := b.ents.Trader(b.all("villager")[0])
		undo := b.s.Haggle(b.join("Bert", at(1.5, 64, 0.5)), trader)
		if got := heroPrices(b, trader); !slices.Equal(got, []int32{14, 1}) || trader.Offers[0].Discount != 0 {
			b.t.Errorf("others pay %v", got)
		}
		undo()
	})
}
