package native

import "golang.org/x/sys/unix"

// threadTime is the current thread of the system and the nanoseconds for which it has run.
func threadTime() (id, nanos int64) {
	var s unix.Timespec
	unix.ClockGettime(unix.CLOCK_THREAD_CPUTIME_ID, &s)
	return int64(unix.Gettid()), s.Nano()
}
