package chunks

import (
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/platform/clock"
)

// walker runs players through the world on the real loop at 20 blocks per second, one block per tick.
type walker struct {
	*fixture
	tickets []*Ticket
	x       int32
	holes   int // ticks in which a player stood in a chunk that was not there
	took    []time.Duration
	gaps    []time.Duration
	last    time.Duration
	each    func()
}

const (
	viewDistance       = 10
	simulationDistance = 8
)

func (w *walker) at(player int) geom.BlockPos {
	return geom.BlockPos{X: w.x, Z: int32(player) * 16 * 200}
}

func (w *walker) run(ticks int) {
	w.t.Helper()
	done := make(chan struct{})
	w.each = func() {
		w.x++
		for i, t := range w.tickets {
			p := w.at(i).Chunk()
			t.Move(p)
			if w.level(0).Blocks.Column(p) == nil {
				w.holes++
			}
		}
		if ticks--; ticks == 0 {
			w.each = nil
			close(done)
		}
	}
	w.handOver()
	ctx := w.t.Context()
	go func() {
		select {
		case <-done:
		case <-ctx.Done():
		}
		w.engine.Stop("the walk is over")
	}()
	must(w.t, w.engine.Run(ctx))
}

func newWalker(t *testing.T, prepare ...func(*fixture)) *walker {
	w := &walker{}
	w.fixture = newFixture(t, append([]func(*fixture){func(f *fixture) {
		f.generator = hills{}
		f.interval = 200
		f.info.Spawn = geom.BlockPos{X: 0, Y: 64, Z: 0}
	}}, prepare...)...)
	must(t, w.Open(t.Context(), &w.info))
	w.engine.AddInput(system{"walk", func(*tick.Tick) {
		if w.each != nil {
			w.each()
		}
	}})
	w.engine.AddPublish(publishing{w})
	w.engine.AddEnd(measure{w})
	return w
}

func (w *walker) enter(players int) {
	for i := range players {
		w.tickets = append(w.tickets, w.Ticket(w.level(0), w.at(i).Chunk(), viewDistance+1, simulationDistance))
	}
}

type publishing struct{ w *walker }

func (publishing) Name() string             { return "publish" }
func (p publishing) Items(*tick.Tick) int   { p.w.publish(); return 0 }
func (publishing) Run(*tick.Tick, int, int) {}

type measure struct{ w *walker }

func (measure) Name() string { return "measure" }
func (m measure) Run(t *tick.Tick) {
	w := m.w
	w.took = append(w.took, clock.Now()-t.Start)
	if w.last > 0 {
		w.gaps = append(w.gaps, t.Start-w.last)
	}
	w.last = t.Start
}

func quantile(list []time.Duration, q float64) time.Duration {
	sorted := slices.Sorted(slices.Values(list))
	return sorted[int(q*float64(len(sorted)-1))]
}

func TestTicksGoOnWhileTheDiskStalls(t *testing.T) {
	w := newWalker(t)
	gate := make(chan struct{})
	w.disk.set(func() { w.disk.gate = gate })
	w.enter(2)
	const ticks = 30
	started := time.Now()
	w.run(ticks)
	if took := time.Since(started); w.engine.Stats().Ticks < ticks || took > 10*time.Second {
		t.Fatalf("%d ticks in %v", w.engine.Stats().Ticks, took)
	}
	if n := w.levels[0].world.Len(); n != 49 {
		t.Fatalf("%d chunks came although the disk stalls", n)
	}
	w.disk.set(func() { w.disk.gate = nil })
	close(gate)
	must(t, w.save())
	must(t, w.Close())
}

func TestWalkingNeverBlocksTheTick(t *testing.T) {
	players, seconds := 4, 5
	if testing.Short() || raceEnabled {
		players, seconds = 2, 2
	}
	w := newWalker(t, func(f *fixture) {
		var mu sync.Mutex
		r := seeded(3, 3)
		f.disk.delay = func() time.Duration { // a slow disk
			mu.Lock()
			defer mu.Unlock()
			return time.Duration(r.IntN(3000)) * time.Microsecond
		}
	})
	w.enter(players)
	w.until("the start", func() bool {
		ready := true
		for i := range players {
			ready = ready && w.allIn(w.at(i).Chunk(), viewDistance+1)
		}
		return ready
	})
	w.took, w.gaps = nil, nil
	loaded := w.heard.count("load")
	w.run(seconds * 20)
	stats := w.engine.Stats()
	t.Logf("%d players, %d ticks, %d chunks came: tick p50 %v, p99 %v, max %v; between ticks %v on average; %d ticks skipped",
		players, len(w.took), w.heard.count("load")-loaded, quantile(w.took, 0.5), quantile(w.took, 0.99), quantile(w.took, 1), stats.Phase[tick.PhaseIdle], stats.Skipped)
	if w.holes > 0 {
		t.Errorf("players stood in missing chunks for %d ticks", w.holes)
	}
	if os.Getenv("GOPHER_PERF") != "" {
		if p99 := quantile(w.took, 0.99); p99 > 6*time.Millisecond {
			t.Errorf("tick p99 is %v", p99)
		}
		if n := w.heard.count("load") - loaded; n < players*(seconds*20/16-1)*(2*viewDistance+3) {
			t.Errorf("only %d chunks came", n)
		}
	}
	must(t, w.save())
	must(t, w.Close())
}
