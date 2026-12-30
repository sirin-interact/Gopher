package entities

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// testShop remembers whom it was opened for.
type testShop struct {
	trader *container.Trader
	player *Player
}

func (s *testShop) Open(p *Player, _ *entity.Entity, t *container.Trader) bool {
	s.trader, s.player = t, p
	return true
}

// TestVillagerChangedDuringATrade changes what a player trades with, as commands and plugins do.
func TestVillagerChangedDuringATrade(t *testing.T) {
	for _, kind := range []string{"villager", "wandering_trader"} {
		shop, tables := &testShop{}, &testLoot{}
		b := newPackLab(t, "26.4.1", &testSky{})
		b.env.Shops, b.env.Loot, tables.b = shop, tables, b
		p, _ := b.join("Anna", 0.5, 64, 1.5)
		e, _ := b.put(kind, 0.5, 64, 0.5)
		b.SetJob(e, b.data.ID(professions, "minecraft:farmer"), 1)
		equal(t, kind+" trades", b.Trade(p, e), true)
		change := func() {
			if err := b.Rewrite(e, b.Save(e).PutBool("Silent", true)); err != nil {
				t.Fatal(err)
			}
		}
		change()
		b.pass(5)
		equal(t, kind+" still serves", b.Serves(p, e), true)
		for range 2 {
			o := &shop.trader.Offers[0]
			o.Uses++
			shop.trader.Traded(o, true)
			change()
		}
		x := villagerIn(e)
		equal(t, kind+" remembers", [2]int32{x.Trader.Offers[0].Uses, x.Trader.XP}, [2]int32{2, 10 * map[bool]int32{true: 1}[kind == "villager"]})
		b.EndTrade(p, e)
		change()
		if b.pass(learnPause + 1); kind == "villager" {
			equal(t, "level", villagerIn(e).Trader.Level, int32(2))
		}
	}
}

func TestTrading(t *testing.T) {
	shop, tables, sky := &testShop{}, &testLoot{}, &testSky{}
	b := newMeadow(t, func(e *Env) { e.Shops, e.Loot, e.Sky = shop, tables, sky })
	tables.b = b
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	q, _ := b.join("Bela", 1.5, 64, 1.5)
	e, m := b.put("villager", 0.5, 64, 0.5)
	x := m.Nature.(*Villager)
	x.Job = b.data.ID(professions, noJob)
	equal(t, "talks to somebody without a job", b.Interact(p, e, Touch{}), true)
	equal(t, "shakes its head", e.Meta[b.known.unhappy], any(int32(refusal)))
	b.pass(refusal + 1)
	equal(t, "stops shaking", e.Meta[b.known.unhappy], any(int32(0)))
	b.SetJob(e, b.data.ID(professions, "minecraft:farmer"), 1)
	equal(t, "shown", e.Meta[b.known.villager].([3]int32)[1], int32(b.data.ID(professions, "minecraft:farmer")))
	equal(t, "opens", b.Interact(p, e, Touch{}), true)
	if shop.player != p || len(shop.trader.Offers) != 1 || tables.seen[len(tables.seen)-1] != "minecraft:farmer/level_1" {
		t.Fatalf("offers %+v from %v", shop.trader, tables.seen)
	}
	equal(t, "serves", [2]bool{b.Serves(p, e), b.Serves(q, e)}, [2]bool{true, false})
	equal(t, "opens for a second one", b.Interact(q, e, Touch{}), false)
	at := e.Body.Pos
	b.pass(200)
	if between(at, e.Body.Pos) > 0.01 {
		t.Errorf("walks away from its customer to %v", e.Body.Pos)
	}
	b.quiet()
	b.call(e, "ambient")
	call, _ := last[*out.Sound](b.audience.near)
	equal(t, "call while it trades", call != nil && call.Name == "minecraft:entity.villager.trade", true)
	trade := func() {
		o := &shop.trader.Offers[0]
		o.Uses++
		shop.trader.Traded(o, true)
	}
	trade()
	trade()
	if _, points := b.things(); points < 6 || points > 17 || shop.trader.XP != 10 {
		t.Errorf("%d points for two trades, %d for the villager", points, shop.trader.XP)
	}
	equal(t, "sold out", shop.trader.Offers[0].SoldOut(), true)
	b.EndTrade(p, e)
	b.pass(learnPause + 1)
	equal(t, "level and offers", [2]int{int(x.Trader.Level), len(x.Trader.Offers)}, [2]int{2, 2})
	equal(t, "new table", tables.seen[len(tables.seen)-1], key.Key("minecraft:farmer/level_2"))
	b.pass(stockEvery)
	equal(t, "fills up its stock", [2]int32{x.Trader.Offers[0].Uses, x.Trader.Offers[0].Demand}, [2]int32{0, 2})
	x.Trader.Offers[0].Uses = 2
	b.pass(stockEvery * 2)
	equal(t, "fills it up again at once", x.Trader.Offers[0].Uses, int32(2))
	sky.day += restockPause
	b.pass(stockEvery)
	equal(t, "later", x.Trader.Offers[0].Uses, int32(0))
	x.Trader.Offers[0].Uses, sky.day = 2, sky.day+restockPause
	b.pass(stockEvery)
	equal(t, "a third time", x.Trader.Offers[0].Uses, int32(2))
	sky.day += dayLength
	b.pass(stockEvery)
	equal(t, "on the next day", x.Trader.Offers[0].Uses, int32(0))
}

