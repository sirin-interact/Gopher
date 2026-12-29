//go:build unix

package proc

import (
	"os"
	"os/exec"
	"syscall"
)

func exitOf(s *os.ProcessState) Exit {
	if w, ok := s.Sys().(syscall.WaitStatus); ok && w.Signaled() {
		return Exit{Code: 128 + int(w.Signal()), Signal: w.Signal().String()}
	}
	return Exit{Code: s.ExitCode()}
}

// Leave starts a program that goes on when this process ends.
func Leave(path string, args ...string) error { return exec.Command(path, args...).Start() }
