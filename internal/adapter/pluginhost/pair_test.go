package pluginhost

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"math/rand/v2"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/gen"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/msg"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
)

// puppet is the host's side of a session, moved by hand.
type puppet struct {
	t     testing.TB
	up    [ring.Channels]*ring.Producer
	down  [ring.Channels]*ring.Consumer
	doors [ring.Channels]net.Conn
}

func connected(t testing.TB) (a, b net.Conn) {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if a, err = net.Dial("tcp4", l.Addr().String()); err != nil {
		t.Fatal(err)
	}
	if b, err = l.Accept(); err != nil {
		t.Fatal(err)
	}
	return a, b
}

// pair connects a Host with a puppet instead of a JVM.
func pair(t testing.TB, core plugapi.Core, change ...func(*Game)) (*Host, *puppet, *buffer) {
	t.Helper()
	words := make([]uint64, ring.Size/8+8)
	skip := -uintptr(unsafe.Pointer(&words[0])) / 8 % 8
	mem := unsafe.Slice((*byte)(unsafe.Pointer(&words[skip])), ring.Size)
	region, err := ring.Format(mem, gen.Schema, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	log := &buffer{}
	g := Game{Core: core, Loop: newQueue()}
	for _, f := range change {
		f(&g)
	}
	h := New(Options{Log: slog.New(slog.NewTextHandler(log, nil))})
	h.Attach(g)
	p := &puppet{t: t}
	var doors [ring.Channels]net.Conn
	for c := range doors {
		doors[c], p.doors[c] = connected(t)
		p.up[c], _ = region.Up(c)
		_, p.down[c] = region.Down(c)
	}
	s := newSession(region, doors, msg.NewTable(testData()), h.game, h.o.Log)
	s.run()
	h.current.Store(s)
	h.running.Store(true)
	t.Cleanup(func() {
		s.close()
		for _, d := range p.doors {
			d.Close()
		}
	})
	return h, p, log
}

func (p *puppet) send(channel int, h ring.Header, body []byte) {
	p.t.Helper()
	dst, ok, err := p.up[channel].Reserve(h, len(body))
	if !ok || err != nil {
		p.t.Fatal("reserve:", ok, err)
	}
	copy(dst, body)
	p.publish(channel)
}

func (p *puppet) publish(channel int) {
	p.up[channel].Publish()
	p.doors[channel].Write(bell)
}

// receive waits for the next record and copies it out.
func (p *puppet) receive(channel int) ring.Record {
	p.t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Microsecond) {
		rec, ok, err := p.down[channel].Next()
		if err != nil {
			p.t.Error(err)
			return rec
		}
		if !ok {
			continue
		}
		rec.Payload = append([]byte{}, rec.Payload...)
		if p.down[channel].Release() {
			p.doors[channel].Write(bell)
		}
		return rec
	}
	p.t.Error("no record arrived")
	return ring.Record{}
}

func le(values ...uint32) []byte {
	var b []byte
	for _, v := range values {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	return b
}

const (
	opBlockGet = 110
	opLoc      = 121
	opMessage  = 122
	opRemove   = 230
	opFree     = 271
	eventBreak = uint16(event.KindBlockBreak)
)

func lost(t *testing.T, h *Host, why string) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); h.Err() == nil; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the host was not given up")
		}
	}
	if !errors.Is(h.Err(), ErrLost) || !strings.Contains(h.Err().Error(), why) {
		t.Fatalf("%v, expected %q", h.Err(), why)
	}
}

