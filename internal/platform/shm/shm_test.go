package shm

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"testing"
)

const size = 3 << 20

func TestMain(m *testing.M) {
	if name := os.Getenv("SHM_TEST_CHILD"); name != "" {
		if err := child(name); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func child(name string) error {
	f, err := open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	got := make([]byte, 5)
	if _, err := f.ReadAt(got, size-5); err != nil {
		return err
	}
	if string(got) != "hello" {
		return fmt.Errorf("child read %q", got)
	}
	_, err = f.WriteAt([]byte("world"), 0)
	return err
}

func TestChildSeesTheRegion(t *testing.T) {
	r, err := Create(t.TempDir(), size)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(r.Bytes(), make([]byte, size)) {
		t.Fatal("a new region is not zero")
	}
	copy(r.Bytes()[size-5:], "hello")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), "SHM_TEST_CHILD="+r.Name())
	cmd.ExtraFiles = r.Files()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if got := r.Bytes()[:5]; string(got) != "world" {
		t.Fatalf("parent read %q", got)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal("second close:", err)
	}
}

func TestNothingIsLeftBehind(t *testing.T) {
	dir := t.TempDir()
	r, err := Create(dir, size)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	left, err := os.ReadDir(dir)
	if err != nil || len(left) != 0 {
		t.Fatal(left, err)
	}
}

func TestInvalidSize(t *testing.T) {
	if _, err := Create(t.TempDir(), 0); err == nil {
		t.Fatal("no error")
	}
}
