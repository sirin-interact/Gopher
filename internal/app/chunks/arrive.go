package chunks

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/light"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	joinBudget             = time.Millisecond     // for one visit at a safe point
	joinLight              = 3 * time.Millisecond // that the light phase may spend on the borders of new chunks
	fewestJoins, mostJoins = 2, 96                // in one tick

	retryAfter  = 200 // ticks until a failed load or save is tried again
	mostReasons = 20  // why chunks of a level are missing that the log quotes
)

// inbox collects what the background has finished.
type inbox struct {
	post func()

	mu     sync.Mutex
	loads  fifo[*request]
	writes fifo[*write]
	posted bool
}

func (b *inbox) addLoad(r *request) {
	b.mu.Lock()
	b.loads.push(r)
	b.unlock()
}

func (b *inbox) addWrite(w *write) {
	b.mu.Lock()
	b.writes.push(w)
	b.unlock()
}

func (b *inbox) unlock() {
	post := !b.posted
	b.posted = true
	b.mu.Unlock()
	if post {
		b.post()
	}
}

func (b *inbox) nextLoad() *request {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.loads.pop()
}

func (b *inbox) nextWrite() *write {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.writes.pop()
}

func (b *inbox) noWrites() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.writes.len() == 0
}

// again asks for another visit if something is left.
func (b *inbox) again() {
	b.mu.Lock()
	b.posted = false
	if b.loads.len()+b.writes.len() == 0 {
		b.mu.Unlock()
		return
	}
	b.unlock()
}

// receive runs at the safe points of the engine and puts finished chunks into the world, as many as the tick can take.
func (s *Service) receive() {
	for w := s.inbox.nextWrite(); w != nil; w = s.inbox.nextWrite() {
		s.written(w)
	}
	for until := s.opt.Clock() + joinBudget; s.quota > 0; {
		r := s.inbox.nextLoad()
		if r == nil {
			break
		}
		s.arrive(r)
		if s.opt.Clock() >= until {
			break
		}
	}
	if s.held = s.quota <= 0; !s.held {
		s.inbox.again()
	}
}

// ask makes a request that the loader does not know yet.
func (s *Service) ask(lv *level, c *chunk) {
	c.state = loading
	c.request = &request{level: lv, chunk: c, create: c.creators > 0}
	s.loading++
}

func (s *Service) start(lv *level, c *chunk, rank int) {
	s.ask(lv, c)
	s.loads.want(c.request, c.request.create, rank)
}

// arrive ends a request. The tick goroutine may have done so before it came out of the inbox.
func (s *Service) arrive(r *request) {
	c, lv := r.chunk, r.level
	if c.request != r {
		return
	}
	c.request = nil
	s.loading--
	err := r.err
	if lv.closed.Load() {
		if err == nil {
			r.column.Release()
		}
		delete(lv.chunks, c.pos)
		return
	}
	if err == nil && c.loads == 0 && !r.column.Dirty { // its place in the light phase is worth more to others
		r.column.Release()
		delete(lv.chunks, c.pos)
		return
	}
	if err == nil {
		if err = s.join(lv, c, r); err == nil {
			return
		}
		r.column.Release()
	}
	c.state = failed
	switch {
	case errors.Is(err, ErrAbsent):
		if c.creators > 0 { // since the job looked
			s.start(lv, c, 0)
		} else if c.loads == 0 {
			delete(lv.chunks, c.pos)
		}
	case c.loads == 0:
		delete(lv.chunks, c.pos)
	default:
		s.report(lv, r, err)
		s.failed.push(deadline{spot{lv, c.pos}, s.now + retryAfter})
	}
	r.err = err
	s.answer(lv, c, err)
}

func (s *Service) join(lv *level, c *chunk, r *request) error {
	if err := lv.world.Add(r.column); err != nil {
		return err
	}
	c.state, c.column, c.mobs, c.near = loaded, r.column, len(r.mobs) > 0, 0
	c.herd = [len(c.herd)]byte{}
	c.index = len(lv.loaded)
	lv.loaded = append(lv.loaded, c)
	s.quota--
	s.joined++
	lv.filling++
	s.opt.Entities.Load(lv.Level, c.pos, r.mobs)
	lv.filling--
	c.raw = s.opt.Settle != nil && c.column.Status == world.Full && hasMarks(c.column)
	lv.settle(c, true)
	s.findRaw(lv, c)
	if s.arrival != nil {
		s.progress()
	}
	*s.late(r) = false
	if s.worked = max(s.worked, r.answered); s.stalled && r.answered > s.refused {
		s.stalled = false
		s.log.Infof("Land can be made again")
	}
	if c.column.Status == world.Full {
		s.opt.Listener.ChunkLoaded(lv.Level, c.pos, r.fresh)
	}
	if c.loads == 0 {
		s.linger(lv, c)
	}
	s.answer(lv, c, nil)
	return nil
}

// answer tells those who wait. Not finding a chunk is no answer to those who want it made.
func (s *Service) answer(lv *level, c *chunk, err error) {
	waiting := c.waiting
	c.waiting = nil
	for _, w := range waiting {
		if w.create && errors.Is(err, ErrAbsent) {
			c.waiting = append(c.waiting, w)
			continue
		}
		s.release(lv, c, w.create)
		w.done(err)
	}
}

