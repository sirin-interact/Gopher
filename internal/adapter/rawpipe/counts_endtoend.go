//go:build endtoend

package rawpipe

import "sync/atomic"

var grants, echoes, echoBytes atomic.Uint64

func countGrant() { grants.Add(1) }

func countEcho(n int) {
	echoes.Add(1)
	echoBytes.Add(uint64(n))
}

// ChunkCounts reports the work of one test server. Only tickets actually
// resolved by a live connection count, not late replies after detach.
func ChunkCounts() (uint64, uint64, uint64) {
	return grants.Load(), echoes.Load(), echoBytes.Load()
}
