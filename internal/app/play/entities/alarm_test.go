package entities

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestVillagersRingTheBell(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, bell *bobberFeels) {
		e, _, x := b.villager(8.5, 8.5)
		x.Mind.Bell = Spot{b.level.Dim.Key, geom.BlockPos{Y: 64}}
		b.pass(100)
		equal(t, "rings without a reason", len(bell.at), 0)
		b.Alarm(e, WaveComes, 10000)
		away := 0.0
		b.until("rings four times", 3000, func() bool {
			if len(bell.at) > 0 {
				away = max(away, between(e.Body.Pos, middle(geom.BlockPos{Y: 64})))
			}
			return len(bell.at) >= 4
		})
		if away < 16 || bell.by != e || bell.at[0] != (geom.BlockPos{Y: 64}) {
			t.Errorf("it rings %v and goes %v away", bell.at, away)
		}
	})
}

// TestChildrenDoNotRingTheBell lets a child run around while a raid waits, also past its bell.
func TestChildrenDoNotRingTheBell(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, bell *bobberFeels) {
		child, m, x := b.villager(4.5, 4.5)
		m.Growth, x.Mind.Bell = -20000, b.here(0, 64, 0)
		b.Alarm(child, WaveComes, 2000)
		ran := 0
		for range 2000 {
			if b.pass(1); runs(child) {
				ran++
			}
		}
		if ran < 1000 || len(bell.at) > 0 {
			t.Errorf("a child runs for %d of 2000 ticks and rings the bell %d times", ran, len(bell.at))
		}
	})
}

func TestVillagersHide(t *testing.T) {
	for what, alarm := range map[string]Alarm{"raiders": WaveFights, "bell": BellRung} {
		t.Run(what, func(t *testing.T) {
			inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
				b.place(17, 64, -3, 23, 67, 3, "oak_planks")
				b.place(18, 64, -2, 22, 66, 2, "air")
				b.place(17, 64, 0, 17, 64, 0, "oak_door[facing=east,half=lower]")
				b.place(17, 65, 0, 17, 65, 0, "oak_door[facing=east,half=upper]")
				b.villageBed(21, 64, 1)
				inside := func(e *entity.Entity) bool {
					return e.Body.Pos.X > 18 && e.Body.Pos.X < 23 && math.Abs(e.Body.Pos.Z) < 3
				}
				var all []*entity.Entity
				for i := range 4 {
					e, m, _ := b.villager(0.5, float64(3*i)-4)
					if i == 3 {
						m.Growth = -20000
					}
					all = append(all, e)
					b.Alarm(e, alarm, 1200)
				}
				b.until("all are in the house", 600, func() bool { return !slices.ContainsFunc(all, func(e *entity.Entity) bool { return !inside(e) }) })
				for range 500 {
					if b.pass(1); slices.ContainsFunc(all, func(e *entity.Entity) bool { return !inside(e) }) {
						t.Fatal("somebody leaves the house")
					}
				}
				b.raidWatcher(20.5, 10.5) // nobody strolls without a player
				b.until("somebody leaves when it is over", 3000, func() bool { return slices.ContainsFunc(all, func(e *entity.Entity) bool { return !inside(e) }) })
			})
		})
	}
}

