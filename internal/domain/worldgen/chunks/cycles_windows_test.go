package chunks_test

import (
	"syscall"
	"unsafe"
)

// Windows counts the processor cycles of a process. Unlike time they do not grow when other programs keep the processors busy.
func init() {
	self, err := syscall.GetCurrentProcess()
	if err != nil {
		return
	}
	query := syscall.NewLazyDLL("kernel32.dll").NewProc("QueryProcessCycleTime")
	cycles = func() (n uint64) {
		query.Call(uintptr(self), uintptr(unsafe.Pointer(&n)))
		return n
	}
}
