package shm

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func create(_ string, size int) (*Region, error) {
	fd, err := unix.MemfdCreate("gopher", unix.MFD_CLOEXEC)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), "gopher")
	// Reserving the pages now turns a lack of memory into an error instead of a bus error later.
	if err := unix.Fallocate(fd, 0, 0, int64(size)); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	mem, err := unix.Mmap(fd, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}
	return &Region{
		mem:   mem,
		name:  "/proc/self/fd/3",
		files: []*os.File{f},
		free:  func() error { return errors.Join(unix.Munmap(mem), f.Close()) },
	}, nil
}
