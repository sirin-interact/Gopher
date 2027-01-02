package vm

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"sync"
	"time"
)

// A program can end a process whatever its threads do. A VM inside of another program has to be able to do the same with itself. Kill makes each
// thread panic where it next comes to a safepoint or stops waiting. No Java code sees that, as it is no exception of Java, and no finally runs.

// killed is what the threads of a VM panic with that is at its end.
type killed struct{}

func (killed) Error() string { return "the VM has been ended" }

// ending is the state of a VM that is killed.
type ending struct {
	once   sync.Once
	signal chan struct{} // closed by Kill
	gone   sync.WaitGroup
	mu     sync.Mutex
	reason error
}

// Killing is closed when the VM is killed. What waits in Block has to look at it.
func (vm *VM) Killing() <-chan struct{} { return vm.ending.signal }

// Killed reports whether the VM is at its end.
func (vm *VM) Killed() bool { return vm.killed.Load() }

// Reason is why the VM was killed, nil while it was not.
func (vm *VM) Reason() error {
	vm.ending.mu.Lock()
	defer vm.ending.mu.Unlock()
	return vm.ending.reason
}

// Kill begins the end of the VM and returns at once. The first reason counts.
func (vm *VM) Kill(reason error) {
	vm.ending.once.Do(func() {
		vm.ending.mu.Lock()
		vm.ending.reason = reason
		vm.ending.mu.Unlock()
		h := &vm.threads
		h.Lock()
		vm.killed.Store(true)
		vm.stop.Store(true) // it stays so, see StartWorld
		if h.going != nil {
			h.going.Broadcast()
		}
		h.Unlock()
		close(vm.ending.signal)
		vm.collecting.close()
	})
}

// Await waits until all threads of a killed VM have ended, for as long as d. It reports how many are left: they wait in a call of the system that
// nothing can interrupt, and the memory of the VM has to stay.
func (vm *VM) Await(d time.Duration) int {
	done := make(chan struct{})
	go func() {
		vm.ending.gone.Wait()
		close(done)
	}()
	end := time.Now().Add(d)
	for wait := 100 * time.Microsecond; ; wait = min(2*wait, 20*time.Millisecond) {
		n := 0
		vm.Threads(func(t *Thread) {
			if n++; t.state.Load() == running {
				t.nudge()
			}
		})
		vm.freeAbandoned()
		select {
		case <-done:
			return 0
		case <-time.After(wait):
		}
		if time.Now().After(end) {
			return n
		}
	}
}

// Run runs f, in which Java code may run, as the whole work of a goroutine for this thread. Whatever goes wrong in there ends the VM and not
// the program. It reports whether f has returned.
func (t *Thread) Run(f func()) (ok bool) {
	vm := t.VM
	vm.ending.gone.Add(1)
	defer vm.ending.gone.Done()
	defer func() {
		if ok {
			return
		}
		r := recover()
		if _, is := r.(killed); !is && r != nil {
			vm.Kill(&Failure{Thread: t.nameOrNumber(), Cause: r, Stack: debug.Stack()})
		} else if r == nil { // runtime.Goexit, or a panic with nil
			vm.Kill(&Failure{Thread: t.nameOrNumber(), Cause: "the goroutine has ended"})
		}
		t.abandon()
	}()
	f()
	return true
}

// Failure is a mistake of the VM itself: a panic in a native method or in what runs the code.
type Failure struct {
	Thread string
	Cause  any
	Stack  []byte
}

func (f *Failure) Error() string {
	return fmt.Sprintf("the VM has failed in thread %s: %v", f.Thread, f.Cause)
}

func (t *Thread) nameOrNumber() (s string) {
	s = fmt.Sprint(t.Number)
	defer func() { recover() }() // the objects may be broken as well
	return t.Name()
}

// abandon takes a thread out of the world that has panicked, with all that it has locked.
func (t *Thread) abandon() {
	t.state.Store(away)
	t.dropMonitors()
	h := &t.VM.threads
	h.Lock()
	h.all[t.Number] = nil
	h.Unlock()
	if !t.Daemon && t != t.VM.main {
		t.VM.alive.Done()
	}
	select {
	case t.VM.threads.arrived <- struct{}{}:
	default:
	}
}

// dropMonitors unlocks what others may wait for.
func (t *Thread) dropMonitors() {
	if l := t.VM.monitors.all.Load(); l != nil {
		for _, m := range *l {
			if m.owner.CompareAndSwap(t, nil) {
				m.mu.Unlock()
			}
		}
	}
}

// freeAbandoned does the same for threads that had ended when somebody found them as the owner, and for those that wait for a lock themselves:
// they never come back to what they have locked.
func (vm *VM) freeAbandoned() {
	l := vm.monitors.all.Load()
	if l == nil {
		return
	}
	vm.threads.Lock()
	alive := map[*Thread]bool{}
	for _, t := range vm.threads.all {
		alive[t] = t != nil && !t.locking.Load()
	}
	vm.threads.Unlock()
	for _, m := range *l {
		if o := m.owner.Load(); o != nil && !alive[o] && m.owner.CompareAndSwap(o, nil) {
			m.mu.Unlock()
		}
	}
}

// lock is mu.Lock for a mutex that somebody may hold for long. When the VM ends meanwhile, it is not held.
func (t *Thread) lock(mu *sync.Mutex) {
	if mu.TryLock() {
		return
	}
	t.leaveWorld()
	t.locking.Store(true)
	t.outside(mu.Lock)
	t.locking.Store(false)
	if !t.enterWorld() {
		mu.Unlock()
		panic(killed{})
	}
}

// yield is for loops that wait for another thread without a safepoint.
func (t *Thread) yield() {
	if t.VM.killed.Load() {
		panic(killed{})
	}
	runtime.Gosched()
}
