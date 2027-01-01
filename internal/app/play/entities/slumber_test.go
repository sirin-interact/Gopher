package entities

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// inBedrooms runs a test in every version, at the time to sleep, with a villager who has a bed close by.
func inBedrooms(t *testing.T, test func(t *testing.T, b *lab, sky *testSky, e *entity.Entity, x *Villager)) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		b.env.Clock = func(*tick.Level) int64 { return 5000 + int64(b.clock) }
		b.villageBed(6, 64, 4)
		e, _, x := b.villager(2.5, 2.5)
		x.Mind.Home = Spot{b.level.Dim.Key, geom.BlockPos{X: 6, Y: 64, Z: 4}}
		b.pass(100)
		equal(t, "sleeps by day", x.slumber.asleep, false)
		sky.day = restFrom
		b.until("sleep", 400, func() bool { return x.slumber.asleep })
		test(t, b, sky, e, x)
	})
}

// bedUsed returns how many halves of the bed are marked as used.
func (b *lab) bedUsed() (n int) {
	for z := int32(3); z <= 4; z++ {
		state, _ := b.level.Blocks.Get(geom.BlockPos{X: 6, Y: 64, Z: z})
		if used, _ := b.data.BlockOf(state).Value(state, "occupied"); used == "true" {
			n++
		}
	}
	return n
}

func TestVillagersSleep(t *testing.T) {
	inBedrooms(t, func(t *testing.T, b *lab, sky *testSky, e *entity.Entity, x *Villager) {
		at, slept := geom.BlockPos{X: 6, Y: 64, Z: 4}, x.Mind.Slept
		looks := func(what string, e *entity.Entity, asleep bool) {
			t.Helper()
			pose, in := b.known.standing, false
			if asleep {
				pose = b.known.sleeping
			}
			if p, ok := e.Meta[b.known.sleepsAt].(*geom.BlockPos); ok && p != nil {
				in = *p == at
			}
			equal(t, what+": pose", e.Body.Pose, pose)
			equal(t, what+": lies in its bed", in, asleep)
			equal(t, what+": is small", e.Body.Size.Height < 0.5, asleep)
		}
		looks("asleep", e, true)
		equal(t, "halves of the bed in use", b.bedUsed(), 2)
		b.pass(100)
		near(t, "height in bed", e.Body.Pos.Y, 64.5625)
		equal(t, "stays where it is", between(e.Body.Pos, middle(at)) < 1, true)
		equal(t, "fell asleep once", x.Mind.Slept, slept)

		c := b.Save(e)
		in, _ := c.Get("sleeping_pos")
		equal(t, "saved bed", [3]int32(in.([]int32)), [3]int32{6, 64, 4})
		equal(t, "saved time", must(farmMemory(c, "minecraft:last_slept").Int64("value")), slept)
		other, err := b.Load(c)
		if err != nil {
			t.Fatal(err)
		}
		looks("loaded", other, true)

		sky.day = dayLength + restUntil
		b.until("morning", 40, func() bool { return !x.slumber.asleep })
		looks("in the morning", e, false)
		beside := e.Body.Pos.Y == 64 && between(e.Body.Pos, middle(at)) <= 1 || between(e.Body.Pos, middle(geom.BlockPos{X: 6, Y: 64, Z: 3})) <= 1
		equal(t, "stands beside its bed", beside, true)
		equal(t, "halves of the bed in use by day", b.bedUsed(), 0)
		c = b.Save(e)
		equal(t, "no bed is saved", c.Has("sleeping_pos"), false)
		equal(t, "saved time of waking", must(farmMemory(c, "minecraft:last_woken").Int64("value")), x.Mind.Woke)
	})
}

