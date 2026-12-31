package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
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
	b := newMeadow(t, func(e *Env) {
		e.Shops, e.Loot, e.Sky = shop, tables, sky
		e.Clock = func(*tick.Level) int64 { return sky.day }
	})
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
	b.employ(e, "composter", geom.BlockPos{X: 1, Y: 64, Z: 0})
	b.works(e)
	equal(t, "fills up its stock", [2]int32{x.Trader.Offers[0].Uses, x.Trader.Offers[0].Demand}, [2]int32{0, 2})
	x.Trader.Offers[0].Uses = 2
	sky.day += restockPause - 1
	b.works(e)
	equal(t, "fills it up again at once", x.Trader.Offers[0].Uses, int32(2))
	sky.day++
	b.works(e)
	equal(t, "later", x.Trader.Offers[0].Uses, int32(0))
	x.Trader.Offers[0].Uses, sky.day = 2, sky.day+restockPause
	b.works(e)
	equal(t, "a third time", x.Trader.Offers[0].Uses, int32(2))
	sky.day += dayLength
	b.works(e)
	equal(t, "on the next day", x.Trader.Offers[0].Uses, int32(0))
}
