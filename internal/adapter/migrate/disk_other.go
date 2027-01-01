//go:build !linux

package migrate

import (
	"context"
	"errors"
	"os"
)

const syncEach = true

// syncFolder flushes the final versions of the converted files before the
// exchange. Linked regions are unchanged, copied regions were synced on copy.
func syncFolder(dir string) error {
	files, err := list(dir)
	if err != nil {
		return err
	}
	return files.without(isRegion).each(context.Background(), smallCopiers, func(f file) error {
		opened, err := os.OpenFile(f.path, os.O_RDWR, 0)
		if err != nil {
			return err
		}
		return errors.Join(opened.Sync(), opened.Close())
	})
}
