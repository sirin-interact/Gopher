package pluginhost

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"sync"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/gen"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/msg"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
)

const (
	maxBacklog = 64 << 20
	// backlogEvery is the number of records after which the pump looks at the backlog even if plugin threads never stop sending.
	backlogEvery = 256
)

// async is the channel for every thread of the host except the server thread.
// The pump goroutine is its only reader. Anybody may write; nobody ever blocks on it.
type async struct {
	s    *session
	core plugapi.Core
	in   *ring.Consumer

	args    msg.Reader
	res     msg.Writer
	release func()
	parts   message

	requests sync.Pool

	mu      sync.Mutex // guards the fields below
	out     *ring.Producer
	backlog []ring.Record // fragments that did not fit
	bytes   int
	dead    error
	last    uint32
	waiting map[uint32]*answer
}

type answer struct {
	done    chan struct{}
	kind    ring.Kind
	payload []byte
	err     error
}

func newAsync(s *session, core plugapi.Core) *async {
	a := &async{s: s, core: core, waiting: map[uint32]*answer{}}
	a.out, _ = s.region.Down(ring.AsyncChannel)
	_, a.in = s.region.Up(ring.AsyncChannel)
	a.args.Table, a.res.Table = s.table, s.table
	a.release = a.free
	a.requests.New = func() any {
		r := &request{a: a}
		r.args.Table, r.res.Table = s.table, s.table
		r.run = r.serve
		return r
	}
	return a
}

func (a *async) free() {
	if a.in.Release() {
		a.s.ring(ring.AsyncChannel)
	}
}

func (a *async) pump() {
	var buf [64]byte
	for n := 1; ; n++ {
		rec, ok, err := a.in.Next()
		if err != nil {
			a.s.lose(violation("%w", err))
			return
		}
		if ok {
			if n%backlogEvery == 0 {
				a.retryBacklog()
			}
			if err := a.receive(rec); err != nil {
				return
			}
			continue
		}
		a.retryBacklog()
		a.in.Arm()
		if !a.in.Readable() {
			if _, err := a.s.doors[ring.AsyncChannel].Read(buf[:]); err != nil {
				a.s.lose(hungUp(err))
				return
			}
		}
		a.in.Disarm()
	}
}

func (a *async) receive(rec ring.Record) error {
	if a.parts.whole(rec) {
		return a.handle(rec, a.release)
	}
	done, err := a.parts.add(rec)
	a.free()
	if err != nil {
		return a.s.lose(violation("%w", err))
	}
	if !done {
		return nil
	}
	return a.handle(ring.Record{Header: a.parts.head, Payload: a.parts.body}, nil)
}

func (a *async) handle(rec ring.Record, release func()) error {
	switch rec.Kind {
	case ring.Return, ring.Error:
		err := a.finish(rec)
		if release != nil {
			release()
		}
		return err
	case ring.Call, ring.Oneway:
	default:
		return a.s.lose(violation("unexpected record kind %d", rec.Kind))
	}
	op := gen.FindOp(rec.Method)
	if op == nil || op.Thread == gen.Main || op.Oneway != (rec.Kind == ring.Oneway) {
		return a.s.lose(violation("op %d with record kind %d from a plugin thread", rec.Method, rec.Kind))
	}
	if op.Thread == gen.Free {
		a.args.Reset(rec.Payload, release)
		err := a.guarded(op, a.core, &a.args, &a.res)
		if errors.Is(err, msg.ErrMalformed) {
			return a.s.lose(violation("%w", err))
		}
		a.reply(op, rec.Header, &a.res, err)
		return a.s.err()
	}
	r := a.requests.Get().(*request)
	r.op, r.header, r.body = op, rec.Header, append(r.body[:0], rec.Payload...)
	if release != nil {
		release()
	}
	if !a.s.loop.TryReenter(r.run) {
		a.reply(op, rec.Header, &r.res, fmt.Errorf("%w: too many calls are waiting", plugapi.ErrInternal))
		r.recycle()
	}
	return nil
}

// guarded keeps a panic on a bridge goroutine from ending the server.
func (a *async) guarded(op *gen.Op, core plugapi.Core, args *msg.Reader, res *msg.Writer) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("panic: %v\n%s", p, debug.Stack())
			args.End()
		}
	}()
	return op.Run(core, args, res)
}

func (a *async) reply(op *gen.Op, h ring.Header, res *msg.Writer, err error) {
	if op.Oneway {
		a.s.dropped(op, err)
		return
	}
	kind := ring.Return
	if err != nil {
		kind = ring.Error
		code, text := a.s.refusal(op, err)
		writeRefusal(res, code, text)
	}
	a.send(ring.Header{Kind: kind, ID: h.ID}, res.B)
}

// request is an op of a plugin thread on its way to the tick goroutine.
type request struct {
	a      *async
	op     *gen.Op
	header ring.Header
	body   []byte
	args   msg.Reader
	res    msg.Writer
	run    func()
}

func (r *request) recycle() {
	if cap(r.body)+cap(r.res.B) <= keepScratch {
		r.a.requests.Put(r)
	}
}

func (r *request) serve() {
	if r.a.s.err() != nil {
		return
	}
	r.args.Reset(r.body, nil)
	err := r.op.Run(r.a.core, &r.args, &r.res)
	if retry, ok := err.(*plugapi.Retry); ok {
		go r.elsewhere(retry.With)
		return
	}
	r.finish(err)
}

