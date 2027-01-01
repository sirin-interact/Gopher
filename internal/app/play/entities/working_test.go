package entities

import (
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// TestVillagersAtWork watches some of them for a day. What the official server did is in the comments.
func TestVillagersAtWork(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.place(0, 64, 0, 0, 64, 0, "air")
		b.env.Clock = func(*tick.Level) int64 { return int64(b.clock) }
		const villagers, ticks = 16, 3500
		var last [villagers]int64
		var near, above, pauses, short int
		var folk []*entity.Entity
		mean := 0.0
		for i := range villagers {
			at := geom.BlockPos{X: int32(-36 + i%4*24), Y: 64, Z: int32(-36 + i/4*24)}
			e, _, _ := b.villager(float64(at.X)+1.5, float64(at.Z)+0.5)
			b.SetJob(e, b.data.ID(professions, "minecraft:shepherd"), 1)
			b.employ(e, "loom", at)
			folk = append(folk, e)
		}
		b.pass(100)
		for range ticks {
			b.pass(1)
			for i, e := range folk {
				x := villagerOf(e)
				at := middle(x.Mind.Site.Pos)
				far := math.Hypot(e.Body.Pos.X-at.X, e.Body.Pos.Z-at.Z)
				if mean += far / villagers / ticks; far <= 1.8 {
					near++
				}
				if e.Body.Pos.Y > 64.5 {
					above++
				}
				if far > 12 {
					t.Fatalf("%.1f blocks from its block", far)
				}
				if w := x.Mind.Worked; w != last[i] {
					if last[i] != 0 {
						if pauses++; w-last[i] < workEvery || w-last[i] > 3*workEvery {
							t.Errorf("works again after %d ticks", w-last[i])
						}
						if w-last[i] < 2*workEvery {
							short++
						}
					}
					last[i] = w
				}
			}
		}
		for what, c := range map[string]struct{ got, from, to float64 }{
			"the time beside the block": {float64(near) / villagers / ticks, 0.65, 0.85},  // .74 to .77
			"the time on top of it":     {float64(above) / villagers / ticks, 0.08, 0.28}, // .13 to .21
			"the mean distance":         {mean, 1.4, 2.2},                                 // 1.7 to 1.8
			"short pauses":              {float64(short) / float64(pauses), 0.2, 0.55},    // .35
		} {
			if c.got < c.from || c.got > c.to {
				t.Errorf("%s: %.2f, want %v to %v", what, c.got, c.from, c.to)
			}
		}
	})
}

// TestVillagersInCellsWorkMore has one that cannot get away from its block.
func TestVillagersInCellsWorkMore(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		b.env.Clock = func(*tick.Level) int64 { return int64(b.clock) }
		b.place(4, 64, 1, 7, 66, 3, "stone")
		b.place(6, 64, 2, 6, 65, 2, "air")
		e, _, x := b.villager(6.5, 2.5)
		b.SetJob(e, b.data.ID(professions, "minecraft:shepherd"), 1)
		b.employ(e, "loom", geom.BlockPos{X: 5, Y: 64, Z: 2})
		b.pass(claimEvery)
		b.quiet()
		b.pass(10 * workEvery)
		equal(t, "sounds of work", b.heard("minecraft:entity.villager.work_shepherd"), 10)
		sky.day = 9500
		b.pass(2 * workEvery)
		equal(t, "sounds in the evening", b.heard("minecraft:entity.villager.work_shepherd"), 10)
		sky.day = 26000
		b.pass(claimEvery)
		equal(t, "sounds as soon as it is day", b.heard("minecraft:entity.villager.work_shepherd"), 11)
		if ago := int64(b.clock) - x.Mind.Worked; ago > claimEvery {
			t.Errorf("remembers a work %d ticks ago", ago)
		}
	})
}

