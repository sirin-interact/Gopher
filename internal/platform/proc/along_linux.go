package proc

import (
	"os"
	"strconv"
)

// TakesAllAlong reports whether what this process starts ends together with it, because it is the main one of a container or a service.
func TakesAllAlong() bool {
	pid, parent := os.Getpid(), os.Getppid()
	if pid == 1 {
		return true
	}
	for _, mark := range []string{"/.dockerenv", "/run/.containerenv"} {
		if _, err := os.Stat(mark); err == nil {
			return true
		}
	}
	return ofService(pid, parent, os.Getenv)
}

// ofService knows what systemd has started, itself or with one script around it. Before version 248 there is no process id in the environment.
func ofService(pid, parent int, variable func(string) string) bool {
	if first, err := strconv.Atoi(variable("SYSTEMD_EXEC_PID")); err == nil {
		return first == pid || first == parent
	}
	return variable("INVOCATION_ID") != "" && parent == 1
}
