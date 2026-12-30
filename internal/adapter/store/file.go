package store

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/klauspost/compress/gzip"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

// ErrCorrupted marks a file that cannot be read. A copy of it was kept, so it may be overwritten.
var ErrCorrupted = errors.New("corrupted")

const largest = 256 << 20

// replaceFile replaces the content of a file in one step. With old, the content before is kept under that name.
func replaceFile(name, old string, content []byte) error {
	if old == "" {
		if target, err := filepath.EvalSymlinks(name); err == nil {
			name = target // servers share their lists through links
		}
	}
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	temp := name + ".tmp"
	if err := writeFile(temp, content); err != nil {
		_ = os.Remove(temp)
		if old == "" && (errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS)) {
			return overwrite(name, content, err)
		}
		return err
	}
	if old != "" {
		if err := keepAs(name, old); err != nil && !errors.Is(err, fs.ErrNotExist) {
			_ = os.Remove(temp)
			return err
		}
	}
	if err := rename(temp, name); err != nil {
		if old == "" && errors.Is(err, syscall.EBUSY) {
			err = overwrite(name, content, err)
		}
		_ = os.Remove(temp)
		return err
	}
	return syncDir(filepath.Dir(name))
}

// overwrite is for a file that is mounted alone into a container, so that no other can take its place. It never leaves an empty one behind.
func overwrite(name string, content []byte, cause error) (err error) {
	f, err := os.OpenFile(name, os.O_WRONLY, 0)
	if err != nil {
		return errors.Join(cause, err)
	}
	_, err = f.WriteAt(content, 0)
	if err == nil {
		err = f.Truncate(int64(len(content)))
	}
	return errors.Join(err, f.Sync(), f.Close())
}

// locked returns an error for a file that its owner has made read-only. Another one could take its place all the same.
func locked(name string) error {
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

// dropUnfinished deletes what a process that was killed has begun to write. Nobody may write to the folders meanwhile.
func dropUnfinished(folders ...string) {
	for _, folder := range folders {
		files, err := os.ReadDir(folder)
		if err != nil {
			continue
		}
		for _, f := range files {
			name, unfinished := strings.CutSuffix(f.Name(), ".tmp")
			if ext := filepath.Ext(name); unfinished && (ext == ".dat" || ext == ".dat_old" || ext == ".json") && f.Type().IsRegular() {
				_ = os.Remove(filepath.Join(folder, f.Name()))
			}
		}
	}
}

func writeFile(name string, content []byte) (err error) {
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
	return f.Sync()
}

// keepAs gives a file a second name. File systems without links lose the first one until the new content is in place.
func keepAs(name, old string) error {
	link := old + ".tmp"
	_ = os.Remove(link)
	if err := os.Link(name, link); err != nil {
		return rename(name, old)
	}
	return rename(link, old)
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

// syncDir makes renamed files survive a power loss. Windows does that by itself.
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

// keepCorrupted copies a file next to itself as name_corrupted_<time>.ext, once for the same content.
func keepCorrupted(name string, content []byte) error {
	dir, base := filepath.Split(name)
	ext := filepath.Ext(base)
	prefix := strings.TrimSuffix(base, ext) + "_corrupted_"
	others, err := os.ReadDir(filepath.Clean(dir))
	if err != nil {
		return err
	}
	for _, other := range others {
		if !strings.HasPrefix(other.Name(), prefix) {
			continue
		}
		if kept, err := os.ReadFile(filepath.Join(dir, other.Name())); err == nil && bytes.Equal(kept, content) {
			return nil
		}
	}
	at := time.Now().UnixMilli()
	copyName := func() string { return fmt.Sprintf("%s%d%s", prefix, at, ext) }
	for slices.ContainsFunc(others, func(other fs.DirEntry) bool { return other.Name() == copyName() }) {
		at++
	}
	return replaceFile(filepath.Join(dir, copyName()), "", content)
}

// readNBT reads a compressed file, which must have the compound need unless that is "". A damaged one is copied and reported as ErrCorrupted.
func readNBT(name, need string) (*nbt.Compound, error) {
	content, err := readFile(name)
	if err != nil {
		return nil, err
	}
	c, err := parseNBT(content)
	if _, ok := c.Compound(need); err == nil && need != "" && !ok {
		err = fmt.Errorf("no %s in it", need)
	}
	if err == nil {
		return c, nil
	}
	if err := keepCorrupted(name, content); err != nil {
		return nil, fmt.Errorf("%s cannot be read, and copying it failed: %w", name, err)
	}
	return nil, fmt.Errorf("%s is %w: %w", name, ErrCorrupted, err)
}

// readOrRestore puts name_old in place of a missing or damaged file at once, because the next save would replace the only good copy.
func readOrRestore(name, need string, l log.Logger) (*nbt.Compound, error) {
	c, err := readNBT(name, need)
	if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, ErrCorrupted) {
		return c, err
	}
	old, oldErr := readNBT(name+"_old", need)
	switch {
	case oldErr == nil:
	case errors.Is(err, fs.ErrNotExist):
		return nil, oldErr
	default:
		return nil, err
	}
	l.Warnf("Using %s_old, the save before the last one: %v", name, err)
	if err := writeNBT(name, "", old); err != nil {
		return nil, fmt.Errorf("restore %s: %w", name, err)
	}
	return old, nil
}

func parseNBT(content []byte) (*nbt.Compound, error) {
	if bytes.HasPrefix(content, []byte{0x1F, 0x8B}) {
		r, err := gzip.NewReader(bytes.NewReader(content))
		if err != nil {
			return nil, err
		}
		if content, err = io.ReadAll(io.LimitReader(r, largest)); err != nil {
			return nil, err
		}
	}
	_, c, err := nbt.Decode(content)
	return c, err
}

func writeNBT(name, old string, root *nbt.Compound) error {
	content, err := packNBT(root)
	if err != nil {
		return err
	}
	return replaceFile(name, old, content)
}

func packNBT(root *nbt.Compound) ([]byte, error) {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write(nbt.Encode(nil, "", root)); err != nil {
		return nil, err
	}
	err := w.Close()
	return b.Bytes(), err
}

// exists is also true for a file that the system does not show, so that nothing is created in its place.
// Linux has an error of its own for what would be below a file.
func exists(name string) bool {
	_, err := os.Stat(name)
	return !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR)
}
