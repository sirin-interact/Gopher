package entities

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// ownSky has half a day more on the clocks of the overworld than on those of all other worlds, which go on although no day follows them.
type ownSky struct{ *testSky }

func (s ownSky) DayTime(l *tick.Level) int64 {
	if l.Dim.Key != "minecraft:overworld" {
		return 0
	}
	return s.Clock(l, Days)
}

func (s ownSky) Clock(l *tick.Level, _ key.Key) int64 {
	if l.Dim.Key != "minecraft:overworld" {
		return s.day
	}
	return s.day + 12000
}

// TestVillagersLiveByTheirOwnWorld has villagers in the nether and in the end. On Paper 1.21.11, 26.3 and 26.4.1 they sleep and work by the clock of their own world that has the name of the overworld: with that at 18000
// and the clocks of the overworld itself at 3000 they sleep, and the other way round they do not.
func TestVillagersLiveByTheirOwnWorld(t *testing.T) {
	for _, v := range versions {
		for i, dimension := range []key.Key{"minecraft:the_nether", "minecraft:the_end"} {
			t.Run(v+" "+string(dimension), func(t *testing.T) {
				sky := &testSky{day: 14000}
				b := newPackLab(t, v, sky)
				b.env.Sky = ownSky{sky}
				b.landOf(dimension, int16(i+1), 2)
				e, m, x := b.villager(5.75, 5.5)
				b.env.Clock = func(*tick.Level) int64 { return sky.day }
				m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false)
				b.pass(dutyEvery) // until it knows that it is night
				b.place(7, 64, 5, 7, 64, 5, "composter")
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
					b.works(e)
					equal(t, "uses of an offer at "+strconv.FormatInt(c.day, 10), x.Trader.Offers[0].Uses, c.want)
				}

				sky.day = 14000
				for name, rests := range map[key.Key]bool{dimension: true, "test:world": true, "minecraft:overworld": false} {
					l := &tick.Level{Dim: &world.Dimension{Key: name, Type: b.data.ID("minecraft:dimension_type", "minecraft:overworld")}}
					equal(t, "rest in "+string(name), b.resting(l), rests)
				}
			})
		}
	}
}

// TestHoursOfVillagers has those of the data files of the game.
func TestHoursOfVillagers(t *testing.T) {
	names := map[string]Duty{"minecraft:idle": Idle, "minecraft:work": Work, "minecraft:meet": Meet, "minecraft:rest": Rest, "minecraft:play": Play}
	inEveryVersion(t, func(t *testing.T, version string) {
		sky := &testSky{}
		b := newPackLab(t, version, sky)
		var file struct {
			Tracks map[string]struct {
				Keyframes []struct {
					Ticks int64
					Value string
				}
			}
		}
		raw, _ := b.data.Files("data/minecraft/timeline/villager_schedule.json")
		if err := json.Unmarshal(raw, &file); err != nil {
			t.Fatal(err)
		}
		for track, baby := range map[string]bool{"minecraft:gameplay/villager_activity": false, "minecraft:gameplay/baby_villager_activity": true} {
			frames := file.Tracks[track].Keyframes
			if len(frames) == 0 {
				t.Fatalf("no %s", track)
			}
			what := names[frames[len(frames)-1].Value]
			for sky.day = 0; sky.day < dayLength; sky.day += 10 {
				for _, x := range frames {
					if x.Ticks == sky.day {
						what = names[x.Value]
					}
				}
				if got := b.duty(b.level, baby); got != what {
					t.Fatalf("%s at %d: %v, not %v", track, sky.day, got, what)
				}
			}
		}
	})
}
