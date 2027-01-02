//go:build unix

package platform

import "golang.org/x/sys/unix"

func mmapWritableCode(size int) ([]byte, error) {
	return unix.Mmap(-1, 0, size, unix.PROT_READ|unix.PROT_WRITE|unix.PROT_EXEC, unix.MAP_ANON|unix.MAP_PRIVATE)
}

func munmapCodeSegment(code []byte) error {
	return unix.Munmap(code)
}

// MprotectCodeSegment is like unix.Mprotect with RX permission.
func MprotectCodeSegment(b []byte) (err error) {
	if codes.has(b) {
		return nil
	}
	return unix.Mprotect(b, unix.PROT_READ|unix.PROT_EXEC)
}
