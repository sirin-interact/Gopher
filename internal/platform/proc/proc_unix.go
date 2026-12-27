//go:build unix

package proc

import (
	"os"
	"syscall"
)

func exitOf(s *os.ProcessState) Exit {
	if w, ok := s.Sys().(syscall.WaitStatus); ok && w.Signaled() {
		return Exit{Code: 128 + int(w.Signal()), Signal: w.Signal().String()}
	}
	return Exit{Code: s.ExitCode()}
}
