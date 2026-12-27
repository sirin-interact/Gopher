package provision

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

const javaExecutable = "java.exe"

func hideWindow(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}

// runJava keeps the console and its Ctrl+C away from the child, which would otherwise end before we can say why.
func runJava(command *exec.Cmd) error {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP}
	return command.Run()
}
