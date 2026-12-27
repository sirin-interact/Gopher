package chunks

import (
	"container/heap"
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/light"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// Priorities on the background pool. Loading and automatic saving are equal, so that neither starves the other.
const (
	usual  = 10
	hasty  = 15 // saving everything, for which there may be little time
	urgent = 20
)

const (
	now    = math.MinInt // rank of a chunk the tick goroutine waits for
	behind = math.MaxInt // of one that has failed before, because reading from a broken disk may take long
)

var (
	// ErrAbsent means that the chunk was never generated.
	ErrAbsent = errors.New("the chunk does not exist")
	// ErrStorage means that chunks cannot be written at the moment, so no new ones are made.
	ErrStorage = errors.New("the world cannot be saved at the moment")

	errAborted = errors.New("the job was aborted")
)

// request is a chunk on its way into the world. The loader owns it until it is delivered.
type request struct {
	level  *level
	chunk  *chunk
	rank   int     // lower goes first
	by     *Ticket // whose distance the rank is, nil for a rank that does not follow a ticket
	seq    uint64
	index  int  // in the queue, -1 once a job has it
	create bool // may be generated
	over   bool
	done   chan struct{} // nil while nobody waits

	column *world.Column
	mobs   []*nbt.Compound
	fresh  bool
	err    error
}

// queue is a heap of requests that know their place.
type queue []*request

func (q queue) Len() int { return len(q) }
func (q queue) Less(i, j int) bool {
	return q[i].rank < q[j].rank || q[i].rank == q[j].rank && q[i].seq < q[j].seq
}
func (q queue) Swap(i, j int) {
	q[i], q[j] = q[j], q[i]
	q[i].index, q[j].index = i, j
}
func (q *queue) Push(r any) {
	r.(*request).index = len(*q)
	*q = append(*q, r.(*request))
}
func (q *queue) Pop() any {
	last := len(*q) - 1
	r := (*q)[last]
	(*q)[last] = nil
	*q = (*q)[:last]
	r.index = -1
	return r
}

// loader reads, generates and lights chunks in the background, the closest first.
type loader struct {
	ctx     context.Context
	store   port.ChunkStore
	jobs    work.Background
	limit   int           // jobs at once, apart from urgent ones and those of readers
	readers chan struct{} // holds one value for each job of a reader
	rules   *light.Rules
	deliver func(*request)
	run     func(context.Context, func())
	frozen  atomic.Bool // new chunks could not be saved

	mu      sync.Mutex
	queue   queue
	seq     uint64
	waiting int // jobs that have not started
	running int // jobs, waiting ones included
	paused  bool
	stopped chan struct{} // closed when the last job has ended after stop
	ended   bool
	lights  []*light.Worker
}

func newLoader(ctx context.Context, o Options, rules *light.Rules, deliver func(*request)) *loader {
	l := &loader{ctx: ctx, store: o.Store, jobs: o.Background, limit: max(o.Workers, 1), rules: rules, deliver: deliver}
	l.readers = make(chan struct{}, l.limit)
	l.run = l.work
	return l
}

func (l *loader) add(r *request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	r.seq = l.seq
	l.seq++
	heap.Push(&l.queue, r)
	l.launch()
}

func (l *loader) launch() {
	for l.running < l.limit && l.waiting < len(l.queue) && !l.paused && l.stopped == nil {
		l.start(usual)
	}
}

func (l *loader) start(prio int) {
	l.running++
	l.waiting++
	l.jobs.Go(l.ctx, prio, l.run)
}

// want updates a request after another holder came.
func (l *loader) want(r *request, create bool, rank int, by *Ticket) {
	l.mu.Lock()
	defer l.mu.Unlock()
	r.create = r.create || create
	l.approach(r, rank, by)
}

// rerank updates a request after a ticket has moved.
func (l *loader) rerank(r *request, rank int, by *Ticket) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if r.by == by {
		l.move(r, rank)
	} else {
		l.approach(r, rank, by)
	}
}

func (l *loader) approach(r *request, rank int, by *Ticket) {
	if rank < r.rank {
		r.by = by
		l.move(r, rank)
	}
}

func (l *loader) move(r *request, rank int) {
	if r.index >= 0 && r.rank != now && r.rank != rank {
		r.rank = rank
		heap.Fix(&l.queue, r.index)
	}
}

// drop reports whether the request was still in the queue. Otherwise it will be delivered.
func (l *loader) drop(r *request) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if r.index < 0 {
		return false
	}
	heap.Remove(&l.queue, r.index)
	return true
}

