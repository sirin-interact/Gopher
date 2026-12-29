package log

import (
	"bytes"
	"sync"
	"sync/atomic"
	"time"
)

const (
	patience = 10 * time.Second // that a message is held back at most
	mostHeld = 4 << 20          // bytes
)

// Line is a message that somebody else hears of before it is written.
type Line struct {
	Number             uint64 // for Answer
	Level              Level
	Thread, Name, Text string
}

// gate holds messages back until somebody has decided about them.
type gate struct {
	write func(*entry)
	wait  time.Duration
	on    atomic.Bool

	mu      sync.Mutex
	ask     func(Line) bool // nil while nobody wants to hear
	deaf    bool            // no answer came in time, so nobody waits until all of them are there
	next    uint64
	held    []*entry    // the numbers before next
	since   []time.Time // when they were asked about
	size    int
	limit   *time.Timer
	waiting []chan struct{}
}

// hold reports whether somebody decides about the message.
func (g *gate) hold(e *entry, message string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.ask == nil || g.deaf || g.size >= mostHeld {
		g.release()
		return false
	}
	if !g.ask(Line{g.next, e.level, e.thread, e.name, message}) {
		g.release()
		return false
	}
	kept := *e
	kept.text, kept.shown = bytes.Clone(e.text), bytes.Clone(e.shown)
	g.held, g.since = append(g.held, &kept), append(g.since, time.Now())
	g.next++
	if g.size += len(kept.text); len(g.held) == 1 {
		g.watch()
	}
	return true
}

func (g *gate) watch() {
	if g.limit != nil {
		g.limit.Stop()
	}
	number := g.next - uint64(len(g.held))
	g.limit = time.AfterFunc(g.wait-time.Since(g.since[0]), func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		if len(g.held) > 0 && g.next-uint64(len(g.held)) == number {
			g.deaf = true
			g.release()
		}
	})
}

func (g *gate) answer(number uint64, keep bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if number+1 == g.next {
		g.deaf = false
	}
	first := g.next - uint64(len(g.held))
	if number < first || number >= g.next {
		return
	}
	for ; first <= number; first++ {
		e := g.held[0]
		g.held[0], g.held, g.since = nil, g.held[1:], g.since[1:]
		if g.size -= len(e.text); keep || first < number {
			g.write(e)
		}
	}
	if len(g.held) > 0 {
		g.watch()
	} else {
		g.settle()
	}
}

// release writes what is held back. The caller holds the lock.
func (g *gate) release() {
	for _, e := range g.held {
		g.write(e)
	}
	g.settle()
}

func (g *gate) settle() {
	g.held, g.since, g.size = nil, nil, 0
	if g.limit != nil {
		g.limit.Stop()
	}
	for _, w := range g.waiting {
		close(w)
	}
	g.waiting = nil
}

// Ask lets ask hear of every message from now on. It must not wait or log, and may refuse a message with false. The message is written when Answer allows
// it, or when no answer comes for a long time. Nil ends that and writes what is still held back.
func (o *Output) Ask(ask func(Line) bool) {
	o.gate.mu.Lock()
	defer o.gate.mu.Unlock()
	o.gate.release()
	o.gate.ask, o.gate.deaf = ask, false
	o.gate.on.Store(ask != nil)
}

// Answer decides about a message.
func (o *Output) Answer(number uint64, keep bool) { o.gate.answer(number, keep) }

// decided waits for the answers that are missing.
func (g *gate) decided(limit <-chan time.Time) {
	g.mu.Lock()
	if len(g.held) == 0 {
		g.mu.Unlock()
		return
	}
	done := make(chan struct{})
	g.waiting = append(g.waiting, done)
	g.mu.Unlock()
	select {
	case <-done:
	case <-limit:
		g.mu.Lock()
		defer g.mu.Unlock()
		g.release()
	}
}
