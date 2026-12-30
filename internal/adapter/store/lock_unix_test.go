//go:build unix

package store

import (
	"testing"

	"golang.org/x/sys/unix"
)

// TestLockGoesWithItsOwner: a program that is just being started has all files of this one for a moment, and so the lock as well.
func TestLockGoesWithItsOwner(t *testing.T) {
	dir := t.TempDir()
	lock, err := lockFolder(dir)
	must(t, err)
	raw, err := lock.SyscallConn()
	must(t, err)
	child := -1
	must(t, raw.Control(func(fd uintptr) { child, err = unix.Dup(int(fd)) }))
	must(t, err)
	defer unix.Close(child)
	must(t, lock.Close())
	again, err := lockFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	must(t, again.Close())
}
