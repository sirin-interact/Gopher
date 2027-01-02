//go:build unix

package mem

import (
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Reserve takes 4 GiB of addresses. They cost nothing until Commit.
func Reserve() (*Space, error) {
	p, err := unix.MmapPtr(-1, 0, nil, Size, unix.PROT_NONE, unix.MAP_PRIVATE|unix.MAP_ANON|unix.MAP_NORESERVE)
	if err != nil {
		return nil, err
	}
	return &Space{p}, nil
}

// Commit makes a part usable. It is zero unless it was committed before. Arguments are multiples of 64 KiB.
func (s *Space) Commit(from, size uint32) error {
	return unix.Mprotect(s.bytes(from, size), unix.PROT_READ|unix.PROT_WRITE)
}

// Decommit gives the memory of a part back. It is zero after the next Commit.
func (s *Space) Decommit(from, size uint32) error {
	_, err := unix.MmapPtr(-1, 0, unsafe.Add(s.base, uintptr(from)), uintptr(size), unix.PROT_NONE, unix.MAP_PRIVATE|unix.MAP_ANON|unix.MAP_NORESERVE|unix.MAP_FIXED)
	return err
}

// Forget gives the memory of a part back, which stays usable and is zero from then on.
func (s *Space) Forget(from, size uint32) error {
	if runtime.GOOS == "linux" {
		return unix.Madvise(s.bytes(from, size), unix.MADV_DONTNEED)
	}
	_, err := unix.MmapPtr(-1, 0, unsafe.Add(s.base, uintptr(from)), uintptr(size), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE|unix.MAP_ANON|unix.MAP_NORESERVE|unix.MAP_FIXED)
	return err
}

// Close ends the use of the space.
func (s *Space) Close() error { return unix.MunmapPtr(s.base, Size) }

func (s *Space) bytes(from, size uint32) []byte {
	return unsafe.Slice((*byte)(unsafe.Add(s.base, uintptr(from))), size)
}

// Pages returns zeros that the collector of Go knows nothing about. They cost memory when they are written.
func Pages(n uintptr) ([]byte, error) {
	return unix.Mmap(-1, 0, int(n), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE|unix.MAP_ANON|unix.MAP_NORESERVE)
}

// FreePages is the end of what Pages has returned.
func FreePages(b []byte) { unix.Munmap(b) }

// MapFile makes a file readable as memory. Nobody may write to it. end gives the memory back.
func MapFile(path string) (b []byte, end func() error, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	s, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	if s.Size() == 0 {
		return nil, func() error { return nil }, nil
	}
	if b, err = unix.Mmap(int(f.Fd()), 0, int(s.Size()), unix.PROT_READ, unix.MAP_PRIVATE); err != nil {
		return nil, nil, &os.PathError{Op: "map", Path: path, Err: err}
	}
	return b, func() error { return unix.Munmap(b) }, nil
}
