package pluginhost

import (
	"bytes"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
)

type packetRecord struct {
	method     uint16
	connection uint32
	body       []byte
}

// pipe is the end of the packet channel in the core.
type pipe struct {
	attached chan func(uint16, uint32, []byte) bool
	received chan packetRecord
	detached chan struct{}
	once     sync.Once
}

func (p *pipe) AttachPackets(_ *ring.Region, send ...func(uint16, uint32, []byte) bool) {
	p.attached <- send[0]
}
func (p *pipe) Detach() { p.once.Do(func() { close(p.detached) }) }

func (p *pipe) Receive(method uint16, connection uint32, body []byte) error {
	if method == 99 {
		return errors.New("strange record")
	}
	p.received <- packetRecord{method, connection, bytes.Clone(body)}
	return nil
}

func packetPair(t *testing.T) (*Host, *puppet, *pipe, func(uint16, uint32, []byte) bool) {
	t.Helper()
	h, host, _ := pair(t, nil)
	p := &pipe{attached: make(chan func(uint16, uint32, []byte) bool, 1), received: make(chan packetRecord, 1024), detached: make(chan struct{})}
	s := h.current.Load()
	s.openPackets([]net.Conn{s.doors[ring.PacketChannel]}, p)
	return h, host, p, <-p.attached
}

func TestPacketChannel(t *testing.T) {
	_, host, p, send := packetPair(t)
	large := bytes.Repeat([]byte("large"), 10000)
	for i, body := range [][]byte{{1}, large, {2}} {
		if !send(ring.PacketOut, uint32(i), body) {
			t.Fatal("the channel is closed")
		}
		var got []byte
		for more := true; more; {
			rec := host.receive(ring.PacketChannel)
			if rec.Kind != ring.Oneway || rec.Method != ring.PacketOut || rec.ID != uint32(i) {
				t.Fatalf("got %+v", rec.Header)
			}
			got, more = append(got, rec.Payload...), rec.Flags&ring.More != 0
		}
		if !bytes.Equal(got, body) {
			t.Fatalf("packet %d is damaged", i)
		}
	}
	host.send(ring.PacketChannel, ring.Header{Kind: ring.Oneway, Flags: ring.More, Method: ring.PacketIn, ID: 7}, []byte("two "))
	host.send(ring.PacketChannel, ring.Header{Kind: ring.Oneway, Method: ring.PacketIn, ID: 7}, []byte("parts"))
	if got := <-p.received; got.method != ring.PacketIn || got.connection != 7 || string(got.body) != "two parts" {
		t.Errorf("got %+v", got)
	}
}

func TestStalledPackets(t *testing.T) {
	h, host, _, send := packetPair(t)
	if d := h.Health().Stalled; d != 0 {
		t.Errorf("stalled for %v with nothing to do", d)
	}
	for range 2 {
		send(ring.PacketOut, 1, []byte{1})
		h.Health()
		time.Sleep(30 * time.Millisecond) // clocks and sleeps of Windows do not agree exactly
		if d := h.Health().Stalled; d < 20*time.Millisecond {
			t.Errorf("stalled for only %v", d)
		}
		host.receive(ring.PacketChannel)
		if d := h.Health().Stalled; d != 0 {
			t.Errorf("stalled for %v although everything was taken", d)
		}
	}
}

// TestStuckPacketThread: one thread hangs in a plugin while the others go on and the ring is empty.
func TestStuckPacketThread(t *testing.T) {
	h, _, _, _ := packetPair(t)
	region := h.current.Load().region
	region.SetThread(0, 7, 7)
	region.SetThread(2, 5, 3)
	h.Health()
	time.Sleep(30 * time.Millisecond) // clocks and sleeps of Windows do not agree exactly
	region.SetThread(0, 9, 8)
	if d := h.Health().Stalled; d < 20*time.Millisecond {
		t.Errorf("stalled for only %v", d)
	}
	region.SetThread(2, 5, 4)
	if d := h.Health().Stalled; d >= 20*time.Millisecond {
		t.Errorf("stalled for %v although the thread goes on", d)
	}
}

// TestPacketChannelEnds: records that break the rules, and a host that never reads. Nobody waits for it.
func TestPacketChannelEnds(t *testing.T) {
	for name, c := range map[string]struct {
		spoil func(host *puppet, send func(uint16, uint32, []byte) bool)
		why   string
	}{
		"call instead of packet": {func(host *puppet, _ func(uint16, uint32, []byte) bool) {
			host.send(ring.PacketChannel, ring.Header{Kind: ring.Call, ID: 1}, nil)
		}, "among packets"},
		"strange record": {func(host *puppet, _ func(uint16, uint32, []byte) bool) {
			host.send(ring.PacketChannel, ring.Header{Kind: ring.Oneway, Method: 99}, nil)
		}, "strange record"},
		"mixed fragments": {func(host *puppet, _ func(uint16, uint32, []byte) bool) {
			host.send(ring.PacketChannel, ring.Header{Kind: ring.Oneway, Flags: ring.More, ID: 1}, nil)
			host.send(ring.PacketChannel, ring.Header{Kind: ring.Oneway, ID: 2}, nil)
		}, "mixed"},
		"host that never reads": {func(_ *puppet, send func(uint16, uint32, []byte) bool) {
			for packet := make([]byte, 1<<20); send(ring.PacketOut, 1, packet); {
			}
		}, "are waiting"},
	} {
		t.Run(name, func(t *testing.T) {
			h, host, p, send := packetPair(t)
			c.spoil(host, send)
			lost(t, h, c.why)
			if send(ring.PacketOut, 1, []byte{1}) {
				t.Error("the channel still takes packets when everybody knows that the host is gone")
			}
			select {
			case <-p.detached:
			case <-time.After(10 * time.Second):
				t.Error("nobody hears that the host is gone")
			}
		})
	}
}
