package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/tools/bots/client"
)

// TestRestart has the server come back in the same console, twice, because the second time is another case on Windows.
func TestRestart(t *testing.T) {
	k := endToEnd(t, newest())
	r := k.start(t, k.folder(t, ""))
	for range 2 {
		r.command("restart")
		r.says("Stopping the server (restart command)")
		r.expect(ready, startLimit)
	}
	r.addr = lastPlace(r.output())
	r.join(client.Options{Name: "Alice"})
	r.command("say still here")
	r.says("still here")
	r.stop()
}

// TestSignalDuringRestart: the system ends the server for good, although somebody wants it to come back.
func TestSignalDuringRestart(t *testing.T) {
	k := endToEnd(t, newest())
	r := k.start(t, k.folder(t, ""))
	r.command("restart")
	r.says("Stopping the server (restart command)")
	if err := send(r.cmd.Process, "SIGTERM"); err != nil {
		t.Fatal(err)
	}
	r.wantEnd(exitOK)
	if n := strings.Count(r.output(), "Starting Gopher"); n != 1 {
		t.Errorf("the server started %d times", n)
	}
}

func lastPlace(said string) string {
	all := place.FindAllStringSubmatch(said, -1)
	return all[len(all)-1][1]
}

func TestRestartWithAScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("it opens a window")
	}
	k := endToEnd(t, newest())
	dir := k.folder(t, "")
	if err := os.WriteFile(filepath.Join(dir, "start.sh"), []byte("echo done >script.log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := k.start(t, dir)
	r.command("restart")
	r.says("Started ./start.sh")
	r.wantEnd(exitOK)
}

// TestRestartAfterAnUpdate has a program restart after somebody has moved it away and put another one in its place.
func TestRestartAfterAnUpdate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the other program is a script")
	}
	path := filepath.Join(t.TempDir(), "gopher")
	if err := link(os.Args[0], path); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(path, "one", "two")
	cmd.Env = append(os.Environ(), childVariable+"="+updatedChild)
	if out, err := cmd.CombinedOutput(); err != nil || string(out) != "the new one got one two\n" {
		t.Errorf("%v: %s", err, out)
	}
}

const updatedChild = "updated"

func updateAndRestart() int {
	path := os.Args[0]
	if err := errors.Join(os.Rename(path, path+".old"), os.WriteFile(path, []byte("#!/bin/sh\necho the new one got $*\n"), 0o755)); err != nil {
		panic(err)
	}
	return startAgain(os.Args[1:], os.Stderr)
}
