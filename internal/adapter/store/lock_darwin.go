package store

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// ofdSetLock is F_OFD_SETLK of macOS, which x/sys does not name.
const ofdSetLock = 90

// tryLock uses a lock of the open file, as on Linux. Network folders only have locks of the process.
func tryLock(f *os.File) error {
	lock := unix.Flock_t{Type: unix.F_WRLCK}
	err := unix.FcntlFlock(f.Fd(), ofdSetLock, &lock)
	if errors.Is(err, unix.ENOTSUP) {
		err = unix.FcntlFlock(f.Fd(), unix.F_SETLK, &lock)
	}
	if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EACCES) {
		return ErrLocked
	}
	return err
}
