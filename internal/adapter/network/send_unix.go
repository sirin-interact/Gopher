//go:build linux || darwin

package network

import (
	"math"
	"syscall"

	"golang.org/x/sys/unix"
)

const (
	refused       = unix.ECONNREFUSED
	reset         = unix.ECONNRESET
	cutOff        = unix.EPIPE
	mostUnsent    = 128 << 10
	filesOfServer = 256 // for worlds, logs and everything else that is not a connection
)

// maxConnections keeps files for the server itself, because it could not save the worlds without them.
func maxConnections() int64 {
	var files unix.Rlimit
	if unix.Getrlimit(unix.RLIMIT_NOFILE, &files) != nil || files.Cur > math.MaxInt32 {
		return math.MaxInt64
	}
	most := int64(files.Cur)
	return max(most-filesOfServer, most/2)
}

func patient(s Socket) Socket { return s }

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
