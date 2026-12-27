package provision

import (
	"os/exec"
	"runtime"
	"syscall"
)

const javaExecutable = "java"

func hideWindow(*exec.Cmd) {}

// runJava ties the child to this process. The death signal belongs to the thread that starts the child.
func runJava(command *exec.Cmd) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	return command.Run()
}
