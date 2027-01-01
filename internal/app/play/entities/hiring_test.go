package entities

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestVillagersTakeUpNoWork(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = 14000
		e, m, x := b.villager(5.75, 5.5)
		b.still(m)
		b.pass(dutyEvery) // until it knows that it is night
		b.place(7, 64, 5, 7, 64, 5, "composter")
		none := x.Job
		for _, c := range []struct {
			what string
			day  int64
			mood Alarm
		}{{"at night", 14000, NoAlarm}, {"in a raid", 2500, WaveFights}, {"for a wave", 2500, WaveComes}} {
			sky.day = c.day
			b.Alarm(e, c.mood, 1000)
			b.pass(3 * jobEvery)
			equal(t, "a job "+c.what, x.Job, none)
		}
		b.Alarm(e, NoAlarm, 0)
		b.until("a job by day", 3*jobEvery, func() bool { return x.Job != none })
	})
}

// TestNewVillagersAreHiredAtNight has a block beside villagers who have just appeared. On the official server most of them had the job within
// 20 ticks at night, and nobody got it later.
func TestNewVillagersAreHiredAtNight(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = 14000
		b.place(2, 64, 2, 2, 64, 2, "composter")
		const tries = 40
		hired := 0
		for range tries {
			e, _, x := b.villager(3.5, 3.5)
			b.pass(dutyEvery + 1)
			early := !b.jobless(x)
			b.pass(100)
			equal(t, "has a job", !b.jobless(x), early)
			if early {
				hired++
			}
			b.exit(e, entity.Discarded)
		}
		if hired < tries*6/10 || hired == tries { // officially 13 of 16
			t.Errorf("%d of %d were hired", hired, tries)
		}
	})
}

// pen keeps villagers near the block at 2 64 0, as they stroll about.
func (b *lab) pen() {
	b.place(-2, 64, -2, 5, 65, 2, "stone")
	b.place(-1, 64, -1, 4, 65, 1, "air")
}

func TestVillagersTakeUpWork(t *testing.T) {
	b, _ := newRealLab(t, 2)
	b.place(-32, 63, -32, 31, 63, 31, "stone")
	b.pen()
	_, m := b.put("villager", 0.5, 64, 0.5)
	x := m.Nature.(*Villager)
	x.Job = b.data.ID(professions, noJob)
	b.pass(jobEvery * 2)
	equal(t, "without a workplace", x.Job, b.data.ID(professions, noJob))
	b.place(2, 64, 0, 2, 64, 0, "composter")
	b.until("a job", 4*jobEvery, func() bool { return !b.jobless(x) })
	equal(t, "with one", x.Job, b.data.ID(professions, "minecraft:farmer"))
	_, other := b.put("villager", 3.5, 64, 0.5)
	y := other.Nature.(*Villager)
	y.Job = b.data.ID(professions, noJob)
	b.pass(jobEvery + 1)
	equal(t, "a second one at the same place", y.Job, b.data.ID(professions, noJob))
}

// TestVillagersWalkToWork has a block 12 blocks away, in a house or not.
func TestVillagersWalkToWork(t *testing.T) {
	for name, c := range map[string]struct {
		door  string
		hired bool
	}{"in the open": {"", true}, "behind a door": {"oak_door", true}, "behind an iron door": {"iron_door", false}, "behind a wall": {"stone", false}} {
		t.Run(name, func(t *testing.T) {
			inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
				if c.door != "" {
					b.place(12, 64, 0, 16, 66, 4, "stone")
					b.place(13, 64, 1, 15, 65, 3, "air")
					lower, upper := c.door, c.door
					if c.door != "stone" {
						lower, upper = c.door+"[half=lower,facing=east]", c.door+"[half=upper,facing=east]"
					}
					b.place(12, 64, 2, 12, 64, 2, lower)
					b.place(12, 65, 2, 12, 65, 2, upper)
				}
				b.place(14, 64, 2, 14, 64, 2, "loom")
				e, _, x := b.villager(2.5, 2.5)
				b.pass(claimEvery)
				equal(t, "wants to go there", x.Mind.Hope == b.here(14, 64, 2), c.hired)
				from := e.Body.Pos.X
				b.pass(40)
				if speed := (e.Body.Pos.X - from) / 40; c.hired && (speed < 0.12 || speed > 0.14) {
					t.Errorf("walks %.3f blocks per tick", speed)
				}
				b.quiet()
				b.pass(120)
				equal(t, "has a job", !b.jobless(x), c.hired)
				equal(t, "has offers", len(x.Trader.Offers) > 0, c.hired)
				equal(t, "is happy", b.shown("VILLAGER_HAPPY") == 1, c.hired)
			})
		})
	}
}

