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

// async is the channel for every thread of the host except the server thread.
type async struct {
	channel

	args msg.Reader
	res  msg.Writer

	requests sync.Pool

	// guarded by the mutex of the channel
	last    uint32
	waiting map[uint32]*answer
}

type answer struct {
	done    chan struct{}
	kind    ring.Kind
	payload []byte
	err     error
}

func newAsync(s *session) *async {
	a := &async{waiting: map[uint32]*answer{}}
	a.open(s, ring.AsyncChannel, s.doors[ring.AsyncChannel])
	a.args.Table, a.res.Table = s.table, s.table
	// Plugins often send identical chat to a whole audience, one recipient at a time.
	a.args.ReuseText()
	a.requests.New = func() any {
		r := &request{a: a}
		r.args.Table, r.res.Table = s.table, s.table
		r.run = r.serve
		return r
	}
	return a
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
		err := a.guarded(op, a.s.game.Load().Async, &a.args, &a.res)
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
	} else if h := a.s.main.hand; h != nil {
		h.Poke()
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
	err := r.op.Run(r.a.s.game.Load().Async, &r.args, &r.res)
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

// abort fails everybody who waits for an answer. The ring is not touched afterwards.
func (a *async) abort(err error) {
	a.channel.abort(err)
	a.mu.Lock()
	defer a.mu.Unlock()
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
