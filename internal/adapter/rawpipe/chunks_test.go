package rawpipe

import (
	"bytes"
	"encoding/binary"
	"math/rand/v2"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

func chunkFrame(t testing.TB, h *Hub, raw []byte, threshold int) *buf.Frame {
	t.Helper()
	data, err := h.frames.Append(nil, raw, threshold)
	if err != nil {
		t.Fatal(err)
	}
	f := buf.Get(len(data))
	f.B = append(f.B, data...)
	t.Cleanup(f.Release)
	return f
}

// Drive the real TCP writer, but hold the host's replies until another
// connection has seen the same chunk.
func TestChunkEcho(t *testing.T) {
	h := newHub(t)
	records := make(chan record, 32)
	h.Attach(func(method uint16, id uint32, body []byte) bool {
		if method == ring.PacketOpen {
			return h.Receive(ring.PacketAnswer, id, []byte{ring.AnswerDivert | ring.AnswerChunks}) == nil
		}
		records <- record{method, id, bytes.Clone(body)}
		return true
	})
	defer h.Detach()
	next := func(want uint16) record {
		t.Helper()
		select {
		case r := <-records:
			if r.method != want {
				t.Fatalf("got method %d, want %d", r.method, want)
			}
			return r
		case <-time.After(patience):
			t.Fatal("no record")
			return record{}
		}
	}
	reply := func(method uint16, id uint32, body []byte) {
		t.Helper()
		if err := h.Receive(method, id, body); err != nil {
			t.Fatal(err)
		}
	}
	join := func() (*server, *player) {
		s, p := pair(t, h)
		s.Compress(256, false)
		reply(ring.PacketMark, s.id, next(ring.PacketMark).body)
		p.reader.SetCompression(256)
		s.play()
		next(ring.PacketPlaying)
		return s, p
	}
	a, x := join()
	b, y := join()
	raw := bytes.Repeat([]byte("chunk"), 13000)
	f := chunkFrame(t, h, raw, 256)
	if err := a.QueueChunk(f, raw); err != nil {
		t.Fatal(err)
	}
	def := next(ring.PacketDefine)
	if !bytes.Equal(def.body, raw) || int(def.connection>>8) != len(raw) {
		t.Fatal("bad definition")
	}
	raw[0] ^= 1 // the worker is free to reuse its scratch space
	grant := next(ring.PacketChunk)
	markA := next(ring.PacketMark)
	if err := b.QueueChunk(f, nil); err != nil {
		t.Fatal(err)
	}
	other := next(ring.PacketChunk)
	markB := next(ring.PacketMark)
	if grant.connection != a.id || other.connection != b.id || binary.LittleEndian.Uint32(grant.body) != def.connection ||
		!bytes.Equal(grant.body[:4], other.body[:4]) || bytes.Equal(grant.body[4:], other.body[4:]) {
		t.Fatal("did not share a definition with independent grants")
	}
	// The socket writer may still have the compression change queued.
	// Inspect just the bytes charged to the plugin host.
	if h.flow.behind(a.Conn) != len(raw)+packetCost || h.flow.behind(b.Conn) != len(raw)+packetCost {
		t.Fatal("charged the reference instead of the body")
	}
	if err := h.Receive(ring.PacketEcho, b.id, grant.body[4:]); err == nil {
		t.Fatal("accepted a grant from another player")
	}
	// b modifies its copy. a's handler emits a message and two originals.
	reply(ring.PacketOut, b.id, raw)
	reply(ring.PacketMark, b.id, markB.body)
	reply(ring.PacketOut, a.id, []byte("before"))
	reply(ring.PacketEcho, a.id, grant.body[4:])
	reply(ring.PacketEcho, a.id, grant.body[4:])
	reply(ring.PacketMark, a.id, markA.body)
	if err := h.Receive(ring.PacketEcho, a.id, grant.body[4:]); err == nil {
		t.Fatal("accepted an expired grant")
	}
	y.want(string(raw))
	x.want("before", string(def.body), string(def.body))
	// A cancelled packet consumes no output. A late write is ordinary data.
	if err := a.QueueChunk(f, nil); err != nil {
		t.Fatal(err)
	}
	next(ring.PacketChunk)
	reply(ring.PacketMark, a.id, next(ring.PacketMark).body)
	reply(ring.PacketOut, a.id, []byte("late"))
	x.want("late")
	if h.chunks.pinned.Load() != 0 || f.Refs.Load() != 2 {
		t.Fatal("leaked a grant")
	}
	h.Detach()
	if f.Refs.Load() != 1 {
		t.Fatal("leaked dictionary entry")
	}
}

func TestChunkEvictionAndLoss(t *testing.T) {
	h := newHub(t)
	var first []byte
	h.Attach(func(method uint16, _ uint32, b []byte) bool {
		if method == ring.PacketChunk && first == nil {
			first = bytes.Clone(b[4:])
		}
		return true
	})
	c := newConn(h, 1, nil)
	h.conns[c.id] = c
	c.answer(ring.AnswerDivert | ring.AnswerChunks)
	c.inject = func([]byte) {}
	raw := bytes.Repeat([]byte{42}, markEvery)
	f := chunkFrame(t, h, raw, -1)
	if err := c.QueueChunk(f, nil); err != nil {
		t.Fatal(err)
	}
	for i := range ring.ChunkSlots {
		raw[1] = byte(i)
		if err := c.QueueChunk(chunkFrame(t, h, raw, -1), raw); err != nil {
			t.Fatal(err)
		}
	}
	if f.Refs.Load() != 2 {
		t.Fatal("eviction dropped the outstanding grant or kept the slot")
	}
	if err := c.echo(first); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(c.out.queue[recordHead:], f.B) {
		t.Fatal("reused a replacement chunk")
	}
	h.Detach()
	if f.Refs.Load() != 1 || h.chunks.pinned.Load() != 0 || c.flying != 0 {
		t.Fatal("unreleased references after host loss")
	}
}

func TestChunkFallback(t *testing.T) {
	for _, test := range []struct {
		name   string
		flags  byte
		plain  bool
		length int
	}{
		{"old host", 1, false, markEvery}, {"plain client", 3, true, markEvery},
		{"small", 3, false, markEvery - 1}, {"large", 3, false, ring.MaxChunkBody + 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			h := newHub(t)
			defer h.Detach()
			c := newConn(h, 1, nil)
			c.answer(test.flags)
			c.threshold, c.plain = 256, test.plain
			c.inject = func([]byte) {}
			var got []byte
			h.Attach(func(method uint16, _ uint32, b []byte) bool {
				switch method {
				case ring.PacketOut:
					got = bytes.Clone(b)
				case ring.PacketMark:
				default:
					t.Fatalf("method %d", method)
				}
				return true
			})
			raw := bytes.Repeat([]byte("x"), test.length)
			f := chunkFrame(t, h, raw, 256)
			if err := c.QueueChunk(f, raw); err != nil || !bytes.Equal(raw, got) {
				t.Fatal("fallback", err)
			}
		})
	}
}

