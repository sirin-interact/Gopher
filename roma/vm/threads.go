package vm

import (
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/sirin-interact/gopher/roma/heap"
)

// States of a thread. The collector only waits for those that run.
const (
	running int32 = iota
	away          // inside Block, or standing still at a safepoint
)

// threads has all threads of a VM and what is needed to let them stand still.
type threads struct {
	sync.Mutex
	all    []*Thread // by Number, with holes
	stacks map[uint32][]uint32
	cold   map[uint32][]uint32 // the same, without memory
	next   uint32              // where the next new stack begins

	world   sync.Mutex    // held by who lets the world stand still
	arrived chan struct{} // somebody has stopped running
	going   *sync.Cond    // the world goes on
}

// NewThread makes a thread with a stack of its own, a multiple of 64 KiB. It counts as away until Enter.
func (vm *VM) NewThread(stack uint32) (*Thread, error) {
	h := &vm.threads
	h.Lock()
	defer h.Unlock()
	if h.going == nil {
		h.stacks, h.cold, h.next, h.all = map[uint32][]uint32{}, map[uint32][]uint32{}, stacksAt, []*Thread{nil}
		h.arrived, h.going = make(chan struct{}, 1), sync.NewCond(&h.Mutex)
	}
	stack = (max(stack, 2*unit) + unit - 1) &^ (unit - 1)
	var base uint32
	if l := h.stacks[stack]; len(l) > 0 {
		base = l[len(l)-1]
		h.stacks[stack] = l[:len(l)-1]
	} else if l := h.cold[stack]; len(l) > 0 {
		base = l[len(l)-1]
		if err := vm.Space.Commit(base, stack); err != nil {
			return nil, err
		}
		h.cold[stack] = l[:len(l)-1]
	} else {
		if stack > nativeAt-h.next {
			return nil, fmt.Errorf("no room for the stack of another thread, there are %d", len(h.all)-1)
		}
		if err := vm.Space.Commit(h.next, stack); err != nil {
			return nil, err
		}
		base = h.next
		h.next += stack
	}
	clear(unsafe.Slice((*byte)(vm.at(base)), tpSize))
	t := &Thread{VM: vm, tp: base, base: base + tpSize, sp: base + tpSize, limit: base + stack - reserve, most: maxFrames, stack: stack, frames: make([]Frame, 0, 64),
		exc: (*Ref)(vm.at(base + tpExc)), Cache: (*heap.Cache)(vm.at(base + tpCache)),
		gate: make(chan struct{}, 1), interrupt: make(chan struct{}, 1)}
	t.state.Store(away)
	*(*uint32)(vm.at(base + tpLimit)) = t.limit
	*t.top32() = t.base
	defer func() {
		*(*uint32)(vm.at(base + tpNumber)) = t.Number
		l := append([]*Thread(nil), h.all...)
		vm.running.Store(&l)
	}()
	for i := 1; i < len(h.all); i++ {
		if h.all[i] == nil {
			t.Number, h.all[i] = uint32(i), t
			return t, nil
		}
	}
	if len(h.all) >= 1<<19 {
		return nil, fmt.Errorf("too many threads")
	}
	t.Number = uint32(len(h.all))
	h.all = append(h.all, t)
	return t, nil
}

// Enter is called by the goroutine of a thread before it touches anything of the VM.
func (t *Thread) Enter() { t.back() }

// warmStacks is how many stacks of a size keep their memory when their threads have ended.
const warmStacks = 16

// End gives back what the thread has. It must not run any more.
func (t *Thread) End() {
	t.VM.Heap.Flush(t.Cache)
	t.leaveWorld()
	h := &t.VM.threads
	still := h.world.TryLock() // otherwise somebody may just be reading this stack
	if still {
		defer h.world.Unlock()
	}
	h.Lock()
	h.all[t.Number] = nil
	if still && len(h.stacks[t.stack]) >= warmStacks && t.VM.Space.Decommit(t.tp, t.stack) == nil {
		h.cold[t.stack] = append(h.cold[t.stack], t.tp)
	} else {
		h.stacks[t.stack] = append(h.stacks[t.stack], t.tp)
	}
	h.Unlock()
}

// Threads calls f for each thread. They may end meanwhile unless the world stands still.
func (vm *VM) Threads(f func(*Thread)) {
	vm.threads.Lock()
	l := append([]*Thread(nil), vm.threads.all...)
	vm.threads.Unlock()
	for _, t := range l {
		if t != nil {
			f(t)
		}
	}
}

