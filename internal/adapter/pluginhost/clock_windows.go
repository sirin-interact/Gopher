package pluginhost

import (
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// time.Now advances in steps of about half a millisecond here, too coarse to bound a spin.
var (
	counter   = windows.NewLazySystemDLL("kernel32.dll").NewProc("QueryPerformanceCounter").Addr()
	frequency = ticksPerSecond()
)

func ticksPerSecond() (n int64) {
	windows.NewLazySystemDLL("kernel32.dll").NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&n)))
	return n
}

func now() time.Duration {
	var n int64
	syscall.SyscallN(counter, uintptr(unsafe.Pointer(&n)))
	return time.Duration(n/frequency*1e9 + n%frequency*1e9/frequency)
}
