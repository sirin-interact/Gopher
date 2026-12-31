package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestVillagersClaim(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, _ *testSky, _ *bobberFeels) {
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

		b.place(-2, 64, -2, 30, 65, 4, "air")
		b.pass(2 * claimEvery)
		equal(t, "nothing is left", ClaimsOf(first), [3]Spot{})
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
		_, _, x := b.villager(0.5, 0.5)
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
