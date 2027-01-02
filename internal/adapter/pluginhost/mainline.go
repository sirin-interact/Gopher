package pluginhost

import (
	"errors"
	"fmt"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/gen"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/msg"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
)

const (
	// MaxDepth is how many events and calls may be nested inside each other.
	MaxDepth = 256

	maxSpill = 64 << 20
)

var (
	errDepth  = errors.New("too many events inside each other")
	errInside = errors.New("the plugin host was called inside an op of a plugin thread")
)

// mainline is the channel between the tick goroutine and the server thread of the host.
// Only one of the two runs at a time. Everything here belongs to the tick goroutine, except signal.
type mainline struct {
	s    *session
	out  *ring.Producer
	in   *ring.Consumer
	wake chan struct{}
	spin spinner

	args    msg.Reader
	res     msg.Writer
	release func()
	held    bool // the last record is still in the ring
	parts   message

	spill      []ring.Record // records moved aside while the outgoing ring was full
	spillBytes int

	last    uint32 // id of the last call
	depth   int
	tooDeep bool // an event was refused inside the running op
	inside  bool // ops of plugin threads are being served
}

func newMainline(s *session) *mainline {
	m := &mainline{s: s, wake: make(chan struct{}, 1), spin: newSpinner()}
	m.out, _ = s.region.Down(ring.MainChannel)
	_, m.in = s.region.Up(ring.MainChannel)
	m.args.Table, m.res.Table = s.table, s.table
	m.release = m.free
	return m
}

func (m *mainline) signal() {
	select {
	case m.wake <- struct{}{}:
	default:
	}
}

func (m *mainline) free() {
	if m.held {
		m.held = false
		if m.in.Release() {
			m.s.knock(m.s.doors[ring.MainChannel])
		}
	}
}

func (m *mainline) ready(room int) bool {
	return m.in.Readable() || m.s.loop.Pending() || room >= 0 && m.out.Room(room)
}

// wait returns when a record has arrived or, with room >= 0, when a record of that size fits into the outgoing ring.
// Meanwhile it runs what plugin threads ask of the tick goroutine.
func (m *mainline) wait(room int) error {
	for {
		if m.s.loop.Pending() {
			m.servePlugins()
		}
		if m.in.Readable() || room >= 0 && m.out.Room(room) {
			return nil
		}
		if err := m.s.err(); err != nil {
			return err
		}
		if m.spin.until(func() bool { return m.ready(room) || m.s.failure.Load() != nil }) {
			continue
		}
		m.park(room)
	}
}

// servePlugins runs the queue of the tick loop. A message may be half written now, so nothing in there may start another one.
func (m *mainline) servePlugins() {
	m.inside = true
	defer func() { m.inside = false }()
	m.s.loop.Serve()
}

func (m *mainline) park(room int) {
	m.in.Arm()
	if room >= 0 {
		m.out.Arm()
	}
	if !m.ready(room) && m.s.failure.Load() == nil {
		select {
		case <-m.wake:
		case <-m.s.loop.Signal():
		}
	}
	m.in.Disarm()
	if room >= 0 {
		m.out.Disarm()
	}
}

// record returns the next record. It is given back by free.
func (m *mainline) record() (ring.Record, error) {
	if len(m.spill) > 0 {
		rec := m.spill[0]
		m.spill[0] = ring.Record{}
		if m.spill = m.spill[1:]; len(m.spill) == 0 {
			m.spill = nil
		}
		m.spillBytes -= len(rec.Payload)
		return rec, nil
	}
	for {
		rec, ok, err := m.in.Next()
		if err != nil {
			return rec, m.s.lose(violation("%w", err))
		}
		if ok {
			m.held = true
			return rec, nil
		}
		if err := m.wait(-1); err != nil {
			return rec, err
		}
	}
}

