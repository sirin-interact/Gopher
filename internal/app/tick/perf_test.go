package tick

import (
	"os"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/spin"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// strictTimes asserts wall-clock budgets. They only hold on a machine that does nothing else.
var strictTimes = os.Getenv("GOPHER_PERF") != ""

// flip toggles one block per chunk of every region, through the apply or the commit phase.
type flip struct {
	*grid
	perChunk int32
	local    bool
}

func (f *flip) Name() string                                 { return "flip" }
func (f *flip) Regions(t *Tick, dst []RegionKey) []RegionKey { return f.regions(t, dst) }

func (f *flip) Compute(_ *Tick, _ int, _ RegionKey, chunks []geom.ChunkPos, dst []Intent) []Intent {
	for _, c := range chunks {
		for n := range f.perChunk {
			p := geom.BlockPos{X: c.X<<4 | n&15, Y: n >> 8, Z: c.Z<<4 | n>>4&15}
			now, _ := f.Get(p)
			dst = append(dst, Intent{Kind: SetBlock, Local: f.local, Pos: p, Expect: now, State: registry.State(now ^ 1)})
		}
	}
	return dst
}

type sum struct{ total []int64 }

func (s *sum) Name() string             { return "sum" }
func (s *sum) Items(*Tick) int          { return len(s.total) }
func (s *sum) Run(_ *Tick, _, item int) { s.total[item]++ }

func busyEngine(t testing.TB, workers int, side, perChunk int32, local bool) *testEngine {
	e := newEngine(t, workers)
	g := newGrid(side)
	e.AddLevel(&Level{Blocks: g})
	e.AddParallel(RandomTicks, &flip{g, perChunk, local})
	e.AddSerial(serialFunc{"serial", func(*Tick) {}})
	e.AddPublish(&sum{make([]int64, 100)})
	return e
}

func TestTickDoesNotAllocate(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector allocates")
	}
	for _, local := range []bool{true, false} {
		e := busyEngine(t, 4, 16, 8, local)
		f := func() {}
		tick := func() {
			e.Post(f)
			e.Reenter(f)
			e.step()
			e.advance()
		}
		for range 2 * forgetEvery {
			tick()
		}
		if n := testing.AllocsPerRun(500, tick); n != 0 {
			t.Errorf("local %v: %v allocations per tick", local, n)
		}
	}
}

func TestOnTickDoesNotAllocate(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector allocates")
	}
	e := newEngine(t, 1)
	if n := testing.AllocsPerRun(100, func() { e.OnTick() }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func percentile(sorted []time.Duration, p float64) time.Duration {
	return sorted[min(len(sorted)-1, int(p*float64(len(sorted))))]
}

func TestTicksStartOnTimeUnderLoad(t *testing.T) {
	ticks, period := 100, 10*time.Millisecond
	if strictTimes {
		ticks, period = 400, Period
	}
	workers, _ := work.Split(runtime.GOMAXPROCS(0))
	e := newEngine(t, workers)
	e.period = period
	e.clock.Pause, e.clock.Nap = func() { spin.Pause(4) }, clock.Nap
	e.players.Store(1)
	var stop atomic.Bool
	var load sync.WaitGroup
	for range runtime.GOMAXPROCS(0) * 3 / 4 {
		load.Go(func() {
			for x := uint64(1); !stop.Load(); {
				for range 100_000 {
					x ^= x<<13 ^ x>>7
				}
			}
		})
	}
	var late []time.Duration
	e.AddSerial(serialFunc{"measure", func(tk *Tick) {
		if late = append(late, tk.Start-e.due); len(late) == ticks {
			e.Stop("done")
		}
	}})
	if err := e.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	stop.Store(true)
	load.Wait()
	slices.Sort(late)
	p50, p99 := percentile(late, 0.5), percentile(late, 0.99)
	t.Logf("%d of %d CPUs busy: late by p50 %v, p99 %v, max %v; %d ticks skipped", runtime.GOMAXPROCS(0)*3/4, runtime.GOMAXPROCS(0), p50, p99, late[len(late)-1], e.Stats().Skipped)
	if late[0] < 0 {
		t.Errorf("a tick started %v early", -late[0])
	}
	if strictTimes && p99 >= time.Millisecond {
		t.Errorf("p99 %v, want less than 1ms", p99)
	}
}

func BenchmarkEmptyTick(b *testing.B) {
	e := newEngine(b, 8)
	b.ReportAllocs()
	for b.Loop() {
		e.step()
	}
}

func benchmarkIntents(b *testing.B, local bool) {
	e := busyEngine(b, 8, 32, 64, local)
	for range 10 {
		e.step()
	}
	phase, name := PhaseCommit, "ns/commit"
	if local {
		phase, name = PhaseApply, "ns/apply"
	}
	b.ReportAllocs()
	var spent time.Duration
	for b.Loop() {
		e.step()
		spent += e.lastPhase(phase)
	}
	b.ReportMetric(float64(spent)/float64(b.N*32*32*64), name)
}

func (e *testEngine) lastPhase(p Phase) time.Duration {
	return e.meter.phases[(e.meter.ticks-1)%shortWindow][p]
}

func BenchmarkCommitIntents(b *testing.B) { benchmarkIntents(b, false) }
func BenchmarkApplyIntents(b *testing.B)  { benchmarkIntents(b, true) }

func BenchmarkReenter(b *testing.B) {
	e := newEngine(b, 1)
	f := func() {}
	b.ReportAllocs()
	for b.Loop() {
		e.TryReenter(f)
		e.Serve()
	}
}

func BenchmarkOnTick(b *testing.B) {
	e := newEngine(b, 1)
	b.ReportAllocs()
	for b.Loop() {
		e.OnTick()
	}
}
