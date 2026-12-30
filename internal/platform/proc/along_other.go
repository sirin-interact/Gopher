//go:build !linux

package proc

// TakesAllAlong is only known on Linux.
func TakesAllAlong() bool { return false }
