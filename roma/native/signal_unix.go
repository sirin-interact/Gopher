//go:build unix

package native

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// reserved are signals that programs cannot have, because the VM uses them or nobody can.
var reserved = []syscall.Signal{syscall.SIGQUIT, syscall.SIGKILL, syscall.SIGSTOP, syscall.SIGILL, syscall.SIGFPE, syscall.SIGSEGV}

var atStart = []syscall.Signal{syscall.SIGBUS, syscall.SIGPIPE, syscall.SIGUSR2}

func signalNumber(name string) int { return int(unix.SignalNum("SIG" + name)) }

func raise(n int) { syscall.Kill(os.Getpid(), syscall.Signal(n)) }
