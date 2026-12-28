package proc

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"
)

var children = struct {
	sync.Mutex
	own map[int]bool
}{own: map[int]bool{}}

func contain() error { return nil }

func attributes() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
}

func watch(int) (func(), error) { return func() {}, nil }

// launch registers the child before Reap can see it.
func launch(cmd *exec.Cmd) error {
	children.Lock()
	defer children.Unlock()
	if err := cmd.Start(); err != nil {
		return err
	}
	children.own[cmd.Process.Pid] = true
	return nil
}

func forget(pid int) {
	children.Lock()
	defer children.Unlock()
	delete(children.own, pid)
}

func adjust(pid, score int) error {
	if score == 0 {
		return nil
	}
	if err := os.WriteFile(fmt.Sprintf("/proc/%d/oom_score_adj", pid), []byte(strconv.Itoa(score)), 0); err != nil {
		return fmt.Errorf("prefer child when memory runs out: %w", err)
	}
	return nil
}

// Reap collects orphans until ctx ends when this process is pid 1 of a container, and returns at once otherwise.
// Every child must be started by this package, or its exit status may be lost.
func Reap(ctx context.Context) {
	if os.Getpid() == 1 {
		reap(ctx)
	}
}

func reap(ctx context.Context) {
	child := make(chan os.Signal, 1)
	signal.Notify(child, unix.SIGCHLD)
	defer signal.Stop(child)
	for {
		collect(os.Getpid())
		select {
		case <-ctx.Done():
			return
		case <-child:
		}
	}
}

func collect(self int) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return
	}
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || !zombieOf(pid, self) {
			continue
		}
		children.Lock()
		if !children.own[pid] {
			unix.Wait4(pid, nil, unix.WNOHANG, nil)
		}
		children.Unlock()
	}
}

func zombieOf(pid, parent int) bool {
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	// The name in the second field may contain anything, so parse after its last parenthesis.
	fields := bytes.Fields(stat[bytes.LastIndexByte(stat, ')')+1:])
	return len(fields) > 1 && string(fields[0]) == "Z" && string(fields[1]) == strconv.Itoa(parent)
}
