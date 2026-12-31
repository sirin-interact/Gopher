//go:build !endtoend

package rawpipe

// The compiler erases these hooks outside the end-to-end test server.
func countGrant()   {}
func countEcho(int) {}
