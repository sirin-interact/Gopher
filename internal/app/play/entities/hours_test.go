package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestVillagersKeepTheHoursOfTheFiles has the days of the game with its files and without them, and those of a datapack.
func TestVillagersKeepTheHoursOfTheFiles(t *testing.T) {
	type row struct {
		day          int64
		adult, child Duty
	}
	usual := []row{
		{0, Rest, Rest}, {9, Rest, Rest}, {10, Idle, Idle}, {1999, Idle, Idle}, {2000, Work, Idle}, {2999, Work, Idle}, {3000, Work, Play},
		{5999, Work, Play}, {6000, Work, Idle}, {8999, Work, Idle}, {9000, Meet, Idle}, {9999, Meet, Idle}, {10000, Meet, Play}, {10999, Meet, Play},
		{11000, Idle, Play}, {11999, Idle, Play}, {12000, Rest, Rest}, {23999, Rest, Rest}, {24000 + 9, Rest, Rest}, {7*24000 + 2000, Work, Idle},
	}
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		read, text := b.data.Files, ""
		t.Cleanup(func() { b.data.Files = read })
		check := func(what string, list []row) {
			t.Helper()
			learnHours(b.Entities)
			for _, r := range list {
				sky.day = r.day
				if adult, child := b.duty(b.level, false), b.duty(b.level, true); adult != r.adult || child != r.child {
					t.Errorf("%s: %d and %d at %d, want %d and %d", what, adult, child, r.day, r.adult, r.child)
				}
			}
		}
		if _, ok := read(timetable); !ok {
			t.Error("this version has no such file")
		}
		check("with the file", usual)
		b.data.Files = nil
		check("without files", usual)
		b.data.Files = func(path string) ([]byte, bool) {
			if path == timetable {
				return []byte(text), text != ""
			}
			return read(path)
		}
		for _, text = range []string{"", "{", "{}", `{"tracks":{"minecraft:gameplay/villager_activity":{"keyframes":[]}}}`} {
			check("with the file "+text, usual)
		}
		text = `{"period_ticks":1000,"tracks":{"minecraft:gameplay/villager_activity":{"keyframes":[{"ticks":500,"value":"minecraft:rest"},{"ticks":100,"value":"meet"},{"ticks":700,"value":"test:dance"}]}}}`
		check("a datapack", []row{{99, Idle, Idle}, {100, Meet, Idle}, {499, Meet, Idle}, {500, Rest, Idle}, {700, Idle, Idle}, {1100, Meet, Idle}, {2600, Rest, Idle}})
	})
}

// TestChildrenSleepByTheirOwnHours has a datapack in which children rest while adults work, and play while they rest.
func TestChildrenSleepByTheirOwnHours(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		read := b.data.Files
		t.Cleanup(func() { b.data.Files = read })
		b.data.Files = func(path string) ([]byte, bool) {
			if path == timetable {
				return []byte(`{"tracks":{"minecraft:gameplay/baby_villager_activity":{"keyframes":[{"ticks":10,"value":"idle"},{"ticks":8000,"value":"rest"},{"ticks":13000,"value":"play"}]}}}`), true
			}
			return read(path)
		}
		learnHours(b.Entities)
		b.findAttributes()
		b.place(18, 64, 2, 22, 67, 6, "stone")
		var folk [4]*Villager
		for i, at := range [...]geom.BlockPos{{X: 6, Y: 64, Z: 4}, {X: 20, Y: 68, Z: 4}, {X: 6, Y: 64, Z: -26}, {X: 20, Y: 68, Z: -26}} { // two of children, one out of reach
			if i == 3 {
				b.place(18, 64, -28, 22, 67, -24, "stone")
			}
			b.villageBed(at.X, at.Y, at.Z)
			e, _, x := b.villager(2.5, float64(at.Z)+0.5)
			if folk[i], x.Mind.Home = x, b.here(at.X, at.Y, at.Z); i < 2 {
				b.SetGrowth(e, -24000)
			}
		}
		sky.day = 8500
		b.pass(600)
		equal(t, "the child is asleep in the afternoon", folk[0].slumber.asleep, true)
		equal(t, "the adult is asleep in the afternoon", folk[2].slumber.asleep, false)
		b.pass(claimLate - 600 + 2*claimEvery)
		equal(t, "the child keeps a bed out of reach", folk[1].Mind.Home == b.here(20, 68, 4), false)
		equal(t, "the adult keeps a bed out of reach", folk[3].Mind.Home == b.here(20, 68, -26), true)
		sky.day = 13500
		b.pass(600)
		equal(t, "the child is asleep at night", folk[0].slumber.asleep, false)
		equal(t, "the adult is asleep at night", folk[2].slumber.asleep, true)
	})
}

