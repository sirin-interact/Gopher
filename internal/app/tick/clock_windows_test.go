package tick

import (
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	counter  = kernel32.NewProc("QueryPerformanceCounter")
	perTick  = func() time.Duration {
		var f int64
		kernel32.NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&f)))
		return time.Duration(int64(time.Second) / f)
	}()
)

func preciseNow() time.Duration {
	var c int64
	syscall.SyscallN(counter.Addr(), uintptr(unsafe.Pointer(&c)))
	return time.Duration(c) * perTick
}