// TestMalformedRecordsEndTheSession sends one bad record while an event is running.
func TestMalformedRecordsEndTheSession(t *testing.T) {
	call := ring.Header{Kind: ring.Call, Method: opBlockGet, ID: 1}
	for _, c := range []struct {
		name string
		why  string
		do   func(p *puppet, event uint32)
	}{
		{"unknown op", "op 999", func(p *puppet, _ uint32) { p.send(0, ring.Header{Kind: ring.Call, Method: 999, ID: 1}, nil) }},
		{"op without answer sent as call", "op 122", func(p *puppet, _ uint32) { p.send(0, ring.Header{Kind: ring.Call, Method: opMessage, ID: 1}, nil) }},
		{"op with answer sent as one-way", "op 110", func(p *puppet, _ uint32) { p.send(0, ring.Header{Kind: ring.Oneway, Method: opBlockGet}, nil) }},
		{"arguments too short", "malformed", func(p *puppet, _ uint32) { p.send(0, call, le(1, 2)) }},
		{"arguments too long", "malformed", func(p *puppet, _ uint32) { p.send(0, call, le(1, 2, 3, 4, 5)) }},
		{"inner length too large", "malformed", func(p *puppet, _ uint32) {
			p.send(0, ring.Header{Kind: ring.Oneway, Method: opMessage}, append(le(1, 0xfffffff0), 8, 0, 0, 1))
		}},
		{"answer to another call", "answer to", func(p *puppet, id uint32) { p.send(0, ring.Header{Kind: ring.Return, ID: id + 1}, le(0)) }},
		{"answer too short", "malformed", func(p *puppet, id uint32) { p.send(0, ring.Header{Kind: ring.Return, ID: id}, le(1)) }},
		{"answer with unknown field", "malformed", func(p *puppet, id uint32) { p.send(0, ring.Header{Kind: ring.Return, ID: id}, le(4, 0)) }},
		{"broken error answer", "malformed", func(p *puppet, id uint32) { p.send(0, ring.Header{Kind: ring.Error, ID: id}, []byte{1}) }},
		{"greeting in the middle", "unexpected record kind", func(p *puppet, _ uint32) { p.send(0, ring.Header{Kind: ring.Hello}, le(0, 0)) }},
		{"event from the host", "unexpected record kind", func(p *puppet, _ uint32) { p.send(0, ring.Header{Kind: ring.Event, Method: 6}, nil) }},
		{"mixed fragments", "fragments", func(p *puppet, _ uint32) {
			p.send(0, ring.Header{Kind: ring.Call, Method: opBlockGet, ID: 1, Flags: ring.More}, le(1))
			p.send(0, ring.Header{Kind: ring.Call, Method: opBlockGet, ID: 2}, le(1))
		}},
		{"unknown record kind", "record kind 77", func(p *puppet, _ uint32) { p.send(0, ring.Header{Kind: 77}, nil) }},
		{"main op from a plugin thread", "from a plugin thread", func(p *puppet, _ uint32) { p.send(1, ring.Header{Kind: ring.Call, Method: opRemove, ID: 1}, le(1)) }},
		{"unknown op from a plugin thread", "op 5", func(p *puppet, _ uint32) { p.send(1, ring.Header{Kind: ring.Call, Method: 5, ID: 1}, nil) }},
		{"broken free op from a plugin thread", "malformed", func(p *puppet, _ uint32) { p.send(1, ring.Header{Kind: ring.Oneway, Method: opMessage}, le(1)) }},
		{"broken sync op from a plugin thread", "malformed", func(p *puppet, _ uint32) { p.send(1, call, le(1)) }},
		{"answer nobody asked for", "unknown call", func(p *puppet, _ uint32) { p.send(1, ring.Header{Kind: ring.Return, ID: 3}, nil) }},
		{"mixed fragments from plugin threads", "fragments", func(p *puppet, _ uint32) {
			p.send(1, ring.Header{Kind: ring.Call, Method: opLoc, ID: 1, Flags: ring.More}, nil)
			p.send(1, ring.Header{Kind: ring.Oneway, Method: opFree}, le(1))
		}},
		{"doorbell closed", "lost", func(p *puppet, _ uint32) { p.doors[0].Close() }},
		{"plugin doorbell closed", "lost", func(p *puppet, _ uint32) { p.doors[1].Close() }},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, p, _ := pair(t, plugapi.Unsupported{})
			go func() {
				c.do(p, p.receive(0).ID)
			}()
			e := &event.BlockBreak{XP: 5}
			h.Fire(e)
			if !e.Cancelled || e.XP != 5 {
				t.Errorf("the event must be refused and unchanged: %+v", e)
			}
			lost(t, h, c.why)
			start := time.Now()
			login := &event.PlayerLogin{}
			h.Fire(login)
			if login.Result == 0 || login.Kick.Value == nil || time.Since(start) > time.Second {
				t.Errorf("a login must be denied at once: %+v", login)
			}
			if err := h.FireAsync(t.Context(), &event.AsyncChat{}); !errors.Is(err, ErrLost) {
				t.Error(err)
			}
			if err := h.API().Done(1, true); !errors.Is(err, ErrLost) {
				t.Error(err)
			}
			h.Prewake()
			h.Heartbeat(1)
		})
	}
}

