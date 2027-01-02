package native

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// processTime is how long the processors have worked for us.
func processTime() time.Duration {
	var a, b, kernel, user windows.Filetime
	if windows.GetProcessTimes(windows.CurrentProcess(), &a, &b, &kernel, &user) != nil {
		return 0
	}
	n := func(f windows.Filetime) int64 { return int64(f.HighDateTime)<<32 | int64(f.LowDateTime) }
	return time.Duration((n(kernel) + n(user)) * 100)
}

func maxFiles() int64 { return 1 << 24 }

// threadTime is the current thread of the system and the nanoseconds for which it has run.
func threadTime() (id, nanos int64) {
	var a, b, kernel, user windows.Filetime
	h := windows.CurrentThread()
	r, _, _ := getThreadTimes.Call(uintptr(h), uintptr(unsafe.Pointer(&a)), uintptr(unsafe.Pointer(&b)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	if r == 0 {
		return 0, 0
	}
	n := func(f windows.Filetime) int64 { return int64(f.HighDateTime)<<32 | int64(f.LowDateTime) }
	return int64(windows.GetCurrentThreadId()), (n(kernel) + n(user)) * 100
}

var getThreadTimes = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetThreadTimes")