// TestVillagersComeToWork has one that has slept far from its block.
func TestVillagersComeToWork(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = 1000
		e, _, x := b.villager(20.5, 20.5)
		b.SetJob(e, b.data.ID(professions, "minecraft:farmer"), 1)
		b.employ(e, "composter", geom.BlockPos{X: -10, Y: 64, Z: -10})
		x.Trader.XP = 5
		b.pass(3)
		sky.day = 2000
		b.pass(workEvery - 10)
		equal(t, "has worked on its way", x.Mind.Worked, int64(0))
		b.until("works", 2*workEvery, func() bool { return x.Mind.Worked != 0 })
		if far := between(e.Body.Pos, middle(x.Mind.Site.Pos)); far > 4 {
			t.Errorf("works %.1f blocks from its block", math.Sqrt(far))
		}
	})
}

// TestStockOfVillagers has the numbers of the official server: offers with their uses and how much they are wanted, before and after a work.
func TestStockOfVillagers(t *testing.T) {
	type offer struct{ uses, demand int32 }
	before := []offer{{16, 0}, {0, 0}, {8, 16}}
	once := []offer{{0, 16}, {0, -16}, {0, 16}}
	for name, c := range map[string]struct {
		restocks  int
		last, now int64 // age of the world
		want      []offer
		after     int
		filled    bool
	}{
		"never on this day":       {0, 0, 300, once, 1, true},
		"once, a while ago":       {1, 0, 2400, once, 2, true},
		"once, not long ago":      {1, 0, 2399, before, 1, false},
		"twice":                   {2, 0, 12000, before, 2, false},
		"twice on the day before": {2, 0, 12001, once, 1, true},
		"once on the day before":  {1, 0, 12001, []offer{{0, -16}, {0, -16}, {0, 0}}, 0, true},
		"never on the day before": {0, 0, 12001, []offer{{0, -32}, {0, -32}, {0, -16}}, 0, true},
	} {
		t.Run(name, func(t *testing.T) {
			inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
				now := c.now
				b.env.Clock = func(*tick.Level) int64 { return now }
				e, _, x := b.villager(2.5, 2.5)
				b.SetJob(e, b.data.ID(professions, "minecraft:shepherd"), 1)
				b.employ(e, "loom", geom.BlockPos{X: 3, Y: 64, Z: 2})
				offers := func() (l []offer) {
					for _, o := range x.Trader.Offers {
						l = append(l, offer{o.Uses, o.Demand})
					}
					return l
				}
				bread := b.stack("bread", 1)
				x.stocked, x.Trader.Offers = true, nil
				for _, o := range before {
					x.Trader.Offers = append(x.Trader.Offers, item.Offer{First: bread, Result: bread, Uses: o.uses, MaxUses: 16, Demand: o.demand})
				}
				x.stock.restocks, x.stock.last = c.restocks, c.last
				b.works(e)
				equal(t, "offers", fmt.Sprint(offers()), fmt.Sprint(c.want))
				last := c.last
				if c.filled {
					last = now
				}
				equal(t, "restocks and the last one", [2]int64{int64(x.stock.restocks), x.stock.last}, [2]int64{int64(c.after), last})
				again, err := b.Load(b.Save(e))
				if err != nil {
					t.Fatal(err)
				}
				y := villagerOf(again)
				equal(t, "saved", [2]int64{int64(y.stock.restocks), y.stock.last}, [2]int64{int64(c.after), last})
			})
		})
	}
}

