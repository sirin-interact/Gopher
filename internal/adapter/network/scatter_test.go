package network

import (
	"bytes"
	"errors"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

func TestSharedFramesStayReadOnly(t *testing.T) {
	for _, writers := range []int{0, 1, 4} {
		o := options(t, false)
		o.Workers, o.Writers = 4, writers
		n := newNetwork(t, o)
		const count = 37
		var links []port.Link
		var clients []*client
		plain := payload(n, 7, 513)
		shared := buf.Get(len(plain))
		shared.B = append(shared.B, plain...)
		refs := int32(1)
		for i := range count {
			l, c := linked(t, n, i%5 != 0)
			links, clients = append(links, l), append(clients, c)
			l.QueueOwn(payload(n, uint32(i), 31+i))
			port.QueueShared(l, shared)
			// The caller can reuse both kinds of private input immediately.
			own := payload(n, 8, 13+i)
			l.QueueOwn(own)
			clear(own)
			borrowed := &buf.Frame{B: payload(n, 9, 15)}
			port.QueueShared(l, borrowed)
			clear(borrowed.B)
			l.QueueChunk(shared, nil)
			l.Inject(payload(n, 6, 12))
			if l.encrypt != nil {
				refs += 2
			}
		}
		if got := shared.Refs.Load(); got != refs {
			t.Fatalf("before Flush: %d references to the shared input, want %d", got, refs)
		}
		for i := 0; i < count; i += 3 {
			n.Flush(i%o.Workers, links[i:min(i+3, count)])
		}
		if writers != 0 && shared.Refs.Load() != refs {
			t.Fatal("the input was released before Dispatch")
		}
		n.Dispatch()
		for i, c := range clients {
			c.wantPayload(t, 6, 12)
			c.wantPayload(t, uint32(i), 31+i)
			c.wantPayload(t, 7, 513)
			c.wantPayload(t, 8, 13+i)
			c.wantPayload(t, 9, 15)
			c.wantPayload(t, 7, 513)
		}
		if !bytes.Equal(shared.B, plain) || shared.Refs.Load() != 1 {
			t.Fatalf("the source changed or remained in use after %d writers", writers)
		}
		shared.Release()
	}
}

func TestPrivateInputsStayPlain(t *testing.T) {
	n := newNetwork(t, options(t, false))
	l, c := linked(t, n, true)
	plain := payload(n, 1, 255)
	l.QueueOwn(plain)
	tick := l.tick.tail
	tick.Retain(1)
	defer tick.Release()
	n.flushNow([]port.Link{l})
	c.wantPayload(t, 1, 255)
	eventually(t, "the writer", func() bool { return l.Pending() == 0 })

	l.Inject(plain)
	side := l.side
	side.Retain(1)
	defer side.Release()
	l.hurry()
	c.wantPayload(t, 1, 255)
	for _, f := range []*buf.Frame{tick, side} {
		if !bytes.Equal(f.B, plain) || f.Refs.Load() != 1 {
			t.Fatal("a private input was overwritten or retained after encryption")
		}
	}
}

// A large claim keeps its stream while the other lanes take new links.
// Each Flush here is too small to form a batch of its own.
func TestLanesRefillAcrossWorkers(t *testing.T) {
	o := options(t, false)
	o.Workers, o.Writers = 4, 1
	n := newNetwork(t, o)
	const count = 2*flushGroup + 1
	calls := make(chan int, count)
	var clients [count]*client
	var sizes [count]int
	for i := range count {
		l, c := linked(t, n, true)
		clients[i] = c
		l.raw = writeOrder{l.raw, calls, i}
		sizes[i] = 100 + i
		if i == 0 {
			sizes[i] = 4 * encryptStep
		}
		l.QueueOwn(payload(n, uint32(i), sizes[i]))
		n.Flush(i%o.Workers, []port.Link{l})
		if i == 0 {
			// The rest of the first batch leaves before the writer starts.
			for j := range flushGroup - 1 {
				gone, _ := linked(t, n, true)
				gone.QueueOwn(payload(n, 0, 1))
				n.Flush(j%o.Workers, []port.Link{gone})
				gone.fail(errSlow)
			}
		}
	}
	n.Dispatch()
	for i := range count {
		want := (i + 1) % count
		if got := receive(t, calls, "a write"); got != want {
			t.Fatalf("write %d for link %d, want %d", i, got, want)
		}
	}
	for i, c := range clients {
		c.wantPayload(t, uint32(i), sizes[i])
	}
}

func TestDispatchRefillsSpareLanes(t *testing.T) {
	o := options(t, false)
	o.Writers = 1
	n := newNetwork(t, o)
	first, c := linked(t, n, true)
	second, d := linked(t, n, true)
	calls := make(chan int, 2)
	first.raw = writeOrder{first.raw, calls, 1}
	second.raw = writeOrder{second.raw, calls, 2}
	first.QueueOwn(payload(n, 1, 4*encryptStep))
	n.Flush(0, []port.Link{first})

	// Pause the sole writer between taking the first claim and starting it.
	// The next dispatch must be able to use one of its idle lanes.
	first.mu.Lock()
	resume := sync.OnceFunc(first.mu.Unlock)
	defer resume()
	n.Dispatch()
	eventually(t, "the first claim", func() bool {
		n.mail.mu.Lock()
		defer n.mail.mu.Unlock()
		return n.mail.writers == 1 && n.mail.ready.waiting == 0
	})
	second.QueueOwn(payload(n, 2, 90))
	n.flushNow([]port.Link{second})
	resume()
	if got := receive(t, calls, "a write"); got != 2 {
		t.Fatal("a short write waited behind a long stream despite idle lanes")
	}
	d.wantPayload(t, 2, 90)
	c.wantPayload(t, 1, 4*encryptStep)
}

func TestActiveWriterWaitsForNextDispatch(t *testing.T) {
	n := newNetwork(t, options(t, false))
	first, c := linked(t, n, true)
	second, d := linked(t, n, true)
	gate := make(chan struct{})
	started := make(chan int, 1)
	first.raw = writeOrder{halted{first.raw, gate}, started, 0}
	first.QueueOwn(payload(n, 1, 120))
	n.flushNow([]port.Link{first})
	receive(t, started, "the first write")
	shared := buf.Get(256)
	shared.B = append(shared.B, payload(n, 2, 110)...)
	defer shared.Release()
	second.QueueShared(shared)
	n.Flush(0, []port.Link{second})
	close(gate)
	c.wantPayload(t, 1, 120)
	eventually(t, "the previous writer to stop", func() bool {
		n.mail.mu.Lock()
		defer n.mail.mu.Unlock()
		return n.mail.writers == 0
	})
	if shared.Refs.Load() != 2 || second.Pending() != len(shared.B) {
		t.Fatal("the earlier writer took a frame from the next tick")
	}
	n.Dispatch()
	d.wantPayload(t, 2, 110)
}

// stopWriting holds the slow path just after the nonblocking write.
type stopWriting struct {
	socket
	once            sync.Once
	started, resume chan struct{}
}

func (s *stopWriting) Write(b []byte) (int, error) {
	s.once.Do(func() {
		close(s.started)
		<-s.resume
	})
	return s.socket.Write(b)
}

func TestPartialCiphertextAndQueuedClose(t *testing.T) {
	n := newNetwork(t, options(t, false))
	l, c := linked(t, n, true)
	stop := &stopWriting{socket: l.conn, started: make(chan struct{}), resume: make(chan struct{})}
	l.conn = stop
	unblock := sync.OnceFunc(func() { close(stop.resume) })
	defer unblock()
	const prefix = 7
	l.attempt = func(fd uintptr) bool {
		l.sent, l.fault = sendNow(fd, l.output[:prefix])
		return true
	}
	f := buf.Get(512)
	f.B = append(f.B, payload(n, 1, 399)...)
	defer f.Release()
	l.QueueShared(f)
	n.flushNow([]port.Link{l})
	receive(t, stop.started, "the slow path")
	if got := l.Pending(); got != len(f.B)-prefix || f.Refs.Load() != 1 {
		t.Fatalf("partial write: %d bytes left and %d references", got, f.Refs.Load())
	}
	frame := payload(n, 2, 67)
	l.QueueOwn(frame)
	l.QueueShared(f)
	n.flushNow([]port.Link{l})
	if got, want := l.Pending(), 2*len(f.B)-prefix+len(frame); got != want {
		t.Fatalf("pending %d, want %d", got, want)
	}
	l.QueueShared(f)
	l.Close(text.Plain("Bye"))
	unblock()
	c.wantPayload(t, 1, 399)
	c.wantPayload(t, 2, 67)
	c.wantPayload(t, 1, 399)
	c.wantPayload(t, 1, 399)
	c.wantDisconnect(t, "Bye")
	c.wantEnd(t)
	if f.Refs.Load() != 1 || l.Pending() != 0 {
		t.Fatal("the slow writer kept the input or its claim")
	}
}

func TestDiscardSharedFrames(t *testing.T) {
	for _, drop := range []bool{false, true} {
		n := newNetwork(t, options(t, false))
		l, _ := linked(t, n, true)
		l.raw = failedSend{l.raw}
		f := buf.Get(16)
		f.B = append(f.B, 1, 2, 3)
		for range 2 {
			l.QueueShared(f)
			n.Flush(0, []port.Link{l})
		}
		l.QueueShared(f)
		if got := f.Refs.Load(); got != 4 {
			t.Fatalf("tick, ready and sending have %d references including the caller", got)
		}
		want := os.ErrClosed
		if drop {
			want = errSlow
			l.fail(want)
			if f.Refs.Load() != 2 {
				t.Fatal("dropping the link must leave only the caller and the writer")
			}
		}
		n.Dispatch()
		eventually(t, "the failed write", func() bool { return l.Pending() == 0 })
		if got := l.reason(); !errors.Is(got, want) || f.Refs.Load() != 1 {
			t.Fatalf("after failure: cause %v, references %d", got, f.Refs.Load())
		}
		f.Release()
	}
}

func TestSharedBytesCountAgainstLimits(t *testing.T) {
	n := newNetwork(t, options(t, false))
	f := buf.Get(1 << 20)
	f.B = f.B[:cap(f.B)]
	defer f.Release()
	l, _ := linked(t, n, true)
	for range maxBuffered/len(f.B) + 1 {
		l.QueueShared(f)
	}
	wantReason(t, l.reason(), errFlood)
	if f.Refs.Load() != 1 {
		t.Fatal("the oversized tick kept its frames")
	}
	n.maxOverdue = maxBacklog
	l, _ = linked(t, n, true)
	var writes atomic.Int64
	l.raw = countedSends{l.raw, &writes}
	for range maxBacklog/len(f.B) + 2 {
		l.QueueShared(f)
		n.Flush(0, []port.Link{l})
	}
	wantReason(t, l.reason(), errSlow)
	n.Dispatch()
	eventually(t, "the last claim to be released", func() bool { return l.Pending() == 0 })
	if f.Refs.Load() != 1 || writes.Load() != 0 {
		t.Fatalf("the dropped link kept %d references and attempted %d sends", f.Refs.Load()-1, writes.Load())
	}
}

func FuzzScatter(f *testing.F) {
	f.Add([]byte{1, 15, 16, 17, 255, 0, 31, 32}, uint8(3))
	f.Add(bytes.Repeat([]byte{0, 1, 127, 128, 255}, 53), uint8(15))
	f.Add(bytes.Repeat([]byte{6, 7, 41, 99}, 1025), uint8(32))
	f.Fuzz(func(t *testing.T, data []byte, width uint8) {
		if len(data) == 0 || len(data) > 2*encryptStep {
			return
		}
		n := &Network{senders: make([]sender, 1), maxBacklog: maxBacklog}
		links := make([]port.Link, 1+int(width)%(2*flushGroup+1))
		inputs := make([][]byte, len(links))
		shared := buf.Get(len(data))
		shared.B = append(shared.B, data...)
		defer shared.Release()
		var sends int
		for i := range links {
			key := [16]byte{byte(i), width}
			enc, _ := crypt.NewEncrypter(key[:], key[:])
			ref, _ := crypt.NewEncrypter(key[:], key[:])
			l := &link{Network: n, encrypt: enc, raw: discardSend{}}
			links[i] = l
			l.attempt = func(uintptr) bool {
				plain := inputs[i]
				ref.XORKeyStream(plain, plain)
				if !bytes.Equal(l.output, plain) {
					t.Fatalf("stream %d of %d differs on write %d", i, len(links), sends)
				}
				inputs[i] = plain[:0]
				l.sent = len(l.output)
				sends++
				return true
			}
		}
		for round := range 2 {
			for i, l := range links {
				// The login tick goes before any injection, subsequent ticks after.
				plain := inputs[i]
				split := int(data[(i+round)%len(data)]) * len(data) / 255
				side := data[split:]
				l.Inject(side)
				if round != 0 {
					plain = append(plain, side...)
				}
				l.QueueOwn(data[:split])
				plain = append(plain, data[:split]...)
				port.QueueShared(l, shared)
				plain = append(plain, data...)
				if round == 0 {
					plain = append(plain, side...)
				}
				inputs[i] = plain
			}
			n.Flush(0, links)
		}
		if sends != 2*len(links) || shared.Refs.Load() != 1 || !bytes.Equal(shared.B, data) {
			t.Fatalf("%d sends, %d references or shared bytes changed", sends, shared.Refs.Load())
		}
	})
}

// The connection sees exactly the cipher text of the concatenated bytes,
// even across block edges and when a tick or a backlog runs out of parts.
func TestScatterMatchesContiguousStream(t *testing.T) {
	n := newNetwork(t, options(t, false))
	l, c := linked(t, n, true)
	key := []byte("0123456789abcdef")
	ref, _ := crypt.NewEncrypter(key, key)
	for round := range 3 {
		var plain []byte
		for tick, parts := range []int{3, maxParts + 7, maxParts / 2, 1} {
			for i := range parts {
				lengths := [...]int{1, 15, 16, 17, 31, 32, 33, 7}
				size := lengths[(round+tick+i)%len(lengths)]
				if i == 1 {
					size = encryptStep + round - 1
				}
				p := bytes.Repeat([]byte{byte(i + tick + round)}, size)
				if i%3 == 0 {
					l.QueueOwn(p)
				} else {
					f := buf.Get(size)
					f.B = append(f.B, p...)
					l.QueueShared(f)
					f.Release()
				}
				plain = append(plain, p...)
			}
			if len(l.tick.parts) > maxParts {
				t.Fatal("unbounded tick")
			}
			n.Flush(0, []port.Link{l})
			if len(l.ready.parts) > maxParts || l.Pending() != len(plain) {
				t.Fatalf("after tick %d: %d parts, %d of %d bytes", tick, len(l.ready.parts), l.Pending(), len(plain))
			}
		}
		n.Dispatch()
		got, want := make([]byte, len(plain)), make([]byte, len(plain))
		ref.XORKeyStream(want, plain)
		if _, err := io.ReadFull(c.conn, got); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("round %d: different wire bytes, read error %v", round, err)
		}
		eventually(t, "the end of the round", func() bool { return l.Pending() == 0 })
	}
}
