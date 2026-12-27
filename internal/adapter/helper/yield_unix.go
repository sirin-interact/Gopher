//go:build unix

package helper

import (
	"fmt"

	"golang.org/x/sys/unix"
)

const niceness = 10

// yield has the system prefer everybody else, first of all the tick. The child leads a process group, and only for a group Linux changes every thread.
func yield(pid int) error {
	if err := unix.Setpriority(unix.PRIO_PGRP, pid, niceness); err != nil {
		return fmt.Errorf("lower priority: %w", err)
	}
	return nil
}
