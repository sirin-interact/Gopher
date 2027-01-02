package vm

import (
	"sync"
	"sync/atomic"
	"time"
)

// The lock word of an object, see ARCHITECTURE.md.
const (
	wordFat     = 1 << 31
	wordCount   = 1<<12 - 1
	wordThread  = 12
	spinsToLock = 30
)

// monitor is what a lock word becomes when threads compete for it or wait for a notification.
type monitor struct {
	mu      sync.Mutex // is the lock itself. The thread that owns the monitor need not be the one that has locked it
	owner   atomic.Pointer[Thread]
	count   int          // of the owner
	waiters []*waiter    // guarded by the lock
	users   atomic.Int32 // threads that wait for the lock or for a notification, so that nobody takes the monitor away
	index   uint32
	object  Ref
}

type waiter struct {
	wake     chan struct{}
	notified bool
}

type monitors struct {
	sync.Mutex
	all  atomic.Pointer[[]*monitor]
	free []*monitor
}

func (vm *VM) lockWord(r Ref) *uint32 { return (*uint32)(vm.at(uint32(r) + 4)) }

func (vm *VM) monitorAt(w uint32) *monitor { return (*vm.monitors.all.Load())[w&^wordFat] }

func (vm *VM) newMonitor(r Ref) *monitor {
	h := &vm.monitors
	h.Lock()
	defer h.Unlock()
	if n := len(h.free); n > 0 {
		m := h.free[n-1]
		h.free = h.free[:n-1]
		m.object = r
		return m
	}
	var l []*monitor
	if p := h.all.Load(); p != nil {
		l = *p
	}
	m := &monitor{index: uint32(len(l)), object: r}
	l = append(l, m)
	h.all.Store(&l)
	return m
}

func (vm *VM) freeMonitor(m *monitor) {
	h := &vm.monitors
	h.Lock()
	m.object = 0
	h.free = append(h.free, m)
	h.Unlock()
}

// inflate returns the monitor of an object that is locked by somebody, or nil when the word has changed meanwhile.
func (vm *VM) inflate(r Ref, w uint32) *monitor {
	m := vm.newMonitor(r)
	m.mu.Lock() // in the name of the owner
	vm.threads.Lock()
	o := vm.threads.all[w>>wordThread]
	vm.threads.Unlock()
	if o == nil { // it has ended with the VM
		m.mu.Unlock()
		vm.freeMonitor(m)
		return nil
	}
	m.owner.Store(o)
	m.count = int(w&wordCount) + 1
	if atomic.CompareAndSwapUint32(vm.lockWord(r), w, wordFat|m.index) {
		return m
	}
	m.owner.Store(nil)
	m.mu.Unlock()
	vm.freeMonitor(m)
	return nil
}

// Lock enters the monitor of r. False when r is null, with an exception pending.
func (t *Thread) Lock(r Ref) bool {
	if r == 0 {
		t.Throw("java/lang/NullPointerException", "")
		return false
	}
	p := t.VM.lockWord(r)
	if atomic.CompareAndSwapUint32(p, 0, t.Number<<wordThread) {
		return true
	}
	t.lockSlow(r, p)
	return true
}

func (t *Thread) lockSlow(r Ref, p *uint32) {
	for i := 0; ; i++ {
		w := atomic.LoadUint32(p)
		switch {
		case w == 0:
			if atomic.CompareAndSwapUint32(p, 0, t.Number<<wordThread) {
				return
			}
		case w&wordFat != 0:
			m := t.VM.monitorAt(w)
			if m.owner.Load() == t {
				m.count++
				return
			}
			t.take(m, r)
			return
		case w>>wordThread == t.Number:
			if w&wordCount == wordCount {
				if m := t.VM.inflate(r, w); m != nil {
					m.count++
					return
				}
			} else if atomic.CompareAndSwapUint32(p, w, w+1) {
				return
			}
		case t.VM.killed.Load():
			panic(killed{})
		case i >= spinsToLock:
			if m := t.VM.inflate(r, w); m != nil {
				t.take(m, r)
				return
			}
		default:
			pause()
		}
	}
}

