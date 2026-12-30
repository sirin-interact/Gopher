package entities

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// inVillages runs a test in every version, by day on a meadow with a bell in its middle.
func inVillages(t *testing.T, test func(t *testing.T, b *lab, sky *testSky, bell *bobberFeels)) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			sky, bell := &testSky{day: 2500}, &bobberFeels{}
			b := newPackLab(t, v, sky)
			b.farmLand(4)
			b.SetFeeling(bell)
			b.place(0, 64, 0, 0, 64, 0, "bell[attachment=floor,facing=north]")
			test(t, b, sky, bell)
		})
	}
}

// villageBed puts a bed with its head at a place.
func (b *lab) villageBed(x, y, z int32) {
	b.place(x, y, z, x, y, z, "red_bed[part=head,facing=south]")
	b.place(x, y, z-1, x, y, z-1, "red_bed[part=foot,facing=south]")
}

func (b *lab) villager(x, z float64) (*entity.Entity, *Mob, *Villager) {
	e, m := b.put("villager", x, 64, z)
	return e, m, m.Nature.(*Villager)
}

func TestVillagersClaim(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		here := func(x, y, z int32) Spot { return Spot{b.level.Dim.Key, geom.BlockPos{X: x, Y: y, Z: z}} }
		b.villageBed(20, 64, 0)
		b.place(-22, 64, -2, -18, 67, 2, "stone")
		b.villageBed(-20, 65, 0) // nobody gets there
		first, m, x := b.villager(2.5, 2.5)
		_, n, y := b.villager(3.5, 3.5)
		for _, m := range []*Mob{m, n} { // work has to be close by
			m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
		}
		b.until("claims", 200, func() bool { return x.claims[claimBell].Dim != "" && y.claims[claimBell].Dim != "" })
		b.until("a bed", 200, func() bool { return x.claims[claimHome].Dim != "" || y.claims[claimHome].Dim != "" })
		b.pass(400)
		homes := []Spot{x.claims[claimHome], y.claims[claimHome]}
		if !slices.Contains(homes, here(20, 64, 0)) || !slices.Contains(homes, Spot{}) {
			t.Errorf("two villagers and a bed: %v", homes)
		}
		equal(t, "a bell for both", x.claims[claimBell] == here(0, 64, 0) && y.claims[claimBell] == x.claims[claimBell], true)

		b.villageBed(24, 64, 0)
		b.until("a bed for each", 1000, func() bool { return x.claims[claimHome].Dim != "" && y.claims[claimHome].Dim != "" })
		b.place(3, 64, 2, 3, 64, 2, "loom")
		b.until("work", 200, func() bool { return x.claims[claimWork] == here(3, 64, 2) || y.claims[claimWork] == here(3, 64, 2) })

		c := b.Save(first)
		for i, name := range claimNames {
			got, _ := readSpot(must(farmMemory(c, name).Compound("value")))
			equal(t, name+" is saved", got, x.claims[i])
		}
		other, err := b.Load(c)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "a file gives back", ClaimsOf(other), x.claims)
		if err := b.Rewrite(first, c.Put("Brain", nbt.NewCompound())); err != nil {
			t.Fatal(err)
		}
		equal(t, "without memories", ClaimsOf(first), [claimKinds]Spot{})

		b.place(-2, 64, -2, 30, 65, 4, "air")
		b.pass(2 * claimEvery)
		equal(t, "nothing is left", ClaimsOf(first), [claimKinds]Spot{})
		equal(t, "of the other one either", y.claims, [claimKinds]Spot{})
	})
}

func must[T any](v T, _ bool) T { return v }

// TestVillagersClaimAtOnce lets two villagers choose the same bed and the same bell in one tick.
func TestVillagersClaimAtOnce(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		first, m, x := b.villager(2.5, 2.5)
		second, n, y := b.villager(3.5, 3.5)
		for kind, want := range map[int]Spot{claimHome: {}, claimBell: {b.level.Dim.Key, geom.BlockPos{Y: 64}}} {
			d := &deed{at: middle(geom.BlockPos{Y: 64}), n: float32(kind)}
			takesClaim(b.Entities, first, m, d)
			takesClaim(b.Entities, second, n, d)
			equal(t, "the first one has it", x.claims[kind], Spot{b.level.Dim.Key, geom.BlockPos{Y: 64}})
			equal(t, claimNames[kind]+" of the second one", y.claims[kind], want)
		}
		for range 40 {
			e, m, _ := b.villager(2.5, 2.5)
			takesClaim(b.Entities, e, m, &deed{at: middle(geom.BlockPos{Y: 64}), n: claimBell})
		}
		equal(t, "villagers with the bell", b.claims(claimBell, geom.BlockPos{Y: 64}), 32)
	})
}

