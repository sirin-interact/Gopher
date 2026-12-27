package provision

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

var errLocked = errors.New("locked by another process")

const lockPoll = 200 * time.Millisecond

// lock yields held = false on file systems without locks. Work may then be done twice, but results are still renamed into place.
func lock(ctx context.Context, path string, onWait func()) (release func(), held bool, err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, false, fmt.Errorf("create cache: %w", err)
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, false, fmt.Errorf("create cache: %w", err)
	}
	for waited := false; ; waited = true {
		err := tryLock(f)
		if err == nil {
			return func() { _ = f.Close() }, true, nil
		}
		if !errors.Is(err, errLocked) {
			_ = f.Close()
			return func() {}, false, nil
		}
		if !waited {
			onWait()
		}
		select {
		case <-ctx.Done():
			_ = f.Close()
			return nil, false, ctx.Err()
		case <-time.After(lockPoll):
		}
	}
}
