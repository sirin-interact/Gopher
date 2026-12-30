package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/sirin-interact/gopher/internal/platform/proc"
)

// checkRights finds files of a world that this process may not change, before anybody plays without them.
// It leaves out most files, because there can be many, and a save replaces them as a whole.
func checkRights(level string) error {
	first, more := (*fs.PathError)(nil), 0
	note := func(path string, err error) {
		if first == nil {
			first = &fs.PathError{Op: "write", Path: path, Err: err}
		} else if first.Path != path {
			more++
		}
	}
	for _, dir := range []string{level, level + "_nether", level + "_the_end"} {
		if about, err := os.Lstat(dir); err == nil && about.Mode()&fs.ModeSymlink != 0 {
			dir, _ = filepath.EvalSymlinks(dir) // worlds are often on another disk
		}
		_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			switch {
			case errors.Is(err, fs.ErrPermission):
				note(path, fs.ErrPermission)
			case err != nil: // the others are for whoever opens the world
			case d.IsDir() && d.Name() == "datapacks": // nobody writes there
				return fs.SkipDir
			case d.IsDir() || filepath.Ext(path) == ".mca", d.Name() == "session.lock":
				if err := proc.MayWrite(path); err != nil {
					note(path, err)
				}
			}
			return nil
		})
	}
	if first == nil {
		return nil
	}
	if more > 0 {
		return fmt.Errorf("files of the world cannot be changed: %w, and %d more", first, more)
	}
	return fmt.Errorf("a file of the world cannot be changed: %w", first)
}

// advice says what to do about files in the server folder that belong to another user, as after a start as root or a copy.
func advice(err error) string {
	var file *fs.PathError
	if !errors.As(err, &file) || !errors.Is(file, fs.ErrPermission) || os.Getuid() < 0 {
		return ""
	}
	folder, failed := os.Getwd()
	if inside, outside := filepath.Rel(folder, file.Path); failed != nil || filepath.IsAbs(file.Path) && (outside != nil || !filepath.IsLocal(inside)) {
		return ""
	}
	return fmt.Sprintf("\nThe server runs as user %d, and its folder has to belong to that user. If it does not: sudo chown -R %d:%d '%s'", os.Getuid(), os.Getuid(), os.Getgid(), folder)
}
