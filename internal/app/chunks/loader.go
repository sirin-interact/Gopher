package chunks

import (
	"container/heap"
	"context"
	"errors"
	"fmt"
	"math"
	"runtime/debug"
	"slices"
	"sync"
	"sync/atomic"
	"time"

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
	// ErrLate means that somebody has waited for a chunk for as long as he may. It is still on its way.
	ErrLate = fmt.Errorf("the chunk takes too long: %w", context.DeadlineExceeded)

	errAborted = errors.New("the job was aborted")
)

// request is a chunk on its way into the world. The loader owns it until it is delivered.
type request struct {
	level  *level
	chunk  *chunk
	rank   int     // lower goes first
	by     *Ticket // whose distance the rank is, nil for a rank that does not follow a ticket
	seq    uint64
	home   *queue // it waits in, for a worker or for another process, nil until the loader knows it
	index  int    // in there, -1 once a job has it
	errand errand
	create bool // may be generated
	over   bool
	done   chan struct{} // nil while nobody waits

	column *world.Column
	mobs   []*nbt.Compound
	fresh  bool
	err    error

	asked, answered uint64 // when another process was asked last, in the order of the loader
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

// order makes a heap of the requests again, after many of them have got another rank or an index of -1, which takes them out.
func (q *queue) order() {
	*q = slices.DeleteFunc(*q, func(r *request) bool { return r.index < 0 })
	for i, r := range *q {
		r.index = i
	}
	heap.Init(q)
}

// errand is what another process does for a chunk.
type errand struct {
	lane *lane
	most int // at once in the lane
	ask  func(context.Context) error
	// rest goes on in the background after ask went well. It reports false when the chunk is on its next errand.
	rest func(k *light.Worker, slice func()) bool
}

// lane keeps errands of one kind from taking the place of others.
type lane struct {
	queue queue
	busy  int
}

// Remote is implemented by generators that work outside of this process. Waiting for them takes no worker, and they get up to Parallel
// chunks at once.
type Remote interface{ Parallel() int }

// loader reads, generates and lights chunks in the background, the closest first.
type loader struct {
	ctx     context.Context
	store   port.ChunkStore
	staged  port.StagedStore // nil when the store has no errands
	jobs    work.Background
	limit   int           // jobs at once, apart from urgent ones and those of readers
	readers chan struct{} // holds one value for each job of a reader
	rules   *light.Rules
	deliver func(*request)
	run     func(context.Context, func())
	frozen  atomic.Bool // new chunks could not be saved

	mu      sync.Mutex
	queue   queue
	making  lane // chunks for a remote generator
	renewal lane // chunks of older versions
	seq     uint64
	asks    uint64 // counts questions to other processes and their answers
	waiting int    // jobs that have not started
	running int    // jobs, waiting ones included
	paused  bool
	stopped chan struct{} // closed when the last job has ended after stop
	ended   bool
	lights  []*light.Worker
	pace    time.Duration // between two new chunks for one player, 0 for no limit
	saving  bool          // until somebody may get a new chunk
	clock   func() time.Duration
}

func newLoader(ctx context.Context, o Options, rules *light.Rules, deliver func(*request)) *loader {
	l := &loader{ctx: ctx, store: o.Store, jobs: o.Background, limit: max(o.Workers, 1), rules: rules, deliver: deliver, clock: o.Clock}
	l.staged, _ = o.Store.(port.StagedStore)
	l.readers = make(chan struct{}, l.limit)
	l.run = l.work
	return l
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
	for _, n := range [...]*lane{&l.making, &l.renewal} {
		for len(n.queue) > 0 && n.busy < n.queue[0].errand.most {
			next := n.queue[0]
			if n == &l.making && l.pace > 0 {
				if next = l.affordable(); next == nil {
					break
				}
			}
			l.order(next)
		}
	}
}

// affordable returns the closest chunk that may be made now, although each player gets only so many new ones in a second. Without one it
// comes back when there is.
func (l *loader) affordable() (best *request) {
	now, soonest := l.clock(), time.Duration(math.MaxInt64)
	for i, r := range l.making.queue {
		if r.by != nil && r.by.metered && r.by.paid > now {
			soonest = min(soonest, r.by.paid)
		} else if best == nil || l.making.queue.Less(i, best.index) {
			best = r
		}
	}
	if best == nil {
		if !l.saving {
			l.saving = true
			time.AfterFunc(soonest-now, func() {
				l.mu.Lock()
				defer l.mu.Unlock()
				l.saving = false
				l.launch()
			})
		}
	} else if best.by != nil {
		best.by.paid = max(best.by.paid, now-time.Second) + l.pace
	}
	return best
}

// setPace says how many new chunks one player gets in a second at most, 0 for no limit.
func (l *loader) setPace(perSecond float64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.pace = 0; perSecond > 0 {
		l.pace = time.Duration(float64(time.Second) / perSecond)
	}
	l.launch()
}

func (l *loader) start(prio int) {
	l.running++
	l.waiting++
	l.jobs.Go(l.ctx, prio, l.run)
}

// want takes a new request, or updates one after another holder came who is at no place.
func (l *loader) want(r *request, create bool, rank int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	r.create = r.create || create
	if l.place(r, rank, nil) {
		heap.Fix(r.home, r.index)
	}
	l.launch()
}

// follow updates everything for a ticket that has moved: it takes the new requests of what the ticket waits for, ranks the others again and
// drops those that are idle, because nobody holds their chunks any more. It returns the ones that no job has yet, the others will be
// delivered.
func (l *loader) follow(t *Ticket, idle []*request) (dropped []*request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	queues := [...]*queue{&l.queue, &l.making.queue, &l.renewal.queue}
	queued := 0
	for _, q := range queues {
		queued += len(*q)
	}
	few := (len(idle)+len(t.waits))*8 < queued // or it is faster to order the heaps anew
	dropped = idle[:0]
	for _, r := range idle {
		if r.index < 0 {
			continue
		}
		if dropped = append(dropped, r); few {
			heap.Remove(r.home, r.index)
		}
		r.index = -1
	}
	for _, c := range t.waits {
		if r := c.request; r != nil {
			r.create = r.create || !t.modest
			x, z := int(c.pos.X-t.at.X), int(c.pos.Z-t.at.Z)
			if l.place(r, x*x+z*z, t) && few {
				heap.Fix(r.home, r.index)
			}
		}
	}
	if !few {
		for _, q := range queues {
			q.order()
		}
	}
	l.launch()
	return dropped
}

// place ranks a request by the distance from a ticket, or for somebody without one. Of several the closest counts, until it goes further
// away itself. It reports whether the heap is out of order now.
func (l *loader) place(r *request, rank int, by *Ticket) bool {
	switch {
	case r.home == nil:
		r.seq, r.home = l.seq, &l.queue
		l.seq++
		l.queue.Push(r)
	case r.rank == now, r.rank == rank, r.rank < rank && r.by != by:
		return false
	}
	r.rank, r.by = rank, by
	return r.index >= 0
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
		r.rank = now
		heap.Fix(r.home, r.index)
		if r.home == &l.queue {
			l.start(urgent)
		} else {
			l.order(r)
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

// abroad reports whether a request waits for another process. Without a request somebody waits for the disk.
func (l *loader) abroad(r *request) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return r != nil && r.home != &l.queue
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
	if l.stopped != nil && l.running+l.making.busy+l.renewal.busy+len(l.readers) == 0 && !l.ended {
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
	if !l.begin(ctx, r, k, slice) {
		r = nil
	}
}

// begin reads a chunk. It reports false when the chunk is on an errand, whose rest comes later.
func (l *loader) begin(ctx context.Context, r *request, k *light.Worker, slice func()) bool {
	c, mobs, later, err := l.read(ctx, r.level, r.chunk.pos)
	if later == nil {
		return l.proceed(ctx, r, k, slice, c, mobs, err)
	}
	l.send(r, errand{&l.renewal, max(l.staged.Parallel(), 1), upgrade(later), func(k *light.Worker, slice func()) bool {
		c, mobs, err := later.Finish()
		return l.proceed(ctx, r, k, slice, c, mobs, err)
	}})
	return false
}

func upgrade(later *port.Later) func(context.Context) error {
	return func(ctx context.Context) error {
		if err := later.Wait(ctx); err != nil {
			return refused{fmt.Errorf("upgrade the chunk: %w", err)}
		}
		return nil
	}
}

// proceed takes what the store has of a chunk, and has the chunk made when that is nothing.
func (l *loader) proceed(ctx context.Context, r *request, k *light.Worker, slice func(), c *world.Column, mobs []*nbt.Compound, err error) bool {
	lv, p := r.level, r.chunk.pos
	if c, err = usable(lv, c, err, l.mayCreate(r)); err != nil {
		r.err = err
		return true
	}
	slice()
	produce := func(ctx context.Context) (err error) {
		c, mobs, err = l.generate(ctx, lv, p)
		return err
	}
	settle := func(k *light.Worker, slice func()) bool {
		l.complete(c, k, slice)
		r.column, r.mobs, r.err = c, mobs, nil
		return true
	}
	if c != nil {
		return settle(k, slice)
	}
	r.fresh = true
	if lv.parallel > 0 {
		l.send(r, errand{&l.making, lv.parallel, produce, settle})
		return false
	}
	if r.err = produce(ctx); r.err != nil {
		return true
	}
	slice()
	return settle(k, slice)
}

func (l *loader) send(r *request, e errand) {
	l.mu.Lock()
	defer l.mu.Unlock()
	r.errand = e
	l.wait(r, &e.lane.queue)
	if r.done != nil {
		l.order(r)
	} else {
		l.launch()
	}
}

func (l *loader) order(r *request) {
	heap.Remove(r.home, r.index)
	r.errand.lane.busy++
	l.asks++
	r.asked = l.asks
	go l.fetch(r)
}

// fetch waits for the other process and gives the rest of the work back to the pool.
func (l *loader) fetch(r *request) {
	ctx, stop := context.WithCancel(l.ctx)
	forget := context.AfterFunc(r.level.ctx, stop) // nobody waits for the chunks of a closed level
	fault, err := safely(ctx, r.errand.ask)
	forget()
	stop()
	l.jobs.Go(l.ctx, l.fetched(r), func(_ context.Context, slice func()) {
		k, done := l.borrow(), r
		defer func() { l.finish(done, k) }()
		if r.err = err; fault != nil {
			panic(fault)
		}
		if err == nil {
			r.err = errAborted
			if !r.errand.rest(k, slice) {
				done = nil
			}
		}
	})
}

// safely returns a panic, so that a job of the pool can report it.
func safely(ctx context.Context, f func(context.Context) error) (fault *work.Panic, err error) {
	defer func() {
		if v := recover(); v != nil {
			fault, err = &work.Panic{Value: v, Stack: debug.Stack()}, errAborted
		}
	}()
	return nil, f(ctx)
}

// fetched counts the errand as done and returns how urgent the rest is.
func (l *loader) fetched(r *request) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	r.errand.lane.busy--
	l.asks++
	r.answered = l.asks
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

func (l *loader) read(ctx context.Context, lv *level, p geom.ChunkPos) (c *world.Column, mobs []*nbt.Compound, later *port.Later, err error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, nil, err
	}
	if lv.closed.Load() {
		return nil, nil, nil, ErrClosed
	}
	if l.staged != nil {
		c, mobs, later, err = l.staged.Begin(ctx, lv.Dim, p)
	} else {
		c, mobs, err = l.store.Load(ctx, lv.Dim, p)
	}
	return c, mobs, later, err
}

// usable returns nil for a chunk that has to be made, because it is new or only begun, and ErrAbsent when create does not allow that.
func usable(lv *level, c *world.Column, err error, create bool) (*world.Column, error) {
	if err != nil {
		return nil, fmt.Errorf("read the chunk: %w", err)
	}
	if c != nil && c.Status == world.Partial && c.Extra.Has("status") && lv.refusal == nil {
		c.Release()
		c = nil
	}
	if c == nil && !create {
		return nil, ErrAbsent
	}
	return c, nil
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
	c.Dirty = true
	return c, mobs, nil
}

// refused is a chunk that nobody has made or upgraded.
type refused struct{ error }

func (r refused) Unwrap() error { return r.error }
