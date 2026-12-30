package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrLocked means that another server uses the world.
var ErrLocked = errors.New("the world is in use by another process")

// snowman is what vanilla writes into session.lock.
const snowman = "\u2603"

// lockFolder takes session.lock in the same way as Java does, so that Paper, vanilla and Gopher keep each other out.
func lockFolder(dir string) (*lockedFile, error) {
	name := filepath.Join(dir, "session.lock")
	f, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	if err := tryLock(f); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if _, err := f.WriteAt([]byte(snowman), 0); err != nil {
		_ = f.Close()
		return nil, err
	}
	return &lockedFile{f}, nil
}

// lockedFile is session.lock. Until a program that is just being started runs, it has the files of this one open too, and would
// keep the lock if closing the file here were all.
type lockedFile struct{ *os.File }

func (f *lockedFile) Close() error { return errors.Join(unlock(f.File), f.File.Close()) }
