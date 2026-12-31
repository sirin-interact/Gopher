//go:build unix

package proc

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"syscall"
)

const killedCode = 128 + int(syscall.SIGKILL)

func exitOf(s *os.ProcessState) Exit {
	if w, ok := s.Sys().(syscall.WaitStatus); ok && w.Signaled() {
		return Exit{Code: 128 + int(w.Signal()), Signal: w.Signal().String()}
	}
	return Exit{Code: s.ExitCode()}
}

// Privileged reports whether this process may do anything to the machine.
func Privileged() bool { return os.Geteuid() == 0 }

// MayWrite tells what keeps this process from changing a file or a folder that is there.
func MayWrite(path string) error {
	const write = 2
	if err := syscall.Access(path, write); errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS) {
		return err
	}
	return nil
}

// Leave starts a program that goes on when this process ends.
func Leave(path string, args ...string) error { return exec.Command(path, args...).Start() }
