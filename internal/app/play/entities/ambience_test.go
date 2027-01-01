package entities

import (
	"math"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/ambience"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	workBegins   = 2000
	workEnds     = 9000
	catGiftFrom  = 23667
	catGiftUntil = 362
	catGiftOdds  = 0.7
)

// patch adds a datapack that replaces files of data/minecraft, as if the server had started with it.
func (b *lab) patch(files map[string]string) {
	d := b.data
	b.Entities.data = d.With(&registry.Fresh{Tags: d.Tags, List: d.Dir, File: func(path string) ([]byte, bool) {
		if text, ok := files[strings.TrimSuffix(strings.TrimPrefix(path, "data/minecraft/"), ".json")]; ok {
			return []byte(text), true
		}
		return d.Files(path)
	}})
	b.findAttributes()
	b.Entities.data = d
}

// inEveryClimate has worlds with biomes, which most of the others do without.
func inEveryClimate(t *testing.T, sky *testSky, f func(t *testing.T, b *lab)) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, p := newVisitorLab(t, version, sky)
			b.SetMode(p, Spectator)
			f(t, b)
		})
	}
}

// climate gives a biome to the middle of the world.
func (b *lab) climate(biome string) {
	for i := range int32(16 * 16 * 16) {
		if !b.level.Blocks.Column(geom.ChunkPos{}).SetBiome(i&15, 64+i>>8, i>>4&15, b.data.ID(biomes, key.MC(biome))) {
			b.t.Fatalf("no biome %s", biome)
		}
	}
}

// TestBiomesDecideAboutBeings has a datapack that turns everything around in the desert, and nothing in the plains.
func TestBiomesDecideAboutBeings(t *testing.T) {
	inEveryClimate(t, &testSky{day: 1000}, func(t *testing.T, b *lab) {
		b.patch(map[string]string{"worldgen/biome/desert": `{"attributes":{"minecraft:gameplay/piglins_zombify":false,"minecraft:gameplay/snow_golem_melts":false,"minecraft:gameplay/monsters_burn":true,
			"minecraft:gameplay/bees_stay_in_hive":{"modifier":"or","argument":true},"minecraft:gameplay/surface_slime_spawn_chance":1,"minecraft:gameplay/cat_waking_up_gift_chance":0.25}}`})
		for biome, want := range map[string][5]bool{"plains": {true, false, true, false, false}, "desert": {false, false, true, true, true}} {
			b.climate(biome)
			b.pass(1)
			r, at := b.rooms[0], geom.BlockPos{Y: 64}
			d := dice(1)
			slimes := 0
			for range 200 {
				if r.slimy(b.Entities, &d, at) {
					slimes++
				}
			}
			got := [5]bool{r.grants(b.says.zombify, at), r.grants(b.says.melts, at), r.grants(b.says.burns, at), r.grants(b.says.hives, at), slimes == 200}
			equal(t, "in "+biome, got, want)
			x := r.scene(at)
			near(t, "gifts of cats in "+biome, b.says.gifts.Number(&x), map[string]float64{"plains": 0, "desert": 0.25}[biome])
		}
	})
}

// TestTimelinesDecideAboutBeings has a datapack in which villagers work at night and patrols come at once, but not on every day.
func TestTimelinesDecideAboutBeings(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.patch(map[string]string{
			"timeline/villager_schedule": `{"period_ticks":24000,"tracks":{"minecraft:gameplay/villager_activity":{"keyframes":[{"ticks":0,"value":"rest"},{"ticks":12000,"value":"minecraft:work"}]},
				"minecraft:gameplay/baby_villager_activity":{"keyframes":[{"ticks":0,"value":"minecraft:play"}]}}}`,
			"timeline/early_game": `{"period_ticks":2000,"tracks":{"minecraft:gameplay/can_pillager_patrol_spawn":{"modifier":"and","keyframes":[{"ticks":0,"value":true},{"ticks":1000,"value":false}]}}}`,
		})
		e, m, _ := b.villager(0.5, 0.5)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		sky, r := b.env.Sky.(*testSky), b.rooms[0]
		for _, c := range []struct {
			day     int64
			what    string
			patrols bool
		}{{0, "rest", true}, {11999, "rest", false}, {12000, "work", true}, {23999, "work", false}, {24500, "rest", true}} {
			sky.day = c.day
			equal(t, "what villagers do", b.busy(r, e), c.what)
			equal(t, "patrols come", b.patrolsMay(r, p, geom.BlockPos{Y: 64}), c.patrols)
		}
		b.SetGrowth(e, forever)
		equal(t, "what children do", [2]any{m.Baby(), b.busy(r, e)}, [2]any{true, "play"})
	})
}

