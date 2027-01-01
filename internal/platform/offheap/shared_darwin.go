//go:build !arenaheap

package offheap

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// create makes memory with a name for a moment, because only who opens it again can have a file that cannot be written to.
func create(size int64) (writable, readable *os.File, err error) {
	name, err := unix.BytePtrFromString(fmt.Sprintf("/gopher-%016x", rand.Uint64()))
	if err != nil {
		return nil, nil, err
	}
	// Such files are closed in child processes without being asked to.
	open := func(flags int) (*os.File, error) {
		fd, _, e := unix.Syscall(unix.SYS_SHM_OPEN, uintptr(unsafe.Pointer(name)), uintptr(flags), 0o600)
		if e != 0 {
			return nil, os.NewSyscallError("shm_open", e)
		}
		return os.NewFile(fd, "gopher-worlds"), nil
	}
	if writable, err = open(unix.O_RDWR | unix.O_CREAT | unix.O_EXCL); err != nil {
		return nil, nil, err
	}
	if err = writable.Truncate(size); err == nil {
		readable, err = open(unix.O_RDONLY)
	}
	if _, _, e := unix.Syscall(unix.SYS_SHM_UNLINK, uintptr(unsafe.Pointer(name)), 0, 0); e != 0 && err == nil {
		err = errors.Join(os.NewSyscallError("shm_unlink", e), readable.Close())
	}
	if err != nil {
		return nil, nil, errors.Join(err, writable.Close())
	}
	return writable, readable, nil
}

func keepOutOfDumps([]byte) {}

func taken(slab []byte) { _ = unix.Madvise(slab, unix.MADV_FREE_REUSE) }

// wantsHuge says no, because macOS has no huge pages for this.
func wantsHuge() bool { return false }

func enlarge([]byte) bool { return true }

// giveBack lets the system take the pages when it needs them. Until then they keep what was in them and still seem to belong to
// this process in some statistics, but macOS offers nothing better for shared memory.
func giveBack(b []byte) error { return unix.Madvise(b, unix.MADV_FREE_REUSABLE) }
