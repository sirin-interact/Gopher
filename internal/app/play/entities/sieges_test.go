package entities

import (
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// nights lets time pass from one tick of a day to another one, many times.
func (b *lab) nights(sky *testSky, n int, from, to int64) (sieges int) {
	b.t.Helper()
	b.look(b.rooms[b.level.Index])
	for range n {
		b.visits[b.level.Index].siege = siege{}
		g := b.visitorsAsk(nil)
		for sky.day = from; sky.day < to; sky.day++ {
			b.tickVisitors(nil)
		}
		if g.why[Sieging] > 0 {
			sieges++
		}
		b.visitorsLeave()
	}
	return sieges
}

func newSiege(t *testing.T, version string) (*lab, *Player, *testSky) {
	sky := &testSky{darkness: night, day: siegeHour}
	b, p := newVisitorLab(t, version, sky)
	b.env.Village = func(_ *tick.Level, at geom.BlockPos, reach int32) bool { return reach == 1 && at.X < 32 }
	b.tickVisitors(nil)
	return b, p, sky
}

func TestSiegesComeAtMidnight(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, version string) {
		b, _, sky := newSiege(t, version)
		equal(t, "sieges before midnight", b.nights(sky, 40, siegeHour-40, siegeHour), 0)
		const nights = 600
		sieges := b.nights(sky, nights, siegeHour-1, siegeHour+4)
		farmShare(t, "nights with a siege", sieges, nights, 1.0/siegeOdds)
	})
}

// TestFilesSayTheHourOfSieges has a clock at many times its pace, which meets the hour or steps over it, and other files.
func TestFilesSayTheHourOfSieges(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, version string) {
		b, _, sky := newSiege(t, version)
		b.look(b.rooms[b.level.Index])
		const nights = 300
		drawn := func(from int64) (n int) {
			for range nights {
				*b.siege() = siege{}
				for sky.day = from; sky.day < from+40; sky.day += 7 {
					b.tickVisitors(nil)
					if b.siege().due {
						n++
						break
					}
				}
			}
			return n
		}
		b.env.Village = func(*tick.Level, geom.BlockPos, int32) bool { return false }
		farmShare(t, "nights that meet the hour", drawn(siegeHour-14), nights, 1.0/siegeOdds)
		equal(t, "nights that step over it", drawn(siegeHour-15), 0)

		const file = "data/minecraft/timeline/day.json"
		raw, _ := b.data.Files(file)
		const mark = `"minecraft:roll_village_siege":18000`
		if strings.Contains(string(raw), mark) == (version == "1.21.11") {
			t.Fatalf("the hour is in the file: %v", version == "1.21.11")
		}
		for _, c := range []struct {
			with string
			hour int64
		}{{`"minecraft:roll_village_siege":17000`, 17000}, {`"minecraft:roll_village_siege":{"ticks":1}`, 1}, {`"minecraft:other":5`, -1}} {
			with, hour := c.with, c.hour
			d := loadPack(t, version)
			files := d.Files
			d.Files = func(path string) ([]byte, bool) {
				if path == file {
					return []byte(strings.Replace(string(raw), mark, with, 1)), true
				}
				return files(path)
			}
			b.siegeHour = newLabWith(t, d, nil).siegeHour
			if version == "1.21.11" {
				hour = siegeHour
			}
			equal(t, "the hour with "+with, b.siegeHour, hour)
			if hour != siegeHour {
				equal(t, "nights with one at midnight", drawn(siegeHour-14), 0)
			}
			if hour > 0 {
				farmShare(t, "nights with one at that hour", drawn(hour), nights, 1.0/siegeOdds)
			}
		}
	})
}