func TestMalformedAnswersToCallsEndTheSession(t *testing.T) {
	for name, call := range map[string]func(h *Host) error{
		"without result": func(h *Host) error { return h.API().Heartbeat(1) },
		"with result":    func(h *Host) error { _, err := h.API().Load(); return err },
	} {
		h, p, _ := pair(t, plugapi.Unsupported{})
		go func() { p.send(0, ring.Header{Kind: ring.Return, ID: p.receive(0).ID}, le(9, 9)) }()
		if err := call(h); !errors.Is(err, ErrLost) {
			t.Error(name, err)
		}
		lost(t, h, "malformed")
	}
}

// TestDoorbellNobodyReads plays a host that always asks for a bell and never listens. The tick goroutine must not wait for ever.
func TestDoorbellNobodyReads(t *testing.T) {
	h, p, _ := pair(t, plugapi.Unsupported{})
	door := h.current.Load().doors[0]
	for err := error(nil); err == nil; { // bells alone need minutes to fill the socket on some systems
		door.SetWriteDeadline(time.Now().Add(100 * time.Millisecond))
		_, err = door.Write(make([]byte, 1<<12))
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for h.Err() == nil {
			h.Prewake()
		}
	}()
	for end := time.Now().Add(time.Minute); h.Err() == nil && time.Now().Before(end); {
		p.down[0].Arm()
		for {
			if _, ok, _ := p.down[0].Next(); !ok {
				break
			}
			if p.down[0].Release() {
				p.doors[0].Write(bell)
			}
		}
	}
	lost(t, h, "timeout")
	<-done
}

func TestLostHostKeepsItsSubscriptions(t *testing.T) {
	h, p, log := pair(t, plugapi.Unsupported{})
	h.current.Load().region.SetWanted(eventBreak, true)
	p.doors[0].Close()
	lost(t, h, "")
	if !h.Wants(event.KindBlockBreak) || h.Wants(event.KindBlockPlace) {
		t.Fatal("the subscriptions changed")
	}
	if h.Health().Running || h.Alive() {
		t.Fatal("still running")
	}
	for end := time.Now().Add(5 * time.Second); !log.contains("plugin host lost"); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("nothing was logged")
		}
	}
}

func TestEventTimesOut(t *testing.T) {
	h, p, _ := pair(t, plugapi.Unsupported{})
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	e := &event.AsyncChat{}
	if err := h.FireAsync(ctx, e); !errors.Is(err, context.DeadlineExceeded) || !e.Cancelled {
		t.Fatal(err, e.Cancelled)
	}
	late := p.receive(1)
	p.send(1, ring.Header{Kind: ring.Return, ID: late.ID}, le(0))
	done := make(chan error)
	go func() { done <- h.FireAsync(t.Context(), e) }()
	p.send(1, ring.Header{Kind: ring.Return, ID: p.receive(1).ID}, le(0))
	if err := <-done; err != nil || e.Cancelled {
		t.Fatal("a late answer broke the channel:", err)
	}
	if err := h.FireAsync(t.Context(), &event.BlockBreak{}); err == nil || h.Err() != nil {
		t.Fatal("main events cannot be fired from other goroutines:", err, h.Err())
	}
}

func TestInvalidAnswerKeepsTheEvent(t *testing.T) {
	h, p, log := pair(t, plugapi.Unsupported{})
	go func() {
		id := p.receive(0).ID
		answer := append(le(1<<31|1), le(1)...)
		answer = append(answer, le(5000, 1, 0)...) // an item id beyond the registry
		p.send(0, ring.Header{Kind: ring.Return, ID: id}, answer)
	}()
	e := &event.EntityDeath{XP: 4}
	h.Fire(e)
	if !e.Cancelled || e.XP != 4 || len(e.Drops) != 0 || h.Err() != nil {
		t.Fatalf("%+v %v", e, h.Err())
	}
	if !log.contains("invalid value") {
		t.Fatal(log)
	}
}

// retrying sends reads of plugin threads elsewhere, like an op that would have to load a chunk.
type retrying struct {
	plugapi.Unsupported
	then plugapi.Core
}

