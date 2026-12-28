package work

import "runtime"

// Roomy runs f on a stack that keeps tens of KiB free. Windows reports a bad memory access on the stack of the goroutine and
// needs more than 11 KiB there on some processors. A program without that room ends at once instead of recovering.
func Roomy(f func()) {
	if runtime.GOOS == "windows" {
		onLargeStack(f)
		return
	}
	f()
}

// onLargeStack has a frame so large that the garbage collector never makes the stack smaller than 128 KiB.
//
//go:noinline
func onLargeStack(f func()) {
	var ballast [64 << 10]byte
	f()
	runtime.KeepAlive(&ballast)
}
