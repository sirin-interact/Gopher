package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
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
