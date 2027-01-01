// Package offheap holds block data outside the garbage collected heap.
package offheap

import (
	"errors"
	"fmt"
	"math/bits"
	"os"
	"sync"
	"sync/atomic"
	"unsafe"
)

const (
	// SlabSize is the step in which an arena takes memory from the system and gives it back.
	SlabSize = 2 << 20
	// MaxLimit is what 32-bit references can address.
	MaxLimit = 1<<32*unitSize - SlabSize

	// MaxFront is what an arena holds beside its slots at most.
	MaxFront = 8 << 30

	unitSize       = 64
	trimPerReclaim = 4 // the system needs about 0.1 ms to take a slab back
)

// behind the last slab nothing is ever written, so that somebody with a wrong reference in the file still reads inside of it.
const behind = SlabSize

// slotSizes is indexed by class and matches the classes of domain/world.
var slotSizes = [...]uintptr{1088, 2112, 5120, 8192, 2048, 128}

// Arena hands out slots of fixed sizes. A reference is the byte offset from Base divided by 64 and never 0.
type Arena[C ~uint8, R ~uint32] struct{ arena }

// New reserves addresses for limit bytes. resized may be nil; it is told every change of committed memory and must not call the arena.
func New[C ~uint8, R ~uint32](limit int64, resized func(committed int64)) (*Arena[C, R], error) {
	a := &Arena[C, R]{}
	if err := a.open(limit, private{}, resized); err != nil {
		return nil, err
	}
	return a, nil
}

// NewShared is New with memory that another process can read, see File. It begins with front bytes for the caller, which are
// zero and do not count. The error is errors.ErrUnsupported where the system has no such memory.
func NewShared[C ~uint8, R ~uint32](limit, front int64, resized func(committed int64)) (*Arena[C, R], error) {
	if front < 0 || front > MaxFront {
		return nil, fmt.Errorf("offheap: %d bytes in front are not between 0 and %d", front, int64(MaxFront))
	}
	a := &Arena[C, R]{}
	a.front = (uintptr(front) + SlabSize - 1) &^ (SlabSize - 1)
	if err := a.open(limit, &shared{}, resized); err != nil {
		return nil, err
	}
	return a, nil
}

// Alloc returns a slot with undefined contents, or 0 when the limit is reached or the system has no memory left.
func (a *Arena[C, R]) Alloc(class C) R { return R(a.alloc(uint8(class))) }

// Free queues a slot. Its contents stay readable until Reclaim.
func (a *Arena[C, R]) Free(slot R) { a.free(uint32(slot)) }

// memory is how an arena gets its memory from the system. Addresses and sizes are multiples of SlabSize.
type memory interface {
	// reserve takes addresses. The first front bytes are zero, and behind them every access faults.
	reserve(front, size uintptr) (unsafe.Pointer, error)
	commit(p unsafe.Pointer, size uintptr) error
	// used comes after commit from whoever got the first slot of a slab, which nobody else knows yet. It may take its time.
	used(slab, slot unsafe.Pointer)
	// decommit gives the memory back and makes every access fault again.
	decommit(p unsafe.Pointer, size uintptr) error
	// file is what another process maps, nil when none can.
	file() *os.File
	close() error
}

type arena struct {
	memory  memory
	base    unsafe.Pointer
	front   uintptr // bytes before base
	limit   int64
	slabs   []slab
	classes [len(slotSizes)]class
	resized func(int64)

	mu        sync.Mutex // taken after the lock of a class
	spare     bitmap     // slabs without memory
	committed atomic.Int64
	starved   atomic.Bool // a class could not grow since the last Reclaim
}

type slab struct {
	class uint8
	size  uintptr // slot size, 0 when the slab has no memory
	count uint32  // free slots
	open  bitmap  // free slots
	held  []uint64
}

type class struct {
	mu      sync.Mutex
	size    uintptr
	perSlab uint32
	slabs   bitmap // slabs of this class with free slots
	empty   int    // slabs of this class without used slots
	used    int64
	held    []heldWord
	_       [64]byte
}