// next returns the next whole message. Its payload is valid until free.
func (m *mainline) next() (ring.Record, error) {
	for {
		rec, err := m.record()
		if err != nil || m.parts.whole(rec) {
			return rec, err
		}
		done, err := m.parts.add(rec)
		m.free()
		if err != nil {
			return rec, m.s.lose(violation("%w", err))
		}
		if done {
			return ring.Record{Header: m.parts.head, Payload: m.parts.body}, nil
		}
	}
}

// drain empties the incoming ring. A side that waits for space must do this, or two full rings block both sides for ever.
func (m *mainline) drain() error {
	for {
		rec, ok, err := m.in.Next()
		if err != nil {
			return m.s.lose(violation("%w", err))
		}
		if !ok {
			return nil
		}
		if m.spillBytes += len(rec.Payload); m.spillBytes > maxSpill || len(m.spill) > maxSpill/ring.HeaderSize {
			return m.s.lose(violation("more than %d bytes are waiting", maxSpill))
		}
		rec.Payload = append([]byte{}, rec.Payload...)
		m.spill = append(m.spill, rec)
		m.held = true
		m.free()
	}
}

// mood is what every message tells of the core.
func (m *mainline) mood() uint8 {
	if g := m.s.game.Load(); g != nil {
		if core, ok := g.Core.(interface{ Unsettled() bool }); ok && core.Unsettled() {
			return ring.Unsettled
		}
	}
	return 0
}

// put adds a message to the outgoing ring without publishing it.
func (m *mainline) put(h ring.Header, body []byte) error {
	mood := m.mood()
	for {
		part := body[:min(len(body), ring.Fragment)]
		body = body[len(part):]
		h.Flags = mood
		if len(body) > 0 {
			h.Flags |= ring.More
		}
		for {
			dst, ok, err := m.out.Reserve(h, len(part))
			if err != nil {
				return m.s.lose(violation("%w", err))
			}
			if ok {
				copy(dst, part)
				break
			}
			m.flush()
			if err := m.makeRoom(len(part)); err != nil {
				return err
			}
		}
		if len(body) == 0 {
			return nil
		}
	}
}

// makeRoom waits for the host to read. That counts as work of the host, even outside of a call.
func (m *mainline) makeRoom(n int) error {
	outside := m.s.turn.Load() == 0
	if outside {
		m.s.turn.Store(m.nextID())
	}
	err := m.wait(n)
	if outside {
		m.s.turn.Store(0)
	}
	if err != nil {
		return err
	}
	return m.drain()
}

func (m *mainline) flush() {
	if m.out.Publish() {
		m.s.knock(m.s.doors[ring.MainChannel])
	}
}

func (m *mainline) send(h ring.Header, body []byte) error {
	if err := m.put(h, body); err != nil {
		return err
	}
	m.flush()
	if cap(m.res.B) > keepScratch {
		m.res.B = nil
	}
	return nil
}

func (m *mainline) usable() error {
	if m.inside {
		return errInside
	}
	return m.s.err()
}

func (m *mainline) nextID() uint32 {
	if m.last++; m.last == 0 {
		m.last = 1
	}
	return m.last
}

// exchange sends what is in res and serves ops until the answer arrives. The caller must End the returned reader.
func (m *mainline) exchange(kind ring.Kind, method uint16) (*msg.Reader, error) {
	if err := m.usable(); err != nil {
		return nil, err
	}
	if m.depth >= MaxDepth {
		m.tooDeep = true
		return nil, errDepth
	}
	id := m.nextID()
	if m.depth == 0 {
		m.s.turn.Store(id)
	}
	m.depth++
	args, err := m.await(ring.Header{Kind: kind, Method: method, ID: id})
	if m.depth--; m.depth == 0 {
		m.s.turn.Store(0)
	}
	return args, err
}

