package heap

import (
	"math/bits"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

const bufferSize = 512

// marker has what the goroutines that mark share.
type marker struct {
	mu      sync.Mutex
	idle    *sync.Cond
	full    [][]Ref // objects whose fields have to be looked at
	pre     []Ref   // the same, from threads that overwrite references
	waiting int
	workers int
	done    bool

	found  [5][]Ref // References whose referent was not marked when they were seen, by kind
	soft   bool     // soft references are cleared as well
	bytes  atomic.Int64
	cycles atomic.Int64
}

func (m *marker) init() { m.idle = sync.NewCond(&m.mu) }

// Marking reports whether overwritten references have to be recorded with Pre.
func (h *Heap) Marking() bool { return h.marking.Load() }

// Pre records a reference that is about to be overwritten, or that a weak reference gives away, while marking is on.
func (h *Heap) Pre(r Ref) {
	if r != 0 && h.shade(r) {
		m := &h.marker
		m.mu.Lock()
		m.pre = append(m.pre, r)
		if m.waiting > 0 && len(m.pre) >= bufferSize {
			m.idle.Signal()
		}
		m.mu.Unlock()
	}
}

// shade marks an object. It reports whether it was not marked before.
func (h *Heap) shade(r Ref) bool {
	w, b := h.bit(r)
	p := &h.marks[w]
	return atomic.LoadUint64(p)>>b&1 == 0 && atomic.OrUint64(p, 1<<b)>>b&1 == 0
}

// Marked reports whether an object was reached. It is for the time between FinishMark and StartSweep.
func (h *Heap) Marked(r Ref) bool {
	w, b := h.bit(r)
	return atomic.LoadUint64(&h.marks[w])>>b&1 != 0
}

// StartMark begins a collection. The world stands still, all caches are flushed, and nothing is left to sweep. soft clears soft references
// that nothing else holds.
func (h *Heap) StartMark(soft bool) {
	m := &h.marker
	m.full, m.pre, m.done, m.waiting, m.soft = nil, nil, false, 0, soft
	m.found = [5][]Ref{}
	m.bytes.Store(0)
	h.marking.Store(true)
	atomic.StoreUint32(h.flag, 1)
}

// Root marks an object that is reachable from outside of the heap. Only one goroutine calls it, between StartMark and Mark or beside it.
func (h *Heap) Root(r Ref) {
	if r != 0 && h.shade(r) {
		h.marker.push([]Ref{r})
	}
}

// Roots is Root for many.
func (h *Heap) Roots(l []Ref) {
	b := make([]Ref, 0, min(len(l), bufferSize))
	for _, r := range l {
		if r != 0 && h.shade(r) {
			if b = append(b, r); len(b) == bufferSize {
				h.marker.push(b)
				b = make([]Ref, 0, bufferSize)
			}
		}
	}
	if len(b) > 0 {
		h.marker.push(b)
	}
}

func (m *marker) push(b []Ref) {
	m.mu.Lock()
	m.full = append(m.full, b)
	if m.waiting > 0 {
		m.idle.Signal()
	}
	m.mu.Unlock()
}

// pop waits for work. Nil means that all workers wait, so that there is none left.
func (m *marker) pop() []Ref {
	m.mu.Lock()
	defer m.mu.Unlock()
	for {
		if n := len(m.full); n > 0 {
			b := m.full[n-1]
			m.full = m.full[:n-1]
			return b
		}
		if len(m.pre) > 0 {
			b := m.pre
			m.pre = nil
			return b
		}
		if m.done {
			return nil
		}
		if m.waiting++; m.waiting == m.workers {
			m.done = true
			m.idle.Broadcast()
			return nil
		}
		m.idle.Wait()
		m.waiting--
	}
}

// Mark follows all references with some goroutines until nothing is left. Programs may run beside it. It can be called again when new
// roots have come.
func (h *Heap) Mark(workers int) {
	m := &h.marker
	m.done, m.waiting, m.workers = false, 0, workers
	var g sync.WaitGroup
	for range workers {
		g.Go(h.markLoop)
	}
	g.Wait()
}

func (h *Heap) markLoop() {
	m := &h.marker
	var found [5][]Ref
	stack := make([]Ref, 0, 4*bufferSize)
	total := int64(0)
	for {
		b := m.pop()
		if b == nil {
			break
		}
		stack = append(stack[:0], b...)
		for n := 0; len(stack) > 0; n++ {
			r := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			l := h.Layout(atomic.LoadUint32((*uint32)(h.at(uint32(r)))))
			if l.Array {
				size := *(*uint32)(h.at(uint32(r) + 8))
				total += int64(l.First) + int64(size)<<l.Shift
				if l.RefElems {
					for p, end := uint32(r)+12, uint32(r)+12+size*4; p < end; p += 4 {
						if c := Ref(atomic.LoadUint32((*uint32)(h.at(p)))); c != 0 && h.shade(c) {
							stack = append(stack, c)
						}
					}
				}
			} else {
				total += int64(l.Size)
				for _, o := range l.Refs {
					if c := Ref(atomic.LoadUint32((*uint32)(h.at(uint32(r) + o)))); c != 0 && h.shade(c) {
						stack = append(stack, c)
					}
				}
				if l.Kind != Strong {
					if c := Ref(atomic.LoadUint32((*uint32)(h.at(uint32(r) + h.Referent)))); c != 0 && !h.Marked(c) {
						if l.Kind == Soft && !m.soft {
							if h.shade(c) {
								stack = append(stack, c)
							}
						} else {
							found[l.Kind] = append(found[l.Kind], r)
						}
					}
				}
			}
			if len(stack) >= 2*bufferSize { // others may have nothing to do
				m.push(append(make([]Ref, 0, bufferSize), stack[:bufferSize]...))
				stack = append(stack[:0], stack[bufferSize:]...)
			}
			if n&0x3fff == 0x3fff {
				runtime.Gosched()
			}
		}
	}
	m.bytes.Add(total)
	m.mu.Lock()
	for k := range found {
		m.found[k] = append(m.found[k], found[k]...)
	}
	m.mu.Unlock()
}

// FinishMark takes the rest and clears weak references. The world stands still, and its stacks need no second look, because whatever was
// reachable at the start is marked. It returns the references that the library has to learn about.
func (h *Heap) FinishMark(workers int) (pending []Ref) {
	m := &h.marker
	h.Mark(workers)
	clear := func(kind int) {
		for _, r := range m.found[kind] {
			p := (*uint32)(h.at(uint32(r) + h.Referent))
			if c := Ref(*p); c != 0 && !h.Marked(c) {
				*p = 0
				pending = append(pending, r)
			}
		}
		m.found[kind] = nil
	}
	clear(Soft)
	clear(Weak)
	for len(m.found[Final]) > 0 { // objects with a finalizer live until it has run
		l := m.found[Final]
		m.found[Final] = nil
		for _, r := range l {
			if c := Ref(*(*uint32)(h.at(uint32(r) + h.Referent))); c != 0 && h.shade(c) {
				pending = append(pending, r)
				m.push([]Ref{c})
			}
		}
		h.Mark(workers)
		clear(Soft)
		clear(Weak)
	}
	clear(Phantom)
	h.marking.Store(false)
	atomic.StoreUint32(h.flag, 0)
	return pending
}

// StartSweep makes the marks count. The world still stands still, and all caches are flushed.
func (h *Heap) StartSweep() {
	h.mu.Lock()
	h.live, h.marks = h.marks, h.live
	h.cycle++
	for k := range h.partial {
		h.partial[k] = h.partial[k][:0]
	}
	h.mu.Unlock()
	h.sweep.Store(0)
	h.swept.Store(false)
	n := h.marker.bytes.Load()
	h.liveBytes.Store(n)
	h.fresh.Store(0)
	h.holes.Store(0)
	// While there is much garbage, the heap may become twice as large until the next time. When collections are rare, they cost nothing, and the
	// memory is better for others.
	room, now := n, time.Now()
	switch since := now.Sub(h.collected); {
	case since > 5*time.Second:
		room = n / 4
	case since > time.Second:
		room = n / 2
	}
	h.collected = now
	h.trigger.Store(max(min(minTrigger, int64(h.count)*BlockSize/4), min(room, (int64(h.count)*BlockSize-n)/2)))
	h.marker.cycles.Add(1)
}

// Sweep frees what is dead. Programs run beside it and help when they need room.
func (h *Heap) Sweep() {
	for h.sweepSome() {
		runtime.Gosched()
	}
	for h.sweepers.Load() > 0 {
		runtime.Gosched()
	}
	h.mu.Lock()
	ready := slices.Clone(h.ready)
	h.mu.Unlock()
	for g, used := range ready { // nobody has marked anything elsewhere, and looking would take memory
		if from := g * group * markWords; used {
			clear(h.marks[from:min(from+group*markWords, len(h.marks))])
		}
	}
	h.fullest()
	h.release()
}

// sweepSome does a part of the work. It reports false when nothing is left.
func (h *Heap) sweepSome() bool {
	h.sweepers.Add(1)
	defer h.sweepers.Add(-1)
	first := h.sweep.Add(16) - 16
	if first >= h.count {
		h.swept.Store(true)
		return false
	}
	end := min(first+16, h.count)
	var states [16]uint8 // who takes a block from now on does so behind our back, and only one that is free
	h.mu.Lock()
	for b := first; b < end; b++ {
		if h.done[b] != h.cycle {
			states[b-first] = h.state[b]
			h.done[b] = h.cycle
		}
	}
	h.mu.Unlock()
	for b := first; b < end; b++ {
		h.sweepBlock(b, states[b-first])
	}
	return true
}

func (h *Heap) sweepBlock(b uint32, state uint8) {
	l := h.live[b*markWords:][:markWords]
	switch state {
	case large:
		if l[0]&1 != 0 {
			return
		}
		n := uint32(1)
		h.mu.Lock()
		for b+n < h.count && h.state[b+n] == rest {
			n++
		}
		*(*uint32)(h.at(h.from + b*BlockSize)) = 0
		h.giveBack(b, n)
		h.mu.Unlock()
	case small:
		k := h.class[b]
		n, used := cellsIn[k], 0
		for _, w := range l {
			used += bits.OnesCount64(w)
		}
		if used == 0 {
			h.mu.Lock()
			h.giveBack(b, 1)
			h.mu.Unlock()
			return
		}
		if uint32(used) >= n {
			return
		}
		start := h.from + b*BlockSize
		for i := uint32(0); i < n; i++ {
			if l[i/64]>>(i%64)&1 == 0 {
				*(*uint32)(h.at(start + i*cellSizes[k])) = 0
			}
		}
		h.mu.Lock()
		h.partial[k] = append(h.partial[k], b)
		h.mu.Unlock()
		h.holes.Add(int64((n - uint32(used)) * cellSizes[k]))
	}
}

// release gives free blocks back to the system when more is free than the next cycle will need. Most of what is new goes into the holes
// between what has survived. The lowest blocks are kept, as they are taken first.
func (h *Heap) release() {
	h.releasing.Store(true)
	defer h.releasing.Store(false)
	next := h.trigger.Load()
	keep := max(next/4, next+next/4-h.holes.Load()) / BlockSize
	for i := range uint32(len(h.open)) {
		h.mu.Lock()
		var w uint64
		for l := h.open[i]; l != 0; l &= l - 1 {
			b := i*64 + uint32(bits.TrailingZeros64(l))
			if !h.ready[b/group] || h.clean[b] {
				continue
			}
			if keep--; keep < 0 {
				w |= l & -l
			}
		}
		n := uint32(bits.OnesCount64(w))
		h.open[i] &^= w // nobody else gets them while the system works
		h.freed -= n
		h.mu.Unlock()
		if n == 0 {
			continue
		}
		var kept uint64
		for l := w; l != 0; {
			first := uint32(bits.TrailingZeros64(l))
			run := uint32(bits.TrailingZeros64(^(l >> first)))
			m := ^uint64(0) >> (64 - run) << first
			if h.space.Forget(h.from+(i*64+first)*BlockSize, run*BlockSize) != nil {
				kept |= m
			}
			l &^= m
		}
		h.mu.Lock()
		for l := w &^ kept; l != 0; l &= l - 1 {
			h.clean[i*64+uint32(bits.TrailingZeros64(l))] = true
		}
		h.open[i] |= w
		h.freed += n
		h.hint = min(h.hint, i*64+uint32(bits.TrailingZeros64(w)))
		h.mu.Unlock()
	}
}

// fullest sorts the blocks with holes: the last one is taken first. Those with little in them come late, so that they may become empty, and
// those with hardly any room come last.
func (h *Heap) fullest() {
	for k := range h.partial {
		n := cellsIn[k]
		used := func(b uint32) (u uint32) {
			for _, w := range h.live[b*markWords:][:markWords] {
				u += uint32(bits.OnesCount64(w))
			}
			if u > n-n/8 {
				return 0
			}
			return u
		}
		h.mu.Lock()
		l := h.partial[k]
		h.partial[k] = nil
		h.mu.Unlock()
		slices.SortFunc(l, func(a, b uint32) int { return int(used(a)) - int(used(b)) })
		h.mu.Lock()
		h.partial[k] = append(l, h.partial[k]...)
		h.mu.Unlock()
	}
}