// claims returns how many villagers have claimed a place.
func (b *lab) claims(kind int, at geom.BlockPos) (n int) {
	for _, e := range b.of("villager") {
		if ClaimsOf(e)[kind] == (Spot{b.level.Dim.Key, at}) {
			n++
		}
	}
	return n
}

func TestVillagersShareBells(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		near, far := geom.BlockPos{Y: 64}, geom.BlockPos{X: 20, Y: 64}
		b.place(far.X, far.Y, far.Z, far.X, far.Y, far.Z, "bell")
		for i := range 40 {
			_, m, _ := b.villager(float64(i%8)-3.5, float64(i/8)+2.5)
			m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
		}
		b.until("a bell for all", 1000, func() bool { return b.claims(claimBell, near)+b.claims(claimBell, far) == 40 })
		equal(t, "villagers with the closest bell", b.claims(claimBell, near), 32)
	})
}

func TestChildrenClaimNoBell(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, bell *bobberFeels) {
		e, m, x := b.villager(2.5, 2.5)
		m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
		m.Growth = -20000
		b.villageBed(5, 64, 5)
		b.until("a bed", 200, func() bool { return x.claims[claimHome].Dim != "" })
		b.Alarm(e, WaveComes, 1000)
		b.pass(1000)
		equal(t, "a bell of a child", x.claims[claimBell], Spot{})
		x.claims[claimBell] = Spot{b.level.Dim.Key, geom.BlockPos{Y: 64}} // by a command
		b.Alarm(e, WaveComes, 1000)
		b.pass(1000)
		equal(t, "a child rings", len(bell.at), 0)
		x.claims[claimBell], m.Growth = Spot{}, 0
		b.until("a bell", 1000, func() bool { return x.claims[claimBell].Dim != "" })
	})
}

// TestVillagersClaimAbove has places on top of a flight of steps, up to where the official server finds them.
func TestVillagersClaimAbove(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.place(0, 64, 0, 0, 64, 0, "air")
		for y := range int32(30) {
			b.place(4+y, 64+y, -1, 36, 64+y, 1, "stone")
		}
		b.place(35, 94, 0, 35, 94, 0, "bell")
		_, m, x := b.villager(0.5, 0.5)
		m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false) // or it walks out of the reach of the bell
		b.until("a bell far above", 200, func() bool { return x.claims[claimBell].Pos == geom.BlockPos{X: 35, Y: 94} })
	})
}

// villageSky has a day only in the overworld.
type villageSky struct{ *testSky }

func (s villageSky) DayTime(l *tick.Level) int64 {
	if l.Dim.Key != "minecraft:overworld" {
		return 0
	}
	return s.day
}

func TestVillagersLiveByTheOverworld(t *testing.T) {
	for _, v := range versions {
		for i, dimension := range []key.Key{"minecraft:the_nether", "minecraft:the_end"} {
			t.Run(v+" "+string(dimension), func(t *testing.T) {
				sky := &testSky{day: 14000}
				b := newPackLab(t, v, sky)
				b.env.Sky = villageSky{sky}
				b.level = b.addLevel(dimension, int16(i+1))
				b.blocks.Fill(7, 64, 5, 7, 64, 5, "composter")
				_, m, x := b.villager(5.5, 5.5)
				m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
				none := x.Job
				b.pass(3 * jobEvery)
				equal(t, "a job at night", x.Job, none)
				sky.day = 2500
				b.until("a job by day", 3*jobEvery, func() bool { return x.Job != none })

				x.stocked, x.Trader.Offers = true, []item.Offer{{MaxUses: 9}}
				for _, c := range []struct {
					day  int64
					want int32
				}{{2600, 0}, {4900, 5}, {5100, 0}, {9000, 5}, {26500, 0}, {28000, 5}, {29000, 0}} {
					sky.day, x.Trader.Offers[0].Uses = c.day, 5
					b.pass(stockEvery)
					equal(t, "uses of an offer at "+strconv.FormatInt(c.day, 10), x.Trader.Offers[0].Uses, c.want)
				}

				world := &tick.Level{Dim: &world.Dimension{Key: "test:world", Type: b.data.ID("minecraft:dimension_type", "minecraft:overworld")}}
				equal(t, "rest in another world with days", b.resting(world), true)
			})
		}
	}
}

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