// TestWhereVillagersAreHired was compared with the official server. The first numbers are the place of the block, seen from the villager, the others
// where that stands in hundredths of a block from the middle of its own.
func TestWhereVillagersAreHired(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		for _, c := range []struct {
			x, y, z, dx, dz int32
			hired, works    bool
		}{
			{1, 0, 0, 0, 0, true, true}, {1, 0, 1, 0, 0, true, true}, {2, 0, 0, 0, 0, false, false}, {2, 0, 0, 45, 0, true, true},
			{1, 0, 0, -45, 0, true, true}, {1, 0, 1, -45, -45, false, false}, {2, 0, 1, 0, 0, false, false}, {2, 0, 0, 20, 0, true, false},
			{0, -1, 0, 0, 0, true, true}, {1, -1, 1, 0, 0, true, true}, {1, 1, 0, 0, 0, false, false}, {1, 1, 1, 0, 0, false, false},
			{0, 2, 0, 0, 0, false, false}, {1, 2, 0, 0, 0, false, false}, {0, -2, 0, 0, 0, false, true}, {2, -1, 0, 0, 0, false, false},
			{2, 1, 0, 0, 0, false, false}, {2, 0, 0, 5, 0, false, false}, {2, 0, 0, -5, 0, false, false}, {3, 0, 0, 0, 0, false, false},
		} {
			b.place(20, 64, 0, 30, 67, 10, "stone")
			b.place(20, 68, 0, 30, 72, 10, "air")
			at := geom.BlockPos{X: 25 + c.x, Y: 68 + c.y, Z: 5 + c.z}
			for _, employed := range []bool{false, true} {
				b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "loom")
				e, m := b.put("villager", 25.5+float64(c.dx)/100, 68, 5.5+float64(c.dz)/100)
				b.still(m)
				x := m.Nature.(*Villager)
				if employed {
					b.SetJob(e, b.data.ID(professions, "minecraft:shepherd"), 1)
					b.employ(e, "loom", at)
				}
				b.pass(2 * claimEvery)
				if employed {
					equal(t, fmt.Sprint("works at ", c), x.Mind.Worked != 0, c.works)
				} else {
					equal(t, fmt.Sprint("hired at ", c), !b.jobless(x), c.hired)
				}
				b.exit(e, entity.Discarded)
			}
		}
	})
}

