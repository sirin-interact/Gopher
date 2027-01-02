// Package heap allocates and collects Java objects. ARCHITECTURE.md describes the layout of objects and the collector.
package heap

import (
	"math/bits"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/sirin-interact/gopher/roma/mem"
)

// Ref is the offset of an object in the space, 0 is null.
type Ref uint32

// Kinds of references that the collector treats apart.
const (
	Strong = iota
	Soft
	Weak
	Final
	Phantom
)

// Layout says what the collector has to know about the objects of a class.
type Layout struct {
	Size     uint32   // of an instance with its header, 0 for arrays
	Refs     []uint32 // offsets of references in an instance, without the referent of a Reference
	Array    bool
	RefElems bool  // elements are references
	First    uint8 // offset of the first element
	Shift    uint8 // log2 of the size of an element
	Kind     uint8 // Strong, or the kind of java.lang.ref.Reference
}

// Options of a heap.
type Options struct {
	From, To uint32 // the part of the space, multiples of BlockSize
	Flag     uint32 // where the heap writes 1 while it marks, for compiled code. 0 is nowhere
}

const (
	// BlockSize is the unit in which the heap gives out memory.
	BlockSize = 64 << 10

	group     = 16 // blocks that are committed together
	maxSmall  = 32768
	markWords = BlockSize / 16 / 64
	classes   = 36

	minTrigger = 32 << 20
)

// States of a block.
const (
	free uint8 = iota
	small
	large
	rest // of a large object
)

var cellSizes = [classes]uint32{16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384, 448, 512, 640, 768, 1024, 1280, 1536, 2048, 2560, 3072, 4096, 5456, 6552, 8192, 10920, 13104, 16384, 21840, 32768}

var (
	classOf  [maxSmall/8 + 1]uint8 // by (size+7)/8
	inverses [classes]uint32       // for a division of what is below BlockSize
	cellsIn  [classes]uint32
)

func init() {
	k := 0
	for i := range classOf {
		for cellSizes[k] < uint32(i)*8 {
			k++
		}
		classOf[i] = uint8(k)
	}
	for i, s := range cellSizes {
		inverses[i] = uint32((1<<32 + uint64(s) - 1) / uint64(s))
		cellsIn[i] = BlockSize / s
	}
}

// Heap of a VM.
type Heap struct {
	space *mem.Space
	base  unsafe.Pointer
	from  uint32
	count uint32 // of blocks

	layouts [1 << 16]atomic.Pointer[Layout]

	// For each block. None of it has pointers, so the collector of Go never looks inside.
	state []uint8
	class []uint8
	done  []uint8  // the cycle in which it was swept or taken, guarded by mu
	clean []bool   // zero since it was committed
	live  []uint64 // one bit for each cell that is in use or belongs to a run that somebody has taken
	marks []uint64 // the same for the next time, while marking

	mu      sync.Mutex // guards what follows
	open    []uint64   // bit for each free block
	ready   []bool     // groups that are committed
	partial [classes][]uint32
	holes   atomic.Int64 // bytes that the last sweep has found free in blocks with objects
	freed   uint32       // number of free blocks
	hint    uint32
	cycle   uint8 // changes when a sweep begins

	marking   atomic.Bool
	flag      *uint32
	sweep     atomic.Uint32 // next block to sweep
	sweepers  atomic.Int32
	swept     atomic.Bool
	releasing atomic.Bool
	fresh     atomic.Int64 // bytes of blocks taken since the last collection
	liveBytes atomic.Int64
	trigger   atomic.Int64

	// Wanted gets an element when a collection would be good.
	Wanted chan struct{}

	// Referent is the offset of the field in java.lang.ref.Reference.
	Referent uint32

	collected time.Time // when the last collection was

	marker marker
}

// Cache has the free cells that one thread has taken. The zero value is ready.
type Cache struct {
	next, end [classes]uint32
	block     [classes]uint32 // one more than its index
	at        [classes]uint32 // the cell where the search for the next run goes on
}

// New makes a heap in a part of the space.
func New(space *mem.Space, o Options) *Heap {
	n := (o.To - o.From) / BlockSize
	h := &Heap{space: space, base: space.Base(), from: o.From, count: n, freed: n, Wanted: make(chan struct{}, 1)}
	h.state, h.class, h.clean = make([]uint8, n), make([]uint8, n), make([]bool, n)
	h.done = make([]uint8, n)
	h.live, h.marks = bitmap(n*markWords), bitmap(n*markWords)
	h.ready = make([]bool, n/group+1)
	h.open = make([]uint64, n/64+1)
	for i := range n {
		h.open[i/64] |= 1 << (i % 64)
	}
	if h.flag = new(uint32); o.Flag != 0 {
		h.flag = (*uint32)(h.at(o.Flag))
	}
	h.swept.Store(true)
	h.trigger.Store(min(minTrigger, int64(o.To-o.From)/4))
	h.marker.init()
	return h
}