func (r retrying) EntityLoc(int32) (plugapi.Loc, error) {
	return plugapi.Loc{}, &plugapi.Retry{With: r.then}
}

type panicking struct{ plugapi.Unsupported }

func (panicking) EntityLoc(int32) (plugapi.Loc, error) { panic("on purpose") }

func TestRetryRunsElsewhere(t *testing.T) {
	block := make(chan struct{})
	slow := &core{locTouch: func(id int32) float64 {
		<-block
		return float64(id)
	}}
	h, p, log := pair(t, plugapi.Unsupported{}, func(g *Game) { g.Async = retrying{then: slow} })
	loop := h.game.Loop.(*queue)
	p.send(1, ring.Header{Kind: ring.Call, Method: opLoc, ID: 7}, le(42))
	for !loop.Pending() {
		time.Sleep(time.Millisecond)
	}
	loop.Serve()
	if loop.Pending() {
		t.Fatal("the op waits on the tick goroutine")
	}
	close(block)
	rec := p.receive(1)
	in := &msg.Reader{}
	in.Reset(rec.Payload[4:], nil)
	if x := in.F64(); rec.Kind != ring.Return || rec.ID != 7 || x != 42 {
		t.Fatalf("%+v %v", rec, x)
	}

	h.current.Load().game.Load().Async = retrying{then: panicking{}}
	p.send(1, ring.Header{Kind: ring.Call, Method: opLoc, ID: 8}, le(42))
	for !loop.Pending() {
		time.Sleep(time.Millisecond)
	}
	loop.Serve()
	if rec := p.receive(1); rec.Kind != ring.Error || rec.Payload[0] != uint8(plugapi.ErrInternal) {
		t.Fatalf("%+v", rec)
	}
	if !log.contains("on purpose") || h.Err() != nil {
		t.Fatal(log, h.Err())
	}
}

func TestFullQueueRefusesPluginThreads(t *testing.T) {
	h, p, _ := pair(t, plugapi.Unsupported{})
	loop := h.game.Loop.(*queue)
	loop.mu.Lock()
	loop.full = true
	loop.mu.Unlock()
	p.send(1, ring.Header{Kind: ring.Call, Method: opLoc, ID: 8}, le(42))
	if rec := p.receive(1); rec.Kind != ring.Error || rec.Payload[0] != uint8(plugapi.ErrInternal) {
		t.Fatalf("%+v", rec)
	}
}

// TestBothRingsFull floods in both directions at once. Without emptying its own ring while it waits, each side would block the other.
func TestBothRingsFull(t *testing.T) {
	const records, size = 400, 8 << 10
	h, p, _ := pair(t, &core{})
	received := make(chan int)
	go func() {
		body := append(le(1, 3), "a:b"...)
		body = append(body, le(size)...)
		body = append(body, make([]byte, size)...)
		for range records {
			for {
				dst, ok, err := p.up[0].Reserve(ring.Header{Kind: ring.Oneway, Method: 263}, len(body))
				if err != nil {
					t.Error(err)
				}
				if ok {
					copy(dst, body)
					break
				}
				time.Sleep(20 * time.Microsecond)
			}
			p.publish(0)
		}
		n := 0
		for p.receive(0).Kind == ring.Oneway {
			n++
		}
		received <- n
	}()
	for range records {
		if err := h.API().PlayerAdded(plugapi.PlayerInfo{Locale: string(make([]byte, size))}); err != nil {
			t.Fatal(err)
		}
	}
	h.Prewake()
	if n := <-received; n != records {
		t.Fatalf("%d of %d notes arrived", n, records)
	}
	if n := len(h.current.Load().main.spill); n == 0 {
		t.Fatal("the test did not fill the ring")
	}
	go func() { p.send(0, ring.Header{Kind: ring.Return, ID: p.receive(0).ID}, le(0)) }()
	h.Fire(&event.BlockBreak{})
	if h.Err() != nil || len(h.current.Load().main.spill) != 0 {
		t.Fatal(h.Err())
	}
}

