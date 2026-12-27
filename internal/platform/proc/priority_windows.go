package proc

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// Prefer lets this process run before others that keep the processors busy. A priority that somebody has chosen for it stays.
func Prefer() error {
	self := windows.CurrentProcess()
	class, err := windows.GetPriorityClass(self)
	if err == nil && class == windows.NORMAL_PRIORITY_CLASS {
		err = windows.SetPriorityClass(self, windows.ABOVE_NORMAL_PRIORITY_CLASS)
	}
	if err != nil {
		return fmt.Errorf("raise the priority: %w", err)
	}
	return nil
}