// TestWhereVillagersHide has beds that nobody has claimed, and those of the villagers themselves.
func TestWhereVillagersHide(t *testing.T) {
	bed := func(x, y int32) geom.BlockPos { return geom.BlockPos{X: x, Y: y} }
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.place(0, 64, 0, 0, 64, 0, "air") // or they stand on the bell
		for _, c := range []struct {
			what  string
			beds  []geom.BlockPos
			own   geom.BlockPos
			wants []geom.BlockPos // each of them for somebody
		}{
			{"close enough", []geom.BlockPos{bed(32, 64)}, geom.BlockPos{}, []geom.BlockPos{bed(32, 64)}},
			{"too far away", []geom.BlockPos{bed(34, 64)}, geom.BlockPos{}, []geom.BlockPos{{}}},
			{"the own one", []geom.BlockPos{bed(50, 64)}, bed(50, 64), []geom.BlockPos{bed(50, 64)}},
			{"the own one and one close by", []geom.BlockPos{bed(50, 64), bed(-20, 64)}, bed(50, 64), []geom.BlockPos{bed(-20, 64)}},
			{"some", []geom.BlockPos{bed(10, 64), bed(-13, 64), bed(25, 64)}, bed(10, 64), []geom.BlockPos{bed(10, 64), bed(-13, 64), bed(25, 64)}},
			{"above", []geom.BlockPos{bed(20, 84)}, geom.BlockPos{}, []geom.BlockPos{bed(20, 84)}},
			{"too far above", []geom.BlockPos{bed(20, 90)}, geom.BlockPos{}, []geom.BlockPos{{}}},
		} {
			for _, p := range c.beds {
				b.villageBed(p.X, p.Y, p.Z)
			}
			seen := map[geom.BlockPos]bool{}
			for range 30*len(c.wants) - 29 { // many push each other away
				e, m, x := b.villager(0.5, 0.5)
				m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
				if x.search.next[homeClaim] = 1000; c.own != (geom.BlockPos{}) {
					x.Mind.Home = Spot{b.level.Dim.Key, c.own}
				}
				b.Alarm(e, BellRung, 1000)
			}
			b.pass(2 * hideLooks)
			for _, e := range b.of("villager") {
				seen[e.Logic.(*Mob).Nature.(*Villager).alarm.shelter.Pos] = true
				b.exit(e, entity.Discarded)
			}
			for _, p := range c.wants {
				if !seen[p] || len(seen) != len(c.wants) {
					t.Errorf("%s: they run to %v", c.what, seen)
					break
				}
			}
			for _, p := range c.beds {
				b.place(p.X, p.Y, p.Z-1, p.X, p.Y, p.Z, "air")
			}
		}
	})
}

// TestVillagersBesideABedStay has another bed close by, to which nobody goes.
func TestVillagersBesideABedStay(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.villageBed(9, 64, 0)
		b.villageBed(-9, 64, 0)
		for range 10 {
			e, _, _ := b.villager(10.5, 1.5)
			b.Alarm(e, BellRung, 300)
			if b.pass(200); math.Sqrt(between(e.Body.Pos, geom.Vec3{X: 10.5, Y: 64, Z: 1.5})) > 0.1 {
				t.Fatalf("it goes to %v", e.Body.Pos)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestVillagersWithoutABedStandStill has a zombie come, somebody hurt them, and a bed appear in the end.
func TestVillagersWithoutABedStandStill(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.raidWatcher(0.5, 12.5) // or nobody would stroll
		var all []*entity.Entity
		for i := range 8 {
			e, _, _ := b.villager(float64(3*i)-10, 5.5)
			all = append(all, e)
		}
		b.until("somebody strolls", 1000, func() bool { return slices.ContainsFunc(all, moves) })
		for _, e := range all {
			b.Alarm(e, BellRung, 300)
		}
		b.until("all stand still", 200, func() bool { return !slices.ContainsFunc(all, moves) })
		stand := func(what string, ticks int) {
			t.Helper()
			for range ticks {
				if b.pass(1); slices.ContainsFunc(all, moves) {
					t.Fatal("somebody moves " + what)
				}
			}
		}
		stand("after the bell", 400)
		b.threat("zombie", 0.5, 8.5)
		stand("near a zombie", 60) // which burns in the sun
		b.exit(b.of("zombie")[0], entity.Discarded)
		b.Hurt(all[0], b.Damage("minecraft:cactus"), 1)
		stand("after it was hurt", 60)
		b.villageBed(0, 64, 20)
		b.pass(10)
		for i, e := range all {
			equal(t, fmt.Sprintf("villager %d sets out", i), moves(e), true)
		}
		b.until("somebody strolls again", 2000, func() bool {
			return slices.ContainsFunc(all, func(e *entity.Entity) bool {
				return e.Logic.(*Mob).Nature.(*Villager).mood(e) == NoAlarm && moves(e)
			})
		})
	})
}

// TestVillagersStandStillUntilTheyClaimABed has a free bed 50 blocks away, and later one 40 blocks away, which a villager can claim.
func TestVillagersStandStillUntilTheyClaimABed(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		e, _, x := b.villager(0.5, 5.5)
		b.villageBed(0, 64, 55)
		b.Alarm(e, BellRung, 300)
		b.pass(5)
		for range claimEvery * (claimPause + 2) {
			if b.pass(1); moves(e) || x.Mind.Home.Dim != "" {
				t.Fatal("it moves or has claimed a bed 50 blocks away")
			}
		}
		b.villageBed(0, 64, 45)
		b.until("it claims the bed", claimEvery*(claimPause+2), func() bool { return x.Mind.Home == b.here(0, 64, 45) })
		b.until("it is there", 400, func() bool { return x.mood(e) == NoAlarm && between(e.Body.Pos, geom.Vec3{X: 0.5, Y: 64, Z: 45.5}) < 9 })
	})
}