func TestWhatWakesVillagers(t *testing.T) {
	for _, c := range []struct {
		name    string
		wake    func(b *lab, e *entity.Entity)
		returns bool // goes to bed again, after a while
	}{
		{"nothing", nil, false},
		{"a blow", func(b *lab, e *entity.Entity) {
			b.Hurt(e, b.Damage("minecraft:cactus"), 1)
			equal(b.t, "asleep after a blow", e.Logic.(*Mob).Nature.(*Villager).slumber.asleep, false)
		}, true},
		{"a bell", func(b *lab, e *entity.Entity) { b.Alarm(e, BellRung, 20) }, true},
		{"a husk", func(b *lab, e *entity.Entity) { _, m := b.put("husk", 8.5, 64, 1.5); m.Still = true }, false},
		{"no bed", func(b *lab, _ *entity.Entity) { b.place(6, 64, 3, 6, 64, 4, "air") }, false},
		{"a push", func(b *lab, e *entity.Entity) {
			b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 6.5, Y: 64.6, Z: 5.7}})
		}, true},
		{"a fall out of bed", func(b *lab, e *entity.Entity) {
			b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 5.7, Y: 64.6, Z: 4.5}})
		}, true},
		{"being carried away", func(b *lab, e *entity.Entity) {
			b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 9.5, Y: 64, Z: 4.5}})
			b.until("back at its bed", 20, func() bool { return between(e.Body.Pos, geom.Vec3{X: 5.5, Y: 64, Z: 4.5}) < 0.01 })
		}, true},
		{"a click", func(b *lab, e *entity.Entity) {
			p, _ := b.join("Anna", 8.5, 64, 4.5)
			b.Interact(p, e, Touch{})
		}, true},
		{"a plugin that opens its offers", func(b *lab, e *entity.Entity) {
			p, _ := b.join("Anna", 8.5, 64, 4.5)
			shop := &testShop{}
			b.env.Shops = shop
			b.SetJob(e, b.data.ID(professions, "minecraft:farmer"), 1)
			equal(b.t, "trades", b.Trade(p, e), true)
			equal(b.t, "the window is open", shop.player == p && b.Serves(p, e), true)
			b.pass(5)
			b.EndTrade(p, e)
		}, true},
		{"a player who wants the bed", func(b *lab, e *entity.Entity) {
			at := geom.BlockPos{X: 6, Y: 64, Z: 4}
			equal(b.t, "somebody in another bed", b.Rouse(b.level, geom.BlockPos{X: 6, Y: 64, Z: 3}), false)
			equal(b.t, "somebody gets up", b.Rouse(b.level, at), true)
			equal(b.t, "somebody else", b.Rouse(b.level, at), false)
		}, true},
		{"death", func(b *lab, e *entity.Entity) { b.feeling = nil; b.Hurt(e, b.Damage("minecraft:generic_kill"), 1000) }, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			inBedrooms(t, func(t *testing.T, b *lab, _ *testSky, e *entity.Entity, x *Villager) {
				b.pass(20)
				if c.wake == nil {
					b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 6.5, Y: 65.4, Z: 5}}) // not far enough
					b.occupy(b.rooms[0], x.slumber.bed, "false")
					b.pass(200)
					equal(t, "asleep all the time", x.slumber.asleep && x.Mind.Woke == 0, true)
					return
				}
				c.wake(b, e)
				b.until("awake", 20, func() bool { return !x.slumber.asleep })
				equal(t, "halves of the bed in use", b.bedUsed(), 0)
				if c.returns {
					b.pass(upAgain - 20)
					equal(t, "asleep again at once", x.slumber.asleep, false)
					b.until("asleep again", 400, func() bool { return x.slumber.asleep })
				}
			})
		})
	}
}