// heldWord names a word of slab.held that is not zero.
type heldWord struct{ slab, word uint32 }

func (a *arena) open(limit int64, m memory, resized func(int64)) error {
	if limit < SlabSize || limit > MaxLimit {
		return fmt.Errorf("offheap: limit of %d bytes is not between %d and %d", limit, SlabSize, int64(MaxLimit))
	}
	count := int(limit/SlabSize) + 1 // slab 0 never gets memory, so using reference 0 faults
	start, err := m.reserve(a.front, a.front+uintptr(count)*SlabSize+behind)
	if err != nil {
		return fmt.Errorf("offheap: reserve %d bytes: %w", limit, err)
	}
	a.memory = m
	a.base = unsafe.Add(start, a.front)
	a.limit = int64(count-1) * SlabSize
	a.resized = resized
	a.slabs = make([]slab, count)
	a.spare = newBitmap(count)
	for s := 1; s < count; s++ {
		a.spare.set(s)
	}
	for i := range a.classes {
		c := &a.classes[i]
		c.size = slotSizes[i]
		c.perSlab = uint32(SlabSize / c.size)
		c.slabs = newBitmap(count)
	}
	return nil
}

// Base is the address that references count from.
func (a *arena) Base() unsafe.Pointer { return a.base }

// Front is the memory before Base. It is a multiple of SlabSize long.
func (a *arena) Front() []byte {
	return unsafe.Slice((*byte)(unsafe.Add(a.base, -int(a.front))), a.front)
}

// File is what another process maps to read the front and, behind it, every slot. Nobody can write through it. It is nil for an
// arena that is not shared. Memory that the arena has given back can still be read there, and may hold anything.
func (a *arena) File() (f *os.File, size int64) {
	return a.memory.file(), int64(a.front) + int64(len(a.slabs))*SlabSize + behind
}

func (a *arena) alloc(k uint8) uint32 {
	ref, grown := a.take(k)
	if grown {
		slot := uintptr(ref) * unitSize
		a.memory.used(a.address(int(slot/SlabSize)), unsafe.Add(a.base, slot)) // without a lock that others wait for
	}
	return ref
}

func (a *arena) take(k uint8) (ref uint32, grown bool) {
	c := &a.classes[k]
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.slabs.first()
	if s < 0 {
		if s = a.grow(k); s < 0 {
			return 0, false
		}
		grown = true
	}
	sl := &a.slabs[s]
	slot := sl.open.first()
	sl.open.unset(slot)
	if sl.count == c.perSlab {
		c.empty--
	}
	sl.count--
	if sl.count == 0 {
		c.slabs.unset(s)
	}
	c.used++
	return uint32((uintptr(s)*SlabSize + uintptr(slot)*c.size) / unitSize), grown
}

// grow gives class k another slab and returns its number, or -1.
func (a *arena) grow(k uint8) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.spare.first()
	if s < 0 || a.memory.commit(a.address(s), SlabSize) != nil {
		a.starved.Store(true)
		return -1
	}
	a.spare.unset(s)
	c, sl := &a.classes[k], &a.slabs[s]
	sl.class, sl.size, sl.count = k, c.size, c.perSlab
	sl.open = newBitmap(int(c.perSlab))
	for slot := range int(c.perSlab) {
		sl.open.set(slot)
	}
	sl.held = make([]uint64, len(sl.open.words))
	c.slabs.set(s)
	c.empty++
	a.resize(SlabSize)
	return s
}

func (a *arena) resize(delta int64) {
	committed := a.committed.Add(delta)
	if a.resized != nil {
		a.resized(committed)
	}
}

func (a *arena) address(slab int) unsafe.Pointer {
	return unsafe.Add(a.base, uintptr(slab)*SlabSize)
}

