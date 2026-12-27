//go:build unix && !linux

package shm

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func create(dir string, size int) (*Region, error) {
	f, err := os.CreateTemp(dir, "ring-*")
	if err != nil {
		return nil, err
	}
	remove := func() error { return os.Remove(f.Name()) }
	if err := f.Truncate(int64(size)); err != nil {
		return nil, errors.Join(err, f.Close(), remove())
	}
	mem, err := unix.Mmap(int(f.Fd()), 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return nil, errors.Join(err, f.Close(), remove())
	}
	return &Region{
		mem:    mem,
		name:   f.Name(),
		unlink: remove,
		free:   func() error { return errors.Join(unix.Munmap(mem), f.Close()) },
	}, nil
}
