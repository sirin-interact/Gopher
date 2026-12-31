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

				world := &tick.Level{Dim: &world.Dimension{Key: "test:world", Type: b.data.ID("minecraft:dimension_type", "minecraft:overworld")}}
				equal(t, "rest in another world with days", b.resting(world), true)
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
