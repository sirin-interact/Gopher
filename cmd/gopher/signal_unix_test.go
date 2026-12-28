//go:build unix

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

var signalNames = []string{"SIGINT", "SIGTERM", "SIGHUP"}

func apart(*exec.Cmd) {}

// TestStartedWithNohup closes the terminal of a server that was started to outlive it.
func TestStartedWithNohup(t *testing.T) {
	k := *endToEnd(t, newest())
	script := filepath.Join(t.TempDir(), "start.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ntrap '' HUP\nexec '"+k.program+"' \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	k.program = script
	r := k.start(t, k.folder(t, ""))
	if err := r.cmd.Process.Signal(syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	r.command("list")
	r.says("There are 0 of a max of 20 players online")
	time.Sleep(200 * time.Millisecond)
	if strings.Contains(r.output(), "Stopping") {
		t.Error("the server stops with its terminal")
	}
	r.stop()
}

// javasBelow returns the processes that run Java for a server.
func javasBelow(pid int) (found []int) {
	list, _ := filepath.Glob("/proc/[0-9]*/stat")
	for _, name := range list {
		line, err := os.ReadFile(name)
		if err != nil {
			continue
		}
		var child, parent int
		var state string
		head, tail, _ := strings.Cut(string(line), " (java) ")
		if _, err := fmt.Sscan(head+" "+tail, &child, &state, &parent); err == nil && parent == pid {
			found = append(found, child)
		}
	}
	return found
}

// memoryOf returns how much memory a process has in use, in MiB.
func memoryOf(pid int) int {
	about, _ := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	_, line, _ := strings.Cut(string(about), "VmRSS:")
	var kib int
	_, _ = fmt.Sscan(line, &kib)
	return kib >> 10
}

func send(p *os.Process, name string) error {
	return p.Signal(map[string]os.Signal{"SIGINT": syscall.SIGINT, "SIGTERM": syscall.SIGTERM, "SIGHUP": syscall.SIGHUP}[name])
}