// TestSleepersSmellFood has things next to the bed of one who picks them up. It rolls over to what it can nearly reach, and sleeps on.
func TestSleepersSmellFood(t *testing.T) {
	for _, c := range []struct {
		name, what  string
		at          geom.Vec3
		wakes, gets bool
	}{
		{"bread", "bread", geom.Vec3{X: 9, Y: 64, Z: 4.5}, true, true},
		{"bread at the other wall", "bread", geom.Vec3{X: 2.7, Y: 64, Z: 4.5}, true, true},
		{"bread further away", "bread", geom.Vec3{X: 12, Y: 64, Z: 4.5}, false, false},
		{"bread in the bed", "bread", geom.Vec3{X: 6.5, Y: 64.5625, Z: 4.5}, false, true},
		{"a stick", "stick", geom.Vec3{X: 9, Y: 64, Z: 4.5}, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			inBedrooms(t, func(t *testing.T, b *lab, _ *testSky, e *entity.Entity, x *Villager) {
				b.pass(20)
				b.DropItem(b.level, c.at, geom.Vec3{}, b.stack(c.what, 3), 0)
				if !c.wakes {
					b.pass(100)
					equal(t, "asleep all the time", x.slumber.asleep && x.Mind.Woke == 0, true)
				} else {
					b.until("awake", 60, func() bool { return !x.slumber.asleep })
					b.until("has it", 60, func() bool { return b.holds(e, c.what) > 0 })
					equal(t, "asleep again at once", x.slumber.asleep, false)
					b.until("asleep again", upAgain+100, func() bool { return x.slumber.asleep })
				}
				equal(t, "in its bag", b.holds(e, c.what), map[bool]int32{true: 3}[c.gets])
			})
		})
	}
}

// TestChildrenSleepAtNight lets a grown villager stay where a child would follow it by day.
func TestChildrenSleepAtNight(t *testing.T) {
	inBedrooms(t, func(t *testing.T, b *lab, _ *testSky, e *entity.Entity, x *Villager) {
		b.SetGrowth(e, -20000)
		slept := x.Mind.Slept
		for _, far := range [...]float64{3.5, 5.5, 7.5} {
			o, m := b.put("villager", 6.5+far, 64, 4.5)
			m.Still = true
			b.pass(100)
			equal(t, "asleep", x.slumber.asleep && x.Mind.Slept == slept, true)
			b.exit(o, entity.Discarded)
		}
	})
}

// TestVillagersSeekBedsRarely counts how often one looks for a way to a bed that nobody can reach.
func TestVillagersSeekBedsRarely(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = restFrom
		b.place(18, 64, 2, 22, 67, 6, "stone")
		b.villageBed(20, 68, 4)
		_, _, x := b.villager(2.5, 2.5)
		x.Mind.Home = Spot{b.level.Dim.Key, geom.BlockPos{X: 20, Y: 68, Z: 4}}
		looks := 0
		for range 200 {
			b.pass(1)
			if b.workers[0].paths.Looked > 0 {
				looks++
			}
		}
		if looks == 0 || looks > 2*200/hideLooks {
			t.Errorf("%d looks in 200 ticks", looks)
		}
	})
}

