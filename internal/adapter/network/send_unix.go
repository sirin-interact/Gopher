//go:build linux || darwin

package network

import (
	"syscall"

	"golang.org/x/sys/unix"
)

const mostUnsent = 128 << 10

// prepareSocket keeps the system from hiding megabytes of old ticks. Some sandboxes lack the option and hide them all the same.
func prepareSocket(raw syscall.RawConn) error {
	return raw.Control(func(fd uintptr) {
		unix.SetsockoptInt(int(fd), unix.IPPROTO_TCP, unix.TCP_NOTSENT_LOWAT, mostUnsent)
	})
}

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