// TestVillagersInHidingAreNotAfraid has a zombie come close to a bed.
func TestVillagersInHidingAreNotAfraid(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.villageBed(9, 64, 0)
		e, _, x := b.villager(10.5, 1.5)
		b.Alarm(e, BellRung, 300)
		b.pass(10)
		b.threat("zombie", 10.5, 6.5)
		at := e.Body.Pos
		for range 280 {
			if b.pass(1); e.Body.Pos != at || x.fears.of != 0 {
				t.Fatalf("it is afraid of %d and goes to %v", x.fears.of, e.Body.Pos)
			}
		}
		b.until("it runs from the zombie after that", 60, func() bool { return x.fears.of != 0 && runs(e) })
	})
}

// TestVillagersRunFromBedToBed compares raiders with a bell, after which villagers stay at the first bed.
func TestVillagersRunFromBedToBed(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		beds := []geom.BlockPos{{X: 12, Y: 64}, {X: -12, Y: 64}, {Y: 64, Z: 12}, {Y: 64, Z: -12}}
		for _, p := range beds {
			b.villageBed(p.X, p.Y, p.Z)
		}
		for what, want := range map[Alarm]int{WaveFights: len(beds), BellRung: 1} {
			e, _, _ := b.villager(3.5, 3.5)
			b.Alarm(e, what, 2000)
			seen := map[int]bool{}
			for range 2000 {
				b.pass(1)
				if i := slices.IndexFunc(beds, func(p geom.BlockPos) bool { return between(middle(p), e.Body.Pos) < hideBeside*hideBeside }); i >= 0 {
					seen[i] = true
				}
			}
			equal(t, fmt.Sprintf("beds at alarm %d", what), len(seen), want)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestVillagersStayWhereOtherBedsAreFar has a second bed 28 blocks from the first one, which only a bell makes them run to.
func TestVillagersStayWhereOtherBedsAreFar(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		beds := []geom.BlockPos{{X: 13, Y: 64}, {X: -15, Y: 64}}
		for _, p := range beds {
			b.villageBed(p.X, p.Y, p.Z)
		}
		for what, want := range map[Alarm]bool{WaveFights: false, BellRung: true} {
			far := false
			for range 12 {
				e, _, _ := b.villager(12.5, 3.5)
				b.Alarm(e, what, 300)
				b.pass(290)
				far = far || between(middle(beds[1]), e.Body.Pos) < hideNear*hideNear
				b.exit(e, entity.Discarded)
			}
			equal(t, fmt.Sprintf("somebody runs to the far bed at alarm %d", what), far, want)
		}
	})
}