// report logs a failure the first time. Whoever makes or upgrades chunks usually fails everywhere, so every reason is quoted once.
func (s *Service) report(lv *level, r *request, err error) {
	c := r.chunk
	var no refused
	var down port.Unavailable
	switch {
	case errors.Is(err, ErrStorage), errors.Is(err, context.Canceled), errors.Is(err, port.ErrStops), errors.Is(err, port.ErrHostGone):
	case errors.As(err, &down):
		if s.refused = max(s.refused, r.answered); !s.stalled && r.asked >= s.worked { // others may have had an answer since
			s.stalled = true
			s.log.Errorf("New land and land from older versions has to wait, everything else can be played: %v", down)
		}
	case errors.Is(err, world.ErrFull):
		s.warnMemory()
	case errors.As(err, &no):
		if text := no.Error(); (lv.refusal == nil || !errors.Is(no, lv.refusal)) && !lv.said[text] && len(lv.said) < mostReasons {
			lv.said[text] = true
			s.log.Errorf("%s misses chunks for now, first %d %d: %s", lv.Dim.Key, c.pos.X, c.pos.Z, text)
		}
	case !c.reported:
		c.reported = true
		s.log.Errorf("Chunk %d %d of %s is missing: %v", c.pos.X, c.pos.Z, lv.Dim.Key, err)
	}
}

// retryFailed asks again for chunks that could not be loaded and are still wanted.
func (s *Service) retryFailed() {
	for {
		d := s.failed.peek()
		if d == nil || d.at > s.now {
			return
		}
		at := s.failed.pop()
		if c := at.level.chunks[at.pos]; c != nil && c.state == failed && c.loads > 0 {
			s.start(at.level, c, behind)
		}
	}
}

// late says whether chunks that come from the same place as this one have been too late.
func (s *Service) late(r *request) *bool {
	if s.loads.abroad(r) {
		return &s.overdue[1]
	}
	return &s.overdue[0]
}

// briefly is how long somebody waits for a chunk after others have given up. A loop over many chunks would stop the server for ever.
const briefly = time.Second

// await waits for a chunk, or for its image to be written, while everything stands still.
func (s *Service) await(ctx context.Context, lv *level, p geom.ChunkPos, r *request, done <-chan struct{}) error {
	if s.arrival != nil { // nobody plays yet, and the log tells how far the spawn is
		return s.engine.Wait(ctx, done)
	}
	soon, cancel := context.WithTimeout(ctx, briefly)
	err := s.engine.Wait(soon, done)
	cancel()
	if err == nil {
		return nil
	}
	if ctx.Err() == nil && !*s.late(r) {
		if err = s.engine.WaitFor(ctx, done, func() string { return fmt.Sprintf("chunk %d %d of %s", p.X, p.Z, lv.Dim.Key) }); err == nil {
			return nil
		}
		*s.late(r) = errors.Is(err, context.DeadlineExceeded)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return ErrLate
	}
	return err
}

// Load returns a chunk and waits for it when it has to be read or, with create, generated. Plugin threads are served meanwhile.
// ErrAbsent means that it was never finished. When nothing can finish it, a chunk that was only begun is returned as it is.
func (s *Service) Load(ctx context.Context, l *tick.Level, p geom.ChunkPos, create bool) (*world.Column, error) {
	lv := s.of(l)
	if lv.closed.Load() {
		return nil, ErrClosed
	}
	c := lv.get(p)
	if s.hold(lv, c, create) {
		s.loads.want(c.request, create, 0)
	}
	defer s.release(lv, c, create)
	if c.state != loaded {
		since := s.opt.Clock()
		defer func() { s.waited(l, p, since) }()
	}
	for c.state != loaded {
		if lv.closed.Load() { // perhaps by somebody who has just heard of the chunk
			return nil, ErrClosed
		}
		var done <-chan struct{}
		switch c.state {
		case failed:
			s.start(lv, c, 0)
			continue
		case leaving:
			if s.fails(lv, p) {
				return nil, fmt.Errorf("chunk %d %d: %w", p.X, p.Z, ErrStorage)
			}
			s.writes.hasten(c.last, urgent)
			done = s.writes.wait(c.last)
		case loading:
			done = s.loads.hurry(c.request)
		}
		r, w := c.request, c.last
		if err := s.await(ctx, lv, p, r, done); err != nil {
			return nil, fmt.Errorf("chunk %d %d: %w", p.X, p.Z, err)
		}
		if lv.closed.Load() {
			return nil, ErrClosed
		}
		if r == nil {
			s.written(w)
		} else if s.arrive(r); r.err != nil && (c.state != loading || !create) {
			return nil, fmt.Errorf("chunk %d %d: %w", p.X, p.Z, r.err)
		}
	}
	return c.column, nil
}