// bitmap makes room that the collector of Go does not count, as most of it is never touched.
func bitmap(words uint32) []uint64 {
	b, err := mem.Pages(uintptr(words) * 8)
	if err != nil {
		return make([]uint64, words)
	}
	return unsafe.Slice((*uint64)(unsafe.Pointer(&b[0])), words)
}

// Close gives back what New has taken.
func (h *Heap) Close() {
	for _, l := range [][]uint64{h.live, h.marks} {
		mem.FreePages(unsafe.Slice((*byte)(unsafe.Pointer(&l[0])), len(l)*8))
	}
	h.live, h.marks = nil, nil
}

// SetLayout has to come before the first object of a class.
func (h *Heap) SetLayout(class uint32, l *Layout) { h.layouts[class].Store(l) }

// Layout of a class.
func (h *Heap) Layout(class uint32) *Layout { return h.layouts[class].Load() }

func (h *Heap) at(a uint32) unsafe.Pointer { return unsafe.Add(h.base, uintptr(a)) }

func (h *Heap) bytes(a, n uint32) []byte { return unsafe.Slice((*byte)(h.at(a)), n) }

// Alloc returns an object of zeros with its class. size has the header. It is 0 when there is no room.
func (h *Heap) Alloc(c *Cache, class, size uint32) Ref {
	if size <= maxSmall {
		k := classOf[(size+7)/8]
		p := c.next[k]
		if n := p + cellSizes[k]; n <= c.end[k] {
			c.next[k] = n
			*(*uint32)(h.at(p)) = class
			return Ref(p)
		}
		if !h.refill(c, uint32(k)) {
			return 0
		}
		p = c.next[k]
		c.next[k] = p + cellSizes[k]
		*(*uint32)(h.at(p)) = class
		return Ref(p)
	}
	return h.allocLarge(class, size)
}

// refill takes the next run of free cells of a size.
func (h *Heap) refill(c *Cache, k uint32) bool {
	for {
		if b := c.block[k]; b != 0 {
			if h.nextRun(c, k, b-1) {
				return true
			}
			h.clean[b-1] = false
		}
		b, ok := h.takeBlock(k)
		if !ok {
			c.block[k] = 0
			return false
		}
		c.block[k], c.at[k] = b+1, 0
	}
}

// nextRun looks for cells that are free in a block of this thread.
func (h *Heap) nextRun(c *Cache, k, b uint32) bool {
	n, l := cellsIn[k], h.live[b*markWords:][:markWords]
	i := c.at[k]
	for i < n { // the first free cell
		w := ^atomic.LoadUint64(&l[i/64]) >> (i % 64)
		if w != 0 {
			i += uint32(bits.TrailingZeros64(w))
			break
		}
		i = (i | 63) + 1
	}
	if i >= n {
		c.at[k] = n
		return false
	}
	j := i
	for j < n { // the first one behind it that is in use
		w := atomic.LoadUint64(&l[j/64]) >> (j % 64)
		if w != 0 {
			j += uint32(bits.TrailingZeros64(w))
			break
		}
		j = (j | 63) + 1
	}
	j = min(j, n)
	setBits(l, i, j)
	if h.marking.Load() { // what is new while marking runs is kept and never scanned
		setBits(h.marks[b*markWords:][:markWords], i, j)
	}
	start := h.from + b*BlockSize
	c.next[k], c.end[k], c.at[k] = start+i*cellSizes[k], start+j*cellSizes[k], j
	if !h.clean[b] {
		clear(h.bytes(c.next[k], c.end[k]-c.next[k]))
	}
	return true
}

func setBits(l []uint64, i, j uint32) {
	for i < j {
		n := min(64-i%64, j-i)
		atomic.OrUint64(&l[i/64], ^uint64(0)>>(64-n)<<(i%64))
		i += n
	}
}

func clearBits(l []uint64, i, j uint32) {
	for i < j {
		n := min(64-i%64, j-i)
		atomic.AndUint64(&l[i/64], ^(^uint64(0) >> (64 - n) << (i % 64)))
		i += n
	}
}

