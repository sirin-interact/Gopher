package pluginhost

import (
	"bytes"
	"errors"
	"net"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
)

type lanePipe struct {
	*pipe
	lanes           chan []func(uint16, uint32, []byte) bool
	entered, resume chan struct{}
}

func (p *lanePipe) AttachPackets(_ *ring.Region, send ...func(uint16, uint32, []byte) bool) {
	p.lanes <- send
}

func (p *lanePipe) Receive(method uint16, id uint32, body []byte) error {
	if id == 0 {
		close(p.entered)
		<-p.resume
	}
	return p.pipe.Receive(method, id, body)
}

func packetCrew(t *testing.T, n int) (*Host, *puppet, *lanePipe, []func(uint16, uint32, []byte) bool) {
	t.Helper()
	h, host, _ := pair(t, nil)
	p := &lanePipe{pipe: &pipe{received: make(chan packetRecord, 32), detached: make(chan struct{})},
		lanes: make(chan []func(uint16, uint32, []byte) bool, 1), entered: make(chan struct{}), resume: make(chan struct{})}
	s := h.current.Load()
	doors := make([]net.Conn, n)
	copy(doors, s.doors[ring.PacketChannel:])
	s.openPackets(doors, p)
	return h, host, p, <-p.lanes
}

// Leave one upstream callback blocked and one downstream ring full.
// The other workers must keep exchanging fragmented records in both directions.
func TestPacketLanesAreIndependent(t *testing.T) {
	_, host, p, send := packetCrew(t, ring.Threads)
	defer close(p.resume)
	host.send(ring.PacketChannel, ring.Header{Kind: ring.Oneway, Method: ring.PacketIn}, []byte{0})
	select {
	case <-p.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("worker did not start")
	}
	if !send[0](ring.PacketOut, 0, make([]byte, 2<<20)) {
		t.Fatal("no backlog")
	}
	if !send[0](ring.PacketMark, 0, nil) || host.down[ring.PacketChannel].Issued() != 2 {
		t.Fatal("the worker barrier missed the queued mark or counted fragments")
	}
	for i := 1; i < ring.Threads; i++ {
		id := uint32(0xfffffff8 + i)
		if ring.PacketLane(id, len(send)) != i {
			t.Fatal("unsigned route")
		}
		payload := bytes.Repeat([]byte{byte(i)}, ring.Fragment+1)
		if !send[i](ring.PacketFrame, id, payload) {
			t.Fatal("lane unavailable")
		}
		if host.down[ring.PacketChannel+i].Issued() != 1 {
			t.Fatal("counted fragments as packets")
		}
		clear(payload)
		for part := range 2 {
			r := host.receive(ring.PacketChannel + i)
			if r.ID != id || r.Method != ring.PacketFrame || (r.Flags&ring.More != 0) != (part == 0) || !bytes.Equal(r.Payload, bytes.Repeat([]byte{byte(i)}, []int{ring.Fragment, 1}[part])) {
				t.Fatalf("bad fragment on lane %d", i)
			}
		}
		host.send(ring.PacketChannel+i, ring.Header{Kind: ring.Oneway, Flags: ring.More, Method: ring.PacketOut, ID: id}, []byte{byte(i)})
	}
	for i := ring.Threads - 1; i > 0; i-- {
		id := uint32(0xfffffff8 + i)
		host.send(ring.PacketChannel+i, ring.Header{Kind: ring.Oneway, Method: ring.PacketOut, ID: id}, []byte{42})
		select {
		case r := <-p.received:
			if r.connection != id || !bytes.Equal(r.body, []byte{byte(i), 42}) {
				t.Fatalf("wrong reply on %d: %+v", i, r)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("lane %d stalled", i)
		}
	}
}

func TestPacketLanesShareOneBacklogLimit(t *testing.T) {
	var queued atomic.Int64
	queued.Store(maxBacklog - 2*(ring.HeaderSize+3))
	a := &channel{queued: &queued, backlog: make([]ring.Record, 1)}
	b := &channel{queued: &queued, backlog: make([]ring.Record, 1)}
	put := func(c *channel) error { return c.put(ring.Header{}, []byte{1, 2, 3}) }
	if put(a) != nil || put(b) != nil || put(b) == nil || queued.Load() != maxBacklog {
		t.Fatal("packet lanes did not enforce the shared backlog limit")
	}
	a.abort(errors.New("test"))
	if put(b) != nil || queued.Load() != maxBacklog {
		t.Fatal("closing a lane did not return credit")
	}
}

func TestWrongLaneStopsAllSenders(t *testing.T) {
	h, host, p, send := packetCrew(t, 3)
	host.send(ring.PacketChannel+1, ring.Header{Kind: ring.Oneway, Method: ring.PacketMark, ID: 2}, nil)
	lost(t, h, "wrong packet lane")
	select {
	case <-p.detached:
	case <-time.After(10 * time.Second):
		t.Fatal("not detached")
	}
	for i, lane := range send {
		if lane(ring.PacketOut, uint32(i), nil) {
			t.Fatal("live sender after terminal error", i)
		}
	}
}

// echoing checks what comes back for its connections and answers some of it from the goroutine that reads.
type echoing struct {
	send  []func(uint16, uint32, []byte) bool
	ready chan struct{}
	seen  [3 * ring.Threads]atomic.Int64
	fail  func(format string, args ...any)
}

func (e *echoing) AttachPackets(_ *ring.Region, send ...func(uint16, uint32, []byte) bool) {
	e.send = send
	close(e.ready)
}
func (e *echoing) Detach() {}

func (e *echoing) Receive(method uint16, id uint32, body []byte) error {
	if method == ring.PacketMark {
		return nil
	}
	n := e.seen[id].Load()
	if !bytes.Equal(body, numbered(id, n)) {
		e.fail("packet %d of connection %d is damaged or in the wrong place", n, id)
	}
	if n%16 == 0 {
		e.send[ring.PacketLane(id, len(e.send))](ring.PacketMark, id, []byte{1})
	}
	e.seen[id].Add(1)
	return nil
}

// numbered is a packet whose size and bytes follow from its number. A few are larger than a fragment.
func numbered(id uint32, n int64) []byte {
	size := 8 + int(n*7919+int64(id)*31)%3000
	if n%8 == 3 {
		size += 5 * ring.Fragment / 2
	}
	body := bytes.Repeat([]byte{byte(n), byte(id), byte(n >> 8)}, size/3+1)[:size]
	return body
}

// TestPacketLanesFullBothWays: the worker of the host reads nothing while its own ring is full. The core must go on reading then.
func TestPacketLanesFullBothWays(t *testing.T) {
	const packets = 1200
	h, host, _ := pair(t, nil)
	s := h.current.Load()
	e := &echoing{ready: make(chan struct{}), fail: t.Errorf}
	s.openPackets(s.doors[ring.PacketChannel:], e)
	<-e.ready
	lanes := *s.packets.Load()
	var hosts, senders sync.WaitGroup
	for lane := ring.PacketChannel; lane < ring.Channels; lane++ {
		hosts.Go(func() {
			in, out := host.down[lane], host.up[lane]
			wait := func() bool { runtime.Gosched(); return h.Err() == nil }
			for left := 3 * packets; left > 0; {
				rec, ok, err := in.Next()
				if err != nil {
					t.Error(err)
					return
				}
				if !ok {
					if !wait() {
						return
					}
					continue
				}
				for {
					to, ok, err := out.Reserve(rec.Header, len(rec.Payload))
					if err != nil {
						t.Error(err)
						return
					}
					if ok {
						copy(to, rec.Payload)
						break
					}
					if !wait() {
						return
					}
				}
				if rec.Method == ring.PacketOut && rec.Flags&ring.More == 0 {
					left--
				}
				if in.Release() {
					host.doors[lane].Write(bell)
				}
				if out.Publish() {
					host.doors[lane].Write(bell)
				}
			}
		})
	}
	var overflowed atomic.Bool
	for id := range uint32(len(e.seen)) {
		senders.Go(func() {
			lane := ring.PacketLane(id, len(lanes))
			for n := range int64(packets) {
				for n-e.seen[id].Load() > 200 && h.Err() == nil {
					runtime.Gosched()
				}
				if !e.send[lane](ring.PacketOut, id, numbered(id, n)) {
					t.Errorf("lane %d is closed: %v", lane, h.Err())
					return
				}
				if lanes[lane].queued.Load() > 0 {
					overflowed.Store(true)
				}
			}
		})
	}
	senders.Wait()
	hosts.Wait()
	for id := range e.seen {
		for end := time.Now().Add(10 * time.Second); e.seen[id].Load() < packets; time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("connection %d got %d packets back: %v", id, e.seen[id].Load(), h.Err())
			}
		}
	}
	if !overflowed.Load() {
		t.Error("the rings were never full")
	}
	if n := lanes[0].queued.Load(); n != 0 {
		t.Errorf("%d bytes of the overflow space are still taken", n)
	}
}

