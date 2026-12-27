package helper

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// yield has the system prefer everybody else, first of all the tick.
func yield(pid int) error {
	p, err := windows.OpenProcess(windows.PROCESS_SET_INFORMATION, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("lower priority: %w", err)
	}
	defer windows.CloseHandle(p)
	if err := windows.SetPriorityClass(p, windows.BELOW_NORMAL_PRIORITY_CLASS); err != nil {
		return fmt.Errorf("lower priority: %w", err)
	}
	return nil
}
