package entities

import (
	"context"
	"math"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/play/places"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/spin"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// inWideLand runs a test in every version, on flat land of 18 by 18 chunks.
func inWideLand(t *testing.T, test func(t *testing.T, b *lab)) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			b := newPackLab(t, v, &testSky{day: 2500})
			b.farmLand(9)
			test(t, b)
		})
	}
}

// ownedBed puts a bed that belongs to somebody.
func (b *lab) ownedBed(x, z int32) {
	b.t.Helper()
	b.villageBed(x, 64, z)
	b.pass(1)
	equal(b.t, "takes a bed", b.Places(b.level).Take(geom.BlockPos{X: x, Y: 64, Z: z}, ^places.Kinds(0)), true)
}

// setsOut lets a being begin a goal so many times and returns how far it wants to go each time.
func (b *lab) setsOut(e *entity.Entity, g goal, tries int) (all []geom.Vec3) {
	e.Body.OnGround = true
	for range tries {
		t := b.shoreThought(e)
		if !g.begin(t) {
			continue
		}
		if g.run != nil {
			g.run(t)
		}
		if t.walking() {
			to := middle(t.m.mind.way[len(t.m.mind.way)-1])
			all = append(all, geom.Vec3{X: to.X - e.Body.Pos.X, Z: to.Z - e.Body.Pos.Z})
			t.halt()
		}
	}
	return all
}

func goalCalled(t *testing.T, m *Mob, name string) goal {
	t.Helper()
	i := slices.IndexFunc(m.kind.goals, func(g goal) bool { return g.name == name })
	if i < 0 {
		t.Fatalf("no goal %s", name)
	}
	return m.kind.goals[i]
}

// leadsTo reports whether all ways lead to the side of a section up to ahead sections away that is so many closer to a village in the west.
func leadsTo(all []geom.Vec3, at geom.Vec3, ahead int32) bool {
	next := blockAt(at).X>>4 - ahead
	return !slices.ContainsFunc(all, func(d geom.Vec3) bool {
		for z := -min(ahead, next); z <= min(ahead, next); z++ {
			if x, z := float64(next*16+8)-at.X, float64(z*16+8)-at.Z; (d.X*x+d.Z*z)/math.Hypot(x, z) > -1.5 { // a way ends in the middle of a block
				return false
			}
		}
		return true
	})
}

func TestIronGolemsSetOutForHome(t *testing.T) {
	inWideLand(t, func(t *testing.T, b *lab) {
		e, m := b.put("iron_golem", 40.5, 64, 8.5)
		g := goalCalled(t, m, "move_back_to_village")
		b.villageBed(8, 64, 8)
		b.pass(1)
		equal(t, "ways to a free bed", len(b.setsOut(e, g, 500)), 0)
		b.ownedBed(8, 8)
		for x, want := range map[float64]bool{8.5: false, 31.5: false, 32.5: true, 72.5: true, 127.5: true, 128.5: false} {
			b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: x, Y: 64, Z: 8.5}})
			all := b.setsOut(e, g, 500)
			if len(all) > 0 != want || !leadsTo(all, e.Body.Pos, 2) {
				t.Errorf("from %v it goes %v", x, all)
			}
		}
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 72.5, Y: 64, Z: 8.5}})
		e.Riders = append(e.Riders, 1)
		equal(t, "ways with a rider", len(b.setsOut(e, g, 500)), 0)
	})
}

// TestIronGolemsPatrol has the share of their walks that lead to the side where a bed is.
func TestIronGolemsPatrol(t *testing.T) {
	inWideLand(t, func(t *testing.T, b *lab) {
		e, m := b.put("iron_golem", 8.5, 64, 8.5)
		g := goalCalled(t, m, "golem_random_stroll_in_village")
		towards := func() float64 {
			all, n := b.setsOut(e, g, 400*patrolRests), 0
			for _, d := range all {
				if d.X > 0 {
					n++
				}
			}
			if len(all) < 300 {
				t.Fatalf("only %d walks", len(all))
			}
			return float64(n) / float64(len(all))
		}
		b.villageBed(40, 64, 8)
		b.pass(1)
		if s := towards(); s < 0.4 || s > 0.6 {
			t.Errorf("%.2f of the walks lead to a free bed", s)
		}
		b.ownedBed(40, 8)
		if s := towards(); s < 0.7 || s > 0.9 {
			t.Errorf("%.2f of the walks lead to a bed of somebody", s)
		}
	})
}

func TestVillagersSetOutForHome(t *testing.T) {
	inWideLand(t, func(t *testing.T, b *lab) {
		b.ownedBed(8, 8)
		e, _, x := b.villager(40.5, 8.5)
		g := villagerReturns(6)
		for _, c := range []struct {
			x    float64
			now  Duty
			bed  bool
			want bool
		}{
			{8.5, Idle, false, false}, {31.5, Idle, false, false}, {32.5, Idle, false, true}, {127.5, Idle, false, true}, {128.5, Idle, false, false}, {72.5, Idle, true, true}, {72.5, Play, false, true},
			{72.5, Work, false, false}, {72.5, Meet, false, false}, {31.5, Rest, false, false}, {32.5, Rest, false, true}, {111.5, Rest, false, true}, {112.5, Rest, false, false}, {72.5, Rest, true, false},
		} {
			b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: c.x, Y: 64, Z: 8.5}})
			x.day.now, x.Mind.Home, e.Age = c.now, Spot{}, 20*homeLooks-int32(e.ID)
			if c.bed {
				x.Mind.Home = b.here(100, 64, 100)
			}
			all, ahead := b.setsOut(e, g, 3000), int32(2)
			if c.now == Rest {
				ahead = 1
			}
			if len(all) > 0 != c.want || !leadsTo(all, e.Body.Pos, ahead) {
				t.Errorf("%+v: it goes %v", c, all)
			}
		}
	})
}

