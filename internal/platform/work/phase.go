package work

import (
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/spin"
)

const (
	cacheLine = 64
	wakeAhead = time.Millisecond
	longWait  = 250 * time.Microsecond

	yieldEvery = 16 // rounds of spinning, some 10 us

	// Worth is how much work pays for waking one more worker.
	Worth = 40 * time.Microsecond
)

// Split divides the processors between phase workers and background workers.
func Split(procs int) (phase, background int) {
	return max(1, procs*3/4), max(1, procs/4)
}

type phaseWorker struct {
	parked atomic.Bool
	bed    bed
	_      [cacheLine]byte
}

// PhasePool is the Pool of the tick. Its workers claim items in order, so the most expensive items belong first.
type PhasePool struct {
	claim atomic.Uint64 // items<<32 | next item
	_     [cacheLine - 8]byte
	spent atomic.Int64 // nanoseconds of all items; counted before done
	done  atomic.Uint32
	_     [cacheLine - 12]byte

	f       func(worker, item int)
	busy    atomic.Bool
	waiting atomic.Bool
	closed  atomic.Bool
	failure atomic.Pointer[Panic]
	alert   atomic.Int64  // workers do not park before this time
	resting atomic.Bool   // workers park as soon as they have nothing to do
	called  atomic.Int32  // workers that should be awake
	spin    time.Duration // of workers without work
	wait    time.Duration // of the caller, until it sleeps
	overdue time.Duration // a worker that is busy for longer looks for help
	workers []phaseWorker
	exited  sync.WaitGroup
}

// NewPool starts workers-1 goroutines; the caller of Do is the remaining worker.
func NewPool(workers int) *PhasePool {
	procs := runtime.GOMAXPROCS(0)
	p := newPool(max(1, workers), spinFor(procs))
	if procs >= 4 {
		p.wait = longWait
	}
	return p
}

func newPool(workers int, spin time.Duration) *PhasePool {
	p := &PhasePool{
		spin:    spin,
		wait:    spin,
		overdue: 2 * Worth,
		workers: make([]phaseWorker, workers),
	}
	p.workers[0].bed.prepare()
	for i := 1; i < workers; i++ {
		p.workers[i].bed.prepare()
		p.exited.Go(func() { Roomy(func() { p.serve(i) }) })
	}
	return p
}

// Spinning on a small machine takes the processor away from whoever we wait for.
func spinFor(procs int) time.Duration {
	switch {
	case procs >= 4:
		return Patience
	case procs == 3:
		return 50 * time.Microsecond
	}
	return 0
}

func (p *PhasePool) Workers() int { return len(p.workers) }

// Need returns how many workers are worth their waking for that much work.
func (p *PhasePool) Need(d time.Duration) int { return min(1+int(d/Worth), len(p.workers)) }

// Do runs f for every item and returns the time all items took together. The given number of workers begins at once, more of
// them join when there is more to do than that. It panics with a *Panic when f panicked.
func (p *PhasePool) Do(items, workers int, f func(worker, item int)) time.Duration {
	if items <= 0 {
		return 0
	}
	if !p.busy.CompareAndSwap(false, true) {
		panic("work: Do called while a phase is running")
	}
	workers = max(1, min(workers, items))
	p.f = f
	p.spent.Store(0)
	p.done.Store(0)
	p.resting.Store(false)
	p.claim.Store(uint64(items) << 32)
	// The anticipated phase has begun. A worker finishing early only
	// needs the usual grace period while waiting for another one.
	p.alert.Store(0)
	p.unpark(workers)
	p.drain(0)
	p.await(uint32(items))
	p.f = nil
	failure := p.failure.Swap(nil)
	p.busy.Store(false)
	if failure != nil {
		panic(failure)
	}
	return time.Duration(p.spent.Load())
}

// Wake makes some workers ready for a phase that starts within a millisecond. The caller of Do counts as one.
func (p *PhasePool) Wake(workers int) {
	if p.spin == 0 {
		return
	}
	p.resting.Store(false)
	p.alert.Store(int64(clock.Now() + wakeAhead))
	p.unpark(workers)
}

// Rest sends the workers to sleep, because no phase follows soon.
func (p *PhasePool) Rest() {
	p.alert.Store(0)
	p.resting.Store(true)
}

