//go:build unix

package helper

import (
	"fmt"
	"runtime"

	"golang.org/x/sys/unix"
)

const (
	extraNiceness = 10
	mostNiceness  = 19
)

// yield has the system prefer everybody else, first of all the tick. The child leads a process group, and only for a group Linux changes every thread.
func yield(pid int) error {
	own, err := ownNiceness()
	if err != nil {
		return fmt.Errorf("lower priority: %w", err)
	}
	if err := unix.Setpriority(unix.PRIO_PGRP, pid, min(own+extraNiceness, mostNiceness)); err != nil {
		return fmt.Errorf("lower priority: %w", err)
	}
	return nil
}

func ownNiceness() (int, error) {
	n, err := unix.Getpriority(unix.PRIO_PROCESS, 0)
	if runtime.GOOS == "linux" {
		n = 20 - n // the system call itself has no negative results
	}
	return n, err
}
