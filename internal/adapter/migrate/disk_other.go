//go:build !linux

package migrate

import (
	"errors"
	"os"
)

const syncEach = true

// syncFolder skips what copy has written to the device already.
func syncFolder(dir string) error {
	files, err := list(dir)
	if err != nil {
		return err
	}
	for _, f := range files.without(isRegion) {
		opened, err := os.OpenFile(f.path, os.O_RDWR, 0)
		if err != nil {
			return err
		}
		if err := errors.Join(opened.Sync(), opened.Close()); err != nil {
			return err
		}
	}
	return nil
}
