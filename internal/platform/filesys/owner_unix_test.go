//go:build unix

package filesys

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestResemble(t *testing.T) {
	dir := t.TempDir()
	model, name := filepath.Join(dir, "model"), filepath.Join(dir, "name")
	if err := errors.Join(os.WriteFile(model, nil, 0o600), os.WriteFile(name, nil, 0o644)); err != nil {
		t.Fatal(err)
	}
	groupOf := func(name string) uint32 {
		about, err := os.Stat(name)
		if err != nil {
			t.Fatal(err)
		}
		return about.Sys().(*syscall.Stat_t).Gid
	}
	groups, err := os.Getgroups()
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		if uint32(g) != groupOf(model) && os.Chown(model, -1, g) == nil {
			break
		}
	}
	for _, rights := range []struct{ model, least, want fs.FileMode }{{0o600, 0, 0o600}, {0o664, 0, 0o664}, {0o440, 0o600, 0o640}} {
		if err := os.Chmod(model, rights.model); err != nil {
			t.Fatal(err)
		}
		Resemble(name, model, rights.least)
		about, err := os.Stat(name)
		if err != nil || about.Mode().Perm() != rights.want || groupOf(name) != groupOf(model) {
			t.Errorf("%v of group %d, want %v of group %d, %v", about.Mode(), groupOf(name), rights.want, groupOf(model), err)
		}
	}
	Resemble(name, filepath.Join(dir, "gone"), 0o777)
	if about, err := os.Stat(name); err != nil || about.Mode().Perm() != 0o640 {
		t.Errorf("%v after a model that does not exist, %v", about.Mode(), err)
	}
}
