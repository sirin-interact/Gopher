package tick

import (
	"sync"
	"sync/atomic"
)

const keepQueued = 4096

// mailbox is a FIFO of functions with many producers and one consumer.
type mailbox struct {
	queued atomic.Int32

	mu sync.Mutex
	in []func()

	out  []func()
	next int
}

// push reports false when limit functions are already waiting.
func (m *mailbox) push(f func(), limit int) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if int(m.queued.Load()) >= limit {
		return false
	}
	m.in = append(m.in, f)
	m.queued.Add(1)
	return true
}

func (m *mailbox) len() int { return int(m.queued.Load()) }

func (m *mailbox) pop() func() {
	if m.queued.Load() == 0 {
		return nil
	}
	if m.next == len(m.out) {
		spare := m.out[:0]
		if cap(spare) > keepQueued {
			spare = nil
		}
		m.mu.Lock()
		m.out, m.in = m.in, spare
		m.mu.Unlock()
		m.next = 0
	}
	f := m.out[m.next]
	m.out[m.next] = nil
	m.next++
	m.queued.Add(-1)
	return f
}
