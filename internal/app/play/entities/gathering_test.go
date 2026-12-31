package entities

import (
	"context"
	"math"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/spin"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// lives lets a day go by, one tick after the other.
func (b *lab) lives(sky *testSky, ticks int, each func()) {
	for range ticks {
		b.pass(1)
		if sky.day++; each != nil {
			each()
		}
	}
}

// bellGoer is a villager with the bell at 0 64 0, and never looks for another one.
func (b *lab) bellGoer(x, z float64) (*entity.Entity, *Villager) {
	e, _, v := b.villager(x, z)
	v.Mind.Bell = b.here(0, 64, 0)
	return e, v
}

// TestVillagersAtTheBell compares where villagers are at their bell with what the official server showed.
func TestVillagersAtTheBell(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		var n, near, close float64
		const rounds = 5
		away, strolls := 0, false
		for range rounds {
			sky.day = 8900
			var folk []*entity.Entity
			for _, at := range [][2]float64{{4.5, 0.5}, {-11.5, 0.5}, {0.5, 30.5}, {-39.5, -39.5}, {0.5, -55.5}, {20.5, 20.5}} {
				e, _ := b.bellGoer(at[0], at[1])
				folk = append(folk, e)
			}
			child, _ := b.bellGoer(50.5, 50.5)
			b.SetGrowth(child, -24000)
			b.lives(sky, 100+900, nil)
			b.lives(sky, 1000, func() {
				for _, e := range folk {
					far := math.Hypot(e.Body.Pos.X-0.5, e.Body.Pos.Z-0.5)
					if n++; far <= 6 {
						near++
					}
					if far <= 3 {
						close++
					}
					if far > 16 {
						t.Fatalf("%.1f blocks from the bell at %d", far, sky.day)
					}
				}
			})
			if between(child.Body.Pos, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}) > 16*16 {
				away++
			}
			sky.day = 11100
			b.lives(sky, 900, func() {
				for _, e := range folk {
					strolls = strolls || math.Hypot(e.Body.Pos.X-0.5, e.Body.Pos.Z-0.5) > 16
				}
			})
			for _, e := range append(folk, child) {
				b.exit(e, entity.Discarded)
			}
		}
		if near /= n; near < 0.65 || near > 0.92 { // officially .77
			t.Errorf("%.2f of the time up to 6 blocks from the bell", near)
		}
		if close /= n; close < 0.05 || close > 0.35 { // officially .16
			t.Errorf("%.2f of the time up to 3 blocks from the bell", close)
		}
		equal(t, "children keep away", away > rounds/2, true)
		equal(t, "they stroll away in the evening", strolls, true)
	})
}

// TestVillagersStopNearTheBell counts blocks along the axes, as the official server does.
func TestVillagersStopNearTheBell(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = 8990
		e, x := b.bellGoer(24.5, 0.5) // it gets there before those at the bell take their next walk
		b.lives(sky, 60, nil)
		equal(t, "on its way", x.day.now == Meet && e.Body.Pos.X < 24, true)
		begun, from := b.clock, e.Body.Pos
		b.until("at the bell", 250, func() bool { return steps(blockAt(e.Body.Pos), geom.BlockPos{Y: 64}) <= bellNear })
		if speed := math.Sqrt(between(from, e.Body.Pos)) / float64(b.clock-begun); speed < 0.13 || speed > 0.14 {
			t.Errorf("speed %.3f, want 0.138", speed)
		}
		b.pass(4)
		if far := steps(blockAt(e.Body.Pos), geom.BlockPos{Y: 64}); far < 5 || e.Logic.(*Mob).moving() {
			t.Errorf("goes on up to %d blocks from the bell", far)
		}
	})
}

// moving reports whether a being is on its way somewhere.
func (m *Mob) moving() bool { return m.mind.at < len(m.mind.way) }

