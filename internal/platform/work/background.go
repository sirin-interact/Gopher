package work

import (
	"context"
	"math"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/platform/clock"
)

const (
	sliceLength = time.Millisecond
	idle        = math.MinInt64
)

type job struct {
	prio int
	seq  uint64
	ctx  context.Context
	run  func(ctx context.Context, slice func())
}

func (j *job) before(k *job) bool {
	return j.prio > k.prio || j.prio == k.prio && j.seq < k.seq
}

// JobPool is the Background of the server. A higher prio goes first; slice runs more urgent jobs in place, so do not hold a lock across it.
type JobPool struct {
	mu     sync.Mutex
	work   sync.Cond
	queue  []job // binary heap
	seq    uint64
	closed bool
	urgent atomic.Int64 // highest waiting prio
	failed func(*Panic)
	exited sync.WaitGroup
}

// NewBackground starts the workers. failed receives the panics of jobs, on the goroutine of the job.
func NewBackground(workers int, failed func(*Panic)) *JobPool {
	p := &JobPool{failed: failed}
	p.work.L = &p.mu
	p.urgent.Store(idle)
	for range max(1, workers) {
		p.exited.Go(func() { Roomy(p.serve) })
	}
	return p
}

// Go queues a job. Every job runs exactly once: after Close, or when ctx ended before its turn, with an ended ctx.
func (p *JobPool) Go(ctx context.Context, prio int, run func(ctx context.Context, slice func())) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		ended, cancel := context.WithCancel(ctx)
		cancel()
		go func() { p.newWorker().run(job{prio: prio, ctx: ended, run: run}) }()
		return
	}
	p.seq++
	p.push(job{prio: prio, seq: p.seq, ctx: ctx, run: run})
	p.mu.Unlock()
	p.work.Signal()
}

// Close waits until all queued jobs have run and the workers are gone.
func (p *JobPool) Close() {
	p.mu.Lock()
	p.closed = true
	p.mu.Unlock()
	p.work.Broadcast()
	p.exited.Wait()
}

func (p *JobPool) push(j job) {
	q := append(p.queue, j)
	i := len(q) - 1
	for i > 0 {
		parent := (i - 1) / 2
		if !q[i].before(&q[parent]) {
			break
		}
		q[i], q[parent] = q[parent], q[i]
		i = parent
	}
	p.queue = q
	p.urgent.Store(int64(q[0].prio))
}

func (p *JobPool) pop() job {
	q := p.queue
	first, last := q[0], len(q)-1
	q[0] = q[last]
	q[last] = job{}
	q = q[:last]
	for i := 0; ; {
		best := i
		for child := 2*i + 1; child <= 2*i+2 && child < last; child++ {
			if q[child].before(&q[best]) {
				best = child
			}
		}
		if best == i {
			break
		}
		q[i], q[best] = q[best], q[i]
		i = best
	}
	p.queue = q
	if last == 0 {
		p.urgent.Store(idle)
	} else {
		p.urgent.Store(int64(q[0].prio))
	}
	return first
}

type jobWorker struct {
	pool  *JobPool
	prio  int
	since time.Duration
	yield func()
}

// newWorker belongs to the calling goroutine.
func (p *JobPool) newWorker() *jobWorker {
	debug.SetPanicOnFault(true)
	w := &jobWorker{pool: p, prio: math.MinInt}
	w.yield = w.slice
	return w
}

func (p *JobPool) serve() {
	finished := false
	defer func() {
		if !finished { // a job called runtime.Goexit
			p.exited.Go(func() { Roomy(p.serve) })
		}
	}()
	w := p.newWorker()
	for {
		p.mu.Lock()
		for len(p.queue) == 0 && !p.closed {
			p.work.Wait()
		}
		if len(p.queue) == 0 {
			p.mu.Unlock()
			finished = true
			return
		}
		j := p.pop()
		p.mu.Unlock()
		w.since = clock.Now()
		w.run(j)
	}
}

func (w *jobWorker) run(j job) {
	outer := w.prio
	returned := false
	defer func() {
		w.prio = outer
		if !returned {
			w.pool.failed(newPanic(recover()))
		}
	}()
	w.prio = j.prio
	j.run(j.ctx, w.yield)
	returned = true
}

func (w *jobWorker) slice() {
	p := w.pool
	for p.urgent.Load() > int64(w.prio) {
		p.mu.Lock()
		if len(p.queue) == 0 || p.queue[0].prio <= w.prio {
			p.mu.Unlock()
			break
		}
		j := p.pop()
		p.mu.Unlock()
		w.run(j)
	}
	if clock.Now()-w.since >= sliceLength {
		runtime.Gosched()
		w.since = clock.Now()
	}
}
