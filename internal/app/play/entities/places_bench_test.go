package entities

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/clock"
)

const (
	placesApart  = 300 // blocks
	placesWide   = 32
	placesRun    = 10 // chunks around each player
	placesSlimes = 65 // around each group, of the 70 that may be there
)

// newPlaces is a flat world by day with groups of players far from each other, in which every chunk runs that is near them.
func newPlaces(t testing.TB, groups, each int) *zooPark {
	z, r := newZooPark(t, zooLatest, geom.ChunkPos{}, false), rand.New(rand.NewPCG(7, 7))
	z.env.Sky = &testSky{day: 6000}
	w, plains := z.level.Blocks.(*world.World), z.data.ID(biomes, "minecraft:plains")
	var ground [world.Volume]uint16
	for i := range ground[:4<<8] {
		s, err := z.data.ParseState([]string{"bedrock", "dirt", "dirt", "grass_block"}[i>>8])
		if err != nil {
			t.Fatal(err)
		}
		ground[i] = uint16(s)
	}
	living := slices.Repeat([]uint16{uint16(plains)}, z.data.BiomeSize)
	runs, side := map[geom.ChunkPos]bool{}, int(math.Ceil(math.Sqrt(float64(groups))))
	for g := range groups {
		x, s := float64(g%side*placesApart), float64(g/side*placesApart)
		home := entity.ChunkAt(geom.Vec3{X: x, Z: s})
		const reach = placesRun + placesWide/16
		for i := range int32((2*reach + 1) * (2*reach + 1)) {
			p := geom.ChunkPos{X: home.X + i%(2*reach+1) - reach, Z: home.Z + i/(2*reach+1) - reach}
			if runs[p] {
				continue
			}
			c := z.level.Dim.NewColumn(p)
			if err := c.Fill(1, &ground); err != nil {
				t.Fatal(err)
			}
			for n := range 2 {
				if err := c.FillBiomes(n+1, living); err != nil {
					t.Fatal(err)
				}
			}
			c.BuildHeights()
			if err := w.Add(c); err != nil {
				t.Fatal(err)
			}
			runs[p] = true
		}
	}
	z.light(-64)
	w.ClearChanges()
	z.env.Active = func(_ *tick.Level, p geom.ChunkPos) bool { return runs[p] }
	z.env.Runs = func(*Player) (int32, int32) { return placesRun, placesRun - 1 }
	near := func(g int, least, most float64) geom.Vec3 {
		way, far := r.Float64()*2*math.Pi, least+r.Float64()*(most-least)
		return geom.Vec3{X: float64(g%side*placesApart) + far*math.Cos(way), Y: -60, Z: float64(g/side*placesApart) + far*math.Sin(way)}
	}
	z.invite(groups*each, func(i int) geom.Vec3 { return near(i/each, 0, placesWide) })
	for i := range groups * placesSlimes {
		if z.Spawn(z.level, z.Types.ID("minecraft:slime"), near(i/placesSlimes, 40, 120), Naturally) == nil {
			t.Fatal("no slime")
		}
	}
	return z
}

// wander lets every third player take a step.
func (z *zooPark) wander(now int) {
	r := z.rooms[0]
	for i := 0; i < len(r.players); i += 3 {
		p, way := r.players[i], 0.2
		if (now+i)/200&1 == 0 {
			way = -way
		}
		p.Body.Pos.X += way
		r.ents.Moved(p.Entity)
	}
}

// BenchmarkPlaces measures what players in many places cost in a tick, on one worker.
func BenchmarkPlaces(b *testing.B) {
	for _, c := range []struct{ groups, each int }{{1, 10}, {500, 20}} {
		b.Run(fmt.Sprintf("%d x %d players", c.groups, c.each), func(b *testing.B) {
			z := newPlaces(b, c.groups, c.each)
			r, w := z.rooms[0], &z.workers[0]
			measure := func(name string, pass func(tk *tick.Tick) (serial, all time.Duration)) {
				b.Run(name, func(b *testing.B) {
					b.ReportAllocs()
					var serial, all []time.Duration
					for n := range b.N {
						z.wander(n)
						s, a := pass(&tick.Tick{Number: uint64(n), Levels: []*tick.Level{z.level}})
						serial, all = append(serial, s), append(all, a-s)
					}
					// The fastest rounds count, as in BenchmarkMobs.
					slices.Sort(serial)
					slices.Sort(all)
					b.ReportMetric(float64(serial[b.N/10].Nanoseconds())/1000, "µs/serial")
					b.ReportMetric(float64(all[b.N/10].Nanoseconds())/1000, "µs/workers")
					b.ReportMetric(0, "ns/op")
				})
			}
			var intents []tick.Intent
			var keys []tick.RegionKey
			measure("spawning", func(tk *tick.Tick) (serial, all time.Duration) {
				start := clock.Now()
				keys = spawning{z.Entities}.Regions(tk, keys[:0])
				serial, intents = clock.Now()-start, intents[:0]
				for _, k := range keys {
					chunks := parkChunks(k)
					intents = spawning{z.Entities}.Compute(tk, 0, k, chunks[:], intents)
				}
				return serial, clock.Now() - start
			})
			regions := func(tk *tick.Tick) []tick.RegionKey {
				keys = motion{z.Entities}.Regions(tk, keys[:0])
				slices.SortFunc(keys, func(a, b tick.RegionKey) int { return cmp.Or(cmp.Compare(a.Z, b.Z), cmp.Compare(a.X, b.X)) })
				return slices.Compact(keys)
			}
			measure("who is around", func(tk *tick.Tick) (serial, all time.Duration) {
				start := clock.Now()
				list := regions(tk)
				serial = clock.Now() - start
				w.enter(z.Entities, r)
				for _, k := range list {
					w.gather(k)
				}
				return serial, clock.Now() - start
			})
			measure("who is nearest", func(tk *tick.Tick) (serial, all time.Duration) {
				list := regions(tk)
				start := clock.Now()
				w.enter(z.Entities, r)
				for _, k := range list {
					w.gather(k)
					for _, p := range parkChunks(k) {
						for _, e := range r.ents.InChunk(p) {
							(&thought{w: w, e: e}).nearest()
						}
					}
				}
				return 0, clock.Now() - start
			})
			measure("counting", func(*tick.Tick) (serial, all time.Duration) {
				start := clock.Now()
				z.count(r)
				return clock.Now() - start, clock.Now() - start
			})
			b.Run("ticks of 16 workers", func(b *testing.B) {
				const warmup = 20
				took := z.run(16, warmup+b.N, z.wander)[warmup:]
				slices.Sort(took)
				b.ReportMetric(float64(took[b.N/2].Nanoseconds())/1000, "µs/median")
				b.ReportMetric(float64(took[b.N*9/10].Nanoseconds())/1000, "µs/slow")
				b.ReportMetric(0, "ns/op")
			})
		})
	}
}
