//go:build unix

package network

import (
	"syscall"

	"golang.org/x/sys/unix"
)

func prepareSocket(syscall.RawConn) error { return nil }

// sendNow returns how much the system took without waiting.
func sendNow(fd uintptr, b []byte) (int, error) {
	for {
		switch n, err := unix.Write(int(fd), b); err {
		case nil:
			return n, nil
		case unix.EAGAIN:
			return 0, nil
		case unix.EINTR:
		default:
			return 0, err
		}
	}
}
