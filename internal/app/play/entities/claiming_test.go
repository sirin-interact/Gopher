package entities

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestVillagersClaim(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		b.villageBed(20, 64, 0)
		b.place(-22, 64, -2, -18, 67, 2, "stone")
		b.villageBed(-20, 65, 0) // nobody gets there
		first, m, x := b.villager(2.5, 2.5)
		second, n, y := b.villager(3.5, 3.5)
		for _, m := range []*Mob{m, n} { // work has to be close by
			m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
		}
		b.until("claims", 200, func() bool { return x.Mind.Bell.Dim != "" && y.Mind.Bell.Dim != "" })
		b.until("a bed", 200, func() bool { return x.Mind.Home.Dim != "" || y.Mind.Home.Dim != "" })
		b.pass(400)
		homes := []Spot{x.Mind.Home, y.Mind.Home}
		if !slices.Contains(homes, b.here(20, 64, 0)) || !slices.Contains(homes, Spot{}) {
			t.Errorf("two villagers and a bed: %v", homes)
		}
		equal(t, "a bell for both", x.Mind.Bell == b.here(0, 64, 0) && y.Mind.Bell == x.Mind.Bell, true)

		b.villageBed(24, 64, 0)
		b.until("a bed for each", 1000, func() bool { return x.Mind.Home.Dim != "" && y.Mind.Home.Dim != "" })
		b.place(3, 64, 2, 3, 64, 2, "loom")
		b.until("work", 200, func() bool { return x.Mind.Site == b.here(3, 64, 2) || y.Mind.Site == b.here(3, 64, 2) })

		c := b.Save(first)
		for i, name := range claimNames {
			got, _ := readSpot(must(farmMemory(c, name).Compound("value")))
			equal(t, name+" is saved", got, *x.spot(claim(i)))
		}
		other, err := b.Load(c)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "a file gives back", ClaimsOf(other), ClaimsOf(first))
		if err := b.Rewrite(first, c.Put("Brain", nbt.NewCompound())); err != nil {
			t.Fatal(err)
		}
		equal(t, "without memories", ClaimsOf(first), [3]Spot{})

		b.until("other places", 200, func() bool { return x.Mind.Home.Dim != "" && x.Mind.Bell.Dim != "" })
		b.place(-2, 64, -2, 30, 65, 4, "air")
		for _, e := range []*entity.Entity{first, second} {
			b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 15.5, Y: 64, Z: 2.5}}) // from where both see the beds and the bell
		}
		b.pass(2 * claimEvery)
		equal(t, "places of work", [2]Spot{x.Mind.Site, y.Mind.Site}, [2]Spot{})
		equal(t, "nobody misses a bed or a bell now", x.Mind.Home.Dim != "" && x.Mind.Bell.Dim != "" && y.Mind.Home.Dim != "" && y.Mind.Bell.Dim != "", true)
		sky.day = 9500
		b.pass(2 * claimEvery)
		equal(t, "bells in the evening", [2]Spot{x.Mind.Bell, y.Mind.Bell}, [2]Spot{})
		equal(t, "beds in the evening", x.Mind.Home.Dim != "" && y.Mind.Home.Dim != "", true)
		sky.day = 13000
		b.pass(2 * claimEvery)
		equal(t, "nothing is left at night", ClaimsOf(first), [3]Spot{})
		equal(t, "of the other one either", ClaimsOf(second), [3]Spot{})
	})
}

// TestVillagersClaimAtOnce lets two villagers choose the same bed and the same bell in one tick.
func TestVillagersClaimAtOnce(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		first, m, x := b.villager(2.5, 2.5)
		second, n, y := b.villager(3.5, 3.5)
		b.villageBed(5, 64, 5)
		for kind, at := range map[claim]Spot{homeClaim: b.here(5, 64, 5), bellClaim: b.here(0, 64, 0)} {
			want := at
			if kind == homeClaim {
				want = Spot{}
			}
			d := &deed{at: middle(at.Pos), n: float32(kind)}
			takesClaim(b.Entities, first, m, d)
			takesClaim(b.Entities, second, n, d)
			equal(t, "the first one has it", *x.spot(kind), at)
			equal(t, claimNames[kind]+" of the second one", *y.spot(kind), want)
		}
		for range 40 {
			e, m, _ := b.villager(2.5, 2.5)
			takesClaim(b.Entities, e, m, &deed{at: middle(geom.BlockPos{Y: 64}), n: float32(bellClaim)})
		}
		equal(t, "villagers with the bell", b.claims(bellClaim, geom.BlockPos{Y: 64}), 32)
	})
}

