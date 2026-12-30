package entities

import (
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
				e, _, x := b.villager(0.5, 0.5)
				if x.search.next[homeClaim] = 1000; c.own != (geom.BlockPos{}) {
					x.Mind.Home = Spot{b.level.Dim.Key, c.own}
				}
				b.Alarm(e, BellRung, 1000)
			}
			b.pass(2 * hideLooks)
			for _, e := range b.of("villager") {
				seen[e.Logic.(*Mob).Nature.(*Villager).alarm.shelter] = true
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