func TestVillagersRingTheBell(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, bell *bobberFeels) {
		e, _, x := b.villager(8.5, 8.5)
		x.claims[claimBell] = Spot{b.level.Dim.Key, geom.BlockPos{Y: 64}}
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
				if x.rests = 1000; c.own != (geom.BlockPos{}) {
					x.claims[claimHome] = Spot{b.level.Dim.Key, c.own}
				}
				b.Alarm(e, BellRung, 1000)
			}
			b.pass(2 * hideLooks)
			for _, e := range b.of("villager") {
				seen[e.Logic.(*Mob).Nature.(*Villager).shelter] = true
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
				t.Fatalf("it leaves its shelter %v and goes to %v", x.shelter, child.Body.Pos)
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

// villageGifts takes note of what is thrown.
type villageGifts struct {
	Quiet
	items []*entity.Entity
	what  item.Stack // the last one
}

func (x *villageGifts) Appearing(e *entity.Entity, st item.Stack) bool {
	x.items, x.what = append(x.items, e), st
	return true
}

func TestHeroesGetGifts(t *testing.T) {
	gifts := map[string]string{
		"armorer": "chainmail", "butcher": "cooked", "cartographer": "map paper", "cleric": "redstone lapis", "farmer": "bread pumpkin_pie cookie", "fisherman": "cod salmon",
		"fletcher": "arrow", "leatherworker": "leather", "librarian": "book", "mason": "clay", "shepherd": "wool", "toolsmith": "stone_", "weaponsmith": "stone_axe golden_axe iron_axe",
		"none": "wheat_seeds", "nitwit": "wheat_seeds", "baby": "poppy",
	}
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		given := &villageGifts{}
		b.env.Listener = given
		p, _ := b.join("Anna", 3.5, 64, 0.5)
		b.SetMode(p, Creative)
		hero := Effect{ID: b.data.ID(effectTypes, "minecraft:hero_of_the_village"), Ticks: Endless}
		for job, words := range gifts {
			e, m, x := b.villager(0.5, 3.5)
			m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
			if job == "baby" {
				m.Growth = -20000
			} else {
				b.SetJob(e, b.data.ID(professions, key.MC(job)), 1)
			}
			b.pass(700)
			equal(t, "gifts for nobody", len(given.items), 0)
			b.AddEffect(p.Entity, hero, ByUnknown, nil)
			b.pass(giftFirst - 1)
			equal(t, "gifts too soon", len(given.items), 0)
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 6.5, Y: 64, Z: 0.5}})
			b.pass(100)
			equal(t, "gifts for a hero farther away", len(given.items), 0)
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 3.5, Y: 64, Z: 0.5}})
			sky.day = 14000
			b.pass(100)
			equal(t, "gifts at night", len(given.items), 0)
			if sky.day = 2500; job == "none" {
				b.Alarm(e, WaveFights, 100)
				b.pass(100)
				equal(t, "gifts in a raid", len(given.items), 0)
			}
			b.until("a gift of a "+job, 5, func() bool { return x.gift > 1 })
			what := string(b.data.Reg[itemTypes].Key(given.what.Item))
			if len(given.items) == 0 {
				equal(t, "who may give nothing", job, "fletcher") // the table says so
			} else if given.items[0].Logic.(*Item).Thrower != e.UUID || !slices.ContainsFunc(strings.Fields(words), func(w string) bool { return strings.Contains(what, w) }) {
				t.Errorf("a %s throws %s", job, what)
			}
			if x.gift < giftPause-10 || x.gift > giftPause+giftMore {
				t.Errorf("the next gift after %d ticks", x.gift)
			}
			for _, o := range given.items {
				b.exit(o, entity.Discarded)
			}
			given.items = nil
			b.exit(e, entity.Discarded)
			b.RemoveEffect(p.Entity, hero.ID, ByUnknown)
		}
	})
}

