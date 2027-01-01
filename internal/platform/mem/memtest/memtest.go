// Package memtest tells tests how much memory something takes.
package memtest

import "runtime"

// Taken returns how many bytes f allocates, also those that are free again.
func Taken(f func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	f()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}