func (m *mainline) await(h ring.Header) (*msg.Reader, error) {
	if err := m.send(h, m.res.B); err != nil {
		return nil, err
	}
	for {
		rec, err := m.next()
		if err != nil {
			return nil, err
		}
		switch rec.Kind {
		case ring.Call, ring.Oneway:
			if err := m.serve(rec); err != nil {
				return nil, err
			}
		case ring.Return, ring.Error:
			if rec.ID != h.ID {
				return nil, m.s.lose(violation("answer to %d while waiting for %d", rec.ID, h.ID))
			}
			m.args.Reset(rec.Payload, m.release)
			if rec.Kind == ring.Return {
				return &m.args, nil
			}
			return nil, m.check(readRefusal(&m.args))
		default:
			return nil, m.s.lose(violation("unexpected record kind %d", rec.Kind))
		}
	}
}

// check ends the session when a message could not be decoded.
func (m *mainline) check(err error) error {
	if errors.Is(err, msg.ErrMalformed) {
		return m.s.lose(violation("%w", err))
	}
	return err
}

// serve runs one op of the server thread.
func (m *mainline) serve(rec ring.Record) error {
	op := gen.FindOp(rec.Method)
	if op == nil || op.Oneway != (rec.Kind == ring.Oneway) {
		return m.s.lose(violation("op %d with record kind %d", rec.Method, rec.Kind))
	}
	m.args.Reset(rec.Payload, m.release)
	err := op.Run(m.s.game.Load().Core, &m.args, &m.res)
	if err != nil {
		if err = m.check(err); errors.Is(err, ErrLost) {
			return err
		}
	}
	if m.tooDeep {
		m.tooDeep = false
		err = plugapi.ErrDepth
	}
	if op.Oneway {
		m.s.dropped(op, err)
		return nil
	}
	h := ring.Header{Kind: ring.Return, ID: rec.ID}
	if err != nil {
		h.Kind = ring.Error
		code, text := m.s.refusal(op, err)
		writeRefusal(&m.res, code, text)
	}
	return m.send(h, m.res.B)
}

func (m *mainline) fire(e event.Event) error {
	kind := e.Kind()
	def := gen.FindEvent(kind)
	if def == nil {
		return fmt.Errorf("event %d is not in the schema", kind)
	}
	if err := m.usable(); err != nil {
		return err
	}
	m.res.Reset()
	if err := def.Write(&m.res, e); err != nil {
		return err
	}
	args, err := m.exchange(ring.Event, uint16(kind))
	if err != nil {
		return err
	}
	return m.check(def.ReadAnswer(args, e))
}

// Begin, Call, End and Note implement gen.Transport.
func (m *mainline) Begin() *msg.Writer {
	if m.inside {
		return &msg.Writer{Table: m.s.table}
	}
	m.res.Reset()
	return &m.res
}

func (m *mainline) Call(number uint16) (*msg.Reader, error) { return m.exchange(ring.Call, number) }

func (m *mainline) End(args *msg.Reader) error { return m.check(args.End()) }

// Note does not wake the host. Notes travel with the next call, event or prewake.
func (m *mainline) Note(number uint16) error {
	if err := m.usable(); err != nil {
		return err
	}
	return m.put(ring.Header{Kind: ring.Oneway, Method: number}, m.res.B)
}

func (m *mainline) prewake() {
	if m.usable() == nil && m.put(ring.Header{Kind: ring.Prewake}, nil) == nil {
		m.flush()
	}
}

// hello waits for the first record of the host.
func (m *mainline) hello() error {
	rec, err := m.next()
	if err != nil {
		return err
	}
	if rec.Kind != ring.Hello {
		return m.s.lose(violation("record kind %d instead of a greeting", rec.Kind))
	}
	m.args.Reset(rec.Payload, m.release)
	schema := uint64(m.args.I64())
	if err := m.check(m.args.End()); err != nil {
		return err
	}
	if schema != gen.Schema {
		return m.s.lose(fmt.Errorf("%w: it was built for another version of the bridge (%#x, not %#x)", ErrLost, schema, gen.Schema))
	}
	return nil
}
