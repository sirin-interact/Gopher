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
	"time"

	"github.com/sirin-interact/gopher/internal/platform/filesys"
	"github.com/sirin-interact/gopher/internal/platform/work"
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

type copyMode uint8

const (
	forBackup     copyMode = iota // all files are final and have to be independent
	forConversion                 // only region files are final and may be linked
)

// copyTo puts the files below dir. done gets the bytes of every file.
func (t tree) copyTo(ctx context.Context, dir string, mode copyMode, done func(bytes int64)) error {
	folders := map[string]bool{}
	for _, f := range t {
		folder := filepath.Dir(filepath.Join(dir, filepath.FromSlash(f.name)))
		if folders[folder] {
			continue
		}
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return err
		}
		for from := filepath.Dir(f.path); !folders[folder]; folder, from = filepath.Dir(folder), filepath.Dir(from) {
			filesys.Resemble(folder, from, 0o700)
			if folders[folder] = true; folder == filepath.Clean(dir) {
				break
			}
		}
	}
	copyOne := func(f file) error {
		to := filepath.Join(dir, filepath.FromSlash(f.name))
		if mode != forConversion || !isRegion(f.name) || os.Link(f.path, to) != nil {
			if err := f.copy(to, mode); err != nil {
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
	return work.Each(ctx, workers, len(t), func(i int) error { return do(t[i]) })
}

func (f file) copy(to string, mode copyMode) (err error) {
	in, err := os.Open(f.path)
	if err != nil {
		return err
	}
	defer in.Close()
	about, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, about.Mode().Perm()|0o600) // never more, it may hold passwords
	if err != nil {
		return err
	}
	filesys.Resemble(to, f.path, 0o600)
	n, err := io.Copy(out, in)
	if err == nil && n != f.size {
		err = fmt.Errorf("it has %d bytes instead of %d, so somebody writes to it", n, f.size)
	}
	if err == nil {
		err = os.Chtimes(to, f.modified, f.modified)
	}
	// Files that may still be rewritten are flushed by syncFolder after conversion.
	if err == nil && syncEach && (mode == forBackup || isRegion(f.name)) {
		err = out.Sync()
	}
	return errors.Join(err, out.Close())
}

// isRegion reports whether a file holds chunks. No conversion of folders changes these, and nearly all of a world is in them.
func isRegion(name string) bool {
	return strings.HasSuffix(name, ".mca") || strings.HasSuffix(name, ".mcc")
}
