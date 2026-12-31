package rawpipe

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// A small FIFO model of the outstanding grants. A return can be delayed,
// duplicated or omitted. Only the next mark retires a grant.
func checkLifecycle(t *testing.T, steps []byte) {
	h := newHub(t)
	raw := [2][]byte{bytes.Repeat([]byte{1}, markEvery), bytes.Repeat([]byte{1}, markEvery+1)}
	raw[1][markEvery] = 2
	frames := [2]*buf.Frame{chunkFrame(t, h, raw[0], 256), chunkFrame(t, h, raw[1], 256)}
	type grant struct {
		ticket, mark []byte
		frame        byte
	}
	var c *Conn
	var issued grant
	var expired []byte
	var pending []grant
	var generation uint32
	connect := func() {
		generation++
		c = newConn(h, generation, nil)
		h.conns[c.id] = c
		c.answer(ring.AnswerDivert | ring.AnswerChunks)
		c.threshold = 256
		c.inject = func([]byte) {}
		h.Attach(func(method uint16, id uint32, b []byte) bool {
			switch method {
			case ring.PacketChunk:
				if id != c.id || len(b) != 12 || issued.ticket != nil {
					t.Fatal("bad grant")
				}
				issued.ticket = bytes.Clone(b[4:])
			case ring.PacketMark:
				if id != c.id || issued.ticket == nil || issued.mark != nil {
					t.Fatal("bad mark")
				}
				issued.mark = bytes.Clone(b)
			}
			return true
		})
	}
	disconnect := func() {
		h.Detach()
		h.forget(c)
		if len(pending) > 0 {
			expired = pending[0].ticket
		}
		pending = nil
		if c.flying != 0 || h.flow.total != 0 || h.chunks.pinned.Load() != 0 || frames[0].Refs.Load() != 1 || frames[1].Refs.Load() != 1 {
			t.Fatal("outstanding resources after detach")
		}
	}
	connect()
	for i, op := range steps {
		var want []byte
		kind := wholeFrames
		switch op % 7 {
		case 0, 1:
			at := op % 7
			issued = grant{frame: at}
			if err := c.QueueChunk(frames[at], raw[at]); err != nil {
				t.Fatal(err)
			}
			if issued.mark == nil || bytes.Equal(issued.ticket, expired) {
				t.Fatalf("step %d: missing or reused ticket", i)
			}
			pending = append(pending, issued)
		case 2: // zero or more copies before the mark
			if len(pending) > 0 {
				if err := h.Receive(ring.PacketEcho, c.id, pending[0].ticket); err != nil {
					t.Fatal(err)
				}
				want = frames[pending[0].frame].B
			}
		case 3: // a changed or late output always takes its own bytes
			kind, want = plainPacket, []byte{42, byte(i)}
			if err := h.Receive(ring.PacketOut, c.id, want); err != nil {
				t.Fatal(err)
			}
		case 4:
			if len(pending) > 0 {
				if err := h.Receive(ring.PacketMark, c.id, pending[0].mark); err != nil {
					t.Fatal(err)
				}
				expired, pending = pending[0].ticket, pending[1:]
			}
		case 5:
			bad := expired
			if len(pending) > 1 {
				bad = pending[1].ticket
			}
			if bad != nil && h.Receive(ring.PacketEcho, c.id, bad) == nil {
				t.Fatalf("step %d: accepted stale or out-of-order ticket", i)
			}
		case 6:
			disconnect()
			connect()
		}
		q := c.out.queue
		if want != nil {
			if len(q) != recordHead+len(want) || recordKind(q[0]) != kind || int(binary.LittleEndian.Uint32(q[1:])) != len(want) || !bytes.Equal(q[recordHead:], want) {
				t.Fatalf("step %d: wrong output", i)
			}
			c.out.queue = q[:0]
		} else if len(q) > 0 {
			t.Fatalf("step %d: unexpected output", i)
		}
		var cost, pinned int
		for _, g := range pending {
			n := len(raw[g.frame]) + packetCost
			cost += n
			pinned += max(n, cap(frames[g.frame].B))
		}
		if len(c.marks) != len(pending) || c.flying != cost || h.flow.total != cost || h.chunks.pinned.Load() != int64(pinned) {
			t.Fatalf("step %d: wrong accounting for %d grants", i, len(pending))
		}
	}
	disconnect()
}

var lifecycleSeed = []byte{0, 1, 5, 2, 2, 4, 5, 4, 3, 0, 6, 0, 5, 2, 4}

func TestChunkLifecycle(t *testing.T) { checkLifecycle(t, lifecycleSeed) }

func FuzzChunkLifecycle(f *testing.F) {
	f.Add(lifecycleSeed)
	f.Add([]byte{0, 4, 5, 6, 1, 2, 3, 4})
	f.Fuzz(func(t *testing.T, steps []byte) {
		if len(steps) > 128 {
			return
		}
		checkLifecycle(t, steps)
	})
}