func TestVillagersTakeUpWork(t *testing.T) {
	b := newMeadow(t, nil)
	_, m := b.put("villager", 0.5, 64, 0.5)
	x := m.Nature.(*Villager)
	x.Job = b.data.ID(professions, noJob)
	m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false) // or it walks away from its work
	b.pass(jobEvery * 2)
	equal(t, "without a workplace", x.Job, b.data.ID(professions, noJob))
	b.blocks.Put(2, 64, 0, "composter")
	b.pass(jobEvery + 1)
	equal(t, "with one", x.Job, b.data.ID(professions, "minecraft:farmer"))
	_, other := b.put("villager", 3.5, 64, 0.5)
	y := other.Nature.(*Villager)
	y.Job = b.data.ID(professions, noJob)
	b.pass(jobEvery + 1)
	equal(t, "a second one at the same place", y.Job, b.data.ID(professions, noJob))
}

// guild decides what villagers learn and offer.
type guild struct {
	Quiet
	job     registry.ID
	refuses bool
	heard   []bool
}

func (g *guild) Offering(_ *entity.Entity, o *item.Offer, fills bool) bool {
	g.heard = append(g.heard, fills)
	o.MaxUses = 99
	return !g.refuses
}

func (g *guild) Hiring(_ *entity.Entity, job *registry.ID) bool {
	*job = g.job
	return !g.refuses
}

func TestOthersDecideAboutTrades(t *testing.T) {
	tables, sky, g := &testLoot{}, &testSky{day: 1000}, &guild{refuses: true} // at 0 villagers still rest
	b := newMeadow(t, func(e *Env) { e.Loot, e.Sky, e.Listener = tables, sky, g })
	tables.b, g.job = b, b.data.ID(professions, "minecraft:fisherman")
	e, m := b.put("villager", 0.5, 64, 0.5)
	x := m.Nature.(*Villager)
	x.Job = b.data.ID(professions, noJob)
	m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false) // or it walks away from its work
	b.blocks.Put(2, 64, 0, "composter")
	b.pass(jobEvery * 2)
	equal(t, "a job that is refused", x.Job, b.data.ID(professions, noJob))
	g.refuses = false
	b.pass(jobEvery * 2)
	equal(t, "another job", x.Job, g.job)
	b.pass(jobEvery * 2)
	equal(t, "the same job later", x.Job, g.job)
	g.refuses = true
	equal(t, "refused offers", len(b.Trader(e).Offers), 0)
	b.ForgetTrades(e)
	g.refuses = false
	equal(t, "changed offers", [2]int32{int32(len(b.Trader(e).Offers)), x.Trader.Offers[0].MaxUses}, [2]int32{1, 99})
	x.Trader.Offers[0].Uses, g.refuses, g.heard = 5, true, nil
	b.pass(stockEvery)
	equal(t, "used up for ever", x.Trader.Offers[0].Uses, int32(5))
	g.refuses, sky.day = false, sky.day+restockPause
	b.pass(stockEvery)
	equal(t, "filled up", x.Trader.Offers[0].Uses, int32(0))
	equal(t, "asked", fmt.Sprint(g.heard), "[true true]")
}

func TestVillagersWithoutDataWearTheClothesOfThePlains(t *testing.T) {
	b := newLab(t, nil)
	e := b.load(t, "villager", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "NoAI", int8(1))
	x := e.Logic.(*Mob).Nature.(*Villager)
	equal(t, "type", b.data.Reg[villagerTypes].Key(x.Type), "minecraft:plains")
	equal(t, "job", b.data.Reg[professions].Key(x.Job), "minecraft:none")
}
