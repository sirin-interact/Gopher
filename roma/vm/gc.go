package vm

import (
	"fmt"
	"math/bits"
	"runtime"
	"slices"
	"sync"
	"time"
)

// collector runs the cycles of the heap on a goroutine of its own.
type collector struct {
	mu      sync.Mutex
	changed *sync.Cond
	begun   int64 // cycles
	ended   int64
	wanted  bool // somebody waits for a whole cycle that begins from now on
	soft    bool // it has to clear soft references
	closed  bool
	wake    func()
	running sync.WaitGroup

	skip []uint32 // slots of the stack that is being looked at

	pending []Ref // references for the library, guarded by mu
	poke    *sync.Cond

	// Pauses of the last cycle, with the time until all threads stood still.
	First, Second time.Duration
	Longest       time.Duration
	Total         time.Duration
}

func (c *collector) start(vm *VM) {
	c.wake = vm.Heap.Ask
	c.changed, c.poke = sync.NewCond(&c.mu), sync.NewCond(&c.mu)
	if vm.Options.Stress { // the first of many
		defer vm.Heap.Ask()
	}
	c.running.Go(func() {
		for range vm.Heap.Wanted {
			c.mu.Lock()
			if c.closed {
				c.mu.Unlock()
				return
			}
			if !c.wanted && !vm.Options.Stress && !vm.Heap.Due() {
				c.mu.Unlock()
				continue
			}
			c.begun++
			soft := c.soft
			c.wanted, c.soft = false, false
			c.mu.Unlock()
			vm.cycle(soft)
			c.mu.Lock()
			c.ended++
			again := c.wanted || vm.Options.Stress && !c.closed
			c.changed.Broadcast()
			c.mu.Unlock()
			if again {
				vm.Heap.Ask()
			}
		}
	})
}

func (c *collector) end() {
	if c.changed == nil {
		return
	}
	c.close()
	c.wake()
	c.running.Wait()
}

// close lets everybody go on who waits for a collection or for its results. There will be no other.
func (c *collector) close() {
	if c.changed == nil {
		return
	}
	c.mu.Lock()
	c.closed = true
	c.poke.Broadcast()
	c.changed.Broadcast()
	c.mu.Unlock()
}

// Collect runs a whole cycle and waits for its end.
func (vm *VM) Collect(t *Thread, soft bool) {
	c := &vm.collecting
	wait := func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.closed {
			return
		}
		want := c.begun + 1
		c.wanted = true
		c.soft = c.soft || soft
		vm.Heap.Ask()
		for c.ended < want && !c.closed {
			c.changed.Wait()
		}
	}
	if t == nil {
		wait()
		return
	}
	t.Block(wait)
}

func (vm *VM) cycle(soft bool) {
	c, h := &vm.collecting, vm.Heap
	workers := min(4, max(1, runtime.GOMAXPROCS(0)/4))
	if soft { // somebody has no memory and waits
		workers = min(8, runtime.GOMAXPROCS(0))
	}

	begin := time.Now()
	vm.StopWorld(nil)
	still := time.Since(begin)
	vm.Threads(func(t *Thread) { h.Flush(t.Cache) })
	h.StartMark(soft)
	vm.Threads(func(t *Thread) { vm.stackRoots(t, soft) })
	vm.linking.Lock()
	roots, statics := vm.roots, vm.staticRefs
	vm.linking.Unlock()
	vm.StartWorld()
	c.First = time.Since(begin)

	// What is overwritten from now on is recorded, so these may be read while the program runs.
	h.Roots(roots)
	h.Roots(vm.jit.constants())
	h.Roots(vm.pins.list())
	l := make([]Ref, 0, len(statics))
	for _, a := range statics {
		l = append(l, vm.Ref(Ref(a), 0))
	}
	h.Roots(l)
	vm.strings.each(h.Root)
	c.mu.Lock()
	l = append([]Ref(nil), c.pending...)
	c.mu.Unlock()
	h.Roots(l)
	h.Mark(workers)
	marked := time.Since(begin)

	begin = time.Now()
	vm.StopWorld(nil)
	still2 := time.Since(begin)
	vm.Threads(func(t *Thread) { h.Flush(t.Cache) }) // while marking is on, so that what nobody has used does not stay marked
	pending := h.FinishMark(workers)
	vm.deflate(func(r Ref) bool { return !h.Marked(r) })
	h.StartSweep()
	c.mu.Lock()
	c.pending = append(c.pending, pending...)
	if len(c.pending) > 0 {
		c.poke.Broadcast()
	}
	c.mu.Unlock()
	vm.StartWorld()
	c.Second = time.Since(begin)
	c.mu.Lock()
	c.Longest = max(c.Longest, c.First, c.Second)
	c.Total += c.First + c.Second
	c.mu.Unlock()
	h.Sweep()
	if f := vm.Options.Collected; f != nil {
		s := h.Stats()
		f(fmt.Sprintf("%s pauses %v (stop %v) and %v (stop %v), marked for %v, done after %v: %d KiB alive of %d KiB\n", time.Now().Format("15:04:05.000"), c.First, still, c.Second, still2, marked,
			time.Since(begin)+marked, s.Live>>10, s.Committed>>10))
	}
}

