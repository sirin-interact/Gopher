package rawpipe

import (
	"encoding/binary"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
)

// waitingHost answers like the real one while a listener looks at a packet on the server thread: what goes to the client and the
// marks wait behind that packet, but what the client sends goes on.
type waitingHost struct {
	*packetDesk
	tasks []byte
	line  []record
	waits bool
}

func newWaitingHost(t *testing.T) *waitingHost {
	d, mem := selectiveDesk(t)
	return &waitingHost{packetDesk: d, tasks: mem[ring.OffThreads+ring.ThreadTasks:]}
}

func (h *waitingHost) task(n uint32) { binary.LittleEndian.PutUint32(h.tasks, n) }

func (h *waitingHost) work(looks func() bool) {
	r := h.sent[0]
	h.sent = h.sent[1:]
	if r.method == ring.PacketIn {
		h.reply(r.method, r.body)
		return
	}
	h.waits = h.waits || r.method == ring.PacketOut && r.body[0] == 2 && looks()
	if h.line = append(h.line, r); !h.waits {
		h.goOn()
	}
}

func (h *waitingHost) goOn() {
	for h.waits = false; len(h.line) > 0; h.line = h.line[1:] {
		h.reply(h.line[0].method, h.line[0].body)
	}
}

func (h *waitingHost) finish() {
	h.task(0)
	for h.goOn(); len(h.sent) > 0; {
		h.work(func() bool { return false })
	}
}

// numbers reads the second and third byte of each packet.
func (h *waitingHost) numbers(frames []byte) (all []int) {
	h.t.Helper()
	var split frame.Splitter
	defer split.Release()
	for len(frames) > 0 {
		packet, rest, err := split.Next(frames, h.threshold)
		if err != nil {
			h.t.Fatal(err)
		}
		all, frames = append(all, int(binary.BigEndian.Uint16(packet[1:]))), rest
	}
	return all
}

func (h *waitingHost) got() (client, server []int) {
	for b := h.out.queue; len(b) > 0; {
		n := recordHead + int(binary.LittleEndian.Uint32(b[1:]))
		if recordKind(b[0]) == plainPacket {
			client = append(client, int(binary.BigEndian.Uint16(b[recordHead+1:])))
		} else {
			client = append(client, h.numbers(b[recordHead:n])...)
		}
		b = b[n:]
	}
	return client, h.numbers(h.in.b)
}

func TestInputDoesNotOvertakeBehindAWaitingMark(t *testing.T) {
	h := newWaitingHost(t)
	arrive := func(n byte) {
		if err := h.arrive([]byte{1, 0, n}, true); err != nil {
			t.Fatal(err)
		}
	}
	h.queue(h.framed(2, 0, 0))
	arrive(0)
	h.task(1) // from now on everything goes to the host
	arrive(1)
	for len(h.sent) > 0 {
		h.work(func() bool { return true })
	}
	h.finish()
	if _, server := h.got(); !slices.Equal(server, []int{0, 1}) {
		t.Errorf("the server got %v", server)
	}
}

func TestBothWaysKeepTheirOrder(t *testing.T) {
	for seed := range uint64(300) {
		h, r := newWaitingHost(t), rand.New(rand.NewPCG(seed, 937))
		var sent, said []int
		for range 200 {
			switch r.IntN(8) {
			case 0, 1:
				h.queue(h.framed(byte(1+r.IntN(2)), byte(len(sent)>>8), byte(len(sent))))
				sent = append(sent, len(sent))
			case 2, 3:
				if err := h.arrive([]byte{byte(1 + r.IntN(3)), byte(len(said) >> 8), byte(len(said))}, true); err != nil {
					t.Fatal(err)
				}
				said = append(said, len(said))
			case 4:
				h.task(uint32(r.IntN(2)))
			case 5:
				h.goOn()
			default:
				for range min(len(h.sent), 1+r.IntN(4)) {
					h.work(func() bool { return r.IntN(3) == 0 })
				}
			}
		}
		h.finish()
		if client, server := h.got(); !slices.Equal(client, sent) || !slices.Equal(server, said) {
			t.Fatalf("seed %d: the client got %v, the server %v", seed, client, server)
		}
	}
}