// TestBacklogKeepsOrder lets plugin threads ask for far more than the ring holds while nobody reads the answers.
func TestBacklogKeepsOrder(t *testing.T) {
	served := 0
	h, p, _ := pair(t, &core{onSection: func(int32, int32, int32) []byte { served++; return make([]byte, 8192) }})
	const calls = 400
	for id := range uint32(calls) {
		p.send(1, ring.Header{Kind: ring.Call, Method: 112, ID: id + 1}, le(0, id, 0, 0))
	}
	start := time.Now()
	for served < calls && h.Err() == nil {
		h.game.Loop.Serve()
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("the tick goroutine was blocked for %v", d)
	}
	for id := range uint32(calls) {
		rec := p.receive(1)
		if rec.ID != id+1 || rec.Kind != ring.Return || len(rec.Payload) != 4+8192 {
			t.Fatalf("answer %d: %+v with %d bytes", id+1, rec.Header, len(rec.Payload))
		}
	}
	if h.Err() != nil {
		t.Fatal(h.Err())
	}
}

// TestFloodDoesNotStarveAnswers sends without a pause while answers wait for space. They must not wait for the end of the flood.
func TestFloodDoesNotStarveAnswers(t *testing.T) {
	served := 0
	h, p, _ := pair(t, &core{onSection: func(int32, int32, int32) []byte { served++; return make([]byte, 8192) }})
	const calls = 400
	for id := range uint32(calls) {
		p.send(1, ring.Header{Kind: ring.Call, Method: 112, ID: id + 1}, le(0, id, 0, 0))
	}
	for served < calls && h.Err() == nil {
		h.game.Loop.Serve()
	}
	var stop atomic.Bool
	flood := make(chan struct{})
	go func() {
		defer close(flood)
		for !stop.Load() {
			if _, ok, _ := p.up[1].Reserve(ring.Header{Kind: ring.Oneway, Method: opFree}, 4); !ok {
				time.Sleep(time.Microsecond)
			}
			if p.up[1].Publish() {
				p.doors[1].Write(bell)
			}
		}
	}()
	defer func() { stop.Store(true); <-flood }()
	for id := range uint32(calls) {
		if rec := p.receive(1); rec.ID != id+1 {
			t.Fatalf("answer %d did not arrive: %+v, %v", id+1, rec.Header, h.Err())
		}
	}
}

