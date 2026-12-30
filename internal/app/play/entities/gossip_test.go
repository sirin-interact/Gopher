package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// gossiper is a villager that sells a bread for ten emeralds.
func (b *lab) gossiper(x, z float64) (*entity.Entity, *Villager) {
	e, m := b.put("villager", x, 64, z)
	b.SetJob(e, b.data.ID(professions, "minecraft:farmer"), 5)
	b.SetOffers(e, []item.Offer{{First: b.stack("emerald", 10), Result: b.stack("bread", 1), MaxUses: 99, PriceFactor: 0.2}})
	return e, m.Nature.(*Villager)
}

func inGossipLabs(t *testing.T, f func(t *testing.T, b *lab, now *int64)) {
	inEveryPack(t, testSky{day: workEnds}, func(t *testing.T, b *lab) {
		now := int64(100)
		b.env.Clock = func(*tick.Level) int64 { return now }
		f(t, b, &now)
	})
}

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

func TestBlowsMakeDearer(t *testing.T) {
	inGossipLabs(t, func(t *testing.T, b *lab, _ *int64) {
		b.env.Shops = &testShop{}
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		z, _ := b.put("spider", 0.5, 64, 4.5)
		e, x := b.gossiper(0.5, 0.5)
		hits := func(e, by *entity.Entity, amount float32) {
			LivingOf(e).pause = 0
			b.Hurt(e, Source{Type: b.Damage(mobAttack).Type, By: by}, amount)
		}
		hits(e, z, 1)
		equal(t, "a monster", len(x.rumors), 0)
		hits(e, p.Entity, 1)
		equal(t, "a blow", x.reputation(p.UUID), int32(-25))
		x.notes(p.UUID, hasTraded, 8)
		b.Interact(p, e, Touch{})
		equal(t, "price", x.Trader.Offers[0].Discount, int32(4))

		b.blocks.Fill(4, 64, -2, 4, 67, 2, "stone")
		_, near := b.gossiper(0.5, 16.4)
		_, far := b.gossiper(0.5, 16.8)
		_, blind := b.gossiper(6.5, 0.5)
		hits(e, p.Entity, 1000)
		equal(t, "killed", LivingOf(e).Dead(), true)
		equal(t, "one that saw it, one far away and one behind a wall", [3]int32{near.reputation(p.UUID), far.reputation(p.UUID), blind.reputation(p.UUID)}, [3]int32{-125, 0, 0})
	})
}

func TestGossipFades(t *testing.T) {
	inGossipLabs(t, func(t *testing.T, b *lab, now *int64) {
		_, x := b.gossiper(0.5, 0.5)
		about := func(i byte) entity.UUID { return entity.UUID{i} }
		for i, r := range [...]rumor{{kind: hasHelped, value: 3}, {kind: hasHelped, value: 2}, {kind: hasTraded, value: 4}, {kind: hasCured, value: 20}, {kind: hasKilled, value: 11}, {kind: hasHurt, value: 200}} {
			x.notes(about(byte(i+1)), r.kind, r.value)
		}
		b.pass(1)
		equal(t, "begins to count", x.faded, int64(100))
		*now += dayLength - 1
		b.pass(1)
		equal(t, "before a day is over", len(x.rumors), 6)
		*now += 3 * dayLength // it fades once all the same
		b.pass(2)
		var left [6]int32
		for i := range left {
			left[i] = x.reputation(about(byte(i + 1)))
		}
		equal(t, "after it", left, [6]int32{2, 0, 2, 100, 0, -180})
		equal(t, "counts anew", x.faded, *now)
	})
}

