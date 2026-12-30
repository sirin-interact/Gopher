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
	err := setLock(f, unix.F_WRLCK)
	if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EACCES) {
		return ErrLocked
	}
	return err
}

func unlock(f *os.File) error { return setLock(f, unix.F_UNLCK) }

func setLock(f *os.File, kind int16) error {
	lock := unix.Flock_t{Type: kind}
	err := unix.FcntlFlock(f.Fd(), ofdSetLock, &lock)
	if errors.Is(err, unix.ENOTSUP) {
		err = unix.FcntlFlock(f.Fd(), unix.F_SETLK, &lock)
	}
	return err
}
