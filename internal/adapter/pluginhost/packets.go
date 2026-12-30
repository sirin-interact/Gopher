package pluginhost

import (
	"net"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
)

// Packets owns the connections whose packets plugins may look at. The methods and their order are those of the ring package.
type Packets interface {
	// Attach comes as soon as plugins ask for packets. send never blocks and returns false once the host is gone.
	Attach(send func(method uint16, connection uint32, body []byte) bool)
	// Receive gets everything the host sends. An error ends the host.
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

// welcome waits until the host wants packets, which it does only for some plugins.
func (s *session) welcome(packets Packets) {
	for {
		select {
		case <-s.ended:
			return
		case g := <-s.lobby.ready:
			if g.channel != ring.PacketChannel || packets == nil || s.packets.Load() != nil {
				g.conn.Close()
				continue
			}
			s.openPackets(g.conn, packets)
		}
	}
}

func (s *session) openPackets(door net.Conn, packets Packets) {
	c := &channel{}
	c.open(s, ring.PacketChannel, door)
	s.packets.Store(c)
	s.tasks.Go(func() { s.pass(c, packets) })
}

func (s *session) pass(c *channel, packets Packets) {
	packets.Attach(func(method uint16, connection uint32, body []byte) bool {
		return c.send(ring.Header{Kind: ring.Oneway, Method: method, ID: connection}, body)
	})
	s.tasks.Go(func() {
		<-s.ended
		c.abort(s.err())
		packets.Detach()
	})
	c.pump(func(rec ring.Record, release func()) error {
		var err error
		if rec.Kind != ring.Oneway {
			err = violation("record kind %d among packets", rec.Kind)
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
