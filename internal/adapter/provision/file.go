package provision

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// errContent marks a file whose content is not the pinned one.
var errContent = errors.New("unexpected content")

func (d digest) check(r io.Reader) error {
	short, long := sha1.New(), sha256.New()
	sums := []io.Writer{io.Discard}
	if d.sha1 != "" {
		sums = append(sums, short)
	}
	if d.sha256 != "" {
		sums = append(sums, long)
	}
	size, err := io.Copy(io.MultiWriter(sums...), r)
	if err != nil {
		return err
	}
	if d.size > 0 && size != d.size {
		return fmt.Errorf("%w: %d bytes instead of %d", errContent, size, d.size)
	}
	if got := hex.EncodeToString(long.Sum(nil)); d.sha256 != "" && got != d.sha256 {
		return fmt.Errorf("%w: sha256 is %s instead of %s", errContent, got, d.sha256)
	}
	if got := hex.EncodeToString(short.Sum(nil)); d.sha1 != "" && got != d.sha1 {
		return fmt.Errorf("%w: sha1 is %s instead of %s", errContent, got, d.sha1)
	}
	return nil
}

func (d digest) checkFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := d.check(f); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func writeFile(path string, content io.Reader) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
	}()
	if _, err := io.Copy(f, content); err != nil {
		return err
	}
	return f.Sync()
}

func copyVerified(from, to string, want digest) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := writeFile(to, in); err != nil {
		return err
	}
	return want.checkFile(to)
}

// place renames from to to, or accepts what another process has put there. Virus scanners make the first tries fail on Windows.
func place(from, to string, good func() error) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	for wait := 10 * time.Millisecond; ; wait *= 2 {
		err := os.Rename(from, to)
		if err == nil || good != nil && good() == nil {
			return nil
		}
		if wait > time.Second || errors.Is(err, os.ErrNotExist) {
			return err
		}
		time.Sleep(wait)
	}
}