// Compare the same eight connections sharing a single sender and split
// over more lanes. Drain the real rings without a JVM or doorbell sleeps.
// Bound the number in flight to keep the backlog out of the measurement.
func BenchmarkPacketLanes(b *testing.B) {
	const window, size = 64, 512
	for _, lanes := range []int{1, 2, 4, 8} {
		b.Run(strconv.Itoa(lanes), func(b *testing.B) {
			region, err := ring.Format(make([]byte, ring.Size), 1, 1, 0)
			if err != nil {
				b.Fatal(err)
			}
			var queued atomic.Int64
			var finished [ring.Threads]struct {
				count atomic.Int64
				_     [56]byte
			}
			var all sync.WaitGroup
			var send [ring.Threads]channel
			b.SetBytes(size)
			b.ReportAllocs()
			b.ResetTimer()
			for lane := range lanes {
				producer, reader := region.Down(ring.PacketChannel + lane)
				send[lane].out, send[lane].queued = producer, &queued
				all.Go(func() {
					for i := lane; i < b.N; {
						rec, ok, err := reader.Next()
						if err != nil {
							panic(err)
						}
						if !ok {
							runtime.Gosched()
							continue
						}
						if ring.PacketLane(rec.ID, lanes) != lane || len(rec.Payload) != size {
							panic("misrouted packet")
						}
						reader.Release()
						finished[rec.ID].count.Add(1)
						i += lanes
					}
				})
			}
			for conn := range ring.Threads {
				all.Go(func() {
					header := ring.Header{Kind: ring.Oneway, ID: uint32(conn), Method: ring.PacketOut}
					lane := &send[ring.PacketLane(header.ID, lanes)]
					var payload [size]byte
					var sent int64
					for i := conn; i < b.N; i += ring.Threads {
						for sent-finished[conn].count.Load() >= window {
							runtime.Gosched()
						}
						if !lane.send(header, payload[:]) {
							panic("lane closed")
						}
						sent++
					}
				})
			}
			all.Wait()
			if queued.Load() != 0 {
				b.Fatal("undrained backlog")
			}
		})
	}
}