// TestNewDayAfterLoading has one that was loaded in the afternoon and works again on the next morning, less than half a day later.
func TestNewDayAfterLoading(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		now := int64(20000)
		b.env.Clock = func(*tick.Level) int64 { return now }
		first, _, x := b.villager(2.5, 2.5)
		b.SetJob(first, b.data.ID(professions, "minecraft:shepherd"), 1)
		b.employ(first, "loom", geom.BlockPos{X: 3, Y: 64, Z: 2})
		bread := b.stack("bread", 1)
		x.stocked, x.Trader.Offers = true, []item.Offer{{First: bread, Result: bread, Uses: 16, MaxUses: 16}}
		x.stock.restocks, x.stock.last = restocksDaily, now
		e, err := b.Load(b.Save(first))
		if err != nil {
			t.Fatal(err)
		}
		b.exit(first, entity.Discarded)
		b.enter(e, b.level)
		x = villagerOf(e)
		sky.day = 8000
		b.works(e)
		equal(t, "uses in the afternoon", x.Trader.Offers[0].Uses, int32(16))
		sky.day, now = dayLength+2500, now+1500
		b.works(e)
		equal(t, "uses and demand on the next morning", [2]int32{x.Trader.Offers[0].Uses, x.Trader.Offers[0].Demand}, [2]int32{0, 16})
		equal(t, "restocks", x.stock.restocks, 1)
	})
}

// TestRefusedOnANewDay has a plugin that wants an offer to stay as it is.
func TestRefusedOnANewDay(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		g := &guild{refuses: true}
		b.env.Listener = g
		b.env.Clock = func(*tick.Level) int64 { return restockLate + 1 }
		e, _, x := b.villager(2.5, 2.5)
		b.SetJob(e, b.data.ID(professions, "minecraft:shepherd"), 1)
		b.employ(e, "loom", geom.BlockPos{X: 3, Y: 64, Z: 2})
		x.stocked, x.Trader.Offers = true, []item.Offer{{Uses: 5, MaxUses: 16}, {MaxUses: 16}}
		b.works(e)
		equal(t, "questions", len(g.heard), 1)
		equal(t, "uses", [2]int32{x.Trader.Offers[0].Uses, x.Trader.Offers[1].Uses}, [2]int32{5, 0})
		equal(t, "demand", [2]int32{x.Trader.Offers[0].Demand, x.Trader.Offers[1].Demand}, [2]int32{0, -32})
		equal(t, "restocks of the new day", x.stock.restocks, 0)
	})
}

// TestDemandStaysPositive has a server on which prices do not fall because nobody buys something.
func TestDemandStaysPositive(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.rooms[0].set.KindTraders = true
		b.env.Clock = func(*tick.Level) int64 { return 300 }
		e, _, x := b.villager(2.5, 2.5)
		b.SetJob(e, b.data.ID(professions, "minecraft:shepherd"), 1)
		b.employ(e, "loom", geom.BlockPos{X: 3, Y: 64, Z: 2})
		x.stocked, x.Trader.Offers = true, []item.Offer{{MaxUses: 16, Demand: 4}, {Uses: 10, MaxUses: 16, Demand: 4}}
		b.works(e)
		equal(t, "how much they are wanted", [2]int32{x.Trader.Offers[0].Demand, x.Trader.Offers[1].Demand}, [2]int32{0, 8})
	})
}

// TestNoBlockNoStock has villagers whose block is gone, far away or in another land.
func TestNoBlockNoStock(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		at := geom.BlockPos{X: 20, Y: 64, Z: 2}
		for name, c := range map[string]struct {
			at   Spot
			want int32
		}{"none": {Spot{}, 5}, "far away": {b.here(at.X, at.Y, at.Z), 5}, "elsewhere": {Spot{"minecraft:the_nether", at}, 5}, "here": {b.here(3, 64, 2), 0}} {
			e, m, x := b.villager(2.5, 2.5)
			b.still(m)
			b.SetJob(e, b.data.ID(professions, "minecraft:shepherd"), 1)
			b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "loom")
			b.place(3, 64, 2, 3, 64, 2, "loom")
			x.Mind.Site, x.Trader.XP = c.at, 5
			x.search.next = [claimKinds]int32{math.MaxInt32, math.MaxInt32, math.MaxInt32, math.MaxInt32}
			x.stocked, x.Trader.Offers = true, []item.Offer{{Uses: 5, MaxUses: 16}}
			b.pass(3 * workEvery)
			equal(t, "uses with a block "+name, x.Trader.Offers[0].Uses, c.want)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestLearningHeals raises a villager who was hurt.
func TestLearningHeals(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		e, m, x := b.villager(2.5, 2.5)
		b.SetJob(e, b.data.ID(professions, "minecraft:shepherd"), 1)
		m.Health, x.Trader.XP = 10, levelXP[0]
		b.rises(e, x)
		equal(t, "its level", x.Trader.Level, 2)
		b.pass(learnHeals)
		equal(t, "its health", m.Health, float32(14))
	})
}

