package migrate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	largeCopiers = 4 // more would only make a hard disk jump between the files
	smallCopiers = 16

	deepest  = 64              // folders in folders
	timeUnit = 2 * time.Second // smallest difference that every file system can store
)

// file is one below a folder. Links are followed, so that what they lead to is copied too.
type file struct {
	path     string // where it is
	name     string // below the folder, with slashes
	size     int64
	modified time.Time
}

const block = 4096 // file systems give whole ones to files

func (f file) space() int64 { return (f.size + block - 1) / block * block }

type tree []file

func (t tree) size() (bytes int64) {
	for _, f := range t {
		bytes += f.size
	}
	return bytes
}

// same reports whether two folders hold the same files, going by names, sizes and times.
func (t tree) same(o tree) bool {
	return slices.EqualFunc(t, o, func(a, b file) bool {
		return a.name == b.name && a.size == b.size && a.modified.Sub(b.modified).Abs() < timeUnit
	})
}

func (t tree) without(skip func(name string) bool) tree {
	return slices.DeleteFunc(slices.Clone(t), func(f file) bool { return skip(f.name) })
}

// list returns the files below dir in order, except those that no copy of a world needs. It fails when a link leads to nothing, because the
// device with a part of the world may be missing.
func list(dir string) (tree, error) {
	return listWith(dir, func(name string) error {
		return fmt.Errorf("%s leads to nothing. Bring back what belongs there, or delete it if the server does not need it", name)
	})
}

func listWith(dir string, missing func(name string) error) (tree, error) {
	root, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	w := walk{missing: missing}
	err = w.folder(dir, "", []fs.FileInfo{root})
	return w.found, err
}

type walk struct {
	found   tree
	missing func(name string) error
}

// folder adds what is in dir. within are this folder and those around it.
func (w *walk) folder(dir, prefix string, within []fs.FileInfo) error {
	if len(within) > deepest {
		return fmt.Errorf("%s is too deep", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Name() == lockFile || e.Name() == workDir && len(within) == 1 {
			continue
		}
		path, name := filepath.Join(dir, e.Name()), prefix+e.Name()
		info, err := os.Stat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			err = w.missing(path)
		case err != nil:
		case info.IsDir():
			if !e.IsDir() && slices.ContainsFunc(within, func(around fs.FileInfo) bool { return os.SameFile(around, info) }) {
				return fmt.Errorf("%s is a link to a folder around it, so it has no end. Delete it", path)
			}
			err = w.folder(path, name+"/", append(slices.Clip(within), info))
		case info.Mode().IsRegular():
			w.found = append(w.found, file{path, name, info.Size(), info.ModTime()})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// copyTo puts the files below dir, as links where possible for those that link picks. done gets the bytes of every file.
func (t tree) copyTo(ctx context.Context, dir string, link func(name string) bool, done func(bytes int64)) error {
	folders := map[string]bool{}
	for _, f := range t {
		if folder := filepath.Dir(filepath.Join(dir, filepath.FromSlash(f.name))); !folders[folder] {
			if err := os.MkdirAll(folder, 0o755); err != nil {
				return err
			}
			folders[folder] = true
		}
	}
	copyOne := func(f file) error {
		to := filepath.Join(dir, filepath.FromSlash(f.name))
		if link == nil || !link(f.name) || os.Link(f.path, to) != nil {
			if err := f.copy(to); err != nil {
				return fmt.Errorf("copy %s: %w", f.path, err)
			}
		}
		done(f.size)
		return nil
	}
	large := t.without(func(name string) bool { return !isRegion(name) })
	return errors.Join(large.each(ctx, largeCopiers, copyOne), t.without(isRegion).each(ctx, smallCopiers, copyOne))
}

// each stops at the first error.
func (t tree) each(ctx context.Context, workers int, do func(file) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var next atomic.Int64
	var all sync.WaitGroup
	for range min(workers, len(t)) {
		all.Go(func() {
			for i := next.Add(1) - 1; i < int64(len(t)) && ctx.Err() == nil; i = next.Add(1) - 1 {
				if err := do(t[i]); err != nil {
					cancel(err)
				}
			}
		})
	}
	all.Wait()
	return context.Cause(ctx)
}

func (f file) copy(to string) (err error) {
	in, err := os.Open(f.path)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, in)
	if err == nil && n != f.size {
		err = fmt.Errorf("it has %d bytes instead of %d, so somebody writes to it", n, f.size)
	}
	if err == nil && syncEach {
		err = out.Sync()
	}
	if err = errors.Join(err, out.Close()); err != nil {
		return err
	}
	return os.Chtimes(to, f.modified, f.modified)
}

// isRegion reports whether a file holds chunks. No conversion of folders changes these, and nearly all of a world is in them.
func isRegion(name string) bool {
	return strings.HasSuffix(name, ".mca") || strings.HasSuffix(name, ".mcc")
}

// exists is also true for what the system does not show. Linux has an error of its own for what would be below a file.
func exists(name string) bool {
	_, err := os.Stat(name)
	return !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, syscall.ENOTDIR)
}
