//go:build unix && !linux

package proc

import (
	"syscall"
	"testing"
)

func TestChildLeadsItsGroup(t *testing.T) {
	p, err := Start(self("sleeper"))
	if err != nil {
		t.Fatal(err)
	}
	defer wait(t, p)
	defer p.Kill()
	if group, err := syscall.Getpgid(p.PID()); err != nil || group != p.PID() {
		t.Fatal(group, err)
	}
}

func TestWatcherEndsWithTheChild(t *testing.T) {
	ended, err := Start(self("echo"))
	if err != nil {
		t.Fatal(err)
	}
	wait(t, ended)
	if err := ended.Degraded(); err != nil {
		t.Fatal(err)
	}
	killed, err := Start(self("sleeper"))
	if err != nil {
		t.Fatal(err)
	}
	killed.Kill()
	wait(t, killed)
	if _, err := Start(Command{Path: "no-such-program"}); err == nil {
		t.Fatal("a missing program was started")
	}
	if pid, err := syscall.Wait4(-1, nil, syscall.WNOHANG, nil); err != syscall.ECHILD {
		t.Fatal("a process was left behind:", pid, err)
	}
}
