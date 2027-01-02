package shm

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func create(_ string, size int) (*Region, error) {
	fd, err := unix.MemfdCreate("gopher", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), "gopher")
	for err = unix.EINTR; err == unix.EINTR; {
		err = unix.Ftruncate(fd, int64(size))
	}
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	// A child that shortens the file would end this process with a bus error. Without the seals everything else still works.
	_, _ = unix.FcntlInt(uintptr(fd), unix.F_ADD_SEALS, unix.F_SEAL_SHRINK|unix.F_SEAL_GROW|unix.F_SEAL_SEAL)
	mem, err := unix.Mmap(fd, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return &Region{
		mem:   mem,
		name:  "/proc/self/fd/3",
		files: []*os.File{f},
		claim: func(offset, size int) (err error) {
			for err = unix.EINTR; err == unix.EINTR; {
				err = unix.Fallocate(fd, 0, int64(offset), int64(size))
			}
			return err
		},
		free: func() error { return errors.Join(unix.Munmap(mem), f.Close()) },
	}, nil
}
