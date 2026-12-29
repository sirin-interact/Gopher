package proc

import (
	"errors"
	"os"
	"os/exec"
	"runtime/debug"
)

const (
	replacedMark  = "GOPHER_REPLACED"
	replacedAgain = 75 // exit code that asks the first process for another one
)

// Replace runs a program in the place of this one and returns its exit code. Windows cannot exchange a process, so this one waits.
func Replace(path string, args []string) (code int, err error) {
	if os.Getenv(replacedMark) != "" {
		return replacedAgain, nil
	}
	if err := contain(); err != nil {
		return 1, err
	}
	debug.FreeOSMemory()
	for {
		cmd := exec.Command(path, args...)
		cmd.Env = append(os.Environ(), replacedMark+"=1")
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil && !errors.As(err, new(*exec.ExitError)) {
			return 1, err
		}
		if code := cmd.ProcessState.ExitCode(); code != replacedAgain {
			return code, nil
		}
	}
}
