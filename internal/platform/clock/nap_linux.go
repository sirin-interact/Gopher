package clock

import (
	"syscall"
	"time"
)

// Nap sleeps for a time too short for the timers of the runtime, which are up to a millisecond late. It may return early.
var Nap = func(d time.Duration) {
	t := syscall.NsecToTimespec(int64(d))
	syscall.Nanosleep(&t, nil)
}
