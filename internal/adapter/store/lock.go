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
func lockFolder(dir string) (*os.File, error) {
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
	return f, nil
}
