//go:build unix

package shm

import "os"

func open(name string) (*os.File, error) { return os.OpenFile(name, os.O_RDWR, 0) }
