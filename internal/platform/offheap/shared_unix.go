//go:build (linux || darwin) && !arenaheap

package offheap

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/unix"
)

// shared is memory with a file that only allows to read it. It never touches a disk.
type shared struct {
	private
	readable *os.File
	start    unsafe.Pointer
	size     uintptr
	pause    atomic.Int32 // how many slabs do without a huge page

	mu     sync.Mutex // guards what follows
	small  []unsafe.Pointer
	asking bool // a goroutine goes through the small slabs
}

// refusedFor is for how many slabs the system is not asked again when it had no huge page, because looking for one takes time.
const refusedFor = 64

func (m *shared) reserve(front, size uintptr) (_ unsafe.Pointer, err error) {
	writable, readable, err := create(int64(size))
	if err != nil {
		return nil, fmt.Errorf("shared memory: %w", err)
	}
	// The mapping stays without the file, and nobody else ever gets one for writing.
	defer writable.Close()
	p, err := m.private.reserve(0, size)
	if err == nil {
		_, err = unix.MmapPtr(int(writable.Fd()), 0, p, size, unix.PROT_NONE, unix.MAP_SHARED|unix.MAP_NORESERVE|unix.MAP_FIXED)
	}
	if err == nil {
		keepOutOfDumps(unsafe.Slice((*byte)(p), size))
	}
	if err == nil && front > 0 {
		err = m.private.commit(p, front)
	}
	if err != nil {
		return nil, errors.Join(err, readable.Close())
	}
	m.readable, m.start, m.size = readable, p, size
	return p, nil
}

func (m *shared) commit(p unsafe.Pointer, size uintptr) error {
	if err := m.private.commit(p, size); err != nil {
		return err
	}
	taken(unsafe.Slice((*byte)(p), size))
	return nil
}

// used has a huge page made for the slab beside the work, because that may take longer than a tick can wait.
func (m *shared) used(slab, slot unsafe.Pointer) {
	if m.pause.Load() > 0 {
		m.pause.Add(-1)
		return
	}
	if !wantsHuge() {
		return
	}
	*(*byte)(slot) = 0 // a slab that nobody has touched yet is refused, and of this one only the slot is ours
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.small = append(m.small, slab); !m.asking {
		m.asking = true
		go m.enlarge()
	}
}

func (m *shared) enlarge() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for len(m.small) > 0 {
		slab := m.small[0]
		m.small = m.small[1:]
		m.mu.Unlock()
		got := enlarge(unsafe.Slice((*byte)(slab), SlabSize))
		m.mu.Lock()
		if !got {
			m.small = nil
			m.pause.Store(refusedFor)
		}
	}
	m.small, m.asking = nil, false
}

func (m *shared) decommit(p unsafe.Pointer, size uintptr) error {
	b := unsafe.Slice((*byte)(p), size)
	if err := giveBack(b); err != nil {
		return err
	}
	return unix.Mprotect(b, unix.PROT_NONE)
}

func (m *shared) file() *os.File { return m.readable }

func (m *shared) close() error {
	if m.readable == nil {
		return nil
	}
	f := m.readable
	m.readable = nil
	return errors.Join(m.private.decommit(m.start, m.size), f.Close())
}