func TestWhereVillagersGetUp(t *testing.T) {
	right, left := geom.Vec3{X: 5.5, Y: 64, Z: 4.5}, geom.Vec3{X: 7.5, Y: 64, Z: 4.5}
	ring := func(b *lab, block string) {
		b.place(5, 64, 2, 7, 64, 2, block)
		b.place(5, 64, 5, 7, 64, 5, block)
		b.place(5, 64, 3, 5, 64, 4, block)
		b.place(7, 64, 3, 7, 64, 4, block)
	}
	for _, c := range []struct {
		name  string
		yaw   float32
		build func(b *lab)
		at    geom.Vec3
	}{
		{"on its right side", 0, nil, right},
		{"it looks to the left", -80, nil, right},
		{"it looks to the right", 80, nil, left},
		{"a wall", 0, func(b *lab) { b.place(5, 64, 4, 5, 64, 4, "stone") }, geom.Vec3{X: 5.5, Y: 64, Z: 3.5}},
		{"a wall along the bed", 0, func(b *lab) { b.place(5, 64, 3, 5, 64, 4, "stone") }, geom.Vec3{X: 5.5, Y: 64, Z: 2.5}},
		{"walls on both sides", 0, func(b *lab) { b.place(5, 64, 1, 5, 64, 6, "stone"); b.place(7, 64, 1, 7, 64, 6, "stone") }, geom.Vec3{X: 6.5, Y: 64, Z: 2.5}},
		{"only a place beyond its head", 0, func(b *lab) { ring(b, "stone"); b.place(6, 64, 5, 6, 64, 5, "air") }, geom.Vec3{X: 6.5, Y: 64, Z: 5.5}},
		{"a slab", 0, func(b *lab) { b.place(5, 64, 4, 5, 64, 4, "stone_slab[type=bottom]") }, geom.Vec3{X: 5.5, Y: 64.5, Z: 4.5}},
		{"water", 0, func(b *lab) { b.place(5, 64, 4, 5, 64, 4, "water") }, right},
		{"a low ceiling", 0, func(b *lab) { b.place(5, 65, 4, 5, 65, 4, "stone") }, geom.Vec3{X: 5.5, Y: 64, Z: 3.5}},
		{"a hole", 0, func(b *lab) { b.place(5, 63, 4, 5, 63, 4, "air") }, geom.Vec3{X: 5.5, Y: 64, Z: 3.5}},
		{"lower ground", 0, func(b *lab) { b.place(5, 63, 4, 5, 63, 4, "stone_slab[type=bottom]") }, geom.Vec3{X: 5.5, Y: 64, Z: 3.5}},
		{"magma", 0, func(b *lab) { b.place(5, 63, 4, 5, 63, 4, "magma_block") }, geom.Vec3{X: 5.5, Y: 64, Z: 3.5}},
		{"a fire", 0, func(b *lab) { b.place(5, 64, 4, 5, 64, 4, "campfire[lit=true]") }, geom.Vec3{X: 5.5, Y: 64, Z: 3.5}},
		{"powder snow", 0, func(b *lab) { b.place(5, 64, 4, 5, 64, 4, "powder_snow") }, geom.Vec3{X: 5.5, Y: 64, Z: 3.5}},
		{"a door", 0, func(b *lab) { b.place(5, 64, 4, 5, 64, 4, "oak_door[open=true]") }, geom.Vec3{X: 5.5, Y: 64, Z: 3.5}},
		{"no place", 0, func(b *lab) { ring(b, "stone") }, geom.Vec3{X: 6.5, Y: 64.5625, Z: 4.5}},
		{"room only above the foot", 0, func(b *lab) { ring(b, "stone"); b.place(6, 65, 4, 6, 65, 4, "stone") }, geom.Vec3{X: 6.5, Y: 64.5625, Z: 3.5}},
		{"no room at all", 0, func(b *lab) { ring(b, "stone"); b.place(6, 65, 3, 6, 65, 4, "stone") }, geom.Vec3{X: 6.5, Y: 65.1, Z: 4.5}},
	} {
		t.Run(c.name, func(t *testing.T) {
			inBedrooms(t, func(t *testing.T, b *lab, _ *testSky, e *entity.Entity, x *Villager) {
				if c.build != nil {
					c.build(b)
				}
				e.Body.Rot.Yaw = c.yaw
				leavesBed(b.Entities, e, e.Logic.(*Mob), nil)
				if between(e.Body.Pos, c.at) > 1e-9 {
					t.Errorf("gets up at %v, want %v", e.Body.Pos, c.at)
				}
				d := geom.Vec3{X: 6.5 - c.at.X, Z: 4.5 - c.at.Z}
				if c.at.Y > 64.5 {
					d = geom.Vec3{} // on the bed
				}
				if e.Body.Rot.Yaw != yawTo(d) || e.Body.HeadYaw != yawTo(d) {
					t.Errorf("looks to %v, and its head to %v", e.Body.Rot.Yaw, e.Body.HeadYaw)
				}
			})
		})
	}
}

