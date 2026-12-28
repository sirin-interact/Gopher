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
	"time"
)

const (
	largeCopiers = 4 // more would only make a hard disk jump between the files
	smallCopiers = 16

	deepest  = 64              // folders in folders, more is a link that leads back to itself
	timeUnit = 2 * time.Second // smallest difference that every file system can store
)

// file is one below a folder. Links are followed, so that what they lead to is copied too.
type file struct {
	path     string // where it is
	name     string // below the folder, with slashes
	size     int64
	modified time.Time
}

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

// list returns the files below dir in order, except those that no copy of a world needs.
func list(dir string) (tree, error) {
	var t tree
	err := walk(dir, "", 0, func(f file) { t = append(t, f) })
	return t, err
}

func walk(dir, prefix string, depth int, found func(file)) error {
	if depth > deepest {
		return fmt.Errorf("%s is too deep, it may contain a link to a folder around it", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Name() == lockFile || e.Name() == workDir && depth == 0 {
			continue
		}
		path, name := filepath.Join(dir, e.Name()), prefix+e.Name()
		info, err := os.Stat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist): // a link to nowhere
			continue
		case err != nil:
			return err
		case info.IsDir():
			err = walk(path, name+"/", depth+1, found)
		case info.Mode().IsRegular():
			found(file{path, name, info.Size(), info.ModTime()})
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

// exists is also true for what the system does not show.
func exists(name string) bool {
	_, err := os.Stat(name)
	return !errors.Is(err, fs.ErrNotExist)
}