// claims returns how many villagers have claimed a place.
func (b *lab) claims(kind claim, at geom.BlockPos) (n int) {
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
		b.until("a bell for all", 1000, func() bool { return b.claims(bellClaim, near)+b.claims(bellClaim, far) == 40 })
		equal(t, "villagers with the closest bell", b.claims(bellClaim, near), 32)
	})
}

func TestChildrenClaimNoBell(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, bell *bobberFeels) {
		e, m, x := b.villager(2.5, 2.5)
		m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
		m.Growth = -20000
		b.villageBed(5, 64, 5)
		b.until("a bed", 200, func() bool { return x.Mind.Home.Dim != "" })
		b.Alarm(e, WaveComes, 1000)
		b.pass(1000)
		equal(t, "a bell of a child", x.Mind.Bell, Spot{})
		x.Mind.Bell = Spot{b.level.Dim.Key, geom.BlockPos{Y: 64}} // by a command
		b.Alarm(e, WaveComes, 1000)
		b.pass(1000)
		equal(t, "a child rings", len(bell.at), 0)
		x.Mind.Bell, m.Growth = Spot{}, 0
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 2.5, Y: 64, Z: 2.5}}) // it may have strolled out of reach
		b.until("a bell", 1000, func() bool { return x.Mind.Bell.Dim != "" })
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
		b.until("a bell far above", 200, func() bool { return x.Mind.Bell.Pos == geom.BlockPos{X: 35, Y: 94} })
	})
}

// TestVillagersForgetWhatIsOutOfReach has villagers who were carried away from their village, and beds that nobody gets to.
func TestVillagersForgetWhatIsOutOfReach(t *testing.T) {
	for name, was := range map[string]func(b *lab) Spot{
		"far away":           func(b *lab) Spot { return Spot{b.level.Dim.Key, geom.BlockPos{X: 900, Y: 64, Z: 3}} },
		"in another land":    func(*lab) Spot { return Spot{"minecraft:the_nether", geom.BlockPos{X: 6, Y: 64, Z: 4}} },
		"on top of a pillar": func(b *lab) Spot { return Spot{b.level.Dim.Key, geom.BlockPos{X: 20, Y: 68, Z: 4}} },
		"behind a wall": func(b *lab) Spot {
			b.place(-23, 64, 0, -17, 67, 7, "stone") // too thick to lie down through it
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
				for kind := range claimKinds {
					*x.spot(kind) = was(b)
				}
				b.until("asleep in a bed close by", 3000, func() bool { return x.slumber.asleep && x.slumber.bed == geom.BlockPos{X: 6, Y: 64, Z: 4} })
				equal(t, "its home", x.Mind.Home, Spot{b.level.Dim.Key, x.slumber.bed})
			})
		})
	}
}

// TestVillagersInAnotherLand has one that was carried away by day. It only misses what it needs at that time.
func TestVillagersInAnotherLand(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		b.place(0, 64, 0, 0, 64, 0, "air")
		at := Spot{"minecraft:the_nether", geom.BlockPos{X: 6, Y: 64, Z: 4}}
		_, _, x := b.villager(2.5, 2.5)
		x.Mind.Home, x.Mind.Bell, x.Mind.Site = at, at, at
		for _, c := range []struct {
			hour int64
			left [3]Spot
		}{{2500, [3]Spot{at, at}}, {9500, [3]Spot{at}}, {13000, [3]Spot{}}} {
			sky.day = c.hour
			b.pass(claimEvery + 1)
			equal(t, "what it remembers", [3]Spot{x.Mind.Home, x.Mind.Bell, x.Mind.Site}, c.left)
		}
	})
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
		b.until("a bed", 600, func() bool { return x.Mind.Home.Pos == geom.BlockPos{X: -40, Y: 64} })
	})
}

// still keeps a being where it is.
func (b *lab) still(m *Mob) {
	m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
}

// TestVillagersTryFiveBeds has beds in boxes and a free one behind them.
func TestVillagersTryFiveBeds(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		for _, boxes := range []int32{claimTries - 1, claimTries, 2*claimTries - 1} {
			for i := range boxes {
				x := 6 + 3*i
				b.place(x-1, 64, 7, x+1, 66, 10, "stone")
				b.villageBed(x, 64, 9)
			}
			b.villageBed(-40, 64, 0)
			e, m, x := b.villager(2.5, 2.5)
			b.still(m)
			b.pass(claimEvery)
			equal(t, fmt.Sprintf("tries only once behind %d boxes", boxes), x.Mind.Home.Dim != "", boxes < claimTries)
			b.until("the free bed", 3*claimEvery, func() bool { return x.Mind.Home == b.here(-40, 64, 0) })
			b.exit(e, entity.Discarded)
			b.place(4, 64, 6, 40, 66, 12, "air")
		}
	})
}

