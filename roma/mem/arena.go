package mem

import "sync"

// Arena gives out memory that stays until the end and has no pointers. The collector of Go neither looks at it nor leaves room for it.
type Arena struct {
	mu   sync.Mutex
	free []byte
	all  [][]byte
}

const arenaChunk = 1 << 20

// Room returns n zero bytes, aligned to 8.
func (a *Arena) Room(n int) []byte {
	size := (n + 7) &^ 7
	a.mu.Lock()
	defer a.mu.Unlock()
	if size > len(a.free) {
		b, err := Pages(uintptr(max(size, arenaChunk)))
		if err != nil {
			return make([]byte, n)
		}
		a.all = append(a.all, b)
		if size > arenaChunk/4 {
			return b[:n:n]
		}
		a.free = b
	}
	b := a.free[:n:n]
	a.free = a.free[size:]
	return b
}

// Copy puts bytes into the arena.
func (a *Arena) Copy(b []byte) []byte {
	c := a.Room(len(b))
	copy(c, b)
	return c
}

// Close gives everything back. Nobody may use it any more.
func (a *Arena) Close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, b := range a.all {
		FreePages(b)
	}
	a.all, a.free = nil, nil
}
