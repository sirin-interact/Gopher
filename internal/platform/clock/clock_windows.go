package clock

import (
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// time.Now advances in steps of about a millisecond here, so the performance counter is read instead.
var (
	counter   uintptr
	frequency int64
	origin    int64
)

func init() {
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	kernel.NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&frequency)))
	counter = kernel.NewProc("QueryPerformanceCounter").Addr()
	origin = ticks()
}

func ticks() int64 {
	var n int64
	syscall.SyscallN(counter, uintptr(unsafe.Pointer(&n)))
	return n
}

func now() time.Duration { return scale(ticks()-origin, frequency) }

func scale(n, frequency int64) time.Duration {
	return time.Duration(n/frequency*1e9 + n%frequency*1e9/frequency)
}