func TestLightningGetsVillagersOutOfBed(t *testing.T) {
	inBedrooms(t, func(t *testing.T, b *lab, _ *testSky, e *entity.Entity, _ *Villager) {
		b.feeling = nil
		b.Flash(b.level, e.Body.Pos, ByWeather, false, nil)
		b.until("it is a witch", 10, func() bool { return len(b.of("witch")) == 1 })
		equal(t, "the villager", alive(e), false)
		equal(t, "halves of the bed in use", b.bedUsed(), 0)
		witch := b.of("witch")[0]
		equal(t, "stands beside the bed", between(witch.Body.Pos, geom.Vec3{X: 5.5, Y: 64, Z: 4.5}) < 0.1, true)
	})
}

// TestBedsOfThoseWhoLeftTheLevel leaves a bed as taken as the game does.
func TestBedsOfThoseWhoLeftTheLevel(t *testing.T) {
	inBedrooms(t, func(t *testing.T, b *lab, _ *testSky, e *entity.Entity, x *Villager) {
		b.Move(e, Place{Level: b.addLevel("minecraft:the_nether", 1), Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
		b.until("awake", 40, func() bool { return !x.slumber.asleep })
		equal(t, "halves of the bed in use", b.bedUsed(), 2)
	})
}

func TestVillagersLieDownThroughWalls(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = restFrom
		b.villageBed(6, 64, 4)
		b.place(5, 64, 0, 5, 67, 8, "stone")
		_, _, x := b.villager(4.7, 4.5)
		x.Mind.Home = Spot{b.level.Dim.Key, geom.BlockPos{X: 6, Y: 64, Z: 4}}
		b.until("asleep", 20, func() bool { return x.slumber.asleep })
	})
}

func TestVillagersSparePlayersBeds(t *testing.T) {
	inBedrooms(t, func(t *testing.T, b *lab, _ *testSky, e *entity.Entity, x *Villager) {
		b.Hurt(e, b.Damage("minecraft:cactus"), 1)
		b.until("awake", 20, func() bool { return !x.slumber.asleep })
		b.occupy(b.rooms[0], geom.BlockPos{X: 6, Y: 64, Z: 4}, "true")
		b.pass(upAgain + 300)
		equal(t, "sleeps in a bed that is taken", x.slumber.asleep, false)
	})
}

// TestSleepersOfOldFiles lets villagers wake up whose bed has gone while they were away.
func TestSleepersOfOldFiles(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = restFrom
		e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:villager").Put("Pos", nbt.NewList(nbt.Double, 3.5, 64.0, 3.5)).Put("sleeping_pos", []int32{3, 64, 3}))
		if err != nil {
			t.Fatal(err)
		}
		b.enter(e, b.level)
		x := e.Logic.(*Mob).Nature.(*Villager)
		equal(t, "asleep", x.slumber.asleep, true)
		b.until("awake", 20, func() bool { return !x.slumber.asleep })
		equal(t, "pose", e.Body.Pose, b.known.standing)
	})
}

type poser struct {
	Quiet
	poses []uint8
}

func (x *poser) Posed(_ *entity.Entity, pose uint8) { x.poses = append(x.poses, pose) }

func TestPosesOfSleepersAreHeardOf(t *testing.T) {
	inBedrooms(t, func(t *testing.T, b *lab, _ *testSky, e *entity.Entity, x *Villager) {
		heard := &poser{}
		b.env.Listener = heard
		bed := x.slumber.bed
		equal(t, "gets up", b.Rouse(b.level, bed), true)
		liesDown(b.Entities, e, e.Logic.(*Mob), &deed{at: middle(bed)})
		equal(t, "lies down again", x.slumber.asleep, true)
		if want := []uint8{b.known.standing, b.known.sleeping}; !slices.Equal(heard.poses, want) {
			t.Errorf("poses %v, want %v", heard.poses, want)
		}
	})
}

