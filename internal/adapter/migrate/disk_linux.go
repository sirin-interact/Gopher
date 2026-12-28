package migrate

import (
	"os"

	"golang.org/x/sys/unix"
)

// syncEach is false because syncFolder gets everything onto the device at once.
const syncEach = false

func syncFolder(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return unix.Syncfs(int(f.Fd()))
}