// TestBedsAmongStones was compared with the official server.
func TestBedsAmongStones(t *testing.T) {
	for name, c := range map[string]struct {
		stones [][3]int32
		want   bool
	}{
		"free":                           {nil, true},
		"above the pillow":               {[][3]int32{{0, 1, 0}}, true},
		"above all of it":                {[][3]int32{{0, 1, 0}, {0, 1, -1}}, true},
		"two above it":                   {[][3]int32{{0, 2, 0}}, true},
		"around the pillow":              {[][3]int32{{1, 0, 0}, {-1, 0, 0}, {0, 0, 1}}, true},
		"on both sides of it":            {[][3]int32{{1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {1, 0, -1}, {-1, 0, -1}}, true},
		"around the pillow and above it": {[][3]int32{{1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 1, 0}}, false},
	} {
		t.Run(name, func(t *testing.T) {
			inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
				b.villageBed(7, 64, 2)
				for _, s := range c.stones {
					b.place(7+s[0], 64+s[1], 2+s[2], 7+s[0], 64+s[1], 2+s[2], "stone")
				}
				_, m, x := b.villager(2.5, 2.5)
				b.still(m)
				b.pass(4 * claimEvery)
				equal(t, "has the bed", x.Mind.Home.Dim != "", c.want)
			})
		})
	}
}

// TestVillagersLikeNoStraw has a closer bed that is only for others.
func TestVillagersLikeNoStraw(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		if b.data.Reg[blocks].ID("minecraft:straw_bed") == registry.None {
			return
		}
		b.place(5, 64, 5, 5, 64, 5, "straw_bed[part=head,facing=south]")
		b.place(5, 64, 4, 5, 64, 4, "straw_bed[part=foot,facing=south]")
		_, m, x := b.villager(2.5, 2.5)
		b.still(m)
		b.pass(10 * claimEvery)
		equal(t, "a bed of straw", x.Mind.Home, Spot{})
		b.villageBed(20, 64, 5)
		b.until("another bed", 200, func() bool { return x.Mind.Home == b.here(20, 64, 5) })
	})
}

// TestVillagersMissWhatTheySee breaks blocks at which others work.
func TestVillagersMissWhatTheySee(t *testing.T) {
	for _, c := range []struct {
		far  int32
		xp   int32
		site bool
		job  bool
	}{{2, 0, false, false}, {15, 0, false, false}, {17, 0, true, true}, {2, 5, false, true}, {15, 5, false, true}, {17, 5, true, true}} {
		t.Run(fmt.Sprint(c.far, " blocks, experience ", c.xp), func(t *testing.T) {
			inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
				for _, hour := range []int64{1000, 2500, 7000, 9500, 11500, 12500} {
					sky.day = hour
					at := geom.BlockPos{X: 2 + c.far, Y: 64, Z: 2}
					e, m, x := b.villager(2.5, 2.5)
					b.still(m)
					b.SetJob(e, b.data.ID(professions, "minecraft:shepherd"), 1)
					b.employ(e, "loom", at)
					x.Trader.XP = c.xp
					b.pass(claimEvery + 1)
					equal(t, "works there", x.Mind.Site.Pos, at)
					b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "air")
					b.pass(claimEvery + 1)
					equal(t, fmt.Sprint("has a place and a job at ", hour), [2]bool{x.Mind.Site.Dim != "", !b.jobless(x)}, [2]bool{c.site, c.job})
					b.exit(e, entity.Discarded)
				}
			})
		})
	}
}

// TestBlocksOfOtherJobs replaces the block of a villager by one for another job, as on the official server.
func TestBlocksOfOtherJobs(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.followPlaces()
		at := geom.BlockPos{X: 4, Y: 64, Z: 2}
		for _, xp := range []int32{0, 5} {
			b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "loom")
			e, m, x := b.villager(2.75, 2.5)
			b.still(m)
			b.until("a job", 4*jobEvery, func() bool { return !b.jobless(x) })
			x.Trader.XP = xp
			b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "lectern")
			b.pass(8 * jobEvery)
			job, site := key.Key("minecraft:librarian"), b.here(at.X, at.Y, at.Z)
			if xp > 0 {
				job, site = "minecraft:shepherd", Spot{}
			}
			equal(t, fmt.Sprint("job with experience ", xp), b.data.Reg[professions].Key(x.Job), job)
			equal(t, fmt.Sprint("block with experience ", xp), x.Mind.Site, site)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestJobsFromCommands gives a villager another job than its block has, as on the official server.
