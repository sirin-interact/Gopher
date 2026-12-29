package work

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"runtime"
	"runtime/debug"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/platform/clock"
)

var _ Background = (*JobPool)(nil)

func unexpected(t *testing.T) func(*Panic) {
	return func(p *Panic) { t.Errorf("a job panicked: %v", p) }
}

func TestBackgroundRunsEveryJobOnce(t *testing.T) {
	const jobs = 20_000
	for _, workers := range []int{1, 4} {
		p := NewBackground(workers, unexpected(t))
		hits := make([]atomic.Int32, jobs)
		var running, most atomic.Int32
		var senders sync.WaitGroup
		for s := range 4 {
			senders.Go(func() {
				for i := s; i < jobs; i += 4 {
					p.Go(t.Context(), rand.IntN(5), func(_ context.Context, slice func()) {
						n := running.Add(1)
						for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
						}
						hits[i].Add(1)
						running.Add(-1)
						slice()
					})
				}
			})
		}
		senders.Wait()
		p.Close()
		for i := range hits {
			if n := hits[i].Load(); n != 1 {
				t.Fatalf("job %d ran %d times", i, n)
			}
		}
		if int(most.Load()) > workers {
			t.Fatalf("%d jobs at once on %d workers", most.Load(), workers)
		}
	}
}

// occupy keeps the only worker busy until the returned function is called.
func occupy(p *JobPool, prio int) (release func()) {
	started, done := make(chan struct{}), make(chan struct{})
	p.Go(context.Background(), prio, func(context.Context, func()) {
		close(started)
		<-done
	})
	<-started
	return func() { close(done) }
}

func TestBackgroundOrder(t *testing.T) {
	p := NewBackground(1, unexpected(t))
	release := occupy(p, 0)
	type key struct{ prio, seq int }
	var got, want []key
	for i := range 500 {
		k := key{rand.IntN(7) - 3, i}
		want = append(want, k)
		p.Go(t.Context(), k.prio, func(context.Context, func()) { got = append(got, k) })
	}
	release()
	p.Close()
	slices.SortStableFunc(want, func(a, b key) int { return b.prio - a.prio })
	if !slices.Equal(got, want) {
		t.Fatalf("ran in the order %v", got)
	}
}

func TestSliceLetsUrgentJobsRun(t *testing.T) {
	p := NewBackground(1, unexpected(t))
	var got []string
	add := func(name string) func(context.Context, func()) {
		return func(context.Context, func()) { got = append(got, name) }
	}
	started, queued, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	p.Go(t.Context(), 1, func(_ context.Context, slice func()) {
		close(started)
		<-queued
		got = append(got, "start")
		slice()
		got = append(got, "end")
	})
	<-started
	p.Go(t.Context(), 1, add("equal"))
	p.Go(t.Context(), 0, func(context.Context, func()) { close(done) })
	p.Go(t.Context(), 2, func(_ context.Context, slice func()) {
		p.Go(t.Context(), 3, add("most urgent"))
		p.Go(t.Context(), 1, add("equal 2"))
		slice()
		got = append(got, "urgent")
	})
	close(queued)
	<-done
	p.Close()
	want := []string{"start", "most urgent", "urgent", "end", "equal", "equal 2"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestBackgroundReportsPanics(t *testing.T) {
	cause := errors.New("bad chunk")
	var failures []*Panic
	p := NewBackground(1, func(f *Panic) { failures = append(failures, f) })
	ran := false
	p.Go(t.Context(), 0, func(context.Context, func()) { panic(cause) })
	p.Go(t.Context(), 0, func(context.Context, func()) { ran = true })
	p.Close()
	if len(failures) != 1 || !errors.Is(failures[0], cause) || len(failures[0].Stack) == 0 {
		t.Fatalf("got %v", failures)
	}
	if !ran {
		t.Fatal("the pool stopped after a panic")
	}
}

func TestBackgroundSurvivesExitingJobs(t *testing.T) {
	var failures atomic.Int32
	p := NewBackground(1, func(*Panic) { failures.Add(1) })
	var ran atomic.Int32
	for range 10 {
		p.Go(t.Context(), 0, func(context.Context, func()) { runtime.Goexit() })
		p.Go(t.Context(), 0, func(context.Context, func()) { ran.Add(1) })
	}
	p.Close()
	if ran.Load() != 10 || failures.Load() != 10 {
		t.Fatalf("%d of 10 jobs ran, %d failures", ran.Load(), failures.Load())
	}
}

func TestJobsAfterCloseSeeAnEndedContext(t *testing.T) {
	p := NewBackground(1, unexpected(t))
	p.Close()
	result := make(chan error)
	p.Go(t.Context(), 0, func(ctx context.Context, slice func()) {
		slice()
		if !debug.SetPanicOnFault(true) {
			t.Error("a memory fault would end the process")
		}
		result <- ctx.Err()
	})
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}

func TestBackgroundDoesNotAllocate(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector allocates")
	}
	p := NewBackground(1, unexpected(t))
	defer p.Close()
	done := make(chan struct{})
	ctx := t.Context()
	run := func(_ context.Context, slice func()) {
		slice()
		done <- struct{}{}
	}
	if n := testing.AllocsPerRun(1000, func() {
		p.Go(ctx, 0, run)
		<-done
	}); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

var sink [64]struct {
	v uint64
	_ [56]byte
}

func burn(lane, steps int) {
	x := sink[lane].v | 1
	for range steps {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
	}
	sink[lane].v = x
}

// phaseTimes runs a phase of about 20 ms every 50 ms and returns how long each one took.
func phaseTimes(p *PhasePool, rounds int) []time.Duration {
	const items, steps = 256, 1_000
	fastest := time.Duration(math.MaxInt64)
	for range 20 {
		start := clock.Now()
		burn(0, 100*steps)
		fastest = min(fastest, clock.Now()-start)
	}
	perItem := int(20 * time.Millisecond * time.Duration(100*p.Workers()) / items / fastest)
	f := func(worker, _ int) { burn(worker, perItem*steps) }
	took := make([]time.Duration, rounds)
	next := clock.Now()
	for i := range took {
		next += 50 * time.Millisecond
		time.Sleep(next - clock.Now())
		p.Wake(p.Workers())
		start := clock.Now()
		p.Do(items, p.Workers(), f)
		took[i] = clock.Now() - start
		next = max(next, clock.Now()-50*time.Millisecond)
	}
	return took
}

func TestPhaseDelayUnderBackgroundLoad(t *testing.T) {
	requireQuietMachine(t)
	phase, background := Split(runtime.GOMAXPROCS(0))
	pool := NewPool(phase)
	defer pool.Close()
	alone := median(phaseTimes(pool, 100))

	jobs := NewBackground(background, unexpected(t))
	var stop atomic.Bool
	for i := range background {
		jobs.Go(t.Context(), 0, func(_ context.Context, slice func()) {
			for !stop.Load() {
				burn(32+i, 20_000)
				slice()
			}
		})
	}
	loaded := phaseTimes(pool, 100)
	stop.Store(true)
	jobs.Close()
	slices.Sort(loaded)
	t.Logf("%d phase and %d background workers: alone p50 %v, loaded p50 %v p99 %v",
		phase, background, alone, percentile(loaded, 50), percentile(loaded, 99))
	if delay := percentile(loaded, 50) - alone; delay > 8*time.Millisecond {
		t.Fatalf("background work delays a phase by %v", delay)
	}
}