// TestVillagersStrollAlone compares how much they walk about with the official server. No player is there. Those who meet others stand
// together and walk less.
func TestVillagersStrollAlone(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		sky.day = 1000
		b.place(0, 64, 0, 0, 64, 0, "air")
		for _, c := range []struct {
			folk, ticks int
			x, z        float64 // of the first one
			share       float64 // of the time, officially
		}{{1, 8000, 0.5, 0.5, 0.445}, {12, 2000, -30.5, -20.5, 0.305}} {
			moves, n := 0.0, 0.0
			for range 12 {
				var folk []*entity.Entity
				for i := range c.folk {
					e, _, _ := b.villager(c.x+float64(i%4*20), c.z+float64(i/4*20))
					folk = append(folk, e)
				}
				for range c.ticks {
					b.pass(1)
					for _, e := range folk {
						if n++; e.Logic.(*Mob).moving() {
							moves++
						}
					}
				}
				for _, e := range folk {
					b.exit(e, entity.Discarded)
				}
			}
			if share := moves / n; math.Abs(share-c.share) > 0.04 {
				t.Errorf("%d walk for %.3f of the time, not %.3f", c.folk, share, c.share)
			}
		}
	})
}

// TestVillagersLiveThroughADay has a village without players that rests in between, with a clock that somebody turns.
func TestVillagersLiveThroughADay(t *testing.T) {
	inVillages(t, func(t *testing.T, b *lab, sky *testSky, _ *bobberFeels) {
		b.env.Clock = func(*tick.Level) int64 { return 5000 + int64(b.clock) }
		drowsy(nil)(&b.env)
		b.Reconfigure()
		sky.day = 1000
		var folk []*Villager
		var who []*entity.Entity
		for i := range int32(4) {
			b.villageBed(30, 64, 4*i)
			e, x := b.bellGoer(-20.5, float64(4*i)+0.5)
			x.Mind.Home = b.here(30, 64, 4*i)
			folk, who = append(folk, x), append(who, e)
		}
		asleep := func() (n int) {
			for _, x := range folk {
				if x.slumber.asleep {
					n++
				}
			}
			return n
		}
		resting := func() (n int) {
			for _, e := range who {
				if b.rests(e.Logic.(*Mob)) {
					n++
				}
			}
			return n
		}
		b.lives(sky, 700, nil)
		equal(t, "rest in the morning", resting(), 4)
		for round := range 2 {
			sky.day = 9000
			b.lives(sky, 400, nil)
			for _, e := range who {
				if far := steps(blockAt(e.Body.Pos), geom.BlockPos{Y: 64}); far > bellNear+bellCrowd {
					t.Errorf("round %d: %d blocks from the bell", round, far)
				}
			}
			equal(t, "rest at the bell", resting(), 4)
			sky.day = 12000
			b.lives(sky, 550, nil)
			equal(t, "in bed at night", asleep(), 4)
			b.lives(sky, 100, nil)
			equal(t, "rest in bed", resting(), 4)
			sky.day = 24000
			b.lives(sky, 60, nil)
			equal(t, "in bed in the morning", asleep(), 0)
			sky.day = 13000
			b.lives(sky, 600, nil)
			equal(t, "in bed after the clock was turned", asleep(), 4)
			b.place(30, 64, -1, 30, 64, 0, "air")
			b.lives(sky, 45, nil)
			equal(t, "in bed when one of the beds is gone", asleep(), 3)
			b.villageBed(30, 64, 0)
			folk[0].Mind.Home = b.here(30, 64, 0)
			sky.day = 24000
			b.lives(sky, 700, nil)
			equal(t, "rest in the morning after", resting(), 4)
		}
	})
}
