// Package filesys holds what every part of the server needs that keeps files.
package filesys

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"runtime"
	"syscall"
	"time"
)

// Patiently tries for a while on Windows, where a file that somebody has open for a moment cannot be replaced or read.
func Patiently(try func() error) error {
	for wait := time.Millisecond; ; wait *= 2 {
		err := try()
		if err == nil || runtime.GOOS != "windows" || wait > time.Second || errors.Is(err, fs.ErrNotExist) {
			return err
		}
		time.Sleep(wait)
	}
}

// Rename is os.Rename with patience.
func Rename(from, to string) error {
	return Patiently(func() error { return os.Rename(from, to) })
}

// Read is os.ReadFile with patience.
func Read(name string) (content []byte, err error) {
	err = Patiently(func() (err error) {
		content, err = os.ReadFile(name)
		return err
	})
	return content, err
}

const largestPacked = 256 << 20 // bytes of one file in an archive

// ReadPacked is fs.ReadFile for archives. What a damaged one says about the size of a file must not take all memory.
func ReadPacked(files fs.FS, name string) ([]byte, error) {
	f, err := files.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var content bytes.Buffer
	if about, err := f.Stat(); err == nil {
		content.Grow(int(min(max(about.Size(), 0), 1<<20)) + bytes.MinRead)
	}
	if _, err := content.ReadFrom(io.LimitReader(f, largestPacked+1)); err != nil {
		return nil, err
	}
	if content.Len() > largestPacked {
		return nil, fmt.Errorf("%s is larger than %d MiB", name, largestPacked>>20)
	}
	return content.Bytes(), nil
}

// Write replaces the content of a file in place. With durable it returns when that is on the device.
func Write(name string, content []byte, durable bool) (err error) {
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
	}()
	if _, err := f.Write(content); err != nil {
		return err
	}
	if durable {
		return f.Sync()
	}
	return nil
}

// Resemble gives a file or folder the owner, the group and the rights of another one, and those in least as well. File systems and systems
// that do not know or allow that leave it as it is.
func Resemble(name, other string, least fs.FileMode) {
	about, err := os.Stat(other)
	if err != nil {
		return
	}
	handOver(name, about)
	_ = os.Chmod(name, about.Mode()&(fs.ModePerm|fs.ModeSetgid|fs.ModeSticky)|least) // last, because another owner takes some of them away
}

// SyncDir makes new and renamed files of a folder survive a power loss. Windows does that by itself.
func SyncDir(name string) error {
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

// Locked returns an error for a file that its owner has made read-only. Another one could take its place all the same.
func Locked(name string) error {
	about, err := os.Stat(name)
	if err != nil || about.Mode().Perm()&0o222 != 0 {
		return nil
	}
	f, err := os.OpenFile(name, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	return f.Close()
}

// Exists is also true for a file that the system does not show, so that nothing is created in its place.
// Linux has an error of its own for what would be below a file.
func Exists(name string) bool {
	_, err := os.Stat(name)
	return !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR)
}