func TestVillagersDanceAfterAVictory(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.env.Listener = &villageRockets{}
		var folk []*entity.Entity
		for i := range 12 {
			e, _, _ := b.villager(float64(i%4*20)-30.5, float64(i/4*20)-20.5)
			folk = append(folk, e)
		}
		moved := func(ticks int) (n int) { // on average
			for range ticks {
				b.pass(1)
				for _, e := range folk {
					if moves(e) {
						n++
					}
				}
			}
			return n / len(folk)
		}
		// With a daily schedule even idle villagers stroll for about half the time.
		if n := moved(300); n > 165 {
			t.Errorf("they move for %d of 300 ticks without a victory", n)
		}
		for _, e := range folk {
			b.Alarm(e, RaidWon, 600)
		}
		if n := moved(600); n < 480 {
			t.Errorf("they move for %d of 600 ticks after a victory", n)
		}
		moved(100)
		if n := moved(300); n > 165 {
			t.Errorf("they move for %d of 300 ticks when all is over", n)
		}
	})
}

// TestVillagersGiveUpBeds has a bed behind a wall. They run as close to it as they can and live on after a while.
func TestVillagersGiveUpBeds(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.place(-8, 64, -8, 8, 66, 8, "glass")
		b.place(-7, 64, -7, 7, 66, 7, "air")
		b.villageBed(18, 64, 0)
		b.raidWatcher(-5.5, 5.5) // or nobody would stroll
		e, _, x := b.villager(-4.5, 0.5)
		b.Alarm(e, BellRung, 300)
		b.until("it is at the wall", 100, func() bool { return e.Body.Pos.X > 6 })
		b.pass(299 - 100)
		equal(t, "it hides", x.mood(e), BellRung)
		b.pass(101)
		equal(t, "it still hides", x.mood(e), NoAlarm)
		b.until("it goes away from the wall", 3000, func() bool { return e.Body.Pos.X < 4 })
	})
}

// TestRestingVillagersHide has a bell wake up villagers that rest because no player is near.
func TestRestingVillagersHide(t *testing.T) {
	for _, version := range versions {
		b := drowsyLab(t, version)
		set := b.rooms[0].set
		b.farmLand(4)
		b.rooms[0].settle(b.Entities, set)
		b.join("Anna", -20.5, 64, 0.5)
		e, m := b.put("villager", 25.5, 64, 0.5)
		b.pass(3 * perSecond)
		equal(t, version+": it rests", b.rests(m), true)
		b.villageBed(40, 64, 0)
		b.Alarm(e, BellRung, 300)
		b.until(version+": it is at the bed", 200, func() bool { return between(middle(geom.BlockPos{X: 40, Y: 64}), e.Body.Pos) < hideNear*hideNear })
		b.until(version+": it rests again", 400, func() bool { return b.rests(m) })
	}
}

func moves(e *entity.Entity) bool { return math.Hypot(e.Body.Vel.X, e.Body.Vel.Z) > 0.01 }

// TestChildrenHide has nobody grown up close by: children know themselves where to go.
func TestChildrenHide(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.villageBed(9, 64, 0)
		child, m, x := b.villager(0.5, 0.5)
		m.Growth = -20000
		hidden := func() bool { return between(child.Body.Pos, middle(geom.BlockPos{X: 9, Y: 64})) < hideNear*hideNear }
		b.Alarm(child, WaveFights, 1000)
		b.until("it hides", 200, hidden)
		for range 500 {
			if b.pass(1); !hidden() {
				t.Fatalf("it leaves its shelter %v and goes to %v", x.alarm.shelter, child.Body.Pos)
			}
		}
	})
}

