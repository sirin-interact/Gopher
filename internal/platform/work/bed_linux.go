package work

import (
	"time"

	"golang.org/x/sys/unix"
)

const (
	// Rising is how long before their work workers have to be woken.
	Rising = 100 * time.Microsecond
	// Patience is how long workers without work stay awake.
	Patience = 50 * time.Microsecond
)

// yield lets a worker go on that has work but shares its processor with one that only spins. Without that it would wait for
// up to a millisecond.
func yield() { unix.RawSyscall(unix.SYS_SCHED_YIELD, 0, 0, 0) }

var knock = [8]byte{1}

// bed is where one worker sleeps. The runtime wakes goroutines one after the other, which takes 340 us for 23 of them.
// Threads that wait in the kernel are all awake after 90 us.
type bed struct {
	door  int
	count [8]byte
	woken chan struct{} // when there is no door left
}

func (b *bed) prepare() {
	door, err := unix.Eventfd(0, unix.EFD_CLOEXEC)
	if err != nil {
		door, b.woken = -1, make(chan struct{}, 1)
	}
	b.door = door
}

func (b *bed) sleep() {
	if b.door < 0 {
		<-b.woken
		return
	}
	for {
		if _, err := unix.Read(b.door, b.count[:]); err != unix.EINTR {
			return
		}
	}
}

func (b *bed) wake() {
	if b.door < 0 {
		b.woken <- struct{}{}
		return
	}
	for {
		if _, err := unix.Write(b.door, knock[:]); err != unix.EINTR {
			return
		}
	}
}

func (b *bed) close() {
	if b.door >= 0 {
		unix.Close(b.door)
	}
}
