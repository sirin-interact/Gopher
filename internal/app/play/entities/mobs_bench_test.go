package entities

import (
	"cmp"
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/spin"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

const (
	herdRegionsX = 20
	herdRegionsZ = 10
	herdSize     = 5000
)

// newPlain is a lab with 200 regions of hills, trees and ponds, and a player in every second one.
func newPlain(t testing.TB) (*lab, world.Slots) {
	t.Helper()
	b := newLab(t, nil)
	arena, err := offheap.New[world.Class, world.Ref](256<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { arena.Close() })
	states, err := world.NewStates(b.data)
	if err != nil {
		t.Fatal(err)
	}
	dim := &world.Dimension{Key: "minecraft:overworld", MinY: -64, Sections: 24, SkyLight: true}
	if err := dim.Bind(arena, states); err != nil {
		t.Fatal(err)
	}
	w := world.New(dim)
	r := rand.New(rand.NewPCG(3, 3))
	block := func(name string) uint16 { s, _ := b.data.ParseState(name); return uint16(s) }
	stone, grass, water, leaves := block("stone"), block("grass_block"), block("water"), block("oak_leaves")
	for x := range int32(herdRegionsX * 4) {
		for z := range int32(herdRegionsZ * 4) {
			c := dim.NewColumn(geom.ChunkPos{X: x, Z: z})
			var cells [world.Volume]uint16
			for i := range cells {
				cells[i] = stone
			}
			for s := 1; s <= 7; s++ {
				if err := c.Fill(s, &cells); err != nil {
					t.Fatal(err)
				}
			}
			for i := range cells {
				cells[i] = 0
			}
			for i := range 256 {
				h := (int(x)*16+i&15)/9%3 + (int(z)*16+i>>4)/11%2
				for y := range h {
					cells[y<<8|i] = grass
				}
			}
			for range 3 {
				at := r.IntN(256)
				for y := range 7 {
					cells[y<<8|at] = leaves
				}
			}
			for range 2 {
				at := r.IntN(256)
				cells[at] = water
			}
			if err := c.Fill(8, &cells); err != nil {
				t.Fatal(err)
			}
			c.BuildHeights()
			if err := w.Add(c); err != nil {
				t.Fatal(err)
			}
		}
	}
	b.level = &tick.Level{Dim: dim, Blocks: w}
	b.AddLevel(b.level)
	return b, arena
}

// populate fills the plain with a mix of everything that behaves.
func (b *lab) populate(n, players int) {
	r := rand.New(rand.NewPCG(4, 4))
	at := func() geom.Vec3 {
		x, z := r.Float64()*(herdRegionsX*64-2)+1, r.Float64()*(herdRegionsZ*64-2)+1
		c := b.level.Blocks.Column(geom.ChunkPos{X: int32(x) >> 4, Z: int32(z) >> 4})
		return geom.Vec3{X: float64(int32(x)) + 0.5, Y: float64(c.Height(world.MotionBlocking, int32(x), int32(z))), Z: float64(int32(z)) + 0.5}
	}
	for i := range players {
		b.join(fmt.Sprint("Player", i), 0, 0, 0)
		b.Move(b.Players()[i].Entity, Place{Level: b.level, Pos: at()})
	}
	var kinds []registry.ID
	for _, name := range []string{"cow", "pig", "sheep", "chicken", "villager", "zombie", "skeleton", "creeper", "spider", "slime", "enderman"} {
		kinds = append(kinds, b.Types.ID(key.MC(name)))
	}
	for i := range n {
		e := b.Spawn(b.level, kinds[i%len(kinds)], at(), Summoned)
		e.Logic.(*Mob).Stays = true
	}
}

// herd runs the plain in the real engine and returns how long the ticks took.
func herd(t testing.TB, workers, ticks, warmup int, prepare func(*lab)) (took []time.Duration, left int) {
	b, slots := newPlain(t)
	pool := work.NewPool(workers)
	defer pool.Close()
	e := tick.New(tick.Options{
		Clock: tick.Clock{Now: clock.Now, Pause: func() { spin.Pause(1) }}, Pool: pool, Plugins: &fake.Plugins{}, Slots: slots, Online: func() int { return 1 }, Log: testLog{t},
	})
	e.AddLevel(b.level)
	b.Install(e, workers)
	prepare(b)
	var start time.Duration
	e.AddInput(system{"start", func(*tick.Tick) { start = clock.Now() }})
	n := 0
	e.AddEnd(system{"stop", func(tk *tick.Tick) {
		if n++; n > warmup {
			took = append(took, clock.Now()-start)
		}
		for _, p := range b.Players() {
			b.SetHealth(p.Entity, 20)
		}
		b.audience.watchers, b.audience.near, b.audience.everyone = b.audience.watchers[:0], b.audience.near[:0], b.audience.everyone[:0]
		if n == warmup+ticks {
			e.Stop("done")
		}
	}})
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	return took, b.level.Ents.(*entity.Index).Len()
}

func BenchmarkHerd(b *testing.B) {
	for _, players := range []int{0, 100} {
		b.Run(fmt.Sprint(players, " players"), func(b *testing.B) {
			took, left := herd(b, 8, max(b.N, 100), 200, func(l *lab) { l.populate(herdSize, players) })
			report(b, took)
			b.ReportMetric(float64(left), "entities")
		})
	}
}

// TestHerdBudget needs a machine that does nothing else.
func TestHerdBudget(t *testing.T) {
	if os.Getenv("GOPHER_PERF") == "" {
		t.Skip("GOPHER_PERF is not set")
	}
	const budget = 8 * time.Millisecond
	took, left := herd(t, 8, 400, 200, func(l *lab) { l.populate(herdSize, 100) })
	median, slow := report(t, took)
	t.Logf("%d entities, median %v, 99th percentile %v", left, median, slow)
	if left < herdSize || median > budget {
		t.Errorf("a tick with %d entities takes %v, want at most %v", left, median, budget)
	}
}

func report(b testing.TB, took []time.Duration) (median, slow time.Duration) {
	slices.Sort(took)
	median, slow = took[len(took)/2], took[len(took)*99/100]
	if x, ok := b.(*testing.B); ok {
		x.ReportMetric(float64(median.Microseconds())/1000, "ms/tick")
		x.ReportMetric(float64(slow.Microseconds())/1000, "p99-ms/tick")
		x.ReportMetric(0, "ns/op")
	}
	return median, slow
}

// BenchmarkMobs measures what one mob costs one worker, without the engine. The fastest rounds count, because others use
// the machine at the same time.
func BenchmarkMobs(b *testing.B) {
	for _, players := range []int{0, 100} {
		b.Run(fmt.Sprint(players, " players"), func(b *testing.B) {
			l, _ := newPlain(b)
			l.populate(herdSize, players)
			tk := &tick.Tick{Levels: []*tick.Level{l.level}}
			for range 200 {
				l.pass(1)
			}
			m := motion{l.Entities}
			var took []time.Duration
			var intents []tick.Intent
			for range b.N {
				regions := m.Regions(tk, nil)
				slices.SortFunc(regions, func(a, b tick.RegionKey) int { return cmp.Or(cmp.Compare(a.Z, b.Z), cmp.Compare(a.X, b.X)) })
				regions = slices.Compact(regions)
				start := clock.Now()
				for _, k := range regions {
					var chunks [16]geom.ChunkPos
					for i := range int32(16) {
						chunks[i] = geom.ChunkPos{X: k.X<<2 + i&3, Z: k.Z<<2 + i>>2}
					}
					intents = m.Compute(tk, 0, k, chunks[:], intents)
				}
				took = append(took, clock.Now()-start)
				for i := range intents {
					l.commit(tk, l.level, &intents[i])
				}
				intents = intents[:0]
				l.tickPlayers(tk)
				l.sweep(tk)
				for _, p := range l.Players() {
					l.SetHealth(p.Entity, 20)
				}
			}
			slices.Sort(took)
			b.ReportMetric(float64(took[len(took)/10].Nanoseconds())/herdSize, "ns/mob")
			b.ReportMetric(0, "ns/op")
		})
	}
}
