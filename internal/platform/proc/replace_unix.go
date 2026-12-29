//go:build unix

package proc

import (
	"os"
	"syscall"
)

// Replace runs a program in the place of this one, with its process id, terminal and service. It returns only if that fails.
func Replace(path string, args []string) (code int, err error) {
	return 1, syscall.Exec(path, append([]string{path}, args...), os.Environ())
}

// OwnsWindow is false because terminals keep their text here.
func OwnsWindow() bool { return false }