// TestWhereMonstersBurn has zombies under the open sky at noon.
func TestWhereMonstersBurn(t *testing.T) {
	sky := &testSky{}
	inEveryClimate(t, sky, func(t *testing.T, b *lab) {
		*sky = testSky{day: 6000}
		burns := func(l *tick.Level) bool {
			b.level = l
			e, m := b.put("zombie", 0.5, 64, 0.5)
			m.Still = true
			defer b.exit(e, entity.Discarded)
			for range 300 {
				if b.pass(1); m.Fire > 0 {
					return true
				}
			}
			return false
		}
		home := b.level
		end := &tick.Level{Index: 1, Blocks: home.Blocks, Dim: &world.Dimension{Key: "minecraft:the_end", Type: b.data.ID("minecraft:dimension_type", "minecraft:the_end"), MinY: -64, Sections: 24, SkyLight: true}}
		b.AddLevel(end)
		b.climate("plains")
		equal(t, "in the sun", burns(home), true)
		equal(t, "in the end", burns(end), false)
		equal(t, "is it day in the end", b.rooms[1].sunny, false)
		b.level, sky.raining = home, true
		equal(t, "in the rain", burns(home), false)
		b.place(-1, 70, -1, 1, 70, 1, "glass")
		home.Blocks.Column(geom.ChunkPos{}).BuildHeights()
		equal(t, "under glass while it rains", burns(home), true)
		b.place(-1, 70, -1, 1, 70, 1, "air")
		home.Blocks.Column(geom.ChunkPos{}).BuildHeights()
		b.climate("desert")
		equal(t, "in a desert while it rains elsewhere", burns(home), true)
		sky.raining, sky.day = false, 13000
		equal(t, "at night", burns(home), false)
	})
}

// TestWhenItIsDay asks what endermen, patrols, foxes, iron golems and burning undead go by. Rain does not end the day.
func TestWhenItIsDay(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		sky := b.env.Sky.(*testSky)
		levels := map[string]*tick.Level{"overworld": b.level, "the_nether": b.addLevel("minecraft:the_nether", 1), "the_end": b.addLevel("minecraft:the_end", 2)}
		for _, c := range []struct {
			what string
			sky  testSky
			day  bool // in the overworld
		}{{"noon", testSky{day: 6000}, true}, {"rain", testSky{day: 6000, raining: true, darkness: 3}, true}, {"a thunderstorm", testSky{day: 6000, raining: true, thunder: true, darkness: 5}, false}, {"night", testSky{day: 18000, darkness: night}, false}} {
			*sky = c.sky
			for name, l := range levels {
				r := b.rooms[l.Index]
				b.look(r)
				equal(t, "day in "+name+" at "+c.what, r.sunny, c.day && name == "overworld")
			}
		}
	})
}

// TestSlimesByTheMoon goes through eight nights. Where there is no moon, there are no such slimes.
func TestSlimesByTheMoon(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		sky, r := b.env.Sky.(*testSky), b.rooms[0]
		for day, want := range []float64{0.5, 0.375, 0.25, 0.125, 0, 0.125, 0.25, 0.375, 0.5} {
			sky.day = int64(day)*24000 + 14000
			d, n := dice(uint64(day+1)), 0
			for range 4000 {
				if r.slimy(b.Entities, &d, geom.BlockPos{Y: 64}) {
					n++
				}
			}
			if got := float64(n) / 4000; math.Abs(got-want) > 0.04 {
				t.Errorf("in night %d: %.3f, not %.3f", day, got, want)
			}
		}
		nether := ambience.Scene{Dimension: b.data.ID("minecraft:dimension_type", "minecraft:the_nether"), Biome: registry.None, Clock: func(key.Key) int64 { return 14000 }}
		equal(t, "slimes by the moon of the nether", b.says.slimes.Number(&nether), 0)
	})
}

// TestWhatHoldsForARegion compares what beings ask for once in a region with an answer for each of them, in and out of the desert, where a
// datapack turns some of it around.
func TestWhatHoldsForARegion(t *testing.T) {
	for what, files := range map[string]map[string]string{"plain": nil, "patched": {
		"worldgen/biome/desert": `{"attributes":{"minecraft:gameplay/bees_stay_in_hive":{"modifier":"or","argument":true},"minecraft:gameplay/villager_activity":"meet"}}`,
	}} {
		t.Run(what, func(t *testing.T) {
			inEveryClimate(t, &testSky{day: 1}, func(t *testing.T, b *lab) {
				b.patch(files)
				b.climate("desert")
				var asked, resting atomic.Int32
				k := *b.kinds[b.Types.ID("minecraft:villager")]
				k.act = func(t *thought) {
					for range 2 {
						for _, a := range []*ambience.Attribute{b.says.burns, b.says.hives, b.says.zombify, b.says.melts} {
							if got, want := t.grants(a), t.w.room.grants(a, blockAt(t.b.Pos)); got != want {
								b.t.Fatalf("at %v on tick %d it is %v, want %v", t.b.Pos, b.env.Sky.(*testSky).day, got, want)
							}
						}
						tracked := b.customs.adultTrack
						if t.m.Baby() {
							tracked = b.customs.childTrack
						}
						if got, want := t.scheduledDuty(), t.asksDuty(tracked); got != want {
							b.t.Fatalf("at %v on tick %d it is time for %v, want %v", t.b.Pos, b.env.Sky.(*testSky).day, got, want)
						} else if got == Rest {
							resting.Add(1)
						}
						asked.Add(1)
					}
				}
				b.teach("villager", &k)
				for i := range 6 {
					e, _ := b.put("villager", 14.5+float64(i%3), 64, 4.5+float64(i)) // in the desert and out of it
					if i > 2 {
						b.SetGrowth(e, forever)
					}
				}
				sky := b.env.Sky.(*testSky)
				for sky.day = 1; sky.day < 26000; sky.day += 499 {
					sky.raining = sky.day%3 == 0
					b.pass(1)
				}
				if all, night := asked.Load(), resting.Load(); all < 500 || night == 0 || night == all {
					t.Errorf("asked %d times, %d of them at night", all, night)
				}
			})
		})
	}
}