// hurry puts a request in front of all others, even while loading is paused, and returns what is closed when it is over.
func (l *loader) hurry(r *request) <-chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()
	if r.index >= 0 && r.rank != now {
		l.move(r, now)
		l.start(urgent)
	}
	if r.done == nil {
		r.done = make(chan struct{})
		if r.over {
			close(r.done)
		}
	}
	return r.done
}

func (l *loader) pause(on bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.paused = on
	l.launch()
}

// stop lets no more jobs start and returns what is closed when the last one has ended.
func (l *loader) stop() <-chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.stopped == nil {
		l.stopped = make(chan struct{})
		l.rest()
	}
	return l.stopped
}

func (l *loader) rest() {
	if l.stopped != nil && l.running+len(l.readers) == 0 && !l.ended {
		l.ended = true
		close(l.stopped)
	}
}

func (l *loader) work(ctx context.Context, slice func()) {
	r, k := l.take()
	defer l.finish(r, k)
	if r != nil {
		r.err = errAborted // stands when the store or the generator panics
		r.column, r.mobs, r.fresh, r.err = l.produce(ctx, r.level, r.chunk.pos, k, func() bool { return l.mayCreate(r) }, slice)
	}
}

func (l *loader) take() (r *request, k *light.Worker) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.waiting--
	if len(l.queue) > 0 {
		r = heap.Pop(&l.queue).(*request)
	}
	return r, l.lightWorker()
}

// enter waits until a reader may start a job, unless the loader has stopped. leave has to follow.
func (l *loader) enter(ctx context.Context) error {
	select {
	case l.readers <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	l.mu.Lock()
	stopped := l.stopped != nil
	l.mu.Unlock()
	if stopped {
		l.leave()
		return context.Canceled
	}
	return nil
}

func (l *loader) leave() {
	l.mu.Lock()
	defer l.mu.Unlock()
	<-l.readers
	l.rest()
}

func (l *loader) borrow() *light.Worker {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.lightWorker()
}

func (l *loader) lightWorker() *light.Worker {
	if n := len(l.lights); n > 0 {
		k := l.lights[n-1]
		l.lights = l.lights[:n-1]
		return k
	}
	return light.NewWorker(l.rules)
}

func (l *loader) keep(k *light.Worker) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lights = append(l.lights, k)
}

func (l *loader) finish(r *request, k *light.Worker) {
	if r == nil || r.err != errAborted {
		l.keep(k)
	}
	if r != nil {
		l.deliver(r)
		l.answer(r)
	}
	l.end()
}

func (l *loader) answer(r *request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	r.over = true
	if r.done != nil {
		close(r.done)
	}
}

// end makes room for the next job.
func (l *loader) end() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.running--
	l.launch()
	l.rest()
}

func (l *loader) mayCreate(r *request) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return r.create
}

// produce reads a chunk, or generates it when create agrees at that moment, and lights it if its light is missing.
func (l *loader) produce(ctx context.Context, lv *level, p geom.ChunkPos, k *light.Worker, create func() bool, slice func()) (
	c *world.Column, mobs []*nbt.Compound, fresh bool, err error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, false, err
	}
	c, mobs, err = l.store.Load(ctx, lv.Dim, p)
	if err != nil {
		return nil, nil, false, fmt.Errorf("read the chunk: %w", err)
	}
	slice()
	if c == nil {
		if !create() {
			return nil, nil, false, ErrAbsent
		}
		if c, mobs, err = l.generate(ctx, lv, p); err != nil {
			return nil, nil, false, err
		}
		fresh = true
		slice()
	}
	if c.Status == world.Full && !c.LightValid {
		k.Fill(c)
		slice()
	}
	c.Dirty = c.Dirty || fresh
	return c, mobs, fresh, nil
}

func (l *loader) generate(ctx context.Context, lv *level, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	switch {
	case lv.refusal != nil:
		return nil, nil, refused{lv.refusal}
	case l.frozen.Load():
		return nil, nil, ErrStorage
	}
	c, mobs, err := lv.generator.Generate(ctx, lv.Dim, p)
	if err == nil && c == nil {
		err = errors.New("the generator returned nothing")
	}
	if err != nil {
		return nil, nil, refused{fmt.Errorf("generate the chunk: %w", err)}
	}
	return c, mobs, nil
}

// refused is a chunk that the generator did not make.
type refused struct{ error }

func (r refused) Unwrap() error { return r.error }
