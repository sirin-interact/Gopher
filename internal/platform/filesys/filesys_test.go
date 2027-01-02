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

// TestNumber: a copy is another file, whatever it has in it.
func TestNumber(t *testing.T) {
	dir := t.TempDir()
	number := func(name string) uint64 {
		t.Helper()
		n, err := Number(filepath.Join(dir, name))
		if err != nil {
			t.Error(err)
		}
		return n
	}
	write := func(name, content string) {
		t.Helper()
		if err := Write(filepath.Join(dir, name), []byte(content), false); err != nil {
			t.Fatal(err)
		}
	}
	write("a", "x")
	write("b", "x")
	a, b := number("a"), number("b")
	if a == 0 || b == 0 || a == b || number("c") != 0 || number(".") == 0 {
		t.Errorf("the numbers are %d and %d, %d of none and %d of the folder", a, b, number("c"), number("."))
	}
	write("a", "y")
	if err := Rename(filepath.Join(dir, "a"), filepath.Join(dir, "c")); err != nil {
		t.Fatal(err)
	}
	if number("c") != a {
		t.Error("another content or name gives another number")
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
	time.AfterFunc(20*time.Millisecond, func() {
		_ = os.Remove(name)
		_ = os.WriteFile(name, []byte("x"), 0o644)
	})
	// Between the two there is no file, which ends the wait.
	if content, err := Read(name); err != nil && !errors.Is(err, fs.ErrNotExist) || err == nil && string(content) != "x" {
		t.Errorf("read %q, %v", content, err)
	}
}

func TestFree(t *testing.T) {
	dir := t.TempDir()
	if free, err := Free(dir); err != nil || free < 0 {
		t.Errorf("%d bytes, %v", free, err)
	}
	if free, err := Free(filepath.Join(dir, "missing")); err == nil {
		t.Errorf("%d bytes in a folder that is not there", free)
	}
}