// TestLevelsComeWithTrades sells for experience that is worth two levels.
func TestLevelsComeWithTrades(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		shop, tables, told := &testShop{}, &testLoot{b: b}, 0
		b.env.Shops, b.env.Loot = shop, tables
		p, _ := b.join("Anna", 2.5, 64, 4.5)
		e, _, x := b.farmer(2.5, 2.5)
		x.Trader.XP = levelXP[1] // as in the files of somebody else
		b.pass(2 * learnPause)
		opens := func() {
			t.Helper()
			equal(t, "trades", b.Trade(p, e), true)
			x.Trader.Changed = func() { told++ }
		}
		opens()
		b.EndTrade(p, e)
		b.pass(2 * learnPause)
		equal(t, "level without a trade", x.Trader.Level, int32(1))

		opens()
		b.quiet()
		shop.trader.Traded(&x.Trader.Offers[0], true)
		_, points := b.things()
		if points < 8 || points > 11 {
			t.Errorf("%d points for a level", points)
		}
		equal(t, "orbs", len(b.of("experience_orb")), 1)
		trades := 1
		if v := b.data.Version.Name; v == "26.3" || v == "26.4.1" {
			equal(t, "level, offers and news in the tick of the trade", [3]int{int(x.Trader.Level), len(x.Trader.Offers), told}, [3]int{2, 2, 1})
			b.pass(2)
			b.EndTrade(p, e)
		} else {
			b.pass(2 * learnPause)
			equal(t, "level while the window is open", x.Trader.Level, int32(1))
			_, points = b.things()
			shop.trader.Traded(&x.Trader.Offers[0], true)
			trades++
			if _, more := b.things(); more-points < 8 || more-points > 11 {
				t.Errorf("%d points for the next trade", more-points)
			}
			b.EndTrade(p, e)
			b.pass(learnPause - 1)
			equal(t, "level just before it comes", x.Trader.Level, int32(1))
			b.pass(2)
			equal(t, "level and offers", [2]int{int(x.Trader.Level), len(x.Trader.Offers)}, [2]int{2, 2})
		}
		equal(t, "green particles, only for trades", b.pleased(e), trades)
		opens()
		b.EndTrade(p, e)
		b.pass(2 * learnPause)
		equal(t, "level without another trade", x.Trader.Level, int32(2))
	})
}

// TestVillagersWorkWhileTheyTrade has a customer who waits for goods that are sold out.
func TestVillagersWorkWhileTheyTrade(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		shop, told := &testShop{}, 0
		b.env.Shops = shop
		p, _ := b.join("Anna", 4.5, 64, 2.5)
		e, m, x := b.farmer(2.5, 2.5)
		b.still(m)
		x.stocked, x.Trader.Offers, x.Trader.XP = true, []item.Offer{{Uses: 5, MaxUses: 5}}, 1
		b.employ(e, "composter", geom.BlockPos{X: 1, Y: 64, Z: 2})
		equal(t, "trades", b.Trade(p, e), true)
		x.Trader.Changed = func() { told++ }
		b.until("it works", 2*workEvery+10, func() bool { return x.Mind.Worked != 0 })
		equal(t, "sold, and told to the customer", [2]int{int(x.Trader.Offers[0].Uses), told}, [2]int{0, 1})
		equal(t, "still serves", b.Serves(p, e), true)
	})
}
