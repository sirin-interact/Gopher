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
// Whoever has nothing with the plugins may go on with small packets, because others may only wait for a thread of their own.
func (f *flow) wait(c *Conn, n int) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.waiting++
	for !c.deaf && (c.flying > inboxSlow || (c.flying > 0 || n > 0) && f.total > 0 && f.total+n > mostWithPlugins) {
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

// behind is how much c has to wait for. What others have there counts only when c has something there as well.
func (f *flow) behind(c *Conn) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c.flying == 0 {
		return 0
	}
	return c.flying + max(0, f.total-mostWithPlugins)
}