// Request calls done on the tick goroutine once the chunk is loaded or has failed, at once if it is loaded already.
func (s *Service) Request(l *tick.Level, p geom.ChunkPos, create bool, done func(error)) {
	lv := s.of(l)
	if lv.closed.Load() {
		done(ErrClosed)
		return
	}
	c := lv.get(p)
	if c.state == loaded {
		done(nil)
		return
	}
	if s.hold(lv, c, create) {
		s.loads.want(c.request, create, 0)
	}
	c.waiting = append(c.waiting, waiter{create, done})
}

// Peek returns a private copy of a chunk that is not loaded. The caller releases it. Any goroutine may call it, except the tick
// goroutine, its workers and background jobs. ErrLoaded means that the world has the chunk by now, so ask there.
func (s *Service) Peek(ctx context.Context, l *tick.Level, p geom.ChunkPos, create bool) (*world.Column, error) {
	var lv *level
	var last *write
	var saved <-chan struct{}
	inWorld, failing := false, false
	asked := make(chan struct{})
	if !s.engine.TryReenter(func() {
		lv = s.of(l)
		if c := lv.chunks[p]; c != nil {
			inWorld = c.state == loaded
			if c.state == leaving {
				s.writes.hasten(c.last, usual)
				last, saved, failing = c.last, s.writes.wait(c.last), s.fails(lv, p)
			}
		}
		close(asked)
	}) {
		return nil, ErrBusy
	}
	if err := await(ctx, asked); err != nil {
		return nil, err
	}
	switch {
	case inWorld:
		return nil, ErrLoaded
	case failing:
		return nil, ErrStorage
	case saved != nil:
		if err := await(ctx, saved); err != nil {
			return nil, err
		}
		if last.err != nil {
			return nil, ErrStorage
		}
	}
	return s.loads.peek(ctx, lv, p, create)
}

func await(ctx context.Context, done <-chan struct{}) error {
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

var (
	// ErrLoaded means that the chunk is in the world and may differ from what is saved.
	ErrLoaded = errors.New("the chunk is loaded")
	ErrBusy   = errors.New("too many calls are waiting for the server")
)

// peek produces a chunk for one reader instead of the world. The reader himself waits for other processes.
func (l *loader) peek(ctx context.Context, lv *level, p geom.ChunkPos, create bool) (*world.Column, error) {
	type step = func(context.Context, *light.Worker, func()) (*world.Column, error)
	settle := func(c *world.Column, err error, k *light.Worker, slice func()) (*world.Column, error) {
		if c, err = usable(lv, c, err, create); c != nil {
			slice()
			l.complete(c, k, slice)
		}
		return c, err
	}
	visit := func(ask func(context.Context) error, rest step) (*world.Column, error) {
		if err := l.enter(ctx); err != nil {
			return nil, err
		}
		fault, err := safely(ctx, ask)
		if err != nil && fault == nil {
			l.leave()
			return nil, err
		}
		return l.serve(ctx, func(ctx context.Context, k *light.Worker, slice func()) (*world.Column, error) {
			if fault != nil {
				panic(fault)
			}
			return rest(ctx, k, slice)
		})
	}
	nothing := func(context.Context) error { return nil }

	var later *port.Later
	c, err := visit(nothing, func(ctx context.Context, k *light.Worker, slice func()) (c *world.Column, err error) {
		if c, _, later, err = l.read(ctx, lv, p); later != nil {
			return nil, nil
		}
		return settle(c, err, k, slice)
	})
	if err == nil && later != nil {
		c, err = visit(upgrade(later), func(_ context.Context, k *light.Worker, slice func()) (*world.Column, error) {
			c, _, err := later.Finish()
			return settle(c, err, k, slice)
		})
	}
	if c != nil || err != nil {
		return c, err
	}
	produce := func(ctx context.Context) (err error) {
		c, _, err = l.generate(ctx, lv, p)
		return err
	}
	finish := func(_ context.Context, k *light.Worker, slice func()) (*world.Column, error) {
		l.complete(c, k, slice)
		return c, nil
	}
	if lv.parallel > 0 {
		return visit(produce, finish)
	}
	return visit(nothing, func(ctx context.Context, k *light.Worker, slice func()) (*world.Column, error) {
		if err := produce(ctx); err != nil {
			return nil, err
		}
		slice()
		return finish(ctx, k, slice)
	})
}

// serve runs a job for a reader, who has entered. When he gives up, the job releases the chunk.
func (l *loader) serve(ctx context.Context, job func(context.Context, *light.Worker, func()) (*world.Column, error)) (*world.Column, error) {
	var column *world.Column
	var settled atomic.Bool // set by whoever is first: the job that delivers or the reader that gives up
	err := errAborted
	done := make(chan struct{})
	l.jobs.Go(ctx, usual, func(ctx context.Context, slice func()) {
		defer l.leave()
		defer close(done)
		k := l.borrow()
		c, failure := job(ctx, k, slice)
		column, err = c, failure
		l.keep(k)
		if !settled.CompareAndSwap(false, true) && c != nil {
			c.Release()
		}
	})
	select {
	case <-done:
	case <-ctx.Done():
		if settled.CompareAndSwap(false, true) {
			return nil, ctx.Err()
		}
		<-done
	}
	return column, err
}