// TestWhoLooksForWork has a block beside each of those who need none, or only one of another kind.
func TestWhoLooksForWork(t *testing.T) {
	for name, c := range map[string]struct {
		job   key.Key
		xp    int32
		baby  bool
		block string
		job2  key.Key
		is    bool
	}{
		"without a job":             {job: noJob, block: "loom", job2: "minecraft:shepherd", is: true},
		"without a job, but traded": {job: noJob, xp: 5, block: "loom", job2: noJob},
		"nitwit":                    {job: nitwit, block: "loom", job2: nitwit},
		"baby":                      {job: noJob, baby: true, block: "loom", job2: noJob},
		"new in its job":            {job: "minecraft:cleric", block: "loom", job2: "minecraft:shepherd", is: true},
		"used to its job":           {job: "minecraft:cleric", xp: 5, block: "loom", job2: "minecraft:cleric"},
		"looks for its own block":   {job: "minecraft:shepherd", xp: 5, block: "loom", job2: "minecraft:shepherd", is: true},
	} {
		t.Run(name, func(t *testing.T) {
			inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
				b.place(4, 64, 2, 4, 64, 2, c.block)
				e, m, x := b.villager(2.75, 2.5)
				b.still(m)
				b.SetJob(e, b.data.ID(professions, c.job), 1)
				if x.Trader.XP = c.xp; c.baby {
					m.Growth = -20000
				}
				b.pass(5 * claimEvery)
				equal(t, "its job", b.data.Reg[professions].Key(x.Job), c.job2)
				equal(t, "has the block", x.Mind.Site.Dim != "", c.is)
				equal(t, "wants it", x.Mind.Hope.Dim != "", false)
			})
		})
	}
}

// TestVillagersHopeAtNight keeps a block for one that waits for the morning.
func TestVillagersHopeAtNight(t *testing.T) {
	at := geom.BlockPos{X: 14, Y: 64, Z: 2}
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = 14000
		b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "loom")
		_, _, x := b.villager(2.5, 2.5)
		b.pass(2 * claimLate)
		equal(t, "what it wants", x.Mind.Hope.Pos, at)
		equal(t, "has no job", b.jobless(x), true)
		sky.day = 26500
		b.until("a job by day", 400, func() bool { return !b.jobless(x) })
	})
}

// TestTwoVillagersAndABlock lets only one of them have it.
func TestTwoVillagersAndABlock(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.place(14, 64, 2, 14, 64, 2, "loom")
		_, _, x := b.villager(2.5, 2.5)
		_, _, y := b.villager(2.5, 4.5)
		b.pass(400)
		equal(t, "one of them has a job", b.jobless(x) != b.jobless(y), true)
		equal(t, "tickets", b.taken(geom.BlockPos{X: 14, Y: 64, Z: 2}), 1)
		b.place(-10, 64, 2, -10, 64, 2, "composter")
		b.until("both have one", 400, func() bool { return !b.jobless(x) && !b.jobless(y) })
	})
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
	b, _ := newRealLab(t, 2)
	b.place(-32, 63, -32, 31, 63, 31, "stone")
	b.pen()
	b.env.Loot, b.env.Sky, b.env.Listener = tables, sky, g
	b.env.Clock = func(*tick.Level) int64 { return sky.day }
	tables.b, g.job = b, b.data.ID(professions, "minecraft:fisherman")
	e, m := b.put("villager", 0.5, 64, 0.5)
	x := m.Nature.(*Villager)
	x.Job = b.data.ID(professions, noJob)
	b.place(2, 64, 0, 2, 64, 0, "composter")
	b.pass(jobEvery * 2)
	equal(t, "a job that is refused", x.Job, b.data.ID(professions, noJob))
	g.refuses = false
	b.pass(jobEvery * 2)
	equal(t, "another job", x.Job, g.job)
	b.pass(jobEvery * 2)
	equal(t, "the same job later", x.Job, g.job)
	g.refuses = true
	b.ForgetTrades(e)
	equal(t, "refused offers", len(b.Trader(e).Offers), 0)
	b.ForgetTrades(e)
	g.refuses = false
	equal(t, "changed offers", [2]int32{int32(len(b.Trader(e).Offers)), x.Trader.Offers[0].MaxUses}, [2]int32{1, 99})
	b.employ(e, "composter", geom.BlockPos{X: 1, Y: 64, Z: 0})
	x.Trader.Offers[0].Uses, g.refuses, g.heard = 5, true, nil
	b.works(e)
	equal(t, "used up for ever", x.Trader.Offers[0].Uses, int32(5))
	g.refuses, sky.day = false, sky.day+restockPause
	b.works(e)
	equal(t, "filled up", x.Trader.Offers[0].Uses, int32(0))
	equal(t, "asked", fmt.Sprint(g.heard), "[true true]")
}