func (r *request) elsewhere(core plugapi.Core) {
	r.args.Reset(r.body, nil)
	r.finish(r.a.guarded(r.op, core, &r.args, &r.res))
}

func (r *request) finish(err error) {
	if errors.Is(err, msg.ErrMalformed) {
		r.a.s.lose(violation("%w", err))
		return
	}
	r.a.reply(r.op, r.header, &r.res, err)
	r.recycle()
}

// send never blocks. What does not fit into the ring waits in the backlog.
func (a *async) send(h ring.Header, body []byte) {
	a.mu.Lock()
	if a.dead != nil {
		a.mu.Unlock()
		return
	}
	var err error
	for err == nil {
		part := body[:min(len(body), ring.Fragment)]
		body = body[len(part):]
		h.Flags = 0
		if len(body) > 0 {
			h.Flags = ring.More
		}
		err = a.put(h, part)
		if len(body) == 0 {
			break
		}
	}
	a.push(err)
}

// put adds one record to the ring or, to keep the order, to the backlog. Called with mu held.
func (a *async) put(h ring.Header, part []byte) error {
	if len(a.backlog) == 0 {
		dst, ok, err := a.out.Reserve(h, len(part))
		if err != nil {
			return err
		}
		if ok {
			copy(dst, part)
			return nil
		}
	}
	if a.bytes += len(part) + ring.HeaderSize; a.bytes > maxBacklog {
		return fmt.Errorf("more than %d bytes are waiting", maxBacklog)
	}
	a.backlog = append(a.backlog, ring.Record{Header: h, Payload: append([]byte{}, part...)})
	return nil
}

// push publishes the ring and refills it from the backlog. Called with mu held, which it releases.
func (a *async) push(err error) {
	ringBell := false
	for err == nil {
		for len(a.backlog) > 0 {
			f := a.backlog[0]
			dst, ok, reserveErr := a.out.Reserve(f.Header, len(f.Payload))
			if err = reserveErr; !ok {
				break
			}
			copy(dst, f.Payload)
			a.bytes -= len(f.Payload) + ring.HeaderSize
			a.backlog[0] = ring.Record{}
			if a.backlog = a.backlog[1:]; len(a.backlog) == 0 {
				a.backlog = nil
			}
		}
		ringBell = a.out.Publish() || ringBell
		if len(a.backlog) == 0 {
			break
		}
		// The pump goroutine wakes up and comes back here as soon as the host has made room.
		a.out.Arm()
		if !a.out.Room(len(a.backlog[0].Payload)) {
			break
		}
	}
	a.mu.Unlock()
	if err != nil {
		a.s.lose(violation("%w", err))
	} else if ringBell {
		a.s.ring(ring.AsyncChannel)
	}
}

func (a *async) retryBacklog() {
	a.mu.Lock()
	if len(a.backlog) == 0 || a.dead != nil {
		a.mu.Unlock()
		return
	}
	a.push(nil)
}

// abort fails everybody who waits for an answer. The ring is not touched afterwards.
func (a *async) abort(err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.dead != nil {
		return
	}
	a.dead, a.backlog = err, nil
	for id, w := range a.waiting {
		delete(a.waiting, id)
		w.err = err
		close(w.done)
	}
}

func (a *async) finish(rec ring.Record) error {
	a.mu.Lock()
	w := a.waiting[rec.ID]
	delete(a.waiting, rec.ID)
	known := a.last - rec.ID
	a.mu.Unlock()
	if w == nil {
		// An answer nobody waits for any more is fine, one to a question never asked is not.
		if known >= 1<<31 || rec.ID == 0 {
			return a.s.lose(violation("answer to unknown call %d", rec.ID))
		}
		return nil
	}
	w.kind = rec.Kind
	w.payload = append([]byte{}, rec.Payload...)
	close(w.done)
	return nil
}

func (a *async) expect() (uint32, *answer, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.dead != nil {
		return 0, nil, a.dead
	}
	if a.last++; a.last == 0 {
		a.last = 1
	}
	w := &answer{done: make(chan struct{})}
	a.waiting[a.last] = w
	return a.last, w, nil
}

func (a *async) forget(id uint32) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.waiting, id)
}

func (a *async) fire(ctx context.Context, e event.Event) error {
	kind := e.Kind()
	def := gen.FindEvent(kind)
	if def == nil {
		return fmt.Errorf("event %d is not in the schema", kind)
	}
	if !def.Async {
		return fmt.Errorf("event %s belongs to the tick goroutine", def.Name)
	}
	res := msg.Writer{Table: a.s.table}
	if err := def.Write(&res, e); err != nil {
		return err
	}
	id, w, err := a.expect()
	if err != nil {
		return err
	}
	a.send(ring.Header{Kind: ring.Event, Method: uint16(kind), ID: id}, res.B)
	select {
	case <-w.done:
	case <-ctx.Done():
		a.forget(id)
		return fmt.Errorf("event %s: %w", def.Name, ctx.Err())
	}
	if w.err != nil {
		return w.err
	}
	args := msg.Reader{Table: a.s.table}
	args.Reset(w.payload, nil)
	if w.kind == ring.Error {
		err = readRefusal(&args)
	} else {
		err = def.ReadAnswer(&args, e)
	}
	if errors.Is(err, msg.ErrMalformed) {
		return a.s.lose(violation("%w", err))
	}
	return err
}