// A tiny compressed frame can represent a large body retained by a slow
// host. Fall back to ordinary flow control, and resume after a mark.
func TestChunkLimit(t *testing.T) {
	h := newHub(t)
	c := newConn(h, 1, nil)
	h.conns[c.id] = c
	c.answer(ring.AnswerDivert | ring.AnswerChunks)
	c.threshold = 256
	c.inject = func([]byte) {}
	var grants, ordinary int
	var first []byte
	h.Attach(func(method uint16, _ uint32, b []byte) bool {
		switch method {
		case ring.PacketMark:
			if first == nil {
				first = bytes.Clone(b)
			}
		case ring.PacketChunk:
			grants++
		case ring.PacketOut:
			ordinary++
		}
		return true
	})
	defer h.Detach()
	raw := bytes.Repeat([]byte{42}, ring.MaxChunkBody)
	f := chunkFrame(t, h, raw, 256)
	per := len(raw) + packetCost
	limit := mostWithPlugins / per
	send := func() {
		if err := c.QueueChunk(f, raw); err != nil {
			t.Fatal(err)
		}
	}
	for range limit + 1 {
		send()
	}
	if grants != limit || ordinary != 1 || h.chunks.pinned.Load() != int64(limit*per) {
		t.Fatalf("grants %d, ordinary %d, pinned %d", grants, ordinary, h.chunks.pinned.Load())
	}
	if err := c.passed(first); err != nil {
		t.Fatal(err)
	}
	send()
	if grants != limit+1 || ordinary != 1 {
		t.Fatal("did not resume")
	}
	h.Detach()
	if h.chunks.pinned.Load() != 0 || c.flying != 0 || f.Refs.Load() != 1 {
		t.Fatal("leaked after pressure")
	}
}

