//go:build unix

package native

import (
	"time"

	"golang.org/x/sys/unix"
)

// processTime is how long the processors have worked for us.
func processTime() time.Duration {
	var u unix.Rusage
	if unix.Getrusage(unix.RUSAGE_SELF, &u) != nil {
		return 0
	}
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}

func maxFiles() int64 {
	var l unix.Rlimit
	if unix.Getrlimit(unix.RLIMIT_NOFILE, &l) != nil {
		return -1
	}
	return int64(l.Cur)
}
