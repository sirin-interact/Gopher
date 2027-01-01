package vm

import (
	"math/bits"
	"sync"
)

// native memory for Unsafe.allocateMemory and direct buffers. Sizes are rounded to four steps for each power of two. Freed pieces wait in a
// list of their size; they are never joined, as programs ask for the same sizes again.
type nativeMemory struct {
	sync.Mutex
	next  uint32 // what was never used begins here
	ready uint32 // committed until here
	free  [128][]uint32
	used  int64
}

const mallocHeader = 16

// step returns the number of a size and the size that it stands for.
func step(n uint64) (int, uint64) {
	n = max(n, 32)
	k := bits.Len64(n-1) - 1 // n is above 1<<k and at most 2<<k
	q := uint64(1) << k / 4
	i := (n - 1<<k + q - 1) / q // 1 to 4
	return k*4 + int(i) - 1, (1<<k + i*q + 15) &^ 15
}

// Malloc returns the address of n bytes, aligned to 16, or 0 when there is no room.
func (vm *VM) Malloc(n int64) uint32 {
	if n <= 0 || n > heapAt-nativeAt {
		return 0
	}
	k, size := step(uint64(n) + mallocHeader)
	m := &vm.native
	m.Lock()
	defer m.Unlock()
	var a uint32
	if l := m.free[k]; len(l) > 0 {
		a = l[len(l)-1]
		m.free[k] = l[:len(l)-1]
	} else {
		if m.next == 0 {
			m.next, m.ready = nativeAt, nativeAt
		}
		if size > uint64(heapAt-m.next) {
			return 0
		}
		a = m.next
		end := a + uint32(size)
		if end > m.ready {
			more := (end - m.ready + 1<<20 - 1) &^ (1<<20 - 1)
			more = min(more, heapAt-m.ready)
			if vm.Space.Commit(m.ready, more) != nil {
				return 0
			}
			m.ready += more
		}
		m.next = end
	}
	*vm.slot(a) = uint64(k)<<48 | uint64(n)
	m.used += int64(size)
	return a + mallocHeader
}

// Free takes back what Malloc has given. 0 is allowed.
func (vm *VM) Free(a uint32) {
	if a < nativeAt+mallocHeader || a >= heapAt {
		return
	}
	a -= mallocHeader
	k := int(*vm.slot(a) >> 48)
	m := &vm.native
	m.Lock()
	m.free[k] = append(m.free[k], a)
	m.Unlock()
}

// MallocSize is the size that was asked for.
func (vm *VM) MallocSize(a uint32) uint64 { return *vm.slot(a - mallocHeader) & (1<<48 - 1) }
