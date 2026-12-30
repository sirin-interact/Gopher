package rawpipe

import "sync"

const (
	mostWithPlugins = 16 << 20 // of all connections; the host is lost when too much piles up
	markEvery       = 32 << 10
	packetCost      = 256 // small packets are work as well
)

// flow counts the bytes that the plugins have not dealt with yet. Clients wait while it is too much.
type flow struct {
	mu      sync.Mutex
	changed sync.Cond
	total   int
	waiting int
}

func (f *flow) add(c *Conn, n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c.flying += n
	f.total += n
	if n < 0 && f.waiting > 0 {
		f.changed.Broadcast()
	}
}

// wait runs with c.mu held. Drop it only if we actually have to sleep:
// acknowledgements need that lock to give credit back. The caller checks
// the route again after waking, since plugins may have left in the meantime.
func (f *flow) wait(c *Conn, n int) bool {
	f.mu.Lock()
	if !c.deaf && f.blocked(c, n) {
		c.mu.Unlock()
		defer c.mu.Lock() // after dropping f.mu
		f.waiting++
		for !c.deaf && f.blocked(c, n) {
			f.changed.Wait()
		}
		f.waiting--
	}
	ok := !c.deaf
	if ok && n != 0 {
		c.flying += n
		f.total += n
	}
	f.mu.Unlock()
	return ok
}

// A connection without outstanding work may still pass small packets
// while a different worker is behind.
func (f *flow) blocked(c *Conn, n int) bool {
	return c.flying > inboxSlow || (c.flying > 0 || n > 0) && f.total > 0 && f.total+n > mostWithPlugins
}

func (f *flow) deafen(c *Conn) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c.deaf = true
	f.changed.Broadcast()
}

// behind is how much c has to wait for. What others have there counts only when c has something there as well.
func (f *flow) behind(c *Conn) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c.flying == 0 {
		return 0
	}
	return c.flying + max(0, f.total-mostWithPlugins)
}