// Block runs f, which may wait and must not touch objects, while the collector does not wait for this thread.
func (t *Thread) Block(f func()) {
	t.leaveWorld()
	t.outside(f)
	t.back()
}

// Inside runs f, which may use objects, in something that runs in Block.
func (t *Thread) Inside(f func()) {
	if t.state.Load() == running {
		f()
		return
	}
	t.back()
	defer t.leaveWorld()
	f()
}

// Failed reports whether an exception is pending.
func (t *Thread) Failed() bool { return *t.exc != 0 }

// Pin keeps an object until Unpin, for natives that have it longer than a call. Pinned returns it.
func (vm *VM) Pin(r Ref) uint32 {
	p := &vm.pins
	p.Lock()
	defer p.Unlock()
	if n := len(p.free); n > 0 {
		i := p.free[n-1]
		p.free = p.free[:n-1]
		p.all[i] = r
		return i
	}
	p.all = append(p.all, r)
	return uint32(len(p.all) - 1)
}

func (vm *VM) Pinned(i uint32) Ref {
	vm.pins.Lock()
	defer vm.pins.Unlock()
	return vm.pins.all[i]
}

func (vm *VM) Unpin(i uint32) {
	p := &vm.pins
	p.Lock()
	defer p.Unlock()
	if r := p.all[i]; r != 0 && vm.Heap.Marking() {
		vm.Heap.Pre(r)
	}
	p.all[i] = 0
	p.free = append(p.free, i)
}

type pins struct {
	sync.Mutex
	all  []Ref
	free []uint32
}

func (p *pins) list() []Ref {
	p.Lock()
	defer p.Unlock()
	return append([]Ref(nil), p.all...)
}

// leaveWorld says that the thread does not touch objects any more. Whoever stops the world first sets stop and then looks at the state; here
// it is the other way round, so at least one of the two sees the other.
func (t *Thread) leaveWorld() {
	t.state.Store(away)
	if t.VM.stop.Load() {
		select {
		case t.VM.threads.arrived <- struct{}{}:
		default:
		}
	}
}

func (t *Thread) back() {
	if !t.enterWorld() {
		panic(killed{})
	}
}

// enterWorld is back for who still has something to do when the VM ends, which it reports by false.
func (t *Thread) enterWorld() bool {
	for {
		t.state.Store(running)
		if !t.VM.stop.Load() {
			return true
		}
		t.leaveWorld()
		h := &t.VM.threads
		h.Lock()
		for t.VM.stop.Load() && !t.VM.killed.Load() {
			h.going.Wait()
		}
		h.Unlock()
		if t.VM.killed.Load() {
			return false
		}
	}
}

// safepoint stops this thread as long as the VM wants all threads to stand still. t.sp is behind everything on the stack.
func (t *Thread) safepoint() {
	t.leaveWorld()
	t.back()
}

// Poll is a safepoint for native methods that run for long. Objects that only they know have to be held.
func (t *Thread) Poll() {
	if t.VM.stop.Load() {
		t.safepoint()
	}
	if t.hand != nil {
		t.serve()
	}
}

// StopWorld returns when no other thread runs. by is the thread that asks, or nil for a goroutine that is none.
func (vm *VM) StopWorld(by *Thread) {
	h := &vm.threads
	if !h.world.TryLock() {
		if by != nil {
			by.lock(&h.world)
		} else {
			h.world.Lock()
		}
	}
	vm.stop.Store(true)
	h.Lock()
	l := h.all
	h.Unlock()
	for _, t := range l {
		if t != nil && t != by && t.state.Load() == running {
			t.nudge()
		}
	}
	for _, t := range l {
		if t == nil || t == by {
			continue
		}
		for i := 0; t.state.Load() == running; i++ {
			if i < 50 {
				continue // most are at the next safepoint within a microsecond
			}
			t.nudge() // Go may have taken the first one for its own before the thread came back into compiled code
			select {
			case <-h.arrived:
			case <-time.After(time.Millisecond): // its message may have gone to an earlier round
			}
		}
	}
}

// StartWorld lets all go on.
func (vm *VM) StartWorld() {
	h := &vm.threads
	h.Lock()
	vm.stop.Store(vm.killed.Load())
	h.going.Broadcast()
	h.Unlock()
	h.world.Unlock()
}