func TestGreeting(t *testing.T) {
	for _, c := range []struct {
		name, why string
		h         ring.Header
		body      []byte
	}{
		{"good", "", ring.Header{Kind: ring.Hello}, binary.LittleEndian.AppendUint64(nil, gen.Schema)},
		{"other schema", "another version", ring.Header{Kind: ring.Hello}, le(1, 2)},
		{"short", "malformed", ring.Header{Kind: ring.Hello}, le(1)},
		{"other kind", "instead of a greeting", ring.Header{Kind: ring.Return}, le(1, 2)},
	} {
		h, p, _ := pair(t, plugapi.Unsupported{})
		p.send(0, c.h, c.body)
		err := h.current.Load().main.hello()
		if (c.why == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

// meddling uses the bridge inside an op of a plugin thread, which the contract of the tick loop forbids.
type meddling struct {
	plugapi.Unsupported
	host *Host
	note error
	fire event.BlockBreak
}

func (m *meddling) EntityLoc(int32) (plugapi.Loc, error) {
	m.note = m.host.API().Done(1<<40, true)
	m.host.Prewake()
	m.host.Fire(&m.fire)
	return plugapi.Loc{}, nil
}

// TestBridgeInsidePluginThreadOps calls the bridge while a large message is only half written.
func TestBridgeInsidePluginThreadOps(t *testing.T) {
	m := &meddling{}
	h, p, log := pair(t, m)
	m.host = h
	data := make([]byte, 3<<20)
	for i := range data {
		data[i] = byte(i >> 9)
	}
	result := make(chan error, 1)
	go func() { result <- h.API().Boot(data, "dir", "version") }()
	for !p.down[0].Readable() { // the first part is published when the ring is full
		time.Sleep(time.Millisecond)
	}
	p.send(1, ring.Header{Kind: ring.Call, Method: opLoc, ID: 1}, le(1))
	if rec := p.receive(1); rec.Kind != ring.Return {
		t.Fatalf("%+v", rec)
	}
	var got []byte
	head := p.receive(0)
	for rec := head; ; rec = p.receive(0) {
		if got = append(got, rec.Payload...); rec.Method != head.Method || rec.ID != head.ID {
			t.Fatalf("record %+v inside of %+v", rec.Header, head.Header)
		}
		if rec.Flags&ring.More == 0 {
			break
		}
	}
	in := &msg.Reader{}
	in.Reset(got, nil)
	if b, dir := in.Bytes(), in.Str(); !bytes.Equal(b, data) || dir != "dir" {
		t.Fatal("the message was damaged")
	}
	p.send(0, ring.Header{Kind: ring.Return, ID: head.ID}, nil)
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if m.note == nil || !m.fire.Cancelled || !log.contains(errInside.Error()) {
		t.Fatal(m.note, m.fire, log)
	}
}

// TestHostThatStopsReading fills the ring with notes nobody takes. The tick goroutine waits outside of a call then.
func TestHostThatStopsReading(t *testing.T) {
	h, _, _ := pair(t, plugapi.Unsupported{})
	go func() {
		for h.Health().For < 100*time.Millisecond && h.Alive() {
			time.Sleep(time.Millisecond)
		}
		h.Kill()
	}()
	defer time.AfterFunc(20*time.Second, func() { h.current.Load().lose(ErrLost) }).Stop()
	for h.API().PlayerAdded(plugapi.PlayerInfo{Locale: string(make([]byte, 8<<10))}) == nil {
	}
	lost(t, h, "killed on request")
	if h := h.Health(); h.Baton {
		t.Fatalf("%+v", h)
	}
}

func TestBusyCountsFromTheFirstLookAtACall(t *testing.T) {
	var s session
	for i, c := range []struct {
		turn uint32
		at   time.Duration
		want time.Duration
	}{{0, 1, 0}, {5, 10, 0}, {5, 25, 15}, {6, 30, 0}, {6, 31, 1}, {0, 40, 0}, {7, 50, 0}} {
		s.turn.Store(c.turn)
		if d, busy := s.busy(c.at); d != c.want || busy != (c.turn != 0) {
			t.Errorf("look %d: %d, busy %v", i, d, busy)
		}
	}
}

func TestDeeplyNestedTextIsRefused(t *testing.T) {
	h, p, log := pair(t, plugapi.Unsupported{})
	deep := append([]byte{10}, bytes.Repeat([]byte{10, 0, 1, 'a'}, 600)...)
	deep = append(deep, make([]byte, 601)...)
	body := append(le(1, uint32(len(deep))), deep...)
	p.send(1, ring.Header{Kind: ring.Oneway, Method: opMessage}, append(body, 0))
	for end := time.Now().Add(5 * time.Second); !log.contains("invalid value") && h.Err() == nil && time.Now().Before(end); time.Sleep(time.Millisecond) {
	}
	if h.Err() != nil || !log.contains("invalid value") {
		t.Fatal(h.Err(), log)
	}
}

// TestNonsense lets a broken host send records at random while events are running. The server gets on, with or without it.
func TestNonsense(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 9))
	methods := []uint16{opBlockGet, opLoc, opMessage, opRemove, opFree}
	for range 120 {
		h, p, _ := pair(t, plugapi.Unsupported{})
		quit, over := make(chan struct{}), make(chan struct{})
		go func() {
			defer close(over)
			id := uint32(1)
			for range 40 {
				select {
				case <-quit:
					return
				default:
				}
				if rec, ok, err := p.down[ring.MainChannel].Next(); ok && err == nil {
					id = rec.ID
					p.down[ring.MainChannel].Release()
				}
				head := ring.Header{Kind: ring.Kind(1 + r.IntN(8)), Method: methods[r.IntN(len(methods))], ID: id}
				switch r.IntN(12) {
				case 0:
					head.Flags = ring.More
				case 1:
					head.Method = uint16(r.Uint32())
				case 2:
					head.ID = r.Uint32()
				case 3:
					head.Kind = ring.Kind(r.Uint32())
				}
				body := make([]byte, 4*r.IntN(12))
				for i := range body {
					if r.IntN(3) == 0 {
						body[i] = byte(r.Uint32())
					}
				}
				p.send(r.IntN(ring.Channels), head, body)
			}
			p.doors[ring.MainChannel].Close()
		}()
		for range 3 {
			begun := time.Now()
			h.Fire(&event.BlockBreak{XP: 5})
			if took := time.Since(begun); took > 5*time.Second {
				t.Errorf("an event takes %v", took)
			}
		}
		close(quit)
		<-over
	}
}
