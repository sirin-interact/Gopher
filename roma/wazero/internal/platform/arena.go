package platform

import (
	"runtime"
	"sync"
	"unsafe"
)

const (
	arenaChunk = 2 << 20
	arenaMost  = arenaChunk / 8 // larger code has a mapping of its own
	arenaAlign = 64
)

// arena puts many small pieces of code next to each other. A mapping for each would cost a page and a place in the table of mappings of the
// process, which is limited, and the processor would have to know thousands of pages.
type arena struct {
	sync.Mutex
	chunks [][]byte
	used   int    // of the last chunk
	free   []span // what was given back
	off    bool   // the system does not allow memory that is writable and executable
}

type span struct{ from, size uintptr }

var codes = arena{off: runtime.GOARCH != "amd64"} // others have to be told about new instructions

func (a *arena) alloc(size int) []byte {
	n := (size + arenaAlign - 1) &^ (arenaAlign - 1)
	if n > arenaMost {
		return nil
	}
	a.Lock()
	defer a.Unlock()
	if a.off {
		return nil
	}
	for i := range a.free {
		if f := &a.free[i]; f.size >= uintptr(n) {
			b := unsafe.Slice((*byte)(a.at(f.from)), size)
			if f.from, f.size = f.from+uintptr(n), f.size-uintptr(n); f.size == 0 {
				a.free[i] = a.free[len(a.free)-1]
				a.free = a.free[:len(a.free)-1]
			}
			return b
		}
	}
	if len(a.chunks) == 0 || a.used+n > arenaChunk {
		b, err := mmapWritableCode(arenaChunk)
		if err != nil {
			a.off = true
			return nil
		}
		a.chunks, a.used = append(a.chunks, b), 0
	}
	b := a.chunks[len(a.chunks)-1][a.used:][:size:size]
	a.used += n
	return b
}

// at is the pointer for an address of a chunk, nil for others.
func (a *arena) at(p uintptr) unsafe.Pointer {
	for _, c := range a.chunks {
		if o := p - uintptr(unsafe.Pointer(&c[0])); o < arenaChunk {
			return unsafe.Pointer(&c[o])
		}
	}
	return nil
}

func (a *arena) has(b []byte) bool {
	a.Lock()
	defer a.Unlock()
	return a.at(uintptr(unsafe.Pointer(&b[0]))) != nil
}

// release takes a piece back. It reports false for code that has a mapping of its own.
func (a *arena) release(b []byte) bool {
	p := uintptr(unsafe.Pointer(&b[0]))
	a.Lock()
	defer a.Unlock()
	if a.at(p) == nil {
		return false
	}
	for i := range b {
		b[i] = 0xcc // whoever still comes here stops
	}
	s := span{p, uintptr(len(b)+arenaAlign-1) &^ (arenaAlign - 1)}
	for i := 0; i < len(a.free); i++ { // neighbours become one
		if f := a.free[i]; f.from+f.size == s.from || s.from+s.size == f.from {
			s = span{min(f.from, s.from), f.size + s.size}
			a.free[i] = a.free[len(a.free)-1]
			a.free = a.free[:len(a.free)-1]
			i = -1
		}
	}
	a.free = append(a.free, s)
	return true
}
