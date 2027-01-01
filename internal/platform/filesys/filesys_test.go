package filesys

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestPatiently(t *testing.T) {
	broken, tries := errors.New("broken"), 0
	err := Patiently(func() error {
		if tries++; tries < 3 {
			return broken
		}
		return nil
	})
	if windows := runtime.GOOS == "windows"; windows != (err == nil) || windows != (tries == 3) {
		t.Errorf("%d tries, %v", tries, err)
	}
	tries = 0
	if err := Patiently(func() error { tries++; return fs.ErrNotExist }); tries != 1 || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%d tries for a missing file, %v", tries, err)
	}
}

func TestFiles(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	if err := os.WriteFile(a, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(Rename(a, b), SyncDir(dir)); err != nil {
		t.Fatal(err)
	}
	if content, err := Read(b); err != nil || string(content) != "x" {
		t.Errorf("read %q, %v", content, err)
	}
	if _, err := Read(a); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing file gives %v", err)
	}
	if Exists(a) || !Exists(b) || Exists(filepath.Join(b, "c")) {
		t.Error("Exists is wrong")
	}
	if err := Locked(b); err != nil {
		t.Errorf("a usual file is locked: %v", err)
	}
	if err := Locked(a); err != nil {
		t.Errorf("a missing file is locked: %v", err)
	}
	if err := os.Chmod(b, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(b, 0o644) })
	if Locked(b) == nil && os.Geteuid() != 0 { // root may write to everything
		t.Error("a read-only file is not locked")
	}
}

func TestReadWaits(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows keeps others from a file")
	}
	name := filepath.Join(t.TempDir(), "a")
	if err := os.Mkdir(name, 0o755); err != nil { // which cannot be read as a file
		t.Fatal(err)
	}
	// Publish a complete file. Read could otherwise open it between creation and the first write.
	if err := os.WriteFile(name+".ready", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	replaced := make(chan error, 1)
	time.AfterFunc(20*time.Millisecond, func() {
		err := Rename(name, name+".old")
		if err == nil {
			err = Rename(name+".ready", name)
		}
		replaced <- err
	})
	// Between the two renames there is no file, which ends the wait.
	content, err := Read(name)
	if change := <-replaced; change != nil {
		t.Fatal(change)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) || err == nil && string(content) != "x" {
		t.Errorf("read %q, %v", content, err)
	}
}