// stackRoots marks what a thread holds. Slots of its stack may be anything, so only what is surely an object counts. last says that
// there is no memory left, so that dead locals do not count.
func (vm *VM) stackRoots(t *Thread, last bool) {
	h, c := vm.Heap, &vm.collecting
	h.Root(t.Object)
	h.Root(*t.exc)
	h.Root(t.ScopedCache)
	h.Roots(t.held)
	end := t.sp
	for i := range t.frames {
		f := &t.frames[i]
		h.Root(f.Locked)
		end = max(end, f.SP)
	}
	if vm.Options.Stress { // nobody may need what is behind the end
		for a := (end + 7) &^ 7; a < min(end+512, t.tp+t.stack); a += 8 {
			*vm.slot(a) = 1<<64 - 1
		}
	}
	dead := c.skip[:0]
	for i := range t.frames {
		f := &t.frames[i]
		if last {
			for l := f.dead(); l != 0; l &= l - 1 {
				dead = append(dead, f.Locals+uint32(bits.TrailingZeros64(l))*8)
			}
		}
		if f.Left != 0 {
			for a := f.Left; a < f.Locals; a += 8 {
				dead = append(dead, a)
			}
		}
	}
	if vm.Options.Stress { // it is an error when somebody reads them
		for _, a := range dead {
			*vm.slot(a) = 1<<64 - 1
		}
	}
	slices.Sort(dead)
	c.skip = dead
	for a := t.base; a < end; a += 4 { // compiled frames keep references in half a slot
		for len(dead) > 0 && dead[0] < a&^7 {
			dead = dead[1:]
		}
		if len(dead) > 0 && dead[0] == a&^7 {
			continue
		}
		if r := h.Find(uint64(*(*uint32)(vm.at(a)))); r != 0 {
			h.Root(r)
		}
	}
}

// TakePending returns the references whose referents are gone, linked through their field discovered, as the library wants them.
func (vm *VM) TakePending() Ref {
	c := &vm.collecting
	c.mu.Lock()
	defer c.mu.Unlock()
	var first Ref
	for _, r := range c.pending {
		vm.SetRef(r, vm.Well.ReferenceDiscovered, first)
		first = r
	}
	c.pending = nil
	return first
}

// HasPending reports whether TakePending would return something.
func (vm *VM) HasPending() bool {
	vm.collecting.mu.Lock()
	defer vm.collecting.mu.Unlock()
	return len(vm.collecting.pending) > 0
}

// WaitPending waits until there are references for TakePending.
func (t *Thread) WaitPending() {
	c := &t.VM.collecting
	t.Block(func() {
		c.mu.Lock()
		for len(c.pending) == 0 && !c.closed {
			c.poke.Wait()
		}
		c.mu.Unlock()
	})
}

// GetReferent is Reference.get: it makes what was held weakly strong again.
func (vm *VM) GetReferent(r Ref) Ref {
	o := vm.Ref(r, vm.Well.ReferenceReferent)
	if vm.Heap.Marking() {
		vm.Heap.Pre(o)
	}
	return o
}

func (h *interned) each(f func(Ref)) {
	h.Lock()
	l := append([]Ref(nil), h.table...)
	h.Unlock()
	for _, r := range l {
		if r != 0 {
			f(r)
		}
	}
}

// Cycles is how often garbage was collected.
func (vm *VM) Cycles() int {
	vm.collecting.mu.Lock()
	defer vm.collecting.mu.Unlock()
	return int(vm.collecting.ended)
}
