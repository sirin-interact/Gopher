package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFilesOfAnotherUser(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs a user who may not do everything")
	}
	dir := t.TempDir()
	put := func(name, text string) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	forbid := func(name string, mode os.FileMode) {
		path := filepath.Join(dir, name)
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(path, 0o755) })
	}
	put("eula.txt", "eula=true\n")
	put("server.properties", "white-list=false\n")
	put("world/region/r.0.0.mca", "")
	put("world/datapacks/pack.zip", "")
	put("world_nether/DIM-1/region/r.0.0.mca", "")
	put("world_nether/DIM-1/region/r.0.1.mca", "")
	level := filepath.Join(dir, "world")
	forbid("world/datapacks/pack.zip", 0o444)
	forbid("world/datapacks", 0o555)
	if err := checkRights(level); err != nil {
		t.Errorf("read-only datapacks are fine, but %v", err)
	}
	if err := checkRights(filepath.Join(dir, "nothing")); err != nil {
		t.Error(err)
	}
	forbid("world_nether/DIM-1/region/r.0.0.mca", 0o444)
	forbid("world_nether/DIM-1/region/r.0.1.mca", 0o444)
	linked := filepath.Join(dir, "elsewhere")
	if err := os.Symlink(level+"_nether", linked); err != nil {
		t.Fatal(err)
	}
	if err := checkRights(linked); err == nil {
		t.Error("nobody looks into a linked world")
	}
	r := gopher(t, dir, "--nogui")
	if r.code != exitFailed || !strings.Contains(r.out, "r.0.0.mca: permission denied, and 1 more") || !strings.Contains(r.out, "sudo chown -R ") {
		t.Errorf("exit code %d, console %q", r.code, r.out)
	}
	forbid("logs", 0o555)
	forbid("logs/latest.log", 0o444)
	if r := gopher(t, dir, "--nogui"); r.code != exitFailed || !strings.Contains(r.out, "latest.log: permission denied") || !strings.Contains(r.out, "sudo chown -R ") {
		t.Errorf("exit code %d, console %q", r.code, r.out)
	}
}
