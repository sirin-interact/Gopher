package work

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/platform/clock"
)

var _ Pool = (*PhasePool)(nil)

func TestSplit(t *testing.T) {
	for _, c := range [][3]int{{1, 1, 1}, {2, 1, 1}, {3, 2, 1}, {4, 3, 1}, {8, 6, 2}, {32, 24, 8}} {
		if phase, background := Split(c[0]); phase != c[1] || background != c[2] {
			t.Errorf("Split(%d) = %d, %d, want %d, %d", c[0], phase, background, c[1], c[2])
		}
	}
}

func TestDoRunsEveryItemOnce(t *testing.T) {
	rounds := 10_000
	if raceEnabled {
		rounds = 1_000
	}
	for _, workers := range []int{1, 2, 7, 32} {
		for _, spin := range []time.Duration{0, 20 * time.Microsecond} {
			t.Run(fmt.Sprintf("%d workers spin %v", workers, spin), func(t *testing.T) {
				p := newPool(workers, spin)
				defer p.Close()
				var hits [700]atomic.Int32
				var running atomic.Int32
				f := func(worker, item int) {
					if worker < 0 || worker >= workers {
						t.Errorf("worker %d", worker)
					}
					running.Add(1)
					hits[item].Add(1)
					running.Add(-1)
				}
				for round := range rounds {
					items := rand.IntN(len(hits) + 1)
					if round%3 == 0 {
						items = rand.IntN(4)
					}
					if round%5 == 0 {
						p.Wake(1 + rand.IntN(workers))
					}
					if round%7 == 0 {
						p.Rest()
					}
					p.Do(items, 1+rand.IntN(workers), f)
					if running.Load() != 0 {
						t.Fatal("Do returned while an item was running")
					}
					for i := range hits {
						want := int32(0)
						if i < items {
							want = 1
						}
						if got := hits[i].Swap(0); got != want {
							t.Fatalf("round %d: item %d of %d ran %d times", round, i, items, got)
						}
					}
					if round%2000 == 0 {
						time.Sleep(2 * time.Millisecond)
					}
				}
			})
		}
	}
}

func TestRecruitHasWorkForEachWorker(t *testing.T) {
	p := newPool(8, 0)
	defer p.Close()
	p.recruit(2, 1, time.Millisecond)
	if got := p.called.Load(); got != 2 {
		t.Fatal("workers called for two items", got)
	}
}

func TestWakeEndsWithThePhase(t *testing.T) {
	p := newPool(2, time.Millisecond)
	defer p.Close()
	p.Wake(2)
	if p.alert.Load() == 0 {
		t.Fatal("workers did not anticipate the phase")
	}
	p.Do(2, 2, func(_, _ int) {})
	if p.alert.Load() != 0 {
		t.Fatal("workers still anticipate a phase that already ran")
	}
}

func TestWakeRespectsSmallMachines(t *testing.T) {
	p := newPool(2, spinFor(2))
	defer p.Close()
	parked := &p.workers[1].parked
	for !parked.Load() {
		time.Sleep(time.Millisecond)
	}
	p.Wake(2)
	if !parked.Load() {
		t.Fatal("a worker spins although it takes the processor from the caller")
	}
}

func TestDoUsesAllWorkers(t *testing.T) {
	const workers = 4
	p := NewPool(workers)
	defer p.Close()
	for range 3 {
		var arrived atomic.Int32
		all := make(chan struct{})
		p.Do(workers, workers, func(_, _ int) {
			if arrived.Add(1) == workers {
				close(all)
			}
			select {
			case <-all:
			case <-time.After(30 * time.Second):
				t.Error("not every worker came")
			}
		})
		time.Sleep(2 * time.Millisecond)
	}
}

func (p *PhasePool) awake() int {
	n := 1
	for i := 1; i < len(p.workers); i++ {
		if !p.workers[i].parked.Load() {
			n++
		}
	}
	return n
}

func (p *PhasePool) settle(t *testing.T, awake int) {
	t.Helper()
	for end := time.Now().Add(30 * time.Second); p.awake() != awake; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%d workers are awake, want %d", p.awake(), awake)
		}
	}
}

func TestNeed(t *testing.T) {
	p := newPool(8, 0)
	defer p.Close()
	for _, c := range []struct {
		work time.Duration
		want int
	}{{0, 1}, {Worth - 1, 1}, {Worth, 2}, {5 * Worth, 6}, {time.Hour, 8}} {
		if n := p.Need(c.work); n != c.want {
			t.Errorf("%d workers for %v, want %d", n, c.work, c.want)
		}
	}
}

func TestOnlyNeededWorkersWakeUp(t *testing.T) {
	const patient = time.Hour // nobody parks without being told
	p := newPool(8, patient)
	defer p.Close()
	p.overdue = patient
	p.Rest()
	p.settle(t, 1)
	p.Do(100, 3, func(_, _ int) {})
	p.settle(t, 3)
	p.Do(100, 2, func(_, _ int) {})
	p.settle(t, 3)
	p.Rest()
	p.settle(t, 1)
	p.Wake(5)
	p.settle(t, 5)
	p.Do(2, 8, func(_, _ int) {})
	p.settle(t, 5)
	p.Rest()
	p.settle(t, 1)
}