// TestVillagersWorkAtTheirOwnBlock has villagers without a job who have a ticket for the only block.
func TestVillagersWorkAtTheirOwnBlock(t *testing.T) {
	at := geom.BlockPos{X: 4, Y: 64, Z: 2}
	for name, begin := range map[string]func(b *lab, r *ranger, e *entity.Entity){
		"on its way there": func(b *lab, _ *ranger, e *entity.Entity) {
			equal(b.t, "a ticket", b.takes(e, villagerOf(e), hopeClaim, at), true)
		},
		"dismissed by others": func(b *lab, _ *ranger, e *entity.Entity) {
			b.until("a job", 2*jobEvery, func() bool { return !b.jobless(villagerOf(e)) })
			b.SetJob(e, b.data.ID(professions, noJob), 1)
		},
		"rewritten while others are asked": func(b *lab, r *ranger, e *entity.Entity) {
			r.change = func(any) {
				if err := b.Rewrite(e, b.Save(e)); err != nil {
					b.t.Error(err)
				}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
				r := &ranger{}
				b.env.Listener = r
				b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "loom")
				b.followPlaces()
				e, m, _ := b.villager(2.75, 2.5)
				m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
				begin(b, r, e)
				b.until("a job", 4*jobEvery, func() bool { return !b.jobless(villagerOf(e)) })
				asked := len(r.asked)
				b.pass(4 * jobEvery)
				equal(t, "asked again", len(r.asked), asked)
				equal(t, "its places of work", [2]Spot{villagerOf(e).Mind.Site, villagerOf(e).Mind.Hope}, [2]Spot{b.here(at.X, at.Y, at.Z)})
				equal(t, "tickets", b.taken(at), 1)
			})
		})
	}
}

// TestVillagersLoseTheirWorkOnce has a plugin that rewrites a villager when it hears that it has no job any more.
func TestVillagersLoseTheirWorkOnce(t *testing.T) {
	at := geom.BlockPos{X: 4, Y: 64, Z: 2}
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		r := &ranger{}
		b.env.Listener = r
		b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "loom")
		e, m, _ := b.villager(2.75, 2.5)
		m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
		b.until("a job", 4*jobEvery, func() bool { return !b.jobless(villagerOf(e)) })
		r.asked, r.change = nil, func(any) {
			if err := b.Rewrite(e, b.Save(e)); err != nil {
				t.Error(err)
			}
		}
		b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "air")
		b.pass(4 * claimEvery)
		equal(t, "asked", len(r.asked), 1)
		equal(t, "it has no job", b.jobless(villagerOf(e)), true)
		equal(t, "its place of work", villagerOf(e).Mind.Site, Spot{})
	})
}

// TestVillagersGiveUpHope has one who never gets to the block where it wants to work, and one beside it.
func TestVillagersGiveUpHope(t *testing.T) {
	at := geom.BlockPos{X: 20, Y: 64, Z: 2}
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "loom")
		b.followPlaces()
		far, _, x := b.villager(2.5, 2.5)
		_, _, y := b.villager(18.75, 2.5)
		for _, e := range b.of("villager") {
			e.Logic.(*Mob).Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
		}
		b.takes(far, x, hopeClaim, at)
		b.pass(claimLate - claimEvery)
		equal(t, "the way takes a while", x.Mind.Hope.Pos, at)
		equal(t, "a job of the other one", b.jobless(y), true)
		b.until("a job of the other one", 2*claimEvery+2*jobEvery, func() bool { return !b.jobless(y) })
		equal(t, "hope", x.Mind.Hope, Spot{})
	})
}

