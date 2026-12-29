//go:build unix

package console

import (
	"os"

	"golang.org/x/sys/unix"
)

func enableEscapes(*os.File) (restore func(), ok bool) { return func() {}, true }

// foreground is false for a job in the background, which the system would stop for reading or changing its terminal.
func foreground(in *os.File) bool {
	group, err := unix.IoctlGetInt(int(in.Fd()), unix.TIOCGPGRP)
	return err != nil || group == unix.Getpgrp()
}

// readsOn is false because a program that takes the place of this one ends its reads.
const readsOn = false

func interruptRead(*os.File) {}