func TestJobsFromCommands(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		at := geom.BlockPos{X: 4, Y: 64, Z: 2}
		b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "loom")
		b.followPlaces()
		for _, xp := range []int32{0, 5} {
			e, m, x := b.villager(2.75, 2.5)
			b.still(m)
			b.until("a job", 4*jobEvery, func() bool { return !b.jobless(x) })
			x.Trader.XP = xp
			c := b.Save(e)
			first(c.Compound("VillagerData")).Put("profession", "minecraft:cleric")
			if err := b.Rewrite(e, c); err != nil {
				t.Fatal(err)
			}
			b.pass(8 * jobEvery)
			job, site := key.Key("minecraft:shepherd"), b.here(at.X, at.Y, at.Z)
			if xp > 0 {
				job, site = "minecraft:cleric", Spot{}
			}
			x = villagerOf(e)
			equal(t, fmt.Sprint("job with experience ", xp), b.data.Reg[professions].Key(x.Job), job)
			equal(t, fmt.Sprint("block with experience ", xp), x.Mind.Site, site)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestJobsThatOthersGive has a plugin that makes a fisherman of everybody. That one keeps its block, also after it was loaded.
func TestJobsThatOthersGive(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		at := geom.BlockPos{X: 4, Y: 64, Z: 2}
		g := &guild{job: b.data.ID(professions, "minecraft:fisherman")}
		b.env.Listener = g
		b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "loom")
		b.followPlaces()
		first, m, x := b.villager(2.75, 2.5)
		b.still(m)
		b.until("a job", 4*jobEvery, func() bool { return !b.jobless(x) })
		b.pass(4 * jobEvery)
		equal(t, "job and block", [2]any{x.Job, x.Mind.Site}, [2]any{g.job, b.here(at.X, at.Y, at.Z)})
		e, err := b.Load(b.Save(first))
		if err != nil {
			t.Fatal(err)
		}
		b.exit(first, entity.Discarded)
		b.enter(e, b.level)
		fisherman := g.job
		x, g.job = villagerOf(e), b.data.ID(professions, noJob)
		b.pass(4 * jobEvery)
		equal(t, "after it was loaded", [2]any{x.Job, x.Mind.Site}, [2]any{fisherman, b.here(at.X, at.Y, at.Z)})
		b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "lectern")
		b.pass(claimEvery + 1)
		equal(t, "has a job at another block", b.jobless(x), true)
	})
}

// TestVillagersFarFromTheirWork has some in cells, as many blocks away from their block and their bed as on the official server.
func TestVillagersFarFromTheirWork(t *testing.T) {
	for _, c := range []struct {
		far  int32
		site bool
	}{{20, false}, {60, false}, {100, false}, {102, true}, {320, true}} {
		t.Run(fmt.Sprint(c.far, " blocks"), func(t *testing.T) {
			inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
				b.place(1, 64, 1, 3, 66, 3, "stone")
				b.place(2, 64, 2, 2, 65, 2, "air")
				e, _, x := b.villager(2.5, 2.5)
				b.SetJob(e, b.data.ID(professions, "minecraft:shepherd"), 1)
				at := b.here(2+c.far, 64, 2)
				x.Mind.Site, x.Mind.Home, x.Trader.XP = at, at, 5
				if c.far == 20 {
					x.Mind.Home = Spot{}
					b.place(at.Pos.X, 64, 2, at.Pos.X, 64, 2, "loom")
				}
				home := x.Mind.Home
				b.pass(claimLate - 2*claimEvery)
				equal(t, "work before", x.Mind.Site, at)
				b.pass(6 * claimEvery)
				equal(t, "has work after", x.Mind.Site.Dim != "", c.site)
				b.pass(claimLate)
				equal(t, "has work later", x.Mind.Site.Dim != "", c.site)
				equal(t, "bed by day", x.Mind.Home, home)
				sky.day = restFrom
				b.pass(claimLate - 2*claimEvery)
				equal(t, "bed in the evening", x.Mind.Home, home)
				b.pass(6 * claimEvery)
				equal(t, "bed at night", x.Mind.Home, Spot{})
			})
		})
	}
}

