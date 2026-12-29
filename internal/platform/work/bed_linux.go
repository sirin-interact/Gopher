package work

import (
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	// Rising is how long before their work workers have to be woken.
	Rising = 100 * time.Microsecond
	// Patience is how long workers without work stay awake.
	Patience = 50 * time.Microsecond
)

const (
	futexWait = 0 | 128 // within one process
	futexWake = 1 | 128
)

// bed is where one worker sleeps. The runtime wakes goroutines one after the other, which takes 340 us for 23 of them.
// Threads that sleep in the kernel are all awake after 90 us.
type bed struct{ woken atomic.Uint32 }

func (b *bed) prepare() {}

func (b *bed) sleep() {
	for !b.woken.CompareAndSwap(1, 0) {
		syscall.Syscall6(syscall.SYS_FUTEX, uintptr(unsafe.Pointer(&b.woken)), futexWait, 0, 0, 0, 0)
	}
}

func (b *bed) wake() {
	b.woken.Store(1)
	syscall.Syscall6(syscall.SYS_FUTEX, uintptr(unsafe.Pointer(&b.woken)), futexWake, 1, 0, 0, 0)
}