func (a *arena) free(ref uint32) {
	offset := uintptr(ref) * unitSize
	s := offset / SlabSize
	if s >= uintptr(len(a.slabs)) || a.slabs[s].size == 0 || offset%SlabSize%a.slabs[s].size != 0 {
		panic(fmt.Sprintf("offheap: %#x is not a slot", ref))
	}
	sl := &a.slabs[s]
	c := &a.classes[sl.class]
	slot := uint32(offset % SlabSize / sl.size)
	word, bit := slot/64, uint64(1)<<(slot%64)
	c.mu.Lock()
	defer c.mu.Unlock()
	if slot >= c.perSlab || (sl.open.words[word]|sl.held[word])&bit != 0 {
		panic(fmt.Sprintf("offheap: slot %#x is not in use", ref))
	}
	if poisonFreed {
		poison(unsafe.Add(a.base, offset), sl.size)
	}
	if sl.held[word] == 0 {
		c.held = append(c.held, heldWord{uint32(s), word})
	}
	sl.held[word] |= bit
}

// Reclaim makes all freed slots available again. The caller guarantees that nobody in this process reads them any more.
func (a *arena) Reclaim() {
	trim, keep := trimPerReclaim, 1
	if a.starved.Swap(false) {
		keep = 0
	}
	for i := range a.classes {
		c := &a.classes[i]
		c.mu.Lock()
		for _, h := range c.held {
			sl := &a.slabs[h.slab]
			n := uint32(bits.OnesCount64(sl.held[h.word]))
			sl.open.setWord(int(h.word), sl.held[h.word])
			sl.held[h.word] = 0
			if sl.count == 0 {
				c.slabs.set(int(h.slab))
			}
			sl.count += n
			if sl.count == c.perSlab {
				c.empty++
			}
			c.used -= int64(n)
		}
		c.held = c.held[:0]
		trim -= a.trim(c, trim, keep)
		c.mu.Unlock()
	}
}

// trim gives up to most empty slabs of c back to the system, from the top, unless only keep of them are left.
func (a *arena) trim(c *class, most, keep int) int {
	done := 0
	for w := len(c.slabs.words) - 1; w >= 0 && c.empty > keep && done < most; w-- {
		for left := c.slabs.words[w]; left != 0 && c.empty > keep && done < most; {
			b := bits.Len64(left) - 1
			left &^= 1 << b
			s := w*64 + b
			if a.slabs[s].count != c.perSlab {
				continue
			}
			if a.memory.decommit(a.address(s), SlabSize) != nil {
				return done
			}
			c.slabs.unset(s)
			c.empty--
			done++
			a.slabs[s] = slab{}
			a.mu.Lock()
			a.spare.set(s)
			a.resize(-SlabSize)
			a.mu.Unlock()
		}
	}
	return done
}

// Stats describes the memory of an arena in bytes.
type Stats struct {
	Limit     int64
	Committed int64 // taken from the system
	Used      int64 // in slots, including freed ones before Reclaim
}

func (a *arena) Stats() Stats {
	s := Stats{Limit: a.limit, Committed: a.committed.Load()}
	for i := range a.classes {
		c := &a.classes[i]
		c.mu.Lock()
		s.Used += c.used * int64(c.size)
		c.mu.Unlock()
	}
	return s
}

// Close gives all memory back, the front as well. The address range stays reserved, so a stale pointer faults instead of hitting foreign data.
func (a *arena) Close() error {
	for i := range a.classes {
		c := &a.classes[i]
		c.mu.Lock()
		defer c.mu.Unlock()
		clear(c.slabs.words)
		c.held, c.empty, c.used = nil, 0, 0
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	clear(a.spare.words)
	var errs []error
	for s := range a.slabs {
		if a.slabs[s].size == 0 {
			continue
		}
		if err := a.memory.decommit(a.address(s), SlabSize); err != nil {
			errs = append(errs, fmt.Errorf("offheap: close slab %d: %w", s, err))
			continue
		}
		a.slabs[s] = slab{}
		a.resize(-SlabSize)
	}
	return errors.Join(append(errs, a.memory.close())...)
}