func TestBellsChangeNothingInRaids(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		e, _, x := b.villager(5.5, 5.5)
		b.Alarm(e, WaveComes, 30)
		b.Alarm(e, BellRung, 300)
		equal(t, "a bell in a raid", x.mood(e), WaveComes)
		b.pass(31)
		equal(t, "after a while", x.mood(e), NoAlarm)
		b.Alarm(e, BellRung, 300)
		equal(t, "a bell", x.mood(e), BellRung)
		b.Alarm(e, WaveFights, 30)
		equal(t, "raiders", x.mood(e), WaveFights)
	})
}

// villageRockets are the rockets that appear, with those who have started them.
type villageRockets struct {
	Quiet
	all []*entity.Entity
	by  []*entity.Entity
}

func (x *villageRockets) Launching(e, by *entity.Entity) bool {
	x.all, x.by = append(x.all, e), append(x.by, by)
	return true
}

func TestVillagersCelebrate(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		rockets := &villageRockets{}
		b.env.Listener = rockets
		b.place(-20, 70, -20, -1, 70, 20, "stone")
		var under, open []*entity.Entity
		for i := range 10 {
			e, m, _ := b.villager(-10.5, float64(2*i)-9)
			o, n, _ := b.villager(10.5, float64(2*i)-9)
			for _, m := range []*Mob{m, n} {
				m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
			}
			under, open = append(under, e), append(open, o)
		}
		b.audience.near = nil
		b.pass(300)
		equal(t, "cheers without a victory", b.heard("minecraft:entity.villager.celebrate")+len(rockets.all), 0)
		for _, e := range append(under, open...) {
			b.Alarm(e, RaidWon, 600)
		}
		b.audience.near = nil
		b.pass(900)
		if n := b.heard("minecraft:entity.villager.celebrate"); n < 60 || n > 200 {
			t.Errorf("%d cheers in 600 ticks", n)
		}
		if n := len(rockets.all); n < 10 || n > 60 || n != b.heard("minecraft:entity.firework_rocket.launch") {
			t.Errorf("%d rockets in 600 ticks", n)
		}
		if s, _ := findSound(b.audience.near, "minecraft:entity.firework_rocket.launch"); s.Source != sourceAmbient {
			t.Errorf("rockets start with the source %d", s.Source)
		}
		flights := map[int32]bool{}
		for i, e := range rockets.all {
			by, x := rockets.by[i], e.Logic.(*Projectile)
			if !slices.Contains(open, by) || x.Owner != by.UUID {
				t.Fatalf("a rocket of a villager at %v", by.Body.Pos)
			}
			about := b.compoundPart(x.Item, rocketPart)
			flights[number(about, "flight_duration", 0)] = true
			stars, _ := about.List("explosions")
			if stars.Len() != 1 {
				t.Fatalf("a rocket with %v", about)
			}
			star := stars.Items[0].(*nbt.Compound)
			shape, _ := star.String("shape")
			colors, _ := star.Get("colors")
			if list, _ := colors.([]int32); shape != "burst" || len(list) != 1 || !slices.Contains(starColors[:], list[0]) {
				t.Fatalf("a rocket with %v", about)
			}
		}
		equal(t, "ways to fly", len(flights), rocketMore)
	})
}

func findSound(list []out.Message, name key.Key) (*out.Sound, bool) {
	for _, m := range list {
		if x, ok := m.(*out.Sound); ok && x.Name == name {
			return x, true
		}
	}
	return &out.Sound{}, false
}

func TestVillagersSweat(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		e, _, _ := b.villager(5.5, 5.5)
		for alarm, want := range map[Alarm]bool{NoAlarm: false, WaveComes: true, WaveFights: true, BellRung: false} {
			b.Alarm(e, alarm, 3000)
			b.audience.watchers = nil
			b.pass(3000)
			if n := b.shown("VILLAGER_SWEAT"); (n > 0) != want || n > 60 {
				t.Errorf("alarm %d: it sweats %d times", alarm, n)
			}
			b.Alarm(e, NoAlarm, 0)
		}
	})
}