// TestLossesThatOthersRefuse has a plugin that wants all villagers to keep their jobs, and blocks that are gone or that nobody gets to.
func TestLossesThatOthersRefuse(t *testing.T) {
	for name, c := range map[string]struct {
		block string
		first int // ticks until the first question
	}{"gone": {"air", 0}, "out of reach": {"loom", claimLate}} {
		t.Run(name, func(t *testing.T) {
			inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
				r := &ranger{refuse: true}
				b.env.Listener = r
				b.place(1, 64, 1, 3, 66, 3, "stone")
				b.place(2, 64, 2, 2, 65, 2, "air")
				e, _, x := b.villager(2.5, 2.5)
				shepherd := b.data.ID(professions, "minecraft:shepherd")
				b.SetJob(e, shepherd, 1)
				b.employ(e, c.block, geom.BlockPos{X: 14, Y: 64, Z: 2})
				b.pass(c.first + 20*jobEvery)
				if n := len(r.asked); n < 10 || n > 21 {
					t.Errorf("%d questions in %d ticks", n, 20*jobEvery)
				}
				equal(t, "its job", x.Job, shepherd)
				if n := len(x.search.shut[hopeClaim]); n > 1 {
					t.Errorf("remembers the same block %d times", n)
				}
			})
		})
	}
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
		x.Mind.Home = Spot{b.level.Dim.Key, geom.BlockPos{X: 6, Y: 64, Z: 4}}
		y.Mind.Home = x.Mind.Home
		b.until("both are asleep", 3000, func() bool { return x.slumber.asleep && y.slumber.asleep })
	})
}

// TestBlocksThatComeBack has a player who breaks the block of a villager and puts it back before anybody has looked.
func TestBlocksThatComeBack(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.feeling = nil
		at := geom.BlockPos{X: 4, Y: 64, Z: 2}
		b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "loom")
		e, _, x := b.villager(2.5, 2.5)
		b.until("a job", 4*jobEvery, func() bool { return !b.jobless(villagerOf(e)) })
		x.Trader.XP = 5
		b.until("a look", claimEvery, func() bool { return (e.Age+int32(e.ID))%claimEvery == 1 })
		b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "air")
		b.pass(2)
		b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "loom")
		b.pass(1)
		equal(t, "right after that", b.tally(siteClaim, at), [2]int{0, 1})
		b.pass(claimEvery)
		equal(t, "later", b.tally(siteClaim, at), [2]int{1, 1})
	})
}

// TestShopkeepersStayAsTheyAre has a villager without a will of its own and nobody around.
func TestShopkeepersStayAsTheyAre(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.feeling = nil
		at := geom.BlockPos{X: 4, Y: 64, Z: 2}
		b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "loom")
		b.villageBed(6, 64, 4)
		e, m, x := b.villager(2.5, 2.5)
		shepherd := b.data.ID(professions, "minecraft:shepherd")
		b.SetJob(e, shepherd, 1)
		m.Still = true
		drowsy(nil)(&b.env)
		b.Reconfigure()
		b.pass(2 * jobEvery)
		equal(t, "places", x.Mind.spots(), [claimKinds]Spot{})
		b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "air")
		b.pass(2 * claimEvery)
		equal(t, "job", x.Job, shepherd)
	})
}

// TestVillagersCountTheirSearches: what others who have to wait count with must not come from another chunk, which depends on the number of workers.
func TestVillagersCountTheirSearches(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		e, _ := b.put("villager", 0.5, 64, 0.5)
		w := b.scouts(e)
		w.w.toll = -1
		before := w.w.paths.Looked
		equal(t, "it gets there", w.arrives(geom.BlockPos{X: 6, Y: 64}, 1), true)
		equal(t, "places it has looked at", w.w.toll, int32(w.w.paths.Looked-before))
	})
}

// TestClaimsShowParticles gives a villager everything that it looks for. What could become its work shows nothing yet.
func TestClaimsShowParticles(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
		b.villageBed(4, 64, 2)
		b.place(0, 64, 3, 0, 64, 3, "loom")
		e, m, x := b.villager(2.5, 2.5)
		late, n, y := b.villager(3.5, 3.5)
		shows := func(what string, e *entity.Entity, m *Mob, c claim, at geom.BlockPos, want int) {
			t.Helper()
			b.quiet()
			takesClaim(b.Entities, e, m, &deed{n: float32(c), at: middle(at)})
			equal(t, what, b.pleased(e), want)
		}
		shows("for a bed", e, m, homeClaim, geom.BlockPos{X: 4, Y: 64, Z: 2}, 1)
		shows("for a bell", e, m, bellClaim, geom.BlockPos{Y: 64}, 1)
		shows("for a loom", e, m, hopeClaim, geom.BlockPos{Y: 64, Z: 3}, 0)
		shows("for the bed of somebody else", late, n, homeClaim, geom.BlockPos{X: 4, Y: 64, Z: 2}, 0)
		equal(t, "what they have", [3]Spot{x.Mind.Home, x.Mind.Bell, y.Mind.Home}, [3]Spot{b.here(4, 64, 2), b.here(0, 64, 0), {}})
	})
}