// TestVillagersHurryHomeAtNight has the share of their walks that end in a section closer to the village. By night they look at more places.
func TestVillagersHurryHomeAtNight(t *testing.T) {
	inWideLand(t, func(t *testing.T, b *lab) {
		b.ownedBed(8, 8)
		e, _, x := b.villager(72.5, 8.5)
		for now, share := range map[Duty][2]float64{Idle: {0.05, 0.2}, Rest: {0.5, 0.75}} {
			x.day.now, x.Mind.Home, e.Age = now, Spot{}, 20*homeLooks-int32(e.ID)
			all, closer := b.setsOut(e, villagerReturns(6), 20000), 0
			for _, d := range all {
				if e.Body.Pos.X+d.X < 64 {
					closer++
				}
			}
			if s := float64(closer) / float64(len(all)); len(all) < 100 || s < share[0] || s > share[1] {
				t.Errorf("%v: %.2f of %d walks end in a closer section", now, s, len(all))
			}
		}
	})
}

// TestIronGolemsGoHome has iron golems far from a village and from all players, who walk to it and stay.
func TestIronGolemsGoHome(t *testing.T) {
	inWideLand(t, func(t *testing.T, b *lab) {
		b.ownedBed(8, 8)
		var golems [2]*entity.Entity
		for i := range golems {
			e, m := b.put("iron_golem", 72.5, 64, float64(i*8)+4.5)
			golems[i], m.Nature.(*IronGolem).Built = e, i == 1
		}
		b.goHome(golems[:])
	})
}

// TestVillagersGoBackToTheirVillage has villagers on all sides of a village, so that none stops to talk to another.
func TestVillagersGoBackToTheirVillage(t *testing.T) {
	inWideLand(t, func(t *testing.T, b *lab) {
		b.ownedBed(8, 8)
		var folk [6]*entity.Entity
		for i, at := range [len(folk)][2]float64{{120.5, 8.5}, {8.5, 120.5}, {-100.5, 8.5}, {8.5, -100.5}, {120.5, 120.5}, {-100.5, -100.5}} {
			e, _, x := b.villager(at[0], at[1])
			folk[i], x.Job = e, b.data.ID("minecraft:villager_profession", nitwit)
		}
		b.goHome(folk[:])
	})
}

// goHome waits until beings are in the village around 8 8 and sees that they stay close by.
func (b *lab) goHome(all []*entity.Entity) {
	b.t.Helper()
	at := func(e *entity.Entity, stray float64) bool {
		p := e.Body.Pos
		return p.X >= -16-stray && p.X < 32+stray && p.Z >= -16-stray && p.Z < 32+stray
	}
	came := map[*entity.Entity]bool{}
	b.until("all in the village", 24000, func() bool {
		for _, e := range all {
			came[e] = came[e] || at(e, 0)
		}
		return !slices.ContainsFunc(all, func(e *entity.Entity) bool { return !came[e] })
	})
	for range 200 {
		b.pass(20)
		for i, e := range all {
			if !at(e, 24) {
				b.t.Fatalf("number %d leaves the village to %v", i, e.Body.Pos)
			}
		}
	}
}

func TestHomingOnAnyNumberOfWorkers(t *testing.T) {
	run := func(t *testing.T, workers int) (hash string) {
		b := newPackLab(t, "26.4.1", &testSky{day: 13000})
		slots := b.farmLand(9)
		for x := int32(-40); x <= 40; x += 16 {
			b.ownedBed(x, 8)
		}
		pool := work.NewPool(workers)
		defer pool.Close()
		var skipped atomic.Int64 // so that nobody waits for the next tick
		now := func() time.Duration { return clock.Now() + time.Duration(skipped.Load()) }
		e := tick.New(tick.Options{
			Clock: tick.Clock{Now: now, Pause: func() { spin.Pause(1) }}, Pool: pool, Plugins: &fake.Plugins{}, Slots: slots,
			Online: func() int { return 0 }, Log: testLog{t},
		})
		e.AddLevel(b.level)
		b.Install(e, workers)
		for i := range 120 {
			b.put([]string{"iron_golem", "villager"}[i%2], float64(i%15*18)-126.5, 64, float64(i/15*32)-111.5)
		}
		done := 0
		e.AddEnd(system{"count", func(*tick.Tick) {
			skipped.Add(int64(tick.Period))
			if done++; done == 300 {
				hash = b.hash()
				e.Stop("done")
			}
		}})
		if err := e.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		return hash
	}
	equal(t, "the same", run(t, 8), run(t, 1))
}
