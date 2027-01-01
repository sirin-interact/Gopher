package rawpipe

import (
	"bytes"
	"encoding/binary"
	"math/rand/v2"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
)

// Host replies are under the test's control. Nothing consumes the outbox.
type packetDesk struct {
	*Conn
	t    testing.TB
	sent []record
}

func newPacketDesk(t testing.TB, flags byte) *packetDesk {
	h := newHub(t)
	c := newConn(h, 0xf1234567, nil)
	h.conns[c.id] = c
	c.threshold = 256
	c.inject = func([]byte) {}
	c.answer(flags | ring.AnswerDivert)
	d := &packetDesk{Conn: c, t: t}
	h.Attach(func(method uint16, id uint32, body []byte) bool {
		d.sent = append(d.sent, record{method, id, bytes.Clone(body)})
		return true
	})
	t.Cleanup(h.Detach)
	return d
}

func (d *packetDesk) next(method uint16) []byte {
	d.t.Helper()
	if len(d.sent) == 0 {
		d.t.Fatalf("missing packet method %d", method)
	}
	r := d.sent[0]
	d.sent = d.sent[1:]
	if r.method != method {
		d.t.Fatalf("got method %d, want %d", r.method, method)
	}
	return r.body
}

func (d *packetDesk) reply(method uint16, body []byte) {
	d.t.Helper()
	if err := d.hub.Receive(method, d.id, body); err != nil {
		d.t.Fatal(err)
	}
}

func (d *packetDesk) output(kind recordKind, want []byte) {
	d.t.Helper()
	b := d.out.queue
	if len(b) < recordHead || recordKind(b[0]) != kind || int(binary.LittleEndian.Uint32(b[1:])) != len(want) || !bytes.HasPrefix(b[recordHead:], want) {
		d.t.Fatalf("wrong output record (%d queued bytes), want kind %d of size %d", len(b), kind, len(want))
	}
	d.out.queue = b[recordHead+len(want):]
}

func (d *packetDesk) empty() {
	d.t.Helper()
	if len(d.sent) != 0 || len(d.out.queue) != 0 || len(d.marks) != 0 || d.hub.flow.total != 0 || d.hub.chunks.pinned.Load() != 0 {
		d.t.Fatalf("still have %d requests, %d bytes, %d marks, %d credit, %d pinned", len(d.sent), len(d.out.queue), len(d.marks), d.hub.flow.total, d.hub.chunks.pinned.Load())
	}
}

func TestCompressedTicketsInOrder(t *testing.T) {
	d := newPacketDesk(t, ring.AnswerFrames)
	a := bytes.Repeat([]byte("word"), 96)
	b := bytes.Repeat([]byte("phrase"), 13000)
	fa := chunkFrame(t, d.hub, a, 256)
	fb := chunkFrame(t, d.hub, b, 256)
	batch := bytes.Join([][]byte{fa.B, fb.B, fa.B}, nil)
	if err := d.Queue(batch); err != nil {
		t.Fatal(err)
	}
	clear(batch) // the network is free to reuse this before the first reply
	ticket := func(seq uint64) []byte { return binary.LittleEndian.AppendUint64(nil, 1<<63|uint64(d.id)<<31|seq) }
	for i, packet := range [][]byte{a, b, a} {
		if !bytes.Equal(d.next(ring.PacketFrame), packet) {
			t.Fatal("wrong body")
		}
		m := d.next(ring.PacketMark)
		n := uint64(i + 1)
		for _, bad := range [][]byte{ticket(n - 1), ticket(n + 1), ticket(n)[:7], binary.LittleEndian.AppendUint64(nil, 1<<63|uint64(d.id+1)<<31|n)} {
			if d.hub.Receive(ring.PacketEcho, d.id, bad) == nil {
				t.Fatal("accepted another grant")
			}
		}
		switch i {
		case 0: // original, replacement and duplicate, in plugin order
			d.reply(ring.PacketEcho, ticket(n))
			d.reply(ring.PacketOut, b)
			d.reply(ring.PacketEcho, ticket(n))
			d.output(wholeFrames, fa.B)
			d.output(plainPacket, b)
			d.output(wholeFrames, fa.B)
		case 1: // cancelled
		case 2: // modified
			d.reply(ring.PacketOut, b)
			d.output(plainPacket, b)
		}
		d.reply(ring.PacketMark, m)
		if d.hub.Receive(ring.PacketEcho, d.id, ticket(n)) == nil {
			t.Fatal("accepted expired grant")
		}
	}
	d.empty()
}

func TestCompressedTicketFallback(t *testing.T) {
	for _, test := range []string{"old host", "login", "different framing", "plain packet", "exhausted", "shared budget"} {
		t.Run(test, func(t *testing.T) {
			d := newPacketDesk(t, ring.AnswerFrames)
			raw := bytes.Repeat([]byte{19}, 400)
			switch test {
			case "old host":
				d.tickets = false
			case "login":
				d.inject = nil
			case "different framing":
				d.plain = true
			case "plain packet":
				raw = raw[:12]
			case "exhausted":
				d.sequence = 1<<31 - 1
			case "shared budget":
				d.hub.chunks.pinned.Store(mostWithPlugins)
			}
			f := chunkFrame(t, d.hub, raw, 256)
			if err := d.Queue(f.B); err != nil || !bytes.Equal(d.next(ring.PacketOut), raw) {
				t.Fatal("fallback failed", err)
			}
			if test == "shared budget" {
				d.hub.chunks.pinned.Add(-mostWithPlugins)
			}
			d.empty()
		})
	}
}

