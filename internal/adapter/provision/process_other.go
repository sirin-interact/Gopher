//go:build unix && !linux

package provision

import (
	"os/exec"
	"syscall"
)

const javaExecutable = "java"

func hideWindow(*exec.Cmd) {}

func runJava(command *exec.Cmd) error {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return command.Run()
}
