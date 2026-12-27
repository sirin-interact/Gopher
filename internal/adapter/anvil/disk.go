package anvil

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"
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
}

type osDisk struct{}

func (osDisk) open(name string, create bool) (file, int64, error) {
	f, err := os.OpenFile(name, os.O_RDWR, 0)
	if create && errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			return nil, 0, err
		}
		if f, err = os.OpenFile(name, os.O_RDWR|os.O_CREATE, 0o644); err == nil {
			err = syncDir(filepath.Dir(name))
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

func (osDisk) read(name string) ([]byte, error) { return readFile(name) }

func (osDisk) replace(name string, data []byte, durable bool) error {
	temp := name + ".tmp"
	if err := writeFile(temp, data, durable); err != nil {
		_ = os.Remove(temp)
		return err
	}
	if err := rename(temp, name); err != nil {
		_ = os.Remove(temp)
		return err
	}
	if durable {
		return syncDir(filepath.Dir(name))
	}
	return nil
}

func (osDisk) remove(name string) error {
	err := os.Remove(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func writeFile(name string, data []byte, durable bool) (err error) {
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
	}()
	if _, err := f.Write(data); err != nil {
		return err
	}
	if durable {
		return f.Sync()
	}
	return nil
}

// patiently tries for a while on Windows, where a file that somebody has open for a moment cannot be replaced or read.
func patiently(try func() error) error {
	for wait := time.Millisecond; ; wait *= 2 {
		err := try()
		if err == nil || runtime.GOOS != "windows" || wait > time.Second || errors.Is(err, fs.ErrNotExist) {
			return err
		}
		time.Sleep(wait)
	}
}

func rename(from, to string) error {
	return patiently(func() error { return os.Rename(from, to) })
}

func readFile(name string) (content []byte, err error) {
	err = patiently(func() (err error) {
		content, err = os.ReadFile(name)
		return err
	})
	return content, err
}

// syncDir makes new and renamed files of a directory survive a power loss. Windows does that by itself.
func syncDir(name string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := os.Open(name)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