// takeBlock returns a block that may have free cells of size k.
func (h *Heap) takeBlock(k uint32) (uint32, bool) {
	for {
		h.mu.Lock()
		if l := h.partial[k]; len(l) > 0 {
			b := l[len(l)-1]
			h.partial[k] = l[:len(l)-1]
			h.mu.Unlock()
			used := uint32(0)
			for _, w := range h.live[b*markWords:][:markWords] {
				used += uint32(bits.OnesCount64(w))
			}
			h.took(int64((cellsIn[k] - min(used, cellsIn[k])) * cellSizes[k]))
			return b, true
		}
		h.mu.Unlock()
		if h.swept.Load() || !h.sweepSome() {
			break
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	b, ok := h.findFree(1)
	if !ok && h.settle() {
		if l := h.partial[k]; len(l) > 0 {
			b = l[len(l)-1]
			h.partial[k] = l[:len(l)-1]
			return b, true
		}
		b, ok = h.findFree(1)
	}
	if !ok {
		return 0, false
	}
	h.state[b], h.class[b] = small, uint8(k)
	h.took(BlockSize)
	return b, true
}

// took counts what is given out, and asks for a collection when it is a lot.
func (h *Heap) took(n int64) {
	if h.fresh.Add(n) > h.trigger.Load() && !h.marking.Load() {
		h.Ask()
	}
}

// Due reports whether so much was given out that a collection makes sense. Somebody may have asked for one just before another began.
func (h *Heap) Due() bool { return h.fresh.Load() > h.trigger.Load() }

// Ask wants a collection soon.
func (h *Heap) Ask() {
	select {
	case h.Wanted <- struct{}{}:
	default:
	}
}

// findFree takes n neighbouring free blocks and commits them. Single ones come from the lower end, others from the upper, so that small
// objects do not tear large holes apart.
func (h *Heap) findFree(n uint32) (uint32, bool) {
	if n > h.freed {
		return 0, false
	}
	b, ok := uint32(0), false
	if n == 1 {
		for i := h.hint / 64; i < uint32(len(h.open)); i++ {
			if w := h.open[i]; w != 0 {
				b, ok = i*64+uint32(bits.TrailingZeros64(w)), true
				h.hint = b
				break
			}
		}
	} else {
		run := uint32(0)
		for i := h.count; i > 0; i-- {
			if h.open[(i-1)/64] == 0 {
				run = 0
				i = (i-1)/64*64 + 1
				continue
			}
			if h.open[(i-1)/64]>>((i-1)%64)&1 == 0 {
				run = 0
				continue
			}
			if run++; run == n {
				b, ok = i-1, true
				break
			}
		}
	}
	if !ok {
		return 0, false
	}
	for g := b / group; g <= (b+n-1)/group; g++ {
		if h.ready[g] {
			continue
		}
		first := g * group
		k := min(group, h.count-first)
		if h.space.Commit(h.from+first*BlockSize, k*BlockSize) != nil {
			return 0, false
		}
		h.ready[g] = true
		for i := first; i < first+k; i++ {
			h.clean[i] = true
		}
	}
	for i := b; i < b+n; i++ {
		h.open[i/64] &^= 1 << (i % 64)
		h.done[i] = h.cycle // the sweeper has nothing to do with it
	}
	h.freed -= n
	return b, true
}

// settle waits until nobody sweeps or gives memory back any more, as they may have blocks in their hands that are free. h.mu is held, but not
// meanwhile. It reports whether there was somebody.
func (h *Heap) settle() bool {
	if h.sweepers.Load() == 0 && !h.releasing.Load() {
		return false
	}
	h.mu.Unlock()
	for h.sweepers.Load() > 0 || h.releasing.Load() {
		runtime.Gosched()
	}
	h.mu.Lock()
	return true
}

// giveBack makes blocks free. h.mu is held.
func (h *Heap) giveBack(b, n uint32) {
	for i := b; i < b+n; i++ {
		h.state[i] = free
		h.clean[i] = false
		h.open[i/64] |= 1 << (i % 64)
	}
	h.freed += n
	h.hint = min(h.hint, b)
}

func (h *Heap) allocLarge(class, size uint32) Ref {
	n := (size + BlockSize - 1) / BlockSize
	h.mu.Lock()
	b, ok := h.findFree(n)
	for !ok && !h.swept.Load() {
		h.mu.Unlock()
		more := h.sweepSome()
		h.mu.Lock()
		if b, ok = h.findFree(n); !more {
			break
		}
	}
	if !ok && h.settle() {
		b, ok = h.findFree(n)
	}
	if !ok {
		h.mu.Unlock()
		return 0
	}
	h.state[b] = large
	for i := b + 1; i < b+n; i++ {
		h.state[i] = rest
	}
	h.mu.Unlock()
	p := h.from + b*BlockSize
	for i := b; i < b+n; i++ {
		if !h.clean[i] {
			clear(h.bytes(h.from+i*BlockSize, BlockSize))
		}
		h.clean[i] = false
	}
	setBits(h.live[b*markWords:], 0, 1)
	if h.marking.Load() {
		setBits(h.marks[b*markWords:], 0, 1)
	}
	*(*uint32)(h.at(p)) = class
	h.took(int64(n) * BlockSize)
	return Ref(p)
}

// Flush gives back what a thread has not used.
func (h *Heap) Flush(c *Cache) {
	for k := range uint32(classes) {
		b := c.block[k]
		if b == 0 {
			continue
		}
		b--
		start := h.from + b*BlockSize
		if c.next[k] < c.end[k] {
			i, j := (c.next[k]-start)/cellSizes[k], (c.end[k]-start)/cellSizes[k]
			clearBits(h.live[b*markWords:][:markWords], i, j)
			if h.marking.Load() {
				clearBits(h.marks[b*markWords:][:markWords], i, j)
			}
		}
		h.clean[b] = false
		h.mu.Lock()
		h.partial[k] = append(h.partial[k], b)
		h.mu.Unlock()
	}
	*c = Cache{}
}

// SizeOf an object in bytes.
func (h *Heap) SizeOf(r Ref) uint32 {
	l := h.Layout(*(*uint32)(h.at(uint32(r))))
	if !l.Array {
		return l.Size
	}
	return uint32(l.First) + *(*uint32)(h.at(uint32(r) + 8))<<l.Shift
}

// Find returns v when it is the address of an object, and 0 for everything else.
func (h *Heap) Find(v uint64) Ref {
	o := v - uint64(h.from)
	if o >= uint64(h.count)*BlockSize || v&7 != 0 {
		return 0
	}
	b := uint32(o / BlockSize)
	switch h.state[b] {
	case small:
		k := h.class[b]
		in := uint32(o % BlockSize)
		if i := uint32(uint64(in) * uint64(inverses[k]) >> 32); i >= cellsIn[k] || i*cellSizes[k] != in {
			return 0
		}
	case large:
		if o%BlockSize != 0 {
			return 0
		}
	default:
		return 0
	}
	if atomic.LoadUint32((*uint32)(h.at(uint32(v)))) == 0 {
		return 0
	}
	return Ref(v)
}

// bit returns where the mark of an object is.
func (h *Heap) bit(r Ref) (word, bit uint32) {
	o := uint32(r) - h.from
	b := o / BlockSize
	i := uint32(0)
	if h.state[b] == small {
		i = uint32(uint64(o%BlockSize) * uint64(inverses[h.class[b]]) >> 32)
	}
	return b*markWords + i/64, i % 64
}

// Each calls f for every object until it returns false. Nobody may allocate meanwhile, and nothing may be left to sweep.
func (h *Heap) Each(f func(Ref) bool) {
	for b := range h.count {
		start := h.from + b*BlockSize
		switch h.state[b] {
		case small:
			k := h.class[b]
			for i := range cellsIn[k] {
				if p := start + i*cellSizes[k]; *(*uint32)(h.at(p)) != 0 && !f(Ref(p)) {
					return
				}
			}
		case large:
			if !f(Ref(start)) {
				return
			}
		}
	}
}

// Stats of a heap, in bytes.
type Stats struct {
	Committed, Used, Live, Max int64
	Cycles                     int64
}

// Stats counts blocks. Used has whole blocks, Live is what the last collection has found.
func (h *Heap) Stats() Stats {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := Stats{Used: int64(h.count-h.freed) * BlockSize, Live: h.liveBytes.Load(), Max: int64(h.count) * BlockSize, Cycles: h.marker.cycles.Load()}
	for _, r := range h.ready {
		if r {
			s.Committed += group * BlockSize
		}
	}
	for b := range h.count {
		if h.ready[b/group] && h.clean[b] && h.open[b/64]>>(b%64)&1 != 0 {
			s.Committed -= BlockSize
		}
	}
	return s
}

// CacheOffsets says where compiled code finds the run for objects of a size: the size of a cell, and the offsets of the next free cell and
// of the end in a Cache. It reports false for sizes that do not come from a run.
func CacheOffsets(size uint32) (cell, next, end uint32, ok bool) {
	if size > maxSmall {
		return 0, 0, 0, false
	}
	k := uint32(classOf[(size+7)/8])
	return cellSizes[k], k * 4, (classes + k) * 4, true
}

// CacheEnds is the distance from the next free cell of a run to its end in a Cache.
const CacheEnds = classes * 4

// MaxSmall is the size of the largest objects that come from a run.
const MaxSmall = maxSmall

// Sizes has for each size, divided by 8, the size of the cell and the offset of the next free cell in a Cache: cell<<16 | offset.
func Sizes() []uint32 {
	l := make([]uint32, len(classOf))
	for i, k := range classOf {
		l[i] = cellSizes[k]<<16 | uint32(k)*4
	}
	return l
}