// TestVillagersGoHome has beds at several distances, the last one farther away than a villager sees.
func TestVillagersGoHome(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = 11980
		var folk []*Villager
		for i, far := range [...]int32{3, 12, 40, 90} {
			z := int32(i*20 - 40)
			b.villageBed(-50+far, 64, z)
			_, _, x := b.villager(-49.5, float64(z)+0.5)
			x.Mind.Home = b.here(-50+far, 64, z)
			folk = append(folk, x)
		}
		slept := map[int]int64{}
		b.lives(sky, 900, func() {
			for i, x := range folk {
				if x.slumber.asleep && slept[i] == 0 {
					slept[i] = sky.day - 12000
				}
			}
		})
		for i, most := range [...]int64{120, 230, 450, 800} { // officially 58, 196, 480 and 710 at most
			if slept[i] == 0 || slept[i] > most {
				t.Errorf("bed %d: asleep after %d ticks", i, slept[i])
			}
		}
	})
}

// TestTwoVillagersAndABed lets the second one get in when the first one gets up.
func TestTwoVillagersAndABed(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = restFrom
		b.env.Clock = func(*tick.Level) int64 { return 5000 + int64(b.clock) }
		b.villageBed(6, 64, 4)
		e, _, x := b.villager(2.5, 4.5)
		o, _, y := b.villager(9.5, 4.5)
		x.Mind.Home, y.Mind.Home = b.here(6, 64, 4), b.here(6, 64, 4)
		b.until("one sleeps", 200, func() bool { return x.slumber.asleep || y.slumber.asleep })
		for range 600 {
			if b.pass(1); x.slumber.asleep == y.slumber.asleep {
				t.Fatal("both sleep, or none")
			}
		}
		if y.slumber.asleep {
			e, x, y = o, y, x
		}
		y.Mind.Home = b.here(6, 64, 4)
		b.feeling = nil
		b.Hurt(e, b.Damage("minecraft:generic_kill"), 1000)
		equal(t, "halves of the bed in use", b.bedUsed(), 0)
		b.until("the other one sleeps", 1500, func() bool { return y.slumber.asleep })
	})
}

// TestVillagersLockedInGiveTheirBedUp has one that cannot get home for a whole night.
func TestVillagersLockedInGiveTheirBedUp(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = 11000
		b.place(-2, 64, 8, 4, 67, 14, "stone")
		b.place(-1, 64, 9, 3, 66, 13, "air")
		b.villageBed(20, 64, 11)
		_, _, x := b.villager(1.5, 11.5)
		x.Mind.Home = b.here(20, 64, 11)
		b.lives(sky, 1000+claimLate-60, nil)
		equal(t, "has its bed after a while", x.Mind.Home, b.here(20, 64, 11))
		b.lives(sky, 200, nil)
		equal(t, "has its bed after 1200 ticks", x.Mind.Home, Spot{})
	})
}

// TestSleepersStayInUnloadedLand lets the land of a sleeper go and come back, once at night and once by day.
func TestSleepersStayInUnloadedLand(t *testing.T) {
	inBedrooms(t, func(t *testing.T, b *lab, sky *testSky, e *entity.Entity, x *Villager) {
		for _, day := range [...]int64{restFrom + 100, dayLength + 1000} {
			c := b.Save(e)
			b.exit(e, entity.Unloaded)
			equal(t, "halves of the bed in use while it is away", b.bedUsed(), 2)
			sky.day = day
			var err error
			if e, err = b.Load(c); err != nil {
				t.Fatal(err)
			}
			b.enter(e, b.level)
			x = villagerOf(e)
			b.pass(60)
			equal(t, "asleep", x.slumber.asleep, day < dayLength)
			equal(t, "halves of the bed in use", b.bedUsed() == 2, day < dayLength)
		}
	})
}

