package store

import (
	"errors"
	"fmt"
	"io"
	"io/fs"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

// Lock keeps other servers out of the world in dir until it is closed. It fails when the world has links that are not allowed.
func Lock(dir string, links Links) (io.Closer, error) {
	if err := links.check(dir); err != nil {
		return nil, err
	}
	f, err := lockFolder(dir)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// ReadLevel returns the data of level.dat, or of the save before, without opening the world. It fails with fs.ErrNotExist when there is none.
func ReadLevel(dir string) (*nbt.Compound, error) {
	var errs []error
	for _, name := range []string{levelFile(dir), levelFile(dir) + "_old"} {
		root, err := ReadNBT(name)
		if data, ok := root.Compound("Data"); ok {
			return data, nil
		}
		if err == nil {
			err = errors.New("no Data in it")
		}
		if !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
		}
	}
	if len(errs) == 0 {
		return nil, fs.ErrNotExist
	}
	return nil, errors.Join(errs...)
}

// ReadNBT reads a compressed file and leaves a damaged one alone.
func ReadNBT(name string) (*nbt.Compound, error) {
	content, err := filesys.Read(name)
	if err != nil {
		return nil, err
	}
	return parseNBT(content)
}

// Rename also works on Windows while somebody looks into the file for a moment.
func Rename(from, to string) error { return filesys.Rename(from, to) }

// SyncDir makes renamed files in a folder survive a power loss.
func SyncDir(name string) error { return filesys.SyncDir(name) }