// TestJoblessVillagersAskNobody has no block to work at around a villager, who then does not have to know what others have claimed.
func TestJoblessVillagersAskNobody(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{day: 2500})
	e, m, x := b.villager(0.5, 0.5)
	_, _, y := b.villager(2.5, 0.5)
	y.Mind.Site = Spot{b.level.Dim.Key, geom.BlockPos{X: 20, Y: 64}}
	th := &thought{w: &worker{s: b.Entities, room: b.rooms[0]}, e: e, m: m, b: &e.Body}
	if n := testing.AllocsPerRun(10, func() { th.workplace(x) }); n > 0 {
		t.Errorf("%v allocations in a look for work", n)
	}
}

// TestThoseOfTheTradeComeFirst puts a composter next to a villager without a job, and has another one further away.
func TestThoseOfTheTradeComeFirst(t *testing.T) {
	for _, c := range []struct {
		name, job string
		x         float64
		locked    bool
		still     bool
		first     bool // the other one
	}{
		{"a farmer", farmer, 14.5, false, false, true}, {"a farmer far away", farmer, 30.5, false, false, false},
		{"a butcher", "minecraft:butcher", 14.5, false, false, false}, {"a farmer behind walls", farmer, 14.5, true, false, false},
		{"a farmer without a mind", farmer, 14.5, false, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
				b.followPlaces()
				if c.locked {
					b.place(13, 64, 1, 15, 66, 3, "stone")
					b.place(14, 64, 2, 14, 65, 2, "air")
				}
				e, m, x := b.villager(2.5, 2.5)
				o, n, y := b.villager(c.x, 2.5)
				b.SetJob(o, b.data.ID(professions, key.Key(c.job)), 1)
				y.Trader.XP = 5
				b.still(m)
				b.still(n)
				n.Still = c.still
				b.pass(50)
				y.search.next[hopeClaim] = o.Age + 1000 // it does not find that itself
				b.place(3, 64, 2, 3, 64, 2, "composter")
				b.until("somebody wants it", 300, func() bool { return y.Mind.Hope.Dim != "" || x.Mind.Site.Dim != "" })
				equal(t, "the other one is first", y.Mind.Hope.Dim != "", c.first)
				b.pass(100)
				equal(t, "work for the one without a job", b.jobless(villagerOf(e)), c.first)
			})
		})
	}
}

// TestHopeIsLeftToTheTrade has a villager on its way to work when a farmer comes along.
func TestHopeIsLeftToTheTrade(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.followPlaces()
		at := geom.BlockPos{X: 10, Y: 64, Z: 2}
		b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "composter")
		e, m, x := b.villager(2.5, 2.5)
		b.still(m)
		b.takes(e, x, hopeClaim, at)
		o, _, y := b.villager(4.5, 2.5)
		b.SetJob(o, b.data.ID(professions, farmer), 1)
		y.Trader.XP = 5
		b.until("the farmer has it", 100, func() bool { return y.Mind.Hope.Pos == at || y.Mind.Site.Pos == at })
		equal(t, "hope", x.Mind.Hope, Spot{})
	})
}

// TestChanceDecidesWhoGetsWork lets two of the same kind wait for a composter, again and again.
func TestChanceDecidesWhoGetsWork(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.followPlaces()
		first := 0
		for range 40 {
			e, m, x := b.villager(2.5, 2.5)
			o, n, y := b.villager(2.5, 4.5)
			b.still(m)
			b.still(n)
			b.pass(50)
			b.place(3, 64, 3, 3, 64, 3, "composter")
			b.until("one wants it", 3*claimEvery, func() bool { return !b.jobless(x) || !b.jobless(y) })
			if !b.jobless(x) {
				first++
			}
			b.place(3, 64, 3, 3, 64, 3, "air")
			b.exit(e, entity.Discarded)
			b.exit(o, entity.Discarded)
			b.pass(1)
		}
		if first < 5 || first > 35 {
			t.Errorf("the one that came first gets it %d of 40 times", first)
		}
	})
}
