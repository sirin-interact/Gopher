package proc

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var processMemory = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

// memoryCounters is PROCESS_MEMORY_COUNTERS.
type memoryCounters struct {
	size, faults                                                               uint32
	peakWorkingSet, workingSet                                                 uintptr
	peakPagedPool, pagedPool, peakNonPagedPool, nonPagedPool, pages, mostPages uintptr
}

// UsageOf asks the system about a process of the same user.
func UsageOf(pid int) (u Usage, err error) {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return u, fmt.Errorf("proc: open process %d: %w", pid, err)
	}
	defer windows.CloseHandle(handle)
	var created, ended, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(handle, &created, &ended, &kernel, &user); err != nil {
		return u, fmt.Errorf("proc: times of process %d: %w", pid, err)
	}
	hundreds := func(t windows.Filetime) time.Duration {
		return time.Duration(int64(t.HighDateTime)<<32|int64(t.LowDateTime)) * 100
	}
	u.CPU = hundreds(kernel) + hundreds(user)
	counters := memoryCounters{size: uint32(unsafe.Sizeof(memoryCounters{}))}
	if ok, _, err := processMemory.Call(uintptr(handle), uintptr(unsafe.Pointer(&counters)), uintptr(counters.size)); ok == 0 {
		return u, fmt.Errorf("proc: memory of process %d: %w", pid, err)
	}
	u.Memory = int64(counters.workingSet)
	return u, nil
}
