//go:build endtoend

package rawpipe

import "sync/atomic"

var grants, echoes, echoBytes atomic.Uint64
var skippedIn, skippedOut, unopened, tickets, unchanged atomic.Uint64

func countFrame()     { tickets.Add(1) }
func countFrameEcho() { unchanged.Add(1) }

func countBypass(in, indexed bool) {
	if in {
		skippedIn.Add(1)
	} else {
		skippedOut.Add(1)
	}
	if indexed {
		unopened.Add(1)
	}
}

// PacketCounts keeps non-chunk echoes separate from dictionary hits.
func PacketCounts() (uint64, uint64, uint64, uint64, uint64) {
	return skippedIn.Load(), skippedOut.Load(), unopened.Load(), tickets.Load(), unchanged.Load()
}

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