// take waits for the lock of a monitor.
func (t *Thread) take(m *monitor, r Ref) {
	if !m.mu.TryLock() {
		m.users.Add(1) // no safepoint since the word was read, so it is still the monitor of r
		n := len(t.held)
		t.held = append(t.held, r)
		t.status(statusBlocked)
		t.wants.Store(uint32(r))
		t.lock(&m.mu)
		t.status(StatusRunnable)
		t.held = t.held[:n]
		m.users.Add(-1)
	}
	m.owner.Store(t)
	m.count = 1
}

func (m *monitor) release() {
	m.owner.Store(nil)
	m.mu.Unlock()
}

// TryLock is Lock for somebody who does not want to wait.
func (t *Thread) TryLock(r Ref) bool {
	p := t.VM.lockWord(r)
	for {
		w := atomic.LoadUint32(p)
		switch {
		case w == 0:
			if atomic.CompareAndSwapUint32(p, 0, t.Number<<wordThread) {
				return true
			}
		case w&wordFat != 0:
			m := t.VM.monitorAt(w)
			if m.owner.Load() == t {
				m.count++
				return true
			}
			if !m.mu.TryLock() {
				return false
			}
			m.owner.Store(t)
			m.count = 1
			return true
		case w>>wordThread == t.Number:
			t.lockSlow(r, p)
			return true
		default:
			return false
		}
	}
}

// Unlock leaves the monitor of r. False with IllegalMonitorStateException when the thread does not own it.
func (t *Thread) Unlock(r Ref) bool {
	if r == 0 {
		t.Throw("java/lang/NullPointerException", "")
		return false
	}
	p := t.VM.lockWord(r)
	if atomic.CompareAndSwapUint32(p, t.Number<<wordThread, 0) {
		return true
	}
	for {
		w := atomic.LoadUint32(p)
		if w&wordFat != 0 {
			m := t.VM.monitorAt(w)
			if m.owner.Load() != t {
				break
			}
			if m.count--; m.count == 0 {
				m.release()
			}
			return true
		}
		if w>>wordThread != t.Number {
			break
		}
		next := w - 1
		if w&wordCount == 0 {
			next = 0
		}
		if atomic.CompareAndSwapUint32(p, w, next) {
			return true
		}
	}
	t.Throw("java/lang/IllegalMonitorStateException", "current thread is not owner")
	return false
}

// Holds reports whether the thread has locked r.
func (t *Thread) Holds(r Ref) bool {
	w := atomic.LoadUint32(t.VM.lockWord(r))
	if w&wordFat != 0 {
		return t.VM.monitorAt(w).owner.Load() == t
	}
	return w>>wordThread == t.Number
}

// own returns the monitor of an object that this thread has locked.
func (t *Thread) own(r Ref) *monitor {
	for {
		w := atomic.LoadUint32(t.VM.lockWord(r))
		if w&wordFat != 0 {
			if m := t.VM.monitorAt(w); m.owner.Load() == t {
				return m
			}
			break
		}
		if w>>wordThread != t.Number {
			break
		}
		if m := t.VM.inflate(r, w); m != nil {
			return m
		}
	}
	t.Throw("java/lang/IllegalMonitorStateException", "current thread is not owner")
	return nil
}

// Wait is Object.wait: it gives the monitor away until a notification, an interrupt or the end of the time, 0 for none. False when an
// exception is pending.
func (t *Thread) Wait(r Ref, d time.Duration) bool {
	m := t.own(r)
	if m == nil {
		return false
	}
	select { // one from before
	case <-t.interrupt:
	default:
	}
	if t.takeInterrupt() {
		t.Throw("java/lang/InterruptedException", "")
		return false
	}
	w := &waiter{wake: make(chan struct{}, 1)}
	m.waiters = append(m.waiters, w)
	m.users.Add(1)
	count := m.count
	m.release()
	n := len(t.held)
	t.held = append(t.held, r)
	if d > 0 {
		t.status(statusTimedWait)
		t.wants.Store(uint32(r))
	} else {
		t.status(statusWaiting)
		t.wants.Store(uint32(r))
	}
	t.Block(func() {
		var end <-chan time.Time
		if d > 0 {
			end = t.alarm(d)
		}
		select {
		case <-w.wake:
		case <-t.interrupt:
		case <-end:
		case <-t.VM.ending.signal:
		}
	})
	t.lock(&m.mu)
	t.status(StatusRunnable)
	t.held = t.held[:n]
	m.users.Add(-1)
	m.owner.Store(t)
	m.count = count
	if w.notified {
		return true // an interrupt that came as well stays for later
	}
	for i, o := range m.waiters {
		if o == w {
			m.waiters = append(m.waiters[:i], m.waiters[i+1:]...)
			break
		}
	}
	if t.takeInterrupt() {
		t.Throw("java/lang/InterruptedException", "")
		return false
	}
	return true
}

