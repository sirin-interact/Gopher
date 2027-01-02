package rawpipe

import (
	"bytes"
	"encoding/binary"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// meddler is a plugin. What it does with a packet depends only on how many it has seen.
type meddler struct {
	seen int
	held [][]byte
}

func (m *meddler) pass(packet []byte) (out [][]byte) {
	if m.seen%5 == 4 {
		out, m.held = m.held, nil
	}
	switch m.seen % 7 {
	case 1:
		out = append(out, packet, packet)
	case 2:
		m.held = append(m.held, packet)
	case 3:
		changed := bytes.Clone(packet)
		changed[len(changed)/2] ^= 1
		out = append(out, changed)
	case 4:
		out = append(out, append(bytes.Clone(packet), "larger"...))
	case 5: // dropped
	default:
		out = append(out, packet)
	}
	m.seen++
	return out
}

// echoLane answers like a lane of the plugin host: with a ticket whenever the output is the packet that was offered.
type echoLane struct {
	hub     *Hub
	records chan record
	slots   [ring.ChunkSlots][]byte
	players map[uint32]*echoPlayer
}

type echoPlayer struct {
	meddler
	frames, ticket uint64
	offered        []byte
}

func (l *echoLane) take(r record) error {
	if r.method == ring.PacketDefine {
		l.slots[r.connection&255] = r.body
		return nil
	}
	p := l.players[r.connection]
	if p == nil {
		p = new(echoPlayer)
		l.players[r.connection] = p
	}
	packet := r.body
	switch r.method {
	case ring.PacketMark:
		p.offered = nil
		return l.hub.Receive(ring.PacketMark, r.connection, r.body)
	case ring.PacketChunk:
		packet = l.slots[r.body[0]]
		p.offered, p.ticket = packet, binary.LittleEndian.Uint64(r.body[4:])
	case ring.PacketFrame:
		p.frames++
		p.offered, p.ticket = packet, frameTicket|uint64(r.connection)<<31|p.frames
	}
	for _, out := range p.pass(packet) {
		method := uint16(ring.PacketOut)
		if p.offered != nil && bytes.Equal(out, p.offered) {
			method, out = ring.PacketEcho, binary.LittleEndian.AppendUint64(nil, p.ticket)
		}
		if err := l.hub.Receive(method, r.connection, out); err != nil {
			return err
		}
	}
	return nil
}

type memorySocket struct {
	Socket
	bytes.Buffer
}

func (s *memorySocket) Read([]byte) (int, error)         { return 0, io.EOF }
func (s *memorySocket) Write(b []byte) (int, error)      { return s.Buffer.Write(b) }
func (s *memorySocket) SetWriteDeadline(time.Time) error { return nil }
func (s *memorySocket) Close() error                     { return nil }

// TestEchoesAreTheSamePackets: players on several lanes share chunks that come and go faster than the dictionary and the pool keep
// them. Every client gets exactly what its plugin wrote.
func TestEchoesAreTheSamePackets(t *testing.T) {
	const lanes, players, ticks, threshold = 3, 9, 150, 256
	h := newHub(t)
	h.frames.TrackPackets(h.PacketIndex())
	h.index.Enable()
	var sends []func(uint16, uint32, []byte) bool
	var hosts, workers sync.WaitGroup
	defer hosts.Wait()
	for range lanes {
		l := &echoLane{hub: h, records: make(chan record, 1<<14), players: map[uint32]*echoPlayer{}}
		defer close(l.records)
		sends = append(sends, func(method uint16, id uint32, body []byte) bool {
			l.records <- record{method, id, bytes.Clone(body)}
			return true
		})
		hosts.Go(func() {
			for r := range l.records {
				if err := l.take(r); err != nil {
					t.Error(err)
				}
			}
		})
	}
	h.Attach(sends...)
	type chunk struct {
		raw []byte
		f   *buf.Frame
	}
	var conns [players]*Conn
	var feeds [players]chan chunk
	var want [players][][]byte
	for i := range conns {
		c := newConn(h, uint32(i+1), new(memorySocket))
		c.inject = func([]byte) {}
		c.answer(ring.AnswerDivert | ring.AnswerChunks | ring.AnswerFrames)
		h.mu.Lock()
		h.conns[c.id] = c
		h.mu.Unlock()
		go c.out.run()
		conns[i], feeds[i] = c, make(chan chunk, 8)
		workers.Go(func() {
			c.Compress(threshold, false)
			var plugin meddler
			for n := 0; ; n++ {
				x, more := <-feeds[i]
				if !more {
					return
				}
				var err error
				if n%4 == 0 {
					other := bytes.Repeat([]byte{7, byte(n)}, 100*(1+n%3))
					batch, _ := h.frames.Append(nil, other, threshold)
					batch = append(batch, x.f.B...)
					err = c.Queue(batch)
					clear(batch)
					want[i] = append(want[i], plugin.pass(other)...)
				} else if n%2 == 0 {
					err = c.QueueChunk(x.f, nil)
				} else {
					err = c.QueueChunk(x.f, x.raw)
				}
				if err != nil {
					t.Error(err)
				}
				want[i] = append(want[i], plugin.pass(x.raw)...)
				x.f.Release()
			}
		})
	}
	for tick := range ticks {
		size := [...]int{markEvery, 40000, ring.MaxChunkBody, markEvery - 1, ring.MaxChunkBody + 1}[tick%5]
		raw := make([]byte, size)
		raw[0] = 4
		binary.LittleEndian.PutUint32(raw[size/3:], uint32(tick/7))
		b, err := h.frames.Append(nil, raw, threshold)
		if err != nil {
			t.Fatal(err)
		}
		f := buf.Get(len(b))
		f.B = append(f.B, b...)
		for _, feed := range feeds {
			f.Retain(1)
			feed <- chunk{raw, f}
		}
		f.Release()
	}
	for _, feed := range feeds {
		close(feed)
	}
	workers.Wait()
	for i, c := range conns {
		c.follow(mark{kind: closeSocket})
		select {
		case <-c.gone:
		case <-time.After(patience):
			t.Fatal("the host does not answer any more")
		}
		wire := c.tcp.(*memorySocket).Bytes()
		var s frame.Splitter
		for n, packet := range want[i] {
			got, rest, err := s.Next(wire, threshold)
			if err != nil || !bytes.Equal(got, packet) {
				t.Fatalf("player %d, packet %d: %d bytes instead of %d, or others, %v", i, n, len(got), len(packet), err)
			}
			wire = rest
		}
		s.Release()
		if len(wire) > 0 {
			t.Errorf("player %d got %d bytes more", i, len(wire))
		}
	}
	h.Detach()
	if total, pinned := h.flow.total, h.chunks.pinned.Load(); total != 0 || pinned != 0 {
		t.Errorf("%d bytes and %d pinned are left", total, pinned)
	}
}
