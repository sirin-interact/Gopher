package publish

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Put one client and one cow in each of a row of settlements. The clients
// never see each other. Double the population and the output only doubles.
func settlements(b *testing.B, players int, heights bool) (*rig, *tick.Level, []*entity.Entity) {
	b.Helper()
	r := newRig(b, 4, func(o *Options) {
		o.Codec, o.Network = &thin{}, wires{}
		if heights {
			o.Height = func(_ *tick.Level, kind registry.ID) int32 {
				if kind == cowType {
					return 8
				}
				return 0
			}
		}
	})
	l := r.addLevel(1)
	cows := make([]*entity.Entity, players)
	for i := range players {
		x := float64(i-players/2) * 256
		e := r.spawn(l, playerType, x, -1)
		cows[i] = r.spawn(l, cowType, x+1, -1)
		v := r.Add(&wire{id: uint32(i)}, e, 2)
		v.Enter(l)
		v.follow()
		// Simulate a settled view without generating thousands of columns.
		v.area.each(v.sent.add)
		v.missing = 0
	}
	r.publish()
	return r, l, cows
}

func BenchmarkPublishRow(b *testing.B) {
	for _, players := range []int{512, 2048, 4096} {
		b.Run(fmt.Sprint(players), func(b *testing.B) {
			r, l, cows := settlements(b, players, true)
			m := &out.EntityStatus{}
			tick := func() {
				for _, e := range cows {
					e.Body.Rot.Yaw++
					r.Nearby(l, e.Body.Pos, 16, 0, m)
				}
				r.publish()
			}
			for range 4 {
				tick()
			}
			b.ReportAllocs()
			for b.Loop() {
				tick()
			}
		})
	}
}

func BenchmarkWatchersRow(b *testing.B) {
	for _, players := range []int{512, 2048, 4096} {
		b.Run(fmt.Sprint(players), func(b *testing.B) {
			r, _, cows := settlements(b, players, false)
			heard := 0
			count := func(entity.ID) { heard++ }
			b.ReportAllocs()
			for b.Loop() {
				for _, e := range cows {
					r.Watchers(e, count)
				}
			}
			if heard != b.N*players {
				b.Fatalf("%d notifications, want %d", heard, b.N*players)
			}
		})
	}
}

// Isolate routing and cleanup when only one of many settlements hears
// a sound. Rotate the sender so that the same tile is not always hot.
func BenchmarkRouteOne(b *testing.B) {
	r, l, cows := settlements(b, 4096, false)
	level := r.levelOf(l)
	m := &out.EntityStatus{}
	i := 0
	b.ReportAllocs()
	for b.Loop() {
		r.Nearby(l, cows[i].Body.Pos, 16, 0, m)
		level.index()
		level.finish(r.Publisher)
		i = (i + 1) % len(cows)
	}
}

func BenchmarkNearbyCrowd(b *testing.B) { benchmarkCrowdEvents(b, 16) }

// Almost everybody hears each sound. The sender still has to be left out.
func BenchmarkWideCrowd(b *testing.B) { benchmarkCrowdEvents(b, 128) }

func benchmarkCrowdEvents(b *testing.B, radius float64) {
	c := newCrowd(b, 1000, 4)
	m := &out.EntityStatus{}
	tick := func() {
		for _, e := range c.bodies {
			c.Nearby(c.level, e.Body.Pos, radius, e.ID, m)
		}
		c.publish()
	}
	for range 4 {
		tick()
	}
	b.ReportAllocs()
	for b.Loop() {
		tick()
	}
}

func BenchmarkHeightLimit(b *testing.B) {
	c := newCrowd(b, 1000, 4)
	c.height = func(*tick.Level, registry.ID) int32 { return 8 }
	e := c.spawn(c.level, cowType, 25, 25)
	c.publish()
	b.ReportAllocs()
	for b.Loop() {
		e.Body.Pos.Y = 64 + float64(c.tick.Number%20)
		c.publish()
	}
}

// BenchmarkCellIndex sorts the chunks that have news around groups of players, 300 blocks apart.
func BenchmarkCellIndex(b *testing.B) {
	for _, groups := range []int{5, 50, 500} {
		b.Run(fmt.Sprint(groups), func(b *testing.B) {
			random := rand.New(rand.NewPCG(1, 2))
			side := int32(math.Ceil(math.Sqrt(float64(groups))))
			var cells []*cell
			for i := range int32(groups * 16) {
				g := i / 16
				cells = append(cells, &cell{pos: geom.ChunkPos{X: g%side*19 + i%4 - 50, Z: g/side*19 + i%16/4 - 50}})
			}
			random.Shuffle(len(cells), func(i, j int) { cells[i], cells[j] = cells[j], cells[i] })
			var s cellIndex
			b.ReportAllocs()
			for b.Loop() {
				s.reset()
				s.cells = append(s.cells, cells...)
				s.build()
			}
		})
	}
}
