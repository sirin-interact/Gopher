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
	class := uint32(windows.BELOW_NORMAL_PRIORITY_CLASS)
	if own, err := windows.GetPriorityClass(windows.CurrentProcess()); err == nil && (own == class || own == windows.IDLE_PRIORITY_CLASS) {
		class = windows.IDLE_PRIORITY_CLASS
	}
	if err := windows.SetPriorityClass(p, class); err != nil {
		return fmt.Errorf("lower priority: %w", err)
	}
	return nil
}