// Time the Go dispatch and socket writer with the same synthetic, copying
// host. A 96 KiB body is outside the ordinary compression reuse cache.
// This measures an already framed packet, not Java or network latency.
func BenchmarkSelectiveDispatch(b *testing.B) {
	for _, route := range []string{"roundtrip", "echo", "bypass"} {
		b.Run(route, func(b *testing.B) {
			d, _ := selectiveDesk(b)
			c := d.Conn
			sink := &chunkSink{}
			c.tcp = sink
			w := writer{c: c, threshold: 256}
			d.hub.frames.TrackPackets(nil)
			enc, err := frame.NewEncoder(1)
			if err != nil {
				b.Fatal(err)
			}
			enc.TrackPackets(d.hub.PacketIndex())
			rng := rand.New(rand.NewPCG(451, 84))
			packet := make([]byte, 96<<10)
			for i := range packet {
				packet[i] = byte(rng.IntN(8))
			}
			packet[0] = 2
			input, err := enc.Append(nil, packet, 256)
			if err != nil {
				b.Fatal(err)
			}
			if route == "bypass" {
				d.interest.out = packetSet{}
			} else {
				d.interest = nil
			}
			d.tickets = route == "echo"
			var ipc int64
			var ticket [8]byte
			dst := make([]byte, len(packet))
			d.hub.AttachPackets(d.hub.send.Load().region, func(method uint16, id uint32, body []byte) bool {
				ipc += int64(len(body))
				if method == ring.PacketFrame || method == ring.PacketOut {
					copy(dst, body)
				}
				return true
			})
			b.ReportAllocs()
			for b.Loop() {
				if err := c.Queue(input); err != nil {
					b.Fatal(err)
				}
				switch route {
				case "roundtrip":
					ipc += int64(len(dst)) + markSize
					err = d.hub.Receive(ring.PacketOut, c.id, dst)
				case "echo":
					ipc += 8 + markSize
					binary.LittleEndian.PutUint64(ticket[:], c.marks[0].ticket)
					err = d.hub.Receive(ring.PacketEcho, c.id, ticket[:])
				}
				if err != nil {
					b.Fatal(err)
				}
				if route != "bypass" {
					if err := c.passed(c.note[:]); err != nil {
						b.Fatal(err)
					}
				}
				if err := w.write(c.out.queue); err != nil {
					b.Fatal(err)
				}
				c.out.queue = c.out.queue[:0]
			}
			if sink.size == 0 || c.flying != 0 || d.hub.chunks.pinned.Load() != 0 || route == "bypass" && ipc != 0 {
				b.Fatal("unexpected round trip")
			}
			b.ReportMetric(float64(ipc)/float64(b.N), "payload-B/op")
		})
	}
}

// A frame may be shared by players in every lane. A slot is defined once
// per reader, while every reference (including a hit) grants its own ticket.
func TestChunkTicketsAcrossLanes(t *testing.T) {
	h := newHub(t)
	raw := bytes.Repeat([]byte("shared"), 8000)
	f := chunkFrame(t, h, raw, 256)
	const n = ring.Threads
	var desks [n]*packetDesk
	var lanes [n]func(uint16, uint32, []byte) bool
	for i := range desks {
		c := newConn(h, uint32(0xfffffff8+i), nil)
		c.threshold, c.inject = 256, func([]byte) {}
		c.answer(ring.AnswerDivert | ring.AnswerChunks)
		h.conns[c.id] = c
		d := &packetDesk{Conn: c, t: t}
		desks[i] = d
		lanes[i] = func(method uint16, id uint32, body []byte) bool {
			if method != ring.PacketDefine && id != c.id {
				t.Errorf("lane %d received connection %d", i, id)
				return false
			}
			d.sent = append(d.sent, record{method, id, bytes.Clone(body)})
			return true
		}
	}
	h.Attach(lanes[:]...)
	t.Cleanup(h.Detach)
	var wg sync.WaitGroup
	for _, d := range desks {
		wg.Go(func() {
			for _, body := range [][]byte{raw, nil} {
				if err := d.QueueChunk(f, body); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	if f.Refs.Load() != 1+3*n {
		t.Fatal("expected one definition and two tickets in each lane")
	}
	for round := range 2 {
		var grants, marks [n][]byte
		for i, d := range desks {
			if round == 0 && !bytes.Equal(d.next(ring.PacketDefine), raw) {
				t.Fatal("missing definition")
			}
			grants[i] = d.next(ring.PacketChunk)[4:]
			marks[i] = d.next(ring.PacketMark)
		}
		for i, d := range desks {
			if h.Receive(ring.PacketEcho, d.id, grants[(i+1)%n]) == nil {
				t.Fatal("accepted a different lane's ticket")
			}
			d.reply(ring.PacketEcho, grants[i])
			d.reply(ring.PacketMark, marks[i])
			d.output(wholeFrames, f.B)
		}
	}
	for _, d := range desks {
		d.empty()
	}
	if f.Refs.Load() != 1+n {
		t.Fatal("wrong dictionary retention")
	}
	h.Detach()
	if f.Refs.Load() != 1 {
		t.Fatal("lane kept a frame after detach")
	}
}

func TestCompressedTicketsOnDetach(t *testing.T) {
	d := newPacketDesk(t, ring.AnswerFrames|ring.AnswerChunks)
	raw := bytes.Repeat([]byte{0x45}, markEvery)
	f := chunkFrame(t, d.hub, raw, 256)
	if err := d.Queue(f.B); err != nil {
		t.Fatal(err)
	}
	if err := d.QueueChunk(f, raw); err != nil {
		t.Fatal(err)
	}
	if d.hub.chunks.pinned.Load() != 2*(markEvery+packetCost) || f.Refs.Load() != 3 {
		t.Fatal("bad shared credit")
	}
	d.sent = nil
	d.hub.Detach()
	d.empty()
	if f.Refs.Load() != 1 {
		t.Fatal("chunk pinned after disconnect")
	}
}