func TestSiegeOfAVillage(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, version string) {
		b, _, sky := newSiege(t, version)
		sky.day = siegeHour + 1
		b.look(b.rooms[b.level.Index])
		x := &b.visitorsOf(int(b.level.Index)).siege
		for range 10 {
			g := b.visitorsAsk(nil)
			x.due = true
			var when []int
			b.tickVisitors(nil)
			middle := x.at
			for i := range 80 {
				if n := len(g.came); n > len(when) {
					when = append(when, i)
				}
				b.tickVisitors(nil)
			}
			if d := math.Hypot(float64(middle.X), float64(middle.Z)); d < siegeAway-1.5 || d > siegeAway+1.5 {
				t.Errorf("it begins %v blocks from the player", d)
			}
			equal(t, "it is over", x.due, false)
			x.begun = false
			if len(when) < 9 || len(when) > siegeSize || (when[len(when)-1]-when[0])%siegeEvery != 0 || when[len(when)-1] > siegeSize*siegeEvery {
				t.Errorf("zombies come after %v ticks", when)
			}
			for _, e := range g.came {
				at := e.Body.Pos
				if e.Type != b.Types.ID("minecraft:zombie") && e.Type != b.Types.ID("minecraft:chicken") || math.Abs(at.X-float64(middle.X)) > siegeSide/2 || math.Abs(at.Z-float64(middle.Z)) > siegeSide/2 || at.X >= 32 || at.Y != 64 {
					t.Errorf("%s at %v, the middle is at %v", b.data.Entities[e.Type].Key, at, middle)
				}
			}
			b.visitorsLeave()
		}
	})
}

// TestSiegesNeedADayBetween also lets the time stand still at midnight: each tick draws again then, for the siege that goes on, too.
func TestSiegesNeedADayBetween(t *testing.T) {
	b, _, sky := newSiege(t, "26.4.1")
	b.look(b.rooms[b.level.Index])
	for range 5 {
		*b.siege() = siege{}
		g := b.visitorsAsk(nil)
		var when []int
		for i := range 3000 {
			b.tickVisitors(nil)
			if n := g.why[Sieging]; n > len(when) {
				when = append(when, i)
			}
		}
		if n := len(when); n < 15 || n > siegeSize || when[n-1]-when[0] < 200 {
			t.Errorf("zombies come after %v ticks", when)
		}
		equal(t, "one siege, not two", b.siege().begun, true)
		sky.darkness = 0
		b.look(b.rooms[b.level.Index])
		b.tickVisitors(nil)
		equal(t, "after a day", *b.siege(), siege{})
		sky.darkness = night
		b.look(b.rooms[b.level.Index])
		b.visitorsLeave()
	}
}

func (b *lab) siege() *siege { return &b.visitorsOf(int(b.level.Index)).siege }

// TestSiegesWait has what keeps a siege that was drawn from beginning, and what ends the wait.
func TestSiegesWait(t *testing.T) {
	b, p, sky := newSiege(t, "26.4.1")
	x := &b.visitorsOf(int(b.level.Index)).siege
	village := b.env.Village
	for _, c := range []struct {
		what        string
		change      func()
		begins, due bool
	}{
		{"in a village", func() {}, true, true},
		{"outside", func() { b.env.Village = func(*tick.Level, geom.BlockPos, int32) bool { return false } }, false, true},
		{"on the island of mushrooms", func() { b.visitorBiome("mushroom_fields") }, false, true},
		{"as a spectator", func() { p.Mode = Spectator }, false, true},
		{"without births", func() { b.rules.off["minecraft:spawn_mobs"] = true }, false, true},
		{"without monsters", func() { b.rules.off["minecraft:spawn_monsters"] = true }, false, true},
		{"in the light of lamps", func() { b.glowing(true) }, false, true},
		{"in peace", func() { b.rules.difficulty = peaceful }, false, false},
		{"at sunrise", func() { sky.darkness = siegeDawn }, false, false},
		{"when it is too bright for zombies", func() { sky.darkness = siegeDawn + 1 }, false, true},
	} {
		*x = siege{due: true}
		sky.day = siegeHour + 1
		c.change()
		b.look(b.rooms[b.level.Index])
		b.tickVisitors(nil)
		equal(t, c.what+": begun, still expected", [2]bool{x.begun, x.due}, [2]bool{c.begins, c.due})
		b.env.Village, b.rules.difficulty, sky.darkness, p.Mode = village, normal, night, Survival
		clear(b.rules.off)
		b.visitorBiome("plains")
		b.glowing(false)
		b.visitorsLeave()
	}
}

// glowing gives the blocks above the ground light.
func (b *lab) glowing(on bool) {
	for c := range b.level.Blocks.(*world.World).All() {
		if err := c.SetLevels(world.Glow, 9, world.Uniform(on)); err != nil {
			b.t.Fatal(err)
		}
	}
}
