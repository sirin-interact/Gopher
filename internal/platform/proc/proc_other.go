//go:build unix && !linux

package proc

import (
	"context"
	"fmt"
	"os/exec"
	"syscall"
)

func contain() error                   { return nil }
func attributes() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }
func launch(cmd *exec.Cmd) error       { return cmd.Start() }
func adjust(int, int) error            { return nil }
func forget(int)                       {}

// watch adds a shell to the process group of the child. It kills the group when its input ends, which is when this process ends.
func watch(pid int) (func(), error) {
	w := exec.Command("/bin/sh", "-c", "read x; kill -9 0")
	w.Env, w.Dir, w.SysProcAttr = []string{}, "/", &syscall.SysProcAttr{Setpgid: true, Pgid: pid}
	_, err := w.StdinPipe()
	if err == nil {
		err = w.Start()
	}
	if err != nil {
		return func() {}, fmt.Errorf("watch child: %w", err)
	}
	return func() {
		w.Process.Kill()
		w.Wait()
	}, nil
}

// Reap collects orphans when this process is pid 1 of a container. Only Linux needs it.
func Reap(context.Context) {}