// TestVillagersWithoutBeds lets them visit the beds of others, and take short steps under a roof.
func TestVillagersWithoutBeds(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		b.place(0, 64, 0, 0, 64, 0, "air")
		sky.day = restFrom
		bed := geom.BlockPos{X: 20, Y: 64, Z: 4}
		b.villageBed(bed.X, bed.Y, bed.Z)
		b.occupy(b.rooms[0], bed, "true")
		equal(t, "somebody else has the bed", b.Places(b.level).Take(bed, b.claimed[homeClaim]), true)
		var folk []*entity.Entity
		for i := range 4 {
			e, _, _ := b.villager(float64(12*i)-22.5, 24.5)
			folk = append(folk, e)
		}
		visits, there := 0, map[*entity.Entity]bool{}
		for range 3000 {
			b.pass(1)
			for _, e := range folk {
				now := between(e.Body.Pos, middle(bed)) < 1.5*1.5
				if now && !there[e] {
					visits++
				}
				if there[e] = now; villagerOf(e).slumber.asleep {
					t.Fatal("sleeps in the bed of somebody else")
				}
			}
		}
		if visits < 4 || visits > 40 { // each one about every 700 ticks
			t.Errorf("%d visits in 3000 ticks", visits)
		}
		for _, e := range folk {
			b.exit(e, entity.Discarded)
		}

		b.place(-40, 67, -40, -10, 67, -10, "stone")
		b.landArrives()
		short, long := 0, 0
		for range 12 {
			e, m, _ := b.villager(-25.5, -25.5)
			b.pass(dutyEvery + 1)
			for range 400 {
				was := m.moving()
				if b.pass(1); m.moving() && !was {
					if end := m.mind.way[len(m.mind.way)-1]; steps(end, blockAt(e.Body.Pos)) <= 3 {
						short++
					} else {
						long++
					}
				}
			}
			b.exit(e, entity.Discarded)
		}
		if share := float64(short) / float64(short+long); share < 0.45 || share > 0.85 { // officially two of three
			t.Errorf("%d short walks and %d long ones under a roof", short, long)
		}
	})
}

// TestVillagersSleepInTheirKindOfBed takes red beds out of the tag that says so, which only newer versions have.
func TestVillagersSleepInTheirKindOfBed(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		all, limited := b.data.TagsOf(blocks)[folksBed]
		equal(t, "beds that are not for villagers", limited, b.data.Reg[blocks].ID("minecraft:straw_bed") >= 0)
		if !limited {
			t.Skip("villagers sleep in every bed")
		}
		tags, red := maps.Clone(b.data.AllTags()), b.data.ID(blocks, "minecraft:red_bed")
		tags[blocks] = maps.Clone(tags[blocks])
		tags[blocks][folksBed] = slices.DeleteFunc(slices.Clone(all), func(id registry.ID) bool { return id == red })
		t.Cleanup(func() { b.data.Renew(nil) })
		b.data.Renew(&registry.Fresh{Tags: tags, File: b.data.Files, List: b.data.Dir})
		b.Renew()

		sky.day = restFrom
		for i, c := range [...]struct {
			bed  string
			fits bool
		}{{"red", false}, {"blue", true}, {"straw", false}} {
			at := geom.BlockPos{X: 6, Y: 64, Z: int32(10*i) + 4}
			b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, c.bed+"_bed[part=head,facing=south]")
			b.place(at.X, at.Y, at.Z-1, at.X, at.Y, at.Z-1, c.bed+"_bed[part=foot,facing=south]")
			e, _, x := b.villager(4.5, float64(at.Z)+0.5)
			x.Mind.Home = b.here(at.X, at.Y, at.Z)
			b.pass(300)
			equal(t, c.bed+": somebody sleeps in it", x.slumber.asleep, c.fits)
			b.GetUp(e)
			equal(t, c.bed+": lies down for a plugin", b.LieDown(e, at), c.fits)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestSleepersWakeWithoutPlayers has beds next to where their owners go by day, and sleepers who are loaded by day.
func TestSleepersWakeWithoutPlayers(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		b.env.Clock = func(*tick.Level) int64 { return 5000 + int64(b.clock) }
		drowsy(nil)(&b.env)
		b.Reconfigure()
		b.villageBed(3, 64, 2)
		b.place(4, 64, 2, 4, 64, 2, "composter")
		e, m, x := b.villager(2.5, 3.5)
		x.Mind.Home, x.Mind.Site, x.Mind.Bell = b.here(3, 64, 2), b.here(4, 64, 2), b.here(0, 64, 0)
		for _, loaded := range [...]bool{false, true} {
			for _, hour := range [...]int64{1000, 6000, 9500, 11500} {
				sky.day = 13000
				b.until("asleep", 400, func() bool { return x.slumber.asleep })
				b.pass(wayThere + 100)
				equal(t, "rests in bed", x.slumber.asleep && b.rests(m), true)
				sky.day = dayLength + hour
				if loaded {
					c := b.Save(e)
					b.exit(e, entity.Unloaded)
					var err error
					if e, err = b.Load(c); err != nil {
						t.Fatal(err)
					}
					b.enter(e, b.level)
					m, x = e.Logic.(*Mob), villagerOf(e)
				}
				b.until(fmt.Sprintf("up at %d, loaded %t", hour, loaded), 6, func() bool { return !x.slumber.asleep })
				b.pass(dutyEvery + 1) // until it knows the time
			}
		}
	})
}

