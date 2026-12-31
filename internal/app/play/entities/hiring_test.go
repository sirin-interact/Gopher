package entities

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestVillagersTakeUpNoWork(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		e, m, x := b.villager(5.5, 5.5)
		m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
		b.place(7, 64, 5, 7, 64, 5, "composter")
		none := x.Job
		for what, begin := range map[string]func(){
			"at night":   func() { sky.day = 14000 },
			"in a raid":  func() { b.Alarm(e, WaveFights, 1000) },
			"for a wave": func() { b.Alarm(e, WaveComes, 1000) },
		} {
			begin()
			b.pass(3 * jobEvery)
			equal(t, "a job "+what, x.Job, none)
			b.Alarm(e, NoAlarm, 0)
			sky.day = 2500
		}
		b.until("a job by day", 3*jobEvery, func() bool { return x.Job != none })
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
	b, _ := newRealLab(t, 2)
	b.place(-32, 63, -32, 31, 63, 31, "stone")
	b.pen()
	b.env.Loot, b.env.Sky, b.env.Listener = tables, sky, g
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
				e, m, _ := b.villager(2.5, 2.5)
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
		e, m, _ := b.villager(2.5, 2.5)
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
		_, _, y := b.villager(18.5, 2.5)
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
