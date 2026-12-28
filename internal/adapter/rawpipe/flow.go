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

// wait returns when there is room for n bytes, which it adds, or false when nobody wants to hear from the client any more.
func (f *flow) wait(c *Conn, n int) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.waiting++
	for !c.deaf && (c.flying > inboxSlow || f.total > 0 && f.total+n > mostWithPlugins) {
		f.changed.Wait()
	}
	f.waiting--
	if c.deaf {
		return false
	}
	c.flying += n
	f.total += n
	return true
}

func (f *flow) deafen(c *Conn) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c.deaf = true
	f.changed.Broadcast()
}

// behind is how much c has to wait for, also when others caused it.
func (f *flow) behind(c *Conn) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return c.flying + max(0, f.total-mostWithPlugins)
}