// TestPluginsPutVillagersToBed uses what Villager.sleep and wakeup call.
func TestPluginsPutVillagersToBed(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		b.env.Clock = func(*tick.Level) int64 { return 5000 + int64(b.clock) }
		at := geom.BlockPos{X: 6, Y: 64, Z: 4}
		sky.day = restFrom
		b.villageBed(6, 64, 4)
		e, _, x := b.villager(30.5, 30.5)
		o, _, _ := b.villager(30.5, 20.5)
		equal(t, "wakes up without sleep", b.GetUp(e), false)
		equal(t, "sleeps on the ground", b.LieDown(e, geom.BlockPos{X: 9, Y: 64, Z: 9}), false)
		equal(t, "sleeps at the foot of a bed", b.LieDown(e, geom.BlockPos{X: 6, Y: 64, Z: 3}), false)
		equal(t, "sleeps", b.LieDown(e, at), true)
		equal(t, "remembers when", x.Mind.Slept, 5000+int64(b.clock))
		equal(t, "halves of the bed in use", b.bedUsed(), 2)
		equal(t, "sleeps twice", b.LieDown(e, at), false)
		equal(t, "two in one bed", b.LieDown(o, at), false)
		b.pass(100)
		equal(t, "still sleeps", x.slumber.asleep && between(e.Body.Pos, middle(at)) < 1, true)
		equal(t, "wakes up", b.GetUp(e), true)
		equal(t, "remembers when it woke", x.Mind.Woke, 5000+int64(b.clock))
		equal(t, "halves of the bed in use later", b.bedUsed(), 0)
		equal(t, "pose", e.Body.Pose, b.known.standing)
		sky.day = 3000
		b.pass(dutyEvery + 1)
		equal(t, "sleeps by day", b.LieDown(e, at), true)
		b.pass(4)
		equal(t, "gets up at once", x.slumber.asleep, false)
		cow, _ := b.put("cow", 2.5, 64, 2.5)
		equal(t, "a cow lies down anywhere", b.LieDown(cow, blockAt(cow.Body.Pos)) && b.GetUp(cow), true)
	})
}

// TestSleepersGoToWhatTheyMayNotTake has bread near the bed while the rule keeps it on the ground.
func TestSleepersGoToWhatTheyMayNotTake(t *testing.T) {
	for what, goes := range map[string]bool{"bread": true, "stick": false} {
		t.Run(what, func(t *testing.T) {
			inBedrooms(t, func(t *testing.T, b *lab, _ *testSky, e *entity.Entity, x *Villager) {
				b.rules.off["minecraft:mob_griefing"] = true
				b.pass(20)
				at := geom.Vec3{X: 9, Y: 64, Z: 4.5}
				b.DropItem(b.level, at, geom.Vec3{}, b.stack(what, 3), 0)
				near := false
				for range 2 * upAgain {
					b.pass(1)
					near = near || !x.slumber.asleep && between(e.Body.Pos, at) < 1.2
				}
				equal(t, "goes to it", near, goes)
				equal(t, "in its bag", b.holds(e, what), 0)
				b.until("asleep again", upAgain+100, func() bool { return x.slumber.asleep })
			})
		})
	}
}
