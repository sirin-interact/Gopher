package pluginhost

import (
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
)

// Packets owns the connections whose packets plugins may look at. The methods and their order are those of the ring package.
type Packets interface {
	// AttachPackets comes as soon as plugins ask for packets. send never blocks and returns false once the host is gone.
	AttachPackets(region *ring.Region, send ...func(method uint16, connection uint32, body []byte) bool)
	// Receive is serial within one lane and concurrent across lanes. An error ends the host.
	Receive(method uint16, connection uint32, body []byte) error
	// Detach may run at the same time as the last Receive.
	Detach()
}

// crew watches the threads of the host that run what plugins do with packets.
type crew struct {
	mu    sync.Mutex
	still [ring.Threads]standstill
}

// stalled returns how long the slowest thread has been busy with the same packet although more wait for it.
func (c *crew) stalled(region *ring.Region, now time.Duration) (longest time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i := range c.still {
		done, waits := region.Thread(i)
		longest = max(longest, c.still[i].look(uint64(done), waits, now))
	}
	return longest
}

type packetLanes []*channel

func (p packetLanes) abort(err error) {
	for _, c := range p {
		c.abort(err)
	}
}

func (p packetLanes) close() {
	for _, c := range p {
		c.door.Close()
	}
}

func (p packetLanes) stalled(now time.Duration) (longest time.Duration) {
	for _, c := range p {
		longest = max(longest, c.stalled(now))
	}
	return longest
}

// The host announces the lane count before connecting the doors. They can
// arrive in any order. Do not expose a partial set to arriving players.
func (s *session) welcome(packets Packets) {
	var doors []net.Conn
	defer func() {
		for _, door := range doors {
			if door != nil {
				door.Close()
			}
		}
	}()
	for ready := 0; ; {
		select {
		case <-s.ended:
			return
		case g := <-s.lobby.ready:
			i := int(g.channel) - ring.PacketChannel
			n := s.region.PacketLanes()
			if packets == nil || s.packets.Load() != nil || n < 1 || n > ring.Threads || i < 0 || i >= n {
				g.conn.Close()
				continue
			}
			if doors == nil {
				doors = make([]net.Conn, n)
			}
			if len(doors) != n || doors[i] != nil {
				g.conn.Close()
				continue
			}
			doors[i] = g.conn
			if ready++; ready == n {
				if err := s.mem.Reserve(ring.OffPackets, n*ring.LaneSize); err != nil {
					s.lose(fmt.Errorf("%w: %w", ErrLost, err))
					return
				}
				s.openPackets(doors, packets)
				doors = nil
			}
		}
	}
}

func (s *session) openPackets(doors []net.Conn, packets Packets) {
	lanes := make(packetLanes, len(doors))
	send := make([]func(uint16, uint32, []byte) bool, len(lanes))
	var queued atomic.Int64
	for i, door := range doors {
		c := &channel{queued: &queued}
		c.open(s, ring.PacketChannel+i, door)
		lanes[i] = c
		send[i] = func(method uint16, connection uint32, body []byte) bool {
			return c.send(ring.Header{Kind: ring.Oneway, Method: method, ID: connection}, body)
		}
	}
	s.packets.Store(&lanes)
	s.tasks.Go(func() {
		packets.AttachPackets(s.region, send...)
		<-s.ended
		lanes.abort(s.err())
		lanes.close()
		packets.Detach()
	})
	for i, c := range lanes {
		s.tasks.Go(func() { s.pass(c, i, len(lanes), packets) })
	}
}

func (s *session) pass(c *channel, lane, lanes int, packets Packets) {
	c.pump(func(rec ring.Record, release func()) error {
		var err error
		if rec.Kind != ring.Oneway {
			err = violation("record kind %d among packets", rec.Kind)
		} else if ring.PacketLane(rec.ID, lanes) != lane {
			err = violation("wrong packet lane %d for connection %d", lane, rec.ID)
		} else if refused := packets.Receive(rec.Method, rec.ID, rec.Payload); refused != nil {
			err = violation("%w", refused)
		}
		if release != nil {
			release()
		}
		if err != nil {
			return s.lose(err)
		}
		return nil
	})
}
