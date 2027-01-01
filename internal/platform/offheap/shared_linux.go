//go:build !arenaheap

package offheap

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"sync"

	"golang.org/x/sys/unix"
)

var (
	overcommit = "/proc/sys/vm/overcommit_memory"
	release    = func() string {
		var name unix.Utsname
		_ = unix.Uname(&name)
		return unix.ByteSliceToString(name.Release[:])
	}
)

// create makes memory without a name. The second file is another look at it that cannot be written to.
func create(size int64) (writable, readable *os.File, err error) {
	// Shared memory is only counted when somebody touches it, and then it is too late for an error.
	switch mode, _ := os.ReadFile(overcommit); {
	case bytes.HasPrefix(mode, []byte("2")):
		return nil, nil, errors.New("with vm.overcommit_memory=2 the server would crash when no memory is left")
	case !bytes.HasPrefix(mode, []byte("1")) && refusesPages(release()):
		return nil, nil, errors.New("before Linux 5.2 the server could crash when no memory is left")
	}
	fd, err := unix.MemfdCreate("gopher-worlds", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	if err != nil {
		return nil, nil, err
	}
	writable = os.NewFile(uintptr(fd), "gopher-worlds")
	if err = writable.Truncate(size); err == nil {
		readable, err = os.Open(fmt.Sprintf("/proc/self/fd/%d", fd))
	}
	if err != nil {
		return nil, nil, errors.Join(err, writable.Close())
	}
	// Who can read it can also open it again for writing. That takes intent, but shortening it would end this process with a bus
	// error. Without the seals everything else still works.
	_, _ = unix.FcntlInt(uintptr(fd), unix.F_ADD_SEALS, unix.F_SEAL_SHRINK|unix.F_SEAL_GROW|unix.F_SEAL_SEAL)
	return writable, readable, nil
}

// refusesPages reports whether a kernel may refuse a page of shared memory that somebody touches although it still has some. Linux 5.2 has
// ended that.
func refusesPages(release string) bool {
	var major, minor int
	_, err := fmt.Sscanf(release, "%d.%d", &major, &minor)
	return err == nil && (major < 5 || major == 5 && minor < 2)
}

// hugeAlways is whether the system wants huge pages for everything. By itself it only does so for private memory.
var hugeAlways = sync.OnceValue(func() bool {
	setting, _ := os.ReadFile("/sys/kernel/mm/transparent_hugepage/enabled")
	return bytes.Contains(setting, []byte("[always]"))
})

// keepOutOfDumps is for core dumps of this process. Linux would fill every hole in shared memory to write it into them, up to the limit
// of the arena, also where nobody may read.
func keepOutOfDumps(b []byte) { _ = unix.Madvise(b, unix.MADV_DONTDUMP) }

func taken([]byte) {}

func wantsHuge() bool { return hugeAlways() }

// enlarge asks for a huge page where private memory would have got one. Kernels before 6.1 cannot do that. The kernel may have to
// move other memory out of the way first.
func enlarge(slab []byte) bool {
	// Others already write to the rest of the slab. When they get a page meanwhile the kernel wants to be asked again, whatever it has.
	err := unix.EAGAIN
	for try := 0; try < 3 && err == unix.EAGAIN; try++ {
		err, _ = unix.Madvise(slab, unix.MADV_COLLAPSE).(unix.Errno)
	}
	return err == 0 || err == unix.EAGAIN
}

// giveBack makes a hole in the memory, for everybody who has mapped it. It reads as zero there.
func giveBack(b []byte) error { return unix.Madvise(b, unix.MADV_REMOVE) }
