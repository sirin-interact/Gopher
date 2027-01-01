package native

import (
	"time"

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