func TestMoreWorkersJoinWhenItTakesLonger(t *testing.T) {
	p := newPool(8, time.Hour)
	defer p.Close()
	p.Rest()
	p.settle(t, 1)
	each := 2 * p.overdue
	if spent := p.Do(100, 1, func(_, _ int) { time.Sleep(each) }); spent < 100*each {
		t.Errorf("100 items of at least %v took %v together", each, spent)
	}
	p.settle(t, 8)
}

func TestTimeBetweenPhasesDoesNotCount(t *testing.T) {
	const pause = 500 * time.Millisecond
	p := newPool(4, time.Hour)
	defer p.Close()
	for range 3 {
		p.Do(4, 4, func(_, _ int) {})
		time.Sleep(pause)
		if spent := p.Do(4, 4, func(_, _ int) {}); spent >= pause {
			t.Errorf("four empty items took %v", spent)
		}
	}
}

func TestDoPassesPanicsToTheCaller(t *testing.T) {
	cause := errors.New("bad region")
	for _, workers := range []int{1, 4} {
		p := NewPool(workers)
		for range 50 {
			var ran atomic.Int32
			caught := func() (failure *Panic) {
				defer func() { failure, _ = recover().(*Panic) }()
				p.Do(100, workers, func(_, item int) {
					ran.Add(1)
					if item%10 == 3 {
						panic(cause)
					}
				})
				return nil
			}()
			if caught == nil || !errors.Is(caught, cause) {
				t.Fatalf("got %v", caught)
			}
			if !strings.Contains(string(caught.Stack), "TestDoPassesPanicsToTheCaller") {
				t.Fatalf("the stack does not show the origin:\n%s", caught.Stack)
			}
			if ran.Load() != 100 {
				t.Fatalf("%d of 100 items ran", ran.Load())
			}
		}
		p.Do(10, workers, func(_, _ int) {})
		p.Close()
	}
}

func TestDoSurvivesAnExitingWorker(t *testing.T) {
	p := NewPool(2)
	defer p.Close()
	var caught any
	func() {
		defer func() { caught = recover() }()
		p.Do(2, 2, func(worker, _ int) {
			if worker == 1 {
				runtime.Goexit()
			}
			time.Sleep(time.Second)
		})
	}()
	if failure, ok := caught.(*Panic); !ok || !errors.Is(failure, errExited) {
		t.Fatalf("got %v", caught)
	}
}

func TestNestedDoPanics(t *testing.T) {
	p := NewPool(2)
	defer p.Close()
	defer func() {
		if failure, ok := recover().(*Panic); !ok || !strings.Contains(failure.Error(), "while a phase is running") {
			t.Fatalf("got %v", failure)
		}
	}()
	p.Do(1, 1, func(_, _ int) { p.Do(1, 1, func(_, _ int) {}) })
}

func TestCloseEndsTheWorkers(t *testing.T) {
	before := runtime.NumGoroutine()
	for range 20 {
		p := NewPool(16)
		p.Do(16, 16, func(_, _ int) {})
		p.Close()
	}
	// A goroutine is still counted for a moment after its last statement.
	for deadline := time.Now().Add(30 * time.Second); runtime.NumGoroutine() > before; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d goroutines, %d before", runtime.NumGoroutine(), before)
		}
	}
}

func TestDoDoesNotAllocate(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector allocates")
	}
	p := NewPool(8)
	defer p.Close()
	f := func(_, _ int) {}
	if n := testing.AllocsPerRun(1000, func() {
		p.Wake(8)
		p.Do(8, 8, f)
	}); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

func BenchmarkEmptyPhase(b *testing.B) {
	for _, workers := range []int{1, 4, 8} {
		b.Run(fmt.Sprint(workers, " workers"), func(b *testing.B) {
			p := NewPool(workers)
			defer p.Close()
			f := func(_, _ int) {}
			took := make([]time.Duration, 0, 1<<20)
			b.ReportAllocs()
			for b.Loop() {
				start := clock.Now()
				p.Do(workers, workers, f)
				if len(took) < cap(took) {
					took = append(took, clock.Now()-start)
				}
			}
			slices.Sort(took)
			b.ReportMetric(float64(percentile(took, 50))/1e3, "p50-us")
			b.ReportMetric(float64(percentile(took, 99))/1e3, "p99-us")
		})
	}
}

func percentile(sorted []time.Duration, p int) time.Duration {
	return sorted[(len(sorted)-1)*p/100]
}

func median(d []time.Duration) time.Duration {
	slices.Sort(d)
	return percentile(d, 50)
}

// Time budgets only hold on a quiet machine, so they are checked on request.
func requireQuietMachine(t *testing.T) {
	if os.Getenv("GOPHER_PERF") == "" {
		t.Skip("set GOPHER_PERF to check time budgets")
	}
}

func TestEmptyPhaseBudget(t *testing.T) {
	requireQuietMachine(t)
	p := NewPool(8)
	defer p.Close()
	took := make([]time.Duration, 20_000)
	for i := range took {
		start := clock.Now()
		p.Do(8, 8, func(_, _ int) {})
		took[i] = clock.Now() - start
	}
	if m := median(took); m > 10*time.Microsecond {
		t.Fatalf("an empty phase takes %v", m)
	}
}
