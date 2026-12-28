package store

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const lockedEnv = "GOPHER_TEST_STORE_LOCKED"

// TestLockedElsewhere is the other process of TestLockOutlivesOtherFiles.
func TestLockedElsewhere(t *testing.T) {
	dir := os.Getenv(lockedEnv)
	if dir == "" {
		t.Skip("only runs as a child process")
	}
	if _, err := lockFolder(dir); !errors.Is(err, ErrLocked) {
		t.Errorf("a folder in use: %v", err)
	}
}

func TestLockOutlivesOtherFiles(t *testing.T) {
	if testing.Short() {
		t.Skip("starts processes")
	}
	dir := t.TempDir()
	refused := func() bool {
		cmd := exec.Command(os.Args[0], "-test.run=^TestLockedElsewhere$")
		cmd.Env = append(os.Environ(), lockedEnv+"="+dir)
		return cmd.Run() == nil
	}
	lock, err := lockFolder(dir)
	must(t, err)
	if _, err := lockFolder(dir); !errors.Is(err, ErrLocked) {
		t.Errorf("locked twice: %v", err)
	}
	f, err := os.Open(filepath.Join(dir, "session.lock"))
	must(t, err)
	must(t, f.Close())
	if !refused() {
		t.Error("another process took the lock")
	}
	must(t, lock.Close())
	if refused() {
		t.Error("the lock was not given back")
	}
}