// TestVillagersForgetWhatIsOutOfReach has villagers who were carried away from their village, and beds that nobody gets to.
func TestVillagersForgetWhatIsOutOfReach(t *testing.T) {
	for name, was := range map[string]func(b *lab) Spot{
		"far away":           func(b *lab) Spot { return Spot{b.level.Dim.Key, geom.BlockPos{X: 900, Y: 64, Z: 3}} },
		"in another land":    func(*lab) Spot { return Spot{"minecraft:the_nether", geom.BlockPos{X: 6, Y: 64, Z: 4}} },
		"on top of a pillar": func(b *lab) Spot { return Spot{b.level.Dim.Key, geom.BlockPos{X: 20, Y: 68, Z: 4}} },
		"behind a wall": func(b *lab) Spot {
			b.place(-21, 64, 2, -19, 67, 5, "stone")
			b.place(-20, 64, 3, -20, 66, 4, "air")
			b.villageBed(-20, 64, 4)
			return Spot{b.level.Dim.Key, geom.BlockPos{X: -20, Y: 64, Z: 4}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
				sky.day = restFrom
				b.env.Clock = func(*tick.Level) int64 { return 5000 + int64(b.clock) }
				b.place(18, 64, 2, 22, 67, 6, "stone")
				b.villageBed(20, 68, 4)
				b.villageBed(6, 64, 4)
				_, _, x := b.villager(2.5, 2.5)
				for kind := range x.claims {
					x.claims[kind] = was(b)
				}
				b.until("asleep in a bed close by", 3000, func() bool { return x.asleep && x.bed == geom.BlockPos{X: 6, Y: 64, Z: 4} })
				equal(t, "its home", x.claims[claimHome], Spot{b.level.Dim.Key, x.bed})
			})
		})
	}
}

// TestVillagersClaimWhatTheyReach has beds that are closer than the only one that somebody gets to.
func TestVillagersClaimWhatTheyReach(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		for x := int32(8); x <= 20; x += 4 {
			b.place(x-1, 64, 7, x+1, 67, 11, "stone")
			b.villageBed(x, 68, 10)
		}
		b.villageBed(-40, 64, 0)
		_, m, x := b.villager(2.5, 2.5)
		m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
		b.until("a bed", 600, func() bool { return x.claims[claimHome].Pos == geom.BlockPos{X: -40, Y: 64} })
	})
}

// TestVillagersShareNoBed lets two villagers have the same one, as after a time in which only one of them was loaded.
func TestVillagersShareNoBed(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = restFrom
		b.env.Clock = func(*tick.Level) int64 { return 5000 + int64(b.clock) }
		b.villageBed(6, 64, 4)
		b.villageBed(-6, 64, 4)
		_, _, x := b.villager(2.5, 2.5)
		_, _, y := b.villager(3.5, 2.5)
		x.claims[claimHome] = Spot{b.level.Dim.Key, geom.BlockPos{X: 6, Y: 64, Z: 4}}
		y.claims[claimHome] = x.claims[claimHome]
		b.until("both are asleep", 3000, func() bool { return x.asleep && y.asleep })
	})
}

// villageBlocks counts how often somebody asks for a block.
type villageBlocks struct {
	world.Blocks
	asked int
}

func (c *villageBlocks) Get(p geom.BlockPos) (registry.State, bool) {
	c.asked++
	return c.Blocks.Get(p)
}

// TestGolemsIgnoreGossipAboutTheAbsent has a golem in a hall of villagers who have traded with players that are far away.
func TestGolemsIgnoreGossipAboutTheAbsent(t *testing.T) {
	asked := func(rumors bool) int {
		b := newPackLab(t, "26.4.1", &testSky{day: 2500})
		p, _ := b.join("Anna", 40.5, 64, 0.5)
		_, m := b.put("iron_golem", 0.5, 64, 0.5)
		m.kind.goals = nil
		for i := range 40 {
			_, m, x := b.villager(float64(i%8)-3.5, float64(i/8)+2.5)
			if m.Still = true; rumors {
				x.notes(p.UUID, hasTraded, 2)
			}
		}
		b.pass(5)
		c := &villageBlocks{Blocks: b.level.Blocks}
		b.level.Blocks = c
		b.pass(20)
		return c.asked
	}
	if with, without := asked(true), asked(false); with > without {
		t.Errorf("%d blocks looked at with rumors, %d without", with, without)
	}
}

// TestJoblessVillagersAskNobody has no block to work at around a villager, who then does not have to know what others have claimed.
func TestJoblessVillagersAskNobody(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{day: 2500})
	e, m, x := b.villager(0.5, 0.5)
	_, _, y := b.villager(2.5, 0.5)
	y.claims[claimWork] = Spot{b.level.Dim.Key, geom.BlockPos{X: 20, Y: 64}}
	th := &thought{w: &worker{s: b.Entities, room: b.rooms[0]}, e: e, m: m, b: &e.Body}
	if n := testing.AllocsPerRun(10, func() { th.workplace(x) }); n > 0 {
		t.Errorf("%v allocations in a look for work", n)
	}
}