// recruit wakes the workers that so many items need which take that long each.
func (p *PhasePool) recruit(items, left int, each time.Duration) {
	need := int32(min(items, p.Need(min(each, time.Second)*time.Duration(left))))
	for {
		called := p.called.Load()
		if need <= called || int(called) >= len(p.workers) {
			return
		}
		if p.called.CompareAndSwap(called, need) {
			p.rouse(0)
			return
		}
	}
}

// Close stops the workers. No phase may be running.
func (p *PhasePool) Close() {
	p.closed.Store(true)
	p.unpark(len(p.workers))
	p.exited.Wait()
	for i := range p.workers {
		p.workers[i].bed.close()
	}
}

// unpark makes sure that the first n workers are awake or about to be.
func (p *PhasePool) unpark(n int) {
	p.called.Store(int32(min(n, len(p.workers))))
	p.rouse(0)
}

// rouse wakes the two workers that a worker is responsible for. They do the same as soon as they are awake.
func (p *PhasePool) rouse(worker int) {
	for i := 2*worker + 1; i <= 2*worker+2 && i < int(p.called.Load()); i++ {
		if w := &p.workers[i]; w.parked.Load() && w.parked.CompareAndSwap(true, false) {
			w.bed.wake()
		} else {
			p.rouse(i)
		}
	}
}

func (p *PhasePool) serve(worker int) {
	debug.SetPanicOnFault(true)
	me := &p.workers[worker]
	for {
		p.drain(worker)
		if p.closed.Load() {
			return
		}
		if p.spinForWork() {
			continue
		}
		me.parked.Store(true)
		if (p.pending() || p.closed.Load()) && me.parked.CompareAndSwap(true, false) {
			continue
		}
		me.bed.sleep()
		p.rouse(worker)
	}
}

func (p *PhasePool) pending() bool {
	v := p.claim.Load()
	return uint32(v) < uint32(v>>32)
}

func (p *PhasePool) spinForWork() bool {
	for end, round := clock.Now()+p.spin, 1; ; round++ {
		if now := clock.Now(); p.resting.Load() || now >= end && now >= time.Duration(p.alert.Load()) {
			return p.pending()
		}
		for range 16 {
			if p.pending() || p.closed.Load() {
				return true
			}
			spin.Pause(4)
		}
		if round%yieldEvery == 0 {
			yield()
		}
	}
}

func (p *PhasePool) drain(worker int) {
	for !p.claimItems(worker) {
	}
}

// claimItems returns false when f panicked and items may be left. What it has done counts at its end, so that the workers do
// not fight over the counter.
func (p *PhasePool) claimItems(worker int) bool {
	var items, count uint32
	var spent, since time.Duration
	running := false
	defer func() {
		if running {
			p.failure.CompareAndSwap(nil, newPanic(recover()))
			p.complete(count+1, items, spent)
		}
	}()
	for {
		v := p.claim.Load()
		item := uint32(v)
		if item >= uint32(v>>32) {
			if count > 0 {
				p.complete(count, items, spent)
			}
			return true
		}
		if !p.claim.CompareAndSwap(v, v+1) {
			continue
		}
		items = uint32(v >> 32)
		if count == 0 {
			since = clock.Now()
		}
		running = true
		p.f(worker, int(item))
		running = false
		count++
		now := clock.Now()
		spent += now - since
		since = now
		if left := items - item - 1; left > 0 && spent > p.overdue {
			p.recruit(int(items), int(left), spent/time.Duration(count))
		}
	}
}

func (p *PhasePool) complete(count, items uint32, spent time.Duration) {
	p.spent.Add(int64(spent))
	if p.done.Add(count) == items && p.waiting.CompareAndSwap(true, false) {
		p.workers[0].bed.wake()
	}
}

func (p *PhasePool) await(items uint32) {
	if p.done.Load() == items {
		return
	}
	for end := clock.Now() + p.wait; clock.Now() < end; {
		for range 16 {
			if p.done.Load() == items {
				return
			}
			spin.Pause(4)
		}
	}
	for {
		p.waiting.Store(true)
		if p.done.Load() == items && p.waiting.CompareAndSwap(true, false) {
			return
		}
		p.workers[0].bed.sleep()
		if p.done.Load() == items {
			return
		}
	}
}
