package anvil

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

type file interface {
	io.ReaderAt
	io.WriterAt
	Sync() error
	Close() error
}

// disk is where region files live. Tests replace it to cut its writes at every point.
type disk interface {
	// open returns the file and its size. Without create a missing file is fs.ErrNotExist.
	open(name string, create bool) (file, int64, error)
	read(name string) ([]byte, error)
	replace(name string, data []byte, durable bool) error
	remove(name string) error
	mkdir(name string) error
	// list returns the names of what is in a folder, none when it does not exist.
	list(dir string) ([]string, error)
	// number is that of filesys.Number.
	number(name string) (uint64, error)
}

type osDisk struct{}

func (osDisk) open(name string, create bool) (file, int64, error) {
	f, err := os.OpenFile(name, os.O_RDWR, 0)
	if create && errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			return nil, 0, err
		}
		if f, err = os.OpenFile(name, os.O_RDWR|os.O_CREATE, 0o644); err == nil {
			err = filesys.SyncDir(filepath.Dir(name))
		}
	}
	if err != nil {
		if f != nil {
			_ = f.Close()
		}
		return nil, 0, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, err
	}
	return f, info.Size(), nil
}

func (osDisk) read(name string) ([]byte, error) { return filesys.Read(name) }

func (osDisk) replace(name string, data []byte, durable bool) error {
	temp := name + ".tmp"
	if err := filesys.Write(temp, data, durable); err != nil {
		_ = os.Remove(temp)
		return err
	}
	filesys.Resemble(temp, name, 0)
	if err := filesys.Rename(temp, name); err != nil {
		_ = os.Remove(temp)
		return err
	}
	if durable {
		return filesys.SyncDir(filepath.Dir(name))
	}
	return nil
}

func (osDisk) mkdir(name string) error { return os.MkdirAll(name, 0o755) }

func (osDisk) number(name string) (uint64, error) { return filesys.Number(name) }

func (osDisk) list(dir string) (names []string, err error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names, err
}

func (osDisk) remove(name string) error {
	err := os.Remove(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
