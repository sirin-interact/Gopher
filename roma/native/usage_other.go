//go:build !linux && !windows

package native

// threadTime is the current thread of the system and the nanoseconds for which it has run. Here the process stands for the thread.
func threadTime() (id, nanos int64) { return 1, int64(processTime()) }
