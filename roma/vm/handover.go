package vm

import (
	"iter"
	"sync"
	"sync/atomic"
)

// Handover lets one thread of Java run on behalf of a goroutine of the program around the VM: only one of both runs at a time, and each gives
// the turn to the other by a switch between coroutines, which takes some ten nanoseconds and no help of the scheduler.
type Handover struct {
	name string
	vm   *VM
	t    *Thread

	ready   chan struct{} // closed when the thread of Java has started
	mu      sync.Mutex    // held while the thread runs
	next    func() (struct{}, bool)
	stop    func()
	yield   func(struct{}) bool
	begun   bool
	over    bool
	running atomic.Bool
	work    atomic.Pointer[Work]
}

// Work is what others want of the goroutine that stands still meanwhile. The thread of Java does it when it waits for something, as it may wait
// for just those others, and at its safepoints after Poke.
type Work struct {
	Pending func() bool
	Signal  <-chan struct{} // has an element when there is new work
	Serve   func()
}

// NewHandover is for the thread with this name.
func NewHandover(name string) *Handover { return &Handover{name: name, ready: make(chan struct{})} }

func (h *Handover) SetWork(w *Work) { h.work.Store(w) }

// Adopt takes a thread that is about to start, if it is the one. It then runs when Resume is called for the first time.
func (t *Thread) Adopt(run func()) bool {
	h := t.VM.Options.Handover
	if h == nil || h.t != nil || t.Name() != h.name {
		return false
	}
	h.t, t.hand = t, h
	h.next, h.stop = iter.Pull(func(yield func(struct{}) bool) {
		h.yield = yield
		run()
	})
	close(h.ready)
	go func() { // when the VM ends while it is not the turn of the thread, somebody has to give it one
		<-t.VM.Killing()
		h.mu.Lock()
		defer h.mu.Unlock()
		if !h.begun {
			t.abandon()
		}
		h.over = true
		h.stop()
	}()
	return true
}

// Resume gives the turn to the thread and returns when it comes back. It reports false when the thread has ended, and so will never run again.
// Only one goroutine may call it at a time.
func (h *Handover) Resume() bool {
	select {
	case <-h.ready:
	case <-h.vm.Killing():
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.over {
		return false
	}
	h.running.Store(true)
	defer h.running.Store(false)
	if w := h.work.Load(); w != nil && w.Pending() { // since the caller has looked, and nobody has poked the thread
		return true
	}
	h.begun = true
	if _, ok := h.next(); !ok {
		h.over = true
		return false
	}
	return true
}

// Give gives the turn back to whoever has called Resume. The thread itself calls it.
func (t *Thread) Give() {
	t.leaveWorld()
	t.hand.yield(struct{}{})
	t.back()
}

// Poke tells the thread that there is work, if it runs.
func (h *Handover) Poke() {
	if h.running.Load() {
		h.t.nudge()
	}
}

// serve does the work of others at a safepoint.
func (t *Thread) serve() {
	w := t.hand.work.Load()
	if w == nil || !w.Pending() {
		return
	}
	t.leaveWorld()
	w.Serve()
	t.back()
}

// outside runs f, which waits, while the thread is out of the world. Others may need the goroutine of this thread meanwhile.
func (t *Thread) outside(f func()) {
	var w *Work
	if t.hand != nil {
		w = t.hand.work.Load()
	}
	if w == nil {
		f()
		return
	}
	done := make(chan any, 1)
	go func() {
		defer func() { done <- recover() }()
		f()
	}()
	for {
		select {
		case p := <-done:
			if p != nil {
				panic(p)
			}
			return
		case <-w.Signal:
			w.Serve()
		}
	}
}
