//go:build unix && !linux

package proc

import (
	"errors"
	"os"
	"runtime"
	"syscall"
	"time"
)

// UsageOf knows only this process here, and of its memory only what the Go heap takes.
func UsageOf(pid int) (u Usage, err error) {
	if pid != os.Getpid() {
		return u, errors.ErrUnsupported
	}
	var own syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &own); err != nil {
		return u, err
	}
	var heap runtime.MemStats
	runtime.ReadMemStats(&heap)
	return Usage{CPU: time.Duration(own.Utime.Nano() + own.Stime.Nano()), Memory: int64(heap.Sys - heap.HeapReleased)}, nil
}