func TestVillagersTellOthers(t *testing.T) {
	inGossipLabs(t, func(t *testing.T, b *lab, now *int64) {
		*now = 5000
		sky := b.env.Sky.(*testSky)
		sky.day = workBegins
		e, x := b.gossiper(0.5, 0.5)
		e.Logic.(*Mob).kind.goals = nil
		_, y := b.gossiper(2.5, 0.5)
		id := entity.UUID{1}
		x.notes(id, hasKilled, 50)
		b.place(0, 64, 8, 1, 64, 8, "composter")
		for i, v := range [...]*Villager{x, y} {
			v.claims[claimWork] = Spot{b.level.Dim.Key, geom.BlockPos{X: int32(i), Y: 64, Z: 8}}
		}
		b.pass(talkEvery)
		equal(t, "at work", y.reputation(id), int32(0))
		sky.day = workEnds
		b.pass(talkEvery)
		equal(t, "told", [2]int32{y.reputation(id), x.reputation(id)}, [2]int32{-200, -250})
		x.notes(id, hasKilled, 50)
		b.pass(talkEvery)
		equal(t, "too soon", y.reputation(id), int32(-200))
		*now += talkPause
		b.pass(talkEvery)
		equal(t, "later", y.reputation(id), int32(-450))

		x.rumors, y.rumors = nil, nil
		x.notes(id, hasCured, 20)
		*now += talkPause
		b.pass(talkEvery)
		equal(t, "a cure stays between the two", len(y.rumors), 0)

		sky.day, y.claims[claimWork], x.rumors = workBegins, Spot{}, nil
		x.notes(id, hasKilled, 50)
		*now += talkPause
		b.pass(talkEvery)
		equal(t, "without a place to work", y.reputation(id), int32(-200))
		y.rumors, sky.day = nil, restFrom
		*now += talkPause
		b.pass(talkEvery)
		equal(t, "at night", len(y.rumors), 0)
	})
}

func TestGossipIsSaved(t *testing.T) {
	inGossipLabs(t, func(t *testing.T, b *lab, _ *int64) {
		e, x := b.gossiper(0.5, 0.5)
		empty, _ := b.Save(e).List("Gossips")
		equal(t, "without any", empty != nil && len(empty.Items) == 0, true)
		x.notes(entity.UUID{3: 1, 7: 2, 11: 3, 15: 4}, hasHelped, 25)
		x.faded = 77
		c := b.Save(e)
		list, _ := c.List("Gossips")
		first := list.Items[0].(*nbt.Compound)
		kind, _ := first.String("Type")
		about, _ := first.Get("Target")
		value, _ := first.Get("Value")
		equal(t, "type", kind, "minor_positive")
		equal(t, "target", [4]int32(about.([]int32)), [4]int32{1, 2, 3, 4})
		equal(t, "value", value, any(int32(25)))
		faded, _ := c.Get("LastGossipDecay")
		equal(t, "decay", faded, any(int64(77)))
		c.Delete("UUID")
		again, err := b.Load(c)
		if err != nil {
			t.Fatal(err)
		}
		y := again.Logic.(*Mob).Nature.(*Villager)
		equal(t, "loaded", [2]int64{int64(y.reputation(x.rumors[0].about)), y.faded}, [2]int64{25, 77})

		z, m := b.put("zombie_villager", 4.5, 64, 0.5)
		equal(t, "zombies without any", b.Save(z).Has("Gossips"), false)
		m.Nature.(*deadVillager).notes(entity.UUID{1}, hasTraded, 5)
		c = b.Save(z)
		equal(t, "zombies", [2]bool{c.Has("Gossips"), c.Has("LastGossipDecay")}, [2]bool{true, false})
	})
}

// TestPaintedVillagersRememberOnce changes what clients see of a villager that has heard something.
func TestPaintedVillagersRememberOnce(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		e, m := b.put("villager", 0.5, 64, 0.5)
		x := m.Nature.(*Villager)
		x.notes(entity.UUID{1}, hasHurt, 10)
		for range 3 {
			b.Paint(e, b.known.villager, [3]int32{int32(x.Type), int32(x.Job), 2})
		}
		equal(t, "rumors and reputation", [2]int32{int32(len(x.rumors)), x.reputation(entity.UUID{1})}, [2]int32{1, -10})
	})
}

func TestMobsLoadTheirListsOnce(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		sniffer, m := b.put("sniffer", 4.5, 64, 0.5)
		x := m.Nature.(*Sniffer)
		x.dug = []Spot{{sniffer.Dim, geom.BlockPos{X: 1, Y: 64}}}
		warden, m := b.put("warden", 8.5, 64, 0.5)
		y := m.Nature.(*Warden)
		y.adds(entity.UUID{2}, 10)
		y.unread = []*nbt.Compound{nbt.NewCompound()}
		for range 3 {
			x.load(b.Entities, sniffer, b.Save(sniffer))
			y.load(b.Entities, warden, b.Save(warden))
		}
		equal(t, "places of the sniffer", len(x.dug), 1)
		equal(t, "whom the warden knows", [3]int32{int32(len(y.Grudges)), y.Grudges[0].points, int32(len(y.unread))}, [3]int32{1, 10, 1})
	})
}
