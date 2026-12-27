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
	"strings"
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
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	temp := name + ".tmp"
	if err := writeFile(temp, content); err != nil {
		_ = os.Remove(temp)
		return err
	}
	if old != "" {
		if err := keepAs(name, old); err != nil && !errors.Is(err, fs.ErrNotExist) {
			_ = os.Remove(temp)
			return err
		}
	}
	if err := rename(temp, name); err != nil {
		_ = os.Remove(temp)
		return err
	}
	return syncDir(filepath.Dir(name))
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

// rename tries for a while on Windows, where virus scanners and readers keep files open for a moment.
func rename(from, to string) error {
	for wait := time.Millisecond; ; wait *= 2 {
		err := os.Rename(from, to)
		if err == nil || runtime.GOOS != "windows" || wait > time.Second || errors.Is(err, fs.ErrNotExist) {
			return err
		}
		time.Sleep(wait)
	}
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
	return replaceFile(filepath.Join(dir, fmt.Sprintf("%s%d%s", prefix, time.Now().UnixMilli(), ext)), "", content)
}

// readNBT reads a compressed file. A damaged one is copied and reported as ErrCorrupted.
func readNBT(name string) (*nbt.Compound, error) {
	content, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	c, err := parseNBT(content)
	if err == nil {
		return c, nil
	}
	if err := keepCorrupted(name, content); err != nil {
		return nil, fmt.Errorf("%s cannot be read, and copying it failed: %w", name, err)
	}
	return nil, fmt.Errorf("%s is %w: %w", name, ErrCorrupted, err)
}

// readOrRestore puts name_old in place of a bad file at once, because the next save would replace the only good copy.
func readOrRestore(name string, l log.Logger) (*nbt.Compound, error) {
	c, err := readNBT(name)
	if err == nil {
		return c, nil
	}
	old, oldErr := readNBT(name + "_old")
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
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write(nbt.Encode(nil, "", root)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return replaceFile(name, old, b.Bytes())
}

func exists(name string) bool {
	_, err := os.Stat(name)
	return err == nil
}
