package store

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/klauspost/compress/gzip"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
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
	if err := filesys.Write(temp, content, true); err != nil {
		_ = os.Remove(temp)
		if old == "" && (errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS)) {
			return overwrite(name, content, err)
		}
		return err
	}
	filesys.Resemble(temp, name, 0)
	if old != "" {
		if err := keepAs(name, old); err != nil && !errors.Is(err, fs.ErrNotExist) {
			_ = os.Remove(temp)
			return err
		}
	}
	if err := filesys.Rename(temp, name); err != nil {
		if old == "" && errors.Is(err, syscall.EBUSY) {
			err = overwrite(name, content, err)
		}
		_ = os.Remove(temp)
		return err
	}
	return filesys.SyncDir(filepath.Dir(name))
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

// dropUnfinished deletes what a process that was killed has begun to write. Nobody may write to the folders meanwhile.
func dropUnfinished(folders ...string) {
	for _, folder := range folders {
		files, err := os.ReadDir(folder)
		if err != nil {
			continue
		}
		for _, f := range files {
			if isUnfinished(f) {
				_ = os.Remove(filepath.Join(folder, f.Name()))
			}
		}
	}
}

func isUnfinished(f fs.DirEntry) bool {
	name, unfinished := strings.CutSuffix(f.Name(), ".tmp")
	return unfinished && f.Type().IsRegular() && slices.Contains([]string{".dat", ".dat_old", ".json", ".mca", ".mcc"}, filepath.Ext(name))
}

// dropUnfinishedBelow does the same for everything below a folder.
func dropUnfinishedBelow(folder string) {
	_ = filepath.WalkDir(folder, func(path string, f fs.DirEntry, err error) error {
		if err == nil && isUnfinished(f) {
			_ = os.Remove(path)
		}
		return nil
	})
}

// dropUnfinishedWorld is for the files of one dimension.
func dropUnfinishedWorld(root, folder string) {
	dropUnfinished(root, filepath.Join(folder, "region"), filepath.Join(folder, "entities"), filepath.Join(folder, "poi"))
	dropUnfinishedBelow(filepath.Join(folder, "data"))
}

// keepAs gives a file a second name. File systems without links lose the first one until the new content is in place.
func keepAs(name, old string) error {
	link := old + ".tmp"
	_ = os.Remove(link)
	if err := os.Link(name, link); err != nil {
		return filesys.Rename(name, old)
	}
	return filesys.Rename(link, old)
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
	content, err := filesys.Read(name)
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
	content, err := PackNBT(root)
	if err != nil {
		return err
	}
	return replaceFile(name, old, content)
}

var packers = sync.Pool{New: func() any { return gzip.NewWriter(nil) }} // each has tables of a megabyte

// PackNBT returns the content of a compressed file.
func PackNBT(root *nbt.Compound) ([]byte, error) {
	var b bytes.Buffer
	w := packers.Get().(*gzip.Writer)
	w.Reset(&b)
	_, err := w.Write(nbt.Encode(nil, "", root))
	if err := errors.Join(err, w.Close()); err != nil {
		return nil, err // nobody uses this writer again
	}
	packers.Put(w)
	return b.Bytes(), nil
}
