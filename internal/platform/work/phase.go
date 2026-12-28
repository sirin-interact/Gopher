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
)

// Split divides the processors between phase workers and background workers.
func Split(procs int) (phase, background int) {
	return max(1, procs*3/4), max(1, procs/4)
}

type phaseWorker struct {
	parked atomic.Bool
	wake   chan struct{}
	_      [cacheLine - 16]byte
}

// PhasePool is the Pool of the tick. Its workers claim items in order, so the most expensive items belong first.
type PhasePool struct {
	claim atomic.Uint64 // items<<32 | next item
	_     [cacheLine - 8]byte
	done  atomic.Uint32
	_     [cacheLine - 4]byte

	f       func(worker, item int)
	busy    atomic.Bool
	waiting atomic.Bool
	closed  atomic.Bool
	failure atomic.Pointer[Panic]
	alert   atomic.Int64 // workers do not park before this time
	spin    time.Duration
	finish  chan struct{}
	workers []phaseWorker
	exited  sync.WaitGroup
}

// NewPool starts workers-1 goroutines; the caller of Do is the remaining worker.
func NewPool(workers int) *PhasePool {
	return newPool(max(1, workers), spinFor(runtime.GOMAXPROCS(0)))
}

func newPool(workers int, spin time.Duration) *PhasePool {
	p := &PhasePool{
		spin:    spin,
		finish:  make(chan struct{}, 1),
		workers: make([]phaseWorker, workers),
	}
	for i := 1; i < workers; i++ {
		p.workers[i].wake = make(chan struct{}, 1)
		p.exited.Go(func() { Roomy(func() { p.serve(i) }) })
	}
	return p
}

// Spinning on a small machine takes the processor away from whoever we wait for.
func spinFor(procs int) time.Duration {
	switch {
	case procs >= 4:
		return 250 * time.Microsecond
	case procs == 3:
		return 50 * time.Microsecond
	}
	return 0
}

func (p *PhasePool) Workers() int { return len(p.workers) }

// Do runs f for every item and returns when all are done. It panics with a *Panic when f panicked.
func (p *PhasePool) Do(items int, f func(worker, item int)) {
	if items <= 0 {
		return
	}
	if !p.busy.CompareAndSwap(false, true) {
		panic("work: Do called while a phase is running")
	}
	p.f = f
	p.done.Store(0)
	p.claim.Store(uint64(items) << 32)
	p.unpark(items - 1)
	p.drain(0)
	p.await(uint32(items))
	p.f = nil
	failure := p.failure.Swap(nil)
	p.busy.Store(false)
	if failure != nil {
		panic(failure)
	}
}

// Wake makes the workers ready for a phase that starts within a millisecond.
func (p *PhasePool) Wake() {
	if p.spin == 0 {
		return
	}
	p.alert.Store(int64(clock.Now() + wakeAhead))
	p.unpark(len(p.workers))
}

// Close stops the workers. No phase may be running.
func (p *PhasePool) Close() {
	p.closed.Store(true)
	p.unpark(len(p.workers))
	p.exited.Wait()
}

func (p *PhasePool) unpark(n int) {
	for i := 1; i < len(p.workers) && i <= n; i++ {
		if w := &p.workers[i]; w.parked.Load() && w.parked.CompareAndSwap(true, false) {
			w.wake <- struct{}{}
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
		<-me.wake
	}
}

func (p *PhasePool) pending() bool {
	v := p.claim.Load()
	return uint32(v) < uint32(v>>32)
}

func (p *PhasePool) spinForWork() bool {
	for end := clock.Now() + p.spin; ; {
		if now := clock.Now(); now >= end && now >= time.Duration(p.alert.Load()) {
			return false
		}
		for range 16 {
			if p.pending() || p.closed.Load() {
				return true
			}
			spin.Pause(4)
		}
	}
}

func (p *PhasePool) drain(worker int) {
	for !p.claimItems(worker) {
	}
}

// claimItems returns false when f panicked and items may be left.
func (p *PhasePool) claimItems(worker int) bool {
	var items uint32
	running := false
	defer func() {
		if running {
			p.failure.CompareAndSwap(nil, newPanic(recover()))
			p.complete(items)
		}
	}()
	for {
		v := p.claim.Load()
		item := uint32(v)
		items = uint32(v >> 32)
		if item >= items {
			return true
		}
		if !p.claim.CompareAndSwap(v, v+1) {
			continue
		}
		running = true
		p.f(worker, int(item))
		running = false
		p.complete(items)
	}
}

func (p *PhasePool) complete(items uint32) {
	if p.done.Add(1) == items && p.waiting.CompareAndSwap(true, false) {
		p.finish <- struct{}{}
	}
}

func (p *PhasePool) await(items uint32) {
	if p.done.Load() == items {
		return
	}
	for end := clock.Now() + p.spin; clock.Now() < end; {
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
		<-p.finish
		if p.done.Load() == items {
			return
		}
	}
}
