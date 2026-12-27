//go:build !windows

package proc

// Prefer does nothing here. These systems give the processor to threads that wake up for a moment anyway.
func Prefer() error { return nil }
