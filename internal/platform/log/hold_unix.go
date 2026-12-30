//go:build unix

package log

import (
	"os"
	"syscall"
)

// hold marks a file as that of this process. It fails only when another process has done so and still runs.
func hold(f *os.File) bool {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != syscall.EWOULDBLOCK
}