func TestConcurrentChunkOffers(t *testing.T) {
	h := newHub(t)
	defer h.Detach()
	raw := bytes.Repeat([]byte{7}, markEvery)
	f := chunkFrame(t, h, raw, -1)
	var mu sync.Mutex
	counts := map[uint16]int{}
	h.Attach(func(method uint16, _ uint32, b []byte) bool {
		mu.Lock()
		defer mu.Unlock()
		counts[method]++
		return true
	})
	var all sync.WaitGroup
	for i := range 32 {
		c := newConn(h, uint32(i+1), nil)
		c.answer(ring.AnswerDivert | ring.AnswerChunks)
		c.inject = func([]byte) {}
		all.Go(func() {
			if err := c.QueueChunk(f, nil); err != nil {
				t.Error(err)
			}
			if err := c.passed(c.note[:]); err != nil {
				t.Error(err)
			}
		})
	}
	all.Wait()
	if counts[ring.PacketDefine] != 1 || counts[ring.PacketChunk] != 32 || counts[ring.PacketMark] != 32 || h.chunks.pinned.Load() != 0 {
		t.Fatalf("counts %v", counts)
	}
}

type chunkSink struct {
	net.Conn
	size int
}

func (s *chunkSink) Write(b []byte) (int, error) { s.size += len(b); return len(b), nil }
func (*chunkSink) CloseWrite() error             { return nil }

// Both sides include the Go writer. A synchronous copying stand-in for
// the host omits JVM handler time, kernel I/O and scheduling delays.
func BenchmarkChunkRoundTrip(b *testing.B) {
	for _, mode := range []string{"ordinary", "unchanged", "modified"} {
		b.Run(mode, func(b *testing.B) {
			h, err := New(1)
			if err != nil {
				b.Fatal(err)
			}
			defer h.Detach()
			sink := &chunkSink{}
			c := newConn(h, 1, sink)
			c.answer(ring.AnswerDivert | ring.AnswerChunks)
			c.threshold = 256
			c.inject = func([]byte) {}
			h.conns[c.id] = c
			w := writer{c: c, threshold: 256}
			rng := rand.New(rand.NewPCG(155, 26))
			raw := make([]byte, 65536)
			for i := range raw {
				raw[i] = byte(rng.IntN(8))
			}
			f := chunkFrame(b, h, raw, 256)
			original, copyForPlugin := make([]byte, len(raw)), make([]byte, len(raw))
			var ticket [8]byte
			var ipc int64
			h.Attach(func(method uint16, _ uint32, body []byte) bool {
				ipc += int64(len(body))
				switch method {
				case ring.PacketDefine:
					copy(original, body)
				case ring.PacketOut:
					copy(copyForPlugin, body)
				case ring.PacketChunk:
					copy(ticket[:], body[4:])
					copy(copyForPlugin, original)
				}
				return true
			})
			b.ReportAllocs()
			for b.Loop() {
				if mode == "ordinary" {
					err = c.Queue(f.B)
				} else {
					err = c.QueueChunk(f, nil)
				}
				if err != nil {
					b.Fatal(err)
				}
				if mode == "modified" {
					copyForPlugin[len(raw)-1] ^= 1
				}
				if mode != "ordinary" && bytes.Equal(copyForPlugin, original) {
					ipc += 8
					err = h.Receive(ring.PacketEcho, c.id, ticket[:])
				} else {
					ipc += int64(len(raw))
					err = h.Receive(ring.PacketOut, c.id, copyForPlugin)
				}
				if err != nil {
					b.Fatal(err)
				}
				ipc += markSize
				if err := c.passed(c.note[:]); err != nil {
					b.Fatal(err)
				}
				if err = w.write(c.out.queue); err != nil {
					b.Fatal(err)
				}
				c.out.queue = c.out.queue[:0]
			}
			if sink.size == 0 || c.flying != 0 {
				b.Fatal("incomplete round trip")
			}
			b.ReportMetric(float64(ipc)/float64(b.N), "payload-B/op")
		})
	}
}
