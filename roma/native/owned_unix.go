//go:build unix

package native

import (
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/sirin-interact/gopher/roma/vm"
)

func hangUp(fd int)               { unix.Shutdown(fd, unix.SHUT_RDWR) }
func endProcess(pid int)          { syscall.Kill(pid, syscall.SIGKILL) }
func closeLeft(fd int)            { unix.Close(fd) }
func opened(t *vm.Thread, fd int) { ofVM(t.VM).has(fd, isFile) }

// connected is opened for a socket.
func connected(t *vm.Thread, fd int) { ofVM(t.VM).has(fd, isSocket) }

// piped is opened for a pipe.
func piped(t *vm.Thread, fd int) { ofVM(t.VM).has(fd, isPipe) }

// untilReadable waits for a pipe to have something, as nothing wakes who waits in a read.
func untilReadable(t *vm.Thread, fd int) {
	o := ofVM(t.VM)
	o.mu.Lock()
	k := o.files[fd]
	o.mu.Unlock()
	if k != isPipe && fd != 0 {
		return
	}
	if f, err := unix.FcntlInt(uintptr(fd), unix.F_GETFL, 0); err == nil && f&unix.O_NONBLOCK == 0 {
		pollAll(t, []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}, -1)
	}
}

func closeFile(t *vm.Thread, fd int) error {
	ofVM(t.VM).loses(fd)
	return unix.Close(fd)
}

// slice is how long a thread waits in the system at once, in milliseconds. Between two of them it sees when the VM ends.
const slice = 500

// pollAll is the call of the system. It waits for ever with ms below 0.
func pollAll(t *vm.Thread, p []unix.PollFd, ms int64) (n int, err error) {
	waits(t, ms, func(ms int) bool {
		n, err = unix.Poll(p, ms)
		return n != 0 || err != nil
	})
	return n, err
}

// waits calls f with parts of a time until it reports true.
func waits(t *vm.Thread, ms int64, f func(ms int) bool) {
	t.Block(func() {
		for !t.VM.Killed() {
			part := ms
			if ms < 0 || ms > slice {
				part = slice
			}
			if f(int(part)) {
				return
			}
			if ms >= 0 {
				if ms -= part; ms == 0 {
					return
				}
			}
		}
	})
}
