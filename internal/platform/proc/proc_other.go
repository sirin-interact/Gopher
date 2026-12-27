//go:build unix && !linux

package proc

import (
	"context"
	"os/exec"
	"syscall"
)

func contain() error                   { return nil }
func attributes() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }
func launch(cmd *exec.Cmd) error       { return cmd.Start() }
func adjust(int, int) error            { return nil }
func forget(int)                       {}

// Reap collects orphans when this process is pid 1 of a container. Only Linux needs it.
func Reap(context.Context) {}
