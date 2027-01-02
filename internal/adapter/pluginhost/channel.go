package pluginhost

import (
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
)

const (
	maxBacklog = 64 << 20
	// backlogEvery is the number of records after which the pump looks at the backlog even if the host never stops sending.
	backlogEvery = 256
)

// channel is a pair of rings that does not belong to the tick goroutine.
// The pump goroutine is its only reader. Anybody may write; nobody ever blocks on it.
type channel struct {
	s       *session
	door    net.Conn
	in      *ring.Consumer
	release func()
	parts   message

	mu      sync.Mutex // guards the fields below
	out     *ring.Producer
	backlog []ring.Record // fragments that did not fit
	bytes   int
	issued  uint64        // complete messages, never fragments
	queued  *atomic.Int64 // aggregate overflow across packet lanes, nil for other channels
	dead    error
	still   standstill
}

func (c *channel) open(s *session, number int, door net.Conn) {
	c.s, c.door = s, door
	c.out, _ = s.region.Down(number)
	_, c.in = s.region.Up(number)
	c.release = c.free
}

func (c *channel) free() {
	if c.in.Release() {
		c.s.knock(c.door)
	}
}

// pump passes on whole messages. handle has to call release, unless it is nil, when it does not need the payload any more.
func (c *channel) pump(handle func(rec ring.Record, release func()) error) {
	var buf [64]byte
	for n := 1; ; n++ {
		rec, ok, err := c.in.Next()
		if err != nil {
			c.s.lose(violation("%w", err))
			return
		}
		if ok {
			if n%backlogEvery == 0 {
				c.retryBacklog()
			}
			if err := c.receive(rec, handle); err != nil {
				return
			}
			continue
		}
		c.retryBacklog()
		c.in.Arm()
		if !c.in.Readable() {
			if _, err := c.door.Read(buf[:]); err != nil {
				c.s.lose(hungUp(err))
				return
			}
		}
		c.in.Disarm()
	}
}

func (c *channel) receive(rec ring.Record, handle func(ring.Record, func()) error) error {
	if c.parts.whole(rec) {
		return handle(rec, c.release)
	}
	done, err := c.parts.add(rec)
	if err != nil {
		c.free()
		return c.s.lose(violation("%w", err))
	}
	if !done {
		c.free()
		return nil
	}
	if c.queued == nil {
		c.free()
		return handle(ring.Record{Header: c.parts.head, Payload: c.parts.body}, nil)
	}
	// Keep the final fragment visible until the reply has actually been
	// handled, just like an unfragmented record (see Region.PacketBusy).
	return handle(ring.Record{Header: c.parts.head, Payload: c.parts.body}, c.release)
}

// send never blocks. What does not fit into the ring waits in the backlog. It returns false when the host is gone.
func (c *channel) send(h ring.Header, body []byte) bool {
	c.mu.Lock()
	if c.dead != nil {
		c.mu.Unlock()
		return false
	}
	var err error
	for err == nil {
		part := body[:min(len(body), ring.Fragment)]
		body = body[len(part):]
		h.Flags = 0
		if len(body) > 0 {
			h.Flags = ring.More
		}
		err = c.put(h, part)
		if len(body) == 0 {
			break
		}
	}
	if err == nil && c.queued != nil {
		c.issued++
		c.out.Issue(c.issued)
	}
	c.push(err)
	return true
}

// put adds one record to the ring or, to keep the order, to the backlog. Called with mu held.
func (c *channel) put(h ring.Header, part []byte) error {
	if len(c.backlog) == 0 {
		dst, ok, err := c.out.Reserve(h, len(part))
		if err != nil {
			return err
		}
		if ok {
			copy(dst, part)
			return nil
		}
	}
	n := len(part) + ring.HeaderSize
	c.bytes += n
	total := int64(c.bytes)
	if c.queued != nil {
		total = c.queued.Add(int64(n))
	}
	if total > maxBacklog {
		c.unqueue(n)
		return fmt.Errorf("more than %d bytes are waiting", maxBacklog)
	}
	c.backlog = append(c.backlog, ring.Record{Header: h, Payload: append([]byte{}, part...)})
	return nil
}

// Uncontended writes to a ring never touch this shared counter.
func (c *channel) unqueue(n int) {
	c.bytes -= n
	if c.queued != nil && n != 0 {
		c.queued.Add(-int64(n))
	}
}

// push publishes the ring and refills it from the backlog. Called with mu held, which it releases.
func (c *channel) push(err error) {
	ringBell := false
	for err == nil {
		for len(c.backlog) > 0 {
			f := c.backlog[0]
			dst, ok, reserveErr := c.out.Reserve(f.Header, len(f.Payload))
			if err = reserveErr; !ok {
				break
			}
			copy(dst, f.Payload)
			c.unqueue(len(f.Payload) + ring.HeaderSize)
			c.backlog[0] = ring.Record{}
			if c.backlog = c.backlog[1:]; len(c.backlog) == 0 {
				c.backlog = nil
			}
		}
		ringBell = c.out.Publish() || ringBell
		if len(c.backlog) == 0 {
			break
		}
		// The pump goroutine wakes up and comes back here as soon as the host has made room.
		c.out.Arm()
		if !c.out.Room(len(c.backlog[0].Payload)) {
			break
		}
	}
	c.mu.Unlock()
	if err != nil {
		c.s.lose(violation("%w", err))
	} else if ringBell {
		c.s.knock(c.door)
	}
}

func (c *channel) retryBacklog() {
	c.mu.Lock()
	if len(c.backlog) == 0 || c.dead != nil {
		c.mu.Unlock()
		return
	}
	c.push(nil)
}

// stalled returns how long the host has taken nothing although something waits for it, as far as calls of this method saw it.
func (c *channel) stalled(now time.Duration) time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dead != nil {
		return 0
	}
	taken, waits := c.out.Taken()
	return c.still.look(taken, waits, now)
}

// standstill notices when a part of the host does not get on.
type standstill struct {
	taken uint64        // when somebody looked last
	since time.Duration // when that changed
}

func (s *standstill) look(taken uint64, waits bool, now time.Duration) time.Duration {
	if !waits || taken != s.taken || s.since == 0 {
		s.taken, s.since = taken, now
	}
	return now - s.since
}

// abort makes sure that the ring is not touched any more.
func (c *channel) abort(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dead == nil {
		c.unqueue(c.bytes)
		c.dead, c.backlog = err, nil
	}
}