// TestVillagersGiveBellsUp has villagers behind walls, one of whom gets out.
func TestVillagersGiveBellsUp(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = 8900
		b.place(18, 64, -2, 24, 67, 4, "stone")
		b.place(19, 64, -1, 23, 66, 3, "air")
		b.place(-24, 64, -2, -18, 67, 4, "stone")
		b.place(-23, 64, -1, -19, 66, 3, "air")
		b.place(-18, 64, 1, -18, 64, 1, "oak_door[half=lower,facing=east]")
		b.place(-18, 65, 1, -18, 65, 1, "oak_door[half=upper,facing=east]")
		_, shut := b.bellGoer(21.5, 1.5)
		e, free := b.bellGoer(-20.5, 1.5)
		rider, rides := b.bellGoer(8.5, 30.5)
		equal(t, "rides", b.Mount(rider, b.launch("oak_boat", 8.5, 64, 30.5)), true)
		b.lives(sky, 90, nil)
		equal(t, "keeps its bell before the meeting", shut.Mind.Bell.Dim != "", true)
		b.lives(sky, 300, nil)
		equal(t, "one without a way keeps its bell", shut.Mind.Bell.Dim != "", false)
		equal(t, "one behind a door keeps its bell", free.Mind.Bell.Dim != "", true)
		equal(t, "it is there", steps(blockAt(e.Body.Pos), geom.BlockPos{Y: 64}) <= 13, true)
		equal(t, "one in a boat keeps its bell", rides.Mind.Bell.Dim != "", true)
	})
}

// TestOthersKeepVillagersFromTheirWays counts how often villagers ask when somebody refuses every way, to a bell and to the bed of somebody else.
func TestOthersKeepVillagersFromTheirWays(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		r := &ranger{wants: Ways, refuse: true}
		b.env.Listener, b.Entities.hears = r, Ways
		sky.day = 9500
		e, x := b.bellGoer(20.5, 0.5)
		at := e.Body.Pos
		b.pass(2000)
		if n := len(r.asked); n < 50 || n > 2000/bellWait+5 {
			t.Errorf("asked %d times about the way to a bell", n)
		}
		equal(t, "keeps its bell where it stands", x.Mind.Bell.Dim != "" && between(e.Body.Pos, at) < 0.01, true)
		r.refuse = false
		b.until("at the bell", 300, func() bool { return steps(blockAt(e.Body.Pos), geom.BlockPos{Y: 64}) <= bellNear })
		b.exit(e, entity.Discarded)

		bed := geom.BlockPos{X: 20, Y: 64, Z: 4}
		b.villageBed(bed.X, bed.Y, bed.Z)
		b.occupy(b.rooms[0], bed, "true")
		equal(t, "somebody else has the bed", b.Places(b.level).Take(bed, b.claimed[homeClaim]), true)
		sky.day, r.refuse, r.asked = restFrom, true, nil
		_, _, x = b.villager(-19.5, 4.5)
		b.until("wants to see a bed", 4000, func() bool { return x.slumber.visits })
		r.asked = nil
		b.pass(2000)
		if n := len(r.asked); n < 50 || n > 250 { // strolls ask, too
			t.Errorf("asked %d times about the ways of a night", n)
		}
	})
}

// TestVillagesOnAnyNumberOfWorkers lets a village meet and go to bed in the real engine. With -race it finds out what thinks and writes at once.
func TestVillagesOnAnyNumberOfWorkers(t *testing.T) {
	run := func(t *testing.T, workers int) (hash string) {
		sky := &testSky{day: 8980}
		b, slots := newGolemWorld(t, "26.4.1", sky, "minecraft:plains")
		b.place(0, 64, 0, 0, 64, 0, "bell[attachment=floor,facing=north]")
		b.place(-40, 67, 20, -10, 67, 40, "stone")
		for i := range int32(24) {
			b.villageBed(6*(i%8)-20, 64, 8*(i/8)-30)
		}
		b.landArrives()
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
		var folk []*Villager
		for i := range 40 {
			_, _, x := b.villager(float64(i%8*8)-29.5, float64(i/8*9)-9.5)
			folk = append(folk, x)
		}
		e.AddEnd(system{"count", func(*tick.Tick) {
			skipped.Add(int64(tick.Period))
			switch sky.day++; sky.day {
			case 9300:
				sky.day = 12000
			case 12500:
				hash = b.hash()
				e.Stop("done")
			}
		}})
		if err := e.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		asleep, met := 0, 0
		for _, x := range folk {
			if x.slumber.asleep {
				asleep++
			}
			if x.meets.mingles > 0 {
				met++
			}
		}
		if asleep < 12 || asleep > 24 || met < 30 {
			t.Errorf("%d are asleep, %d were at the bell", asleep, met)
		}
		return hash
	}
	equal(t, "the same", run(t, 8), run(t, 1))
}
