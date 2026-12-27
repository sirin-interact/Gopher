package mem

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel             = windows.NewLazySystemDLL("kernel32.dll")
	globalMemoryStatus = kernel.NewProc("GlobalMemoryStatusEx")
	queryJob           = kernel.NewProc("QueryInformationJobObject")
)

// memoryStatus is MEMORYSTATUSEX.
type memoryStatus struct {
	length, load                                        uint32
	total, available                                    uint64
	totalPage, availablePage, totalVirtual, freeVirtual uint64
	extended                                            uint64
}

func detect() (Limit, error) {
	var status memoryStatus
	status.length = uint32(unsafe.Sizeof(status))
	if ok, _, err := globalMemoryStatus.Call(uintptr(unsafe.Pointer(&status))); ok == 0 {
		return Limit{}, fmt.Errorf("mem: GlobalMemoryStatusEx: %w", err)
	}
	var limit Limit
	limit.lower(int64(status.total), physical)
	limit.lower(jobLimit(), "job object")
	if limit.Source == physical {
		limit.lower(int64(status.available), available)
	}
	return limit, nil
}

// jobLimit returns 0 when this process is in no job or the job has no memory limit.
func jobLimit() int64 {
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	// windows.QueryInformationJobObject would let info move with the stack while the kernel fills it.
	ok, _, _ := queryJob.Call(0, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), 0)
	if ok == 0 || info.BasicLimitInformation.LimitFlags&windows.JOB_OBJECT_LIMIT_JOB_MEMORY == 0 {
		return 0
	}
	return int64(info.JobMemoryLimit)
}