// Notify wakes the thread that has waited longest, or all. False when an exception is pending.
func (t *Thread) Notify(r Ref, all bool) bool {
	if w := atomic.LoadUint32(t.VM.lockWord(r)); w&wordFat == 0 && w>>wordThread == t.Number {
		return true // who waits has made a monitor
	}
	m := t.own(r)
	if m == nil {
		return false
	}
	for len(m.waiters) > 0 {
		w := m.waiters[0]
		m.waiters = m.waiters[1:]
		w.notified = true
		w.wake <- struct{}{}
		if !all {
			break
		}
	}
	return true
}

// deflate takes the monitors back that nobody needs. The world stands still. dead says which objects are gone.
func (vm *VM) deflate(dead func(Ref) bool) {
	p := vm.monitors.all.Load()
	if p == nil {
		return
	}
	for _, m := range *p {
		if m.object == 0 || m.users.Load() > 0 || m.owner.Load() != nil || len(m.waiters) > 0 {
			continue
		}
		if !dead(m.object) {
			atomic.StoreUint32(vm.lockWord(m.object), 0)
		}
		vm.freeMonitor(m)
	}
}

// alarm returns the channel of the timer of the thread, which goes off after d.
func (t *Thread) alarm(d time.Duration) <-chan time.Time {
	if t.timer == nil {
		t.timer = time.NewTimer(d)
	} else {
		t.timer.Reset(d)
	}
	return t.timer.C
}

// takeInterrupt reports whether the thread is interrupted, and ends that.
func (t *Thread) takeInterrupt() bool {
	if t.Object == 0 {
		return t.interrupted.Swap(false)
	}
	o := t.VM.Well.ThreadInterrupted
	if t.VM.Byte(t.Object, o) == 0 {
		return false
	}
	t.VM.SetByte(t.Object, o, 0)
	return true
}

func (t *Thread) isInterrupted() bool {
	if t.Object == 0 {
		return t.interrupted.Load()
	}
	return t.VM.Byte(t.Object, t.VM.Well.ThreadInterrupted) != 0
}

// Interrupt wakes a thread from Wait, Park and Sleep. Java code has set the field of the Thread before.
func (t *Thread) Interrupt() {
	if t.Object == 0 {
		t.interrupted.Store(true)
	}
	select {
	case t.interrupt <- struct{}{}:
	default:
	}
}

// Park waits for Unpark, an interrupt or the end of the time. A call of Unpark before counts. d below 0 waits without end.
func (t *Thread) Park(d time.Duration) {
	select {
	case <-t.gate:
		return
	default:
	}
	select {
	case <-t.interrupt:
	default:
	}
	if d == 0 || t.isInterrupted() {
		return
	}
	s := int32(statusParked)
	if d > 0 {
		s = statusTimedPark
	}
	t.status(s)
	t.Block(func() {
		var end <-chan time.Time
		if d > 0 {
			end = t.alarm(d)
		}
		select {
		case <-t.gate:
		case <-t.interrupt:
		case <-end:
		case <-t.VM.ending.signal:
		}
	})
	t.status(StatusRunnable)
}

// Unpark lets the next or the current Park of a thread return.
func (t *Thread) Unpark() {
	select {
	case t.gate <- struct{}{}:
	default:
	}
}

// Sleep waits. False when an InterruptedException is pending.
func (t *Thread) Sleep(d time.Duration) bool {
	select {
	case <-t.interrupt:
	default:
	}
	if t.takeInterrupt() {
		t.Throw("java/lang/InterruptedException", "sleep interrupted")
		return false
	}
	woken := false
	t.status(statusSleeping)
	t.Block(func() {
		select {
		case <-t.interrupt:
			woken = true
		case <-t.VM.ending.signal:
		case <-t.alarm(d):
		}
	})
	t.status(StatusRunnable)
	if woken && t.takeInterrupt() {
		t.Throw("java/lang/InterruptedException", "sleep interrupted")
		return false
	}
	return true
}
