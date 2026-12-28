package chunks

import (
	"container/heap"
	"context"
	"errors"
	"fmt"
	"math"
	"runtime/debug"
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
	home   *queue // it waits in, for a worker or for the generator
	index  int    // in there, -1 once a job has it
	create bool   // may be generated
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

// Remote is implemented by generators that work outside of this process. Waiting for them takes no worker, and they get up to Parallel
// chunks at once.
type Remote interface{ Parallel() int }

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
	unmade  queue // chunks that a remote generator has to make
	making  int   // chunks that it is making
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
	l.wait(r, &l.queue)
	l.launch()
}

func (l *loader) wait(r *request, in *queue) {
	r.home = in
	heap.Push(in, r)
}

func (l *loader) launch() {
	if l.paused || l.stopped != nil {
		return
	}
	for l.running < l.limit && l.waiting < len(l.queue) {
		l.start(usual)
	}
	for len(l.unmade) > 0 && l.making < l.unmade[0].level.parallel {
		l.order(l.unmade[0])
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
		heap.Fix(r.home, r.index)
	}
}

// drop reports whether the request was still in the queue. Otherwise it will be delivered.
func (l *loader) drop(r *request) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if r.index < 0 {
		return false
	}
	heap.Remove(r.home, r.index)
	return true
}

// hurry puts a request in front of all others, even while loading is paused, and returns what is closed when it is over.
func (l *loader) hurry(r *request) <-chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()
	if r.index >= 0 && r.rank != now {
		l.move(r, now)
		if r.home == &l.unmade {
			l.order(r)
		} else {
			l.start(urgent)
		}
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
	if l.stopped != nil && l.running+l.making+len(l.readers) == 0 && !l.ended {
		l.ended = true
		close(l.stopped)
	}
}

func (l *loader) work(ctx context.Context, slice func()) {
	r, k := l.take()
	defer func() { l.finish(r, k) }()
	if r == nil {
		return
	}
	r.err = errAborted // stands when the store or the generator panics
	create := func() bool { return l.mayCreate(r) }
	if r.level.parallel == 0 {
		r.column, r.mobs, r.fresh, r.err = l.produce(ctx, r.level, r.chunk.pos, k, create, slice)
		return
	}
	r.column, r.mobs, r.err = l.read(ctx, r.level, r.chunk.pos, create)
	if r.err == nil && r.column == nil {
		l.leaveToOthers(r)
		r = nil
	} else if r.err == nil {
		slice()
		l.complete(r.column, k, slice)
	}
}

// leaveToOthers has a remote generator make a chunk.
func (l *loader) leaveToOthers(r *request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.wait(r, &l.unmade)
	if r.done != nil {
		l.order(r)
	} else {
		l.launch()
	}
}

func (l *loader) order(r *request) {
	heap.Remove(&l.unmade, r.index)
	l.making++
	go l.fetch(r)
}

// fetch waits for a chunk of a remote generator and gives the rest of the work back to the pool.
func (l *loader) fetch(r *request) {
	var fault *work.Panic
	r.column, r.mobs, fault, r.err = l.ask(l.ctx, r.level, r.chunk.pos)
	l.jobs.Go(l.ctx, l.fetched(r), func(_ context.Context, slice func()) {
		k := l.borrow()
		defer l.finish(r, k)
		if fault != nil {
			panic(fault)
		}
		if r.err == nil {
			r.fresh, r.column.Dirty = true, true
			l.complete(r.column, k, slice)
		}
	})
}

// ask returns a panic of a remote generator, so that a job of the pool can report it.
func (l *loader) ask(ctx context.Context, lv *level, p geom.ChunkPos) (c *world.Column, mobs []*nbt.Compound, fault *work.Panic, err error) {
	defer func() {
		if v := recover(); v != nil {
			c, mobs, fault, err = nil, nil, &work.Panic{Value: v, Stack: debug.Stack()}, errAborted
		}
	}()
	c, mobs, err = l.generate(ctx, lv, p)
	return c, mobs, nil, err
}

// fetched counts the generator's part of the work as done and returns how urgent the rest is.
func (l *loader) fetched(r *request) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.making--
	l.running++
	l.launch()
	if r.done != nil {
		return urgent
	}
	return usual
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

// read returns nil for a chunk that has to be made, because it is new or only begun, and ErrAbsent when create does not agree to that.
func (l *loader) read(ctx context.Context, lv *level, p geom.ChunkPos, create func() bool) (*world.Column, []*nbt.Compound, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if lv.closed.Load() {
		return nil, nil, ErrClosed
	}
	c, mobs, err := l.store.Load(ctx, lv.Dim, p)
	if err != nil {
		return nil, nil, fmt.Errorf("read the chunk: %w", err)
	}
	if c != nil && c.Status == world.Partial && c.Extra.Has("status") && lv.refusal == nil {
		c.Release()
		c = nil
	}
	if c == nil && !create() {
		return nil, nil, ErrAbsent
	}
	return c, mobs, nil
}

// produce reads a chunk, or generates it when create agrees at that moment, and lights it if its light is missing.
func (l *loader) produce(ctx context.Context, lv *level, p geom.ChunkPos, k *light.Worker, create func() bool, slice func()) (
	c *world.Column, mobs []*nbt.Compound, fresh bool, err error) {
	if c, mobs, err = l.read(ctx, lv, p, create); err != nil {
		return nil, nil, false, err
	}
	slice()
	if c == nil {
		if c, mobs, err = l.generate(ctx, lv, p); err != nil {
			return nil, nil, false, err
		}
		fresh, c.Dirty = true, true
		slice()
	}
	l.complete(c, k, slice)
	return c, mobs, fresh, nil
}

func (l *loader) complete(c *world.Column, k *light.Worker, slice func()) {
	if c.Status == world.Full && !c.LightValid {
		k.Fill(c)
		slice()
	}
}

func (l *loader) generate(ctx context.Context, lv *level, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	switch {
	case lv.refusal != nil:
		return nil, nil, refused{lv.refusal}
	case l.frozen.Load():
		return nil, nil, ErrStorage
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	defer context.AfterFunc(lv.ctx, stop)()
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
