// Package work holds the two worker pools.
package work

import (
	"context"
	"time"
)

// Pool runs the parallel phases. Worker 0 is the calling (tick) goroutine.
type Pool interface {
	Workers() int
	// Need returns how many workers are worth their waking for that much work.
	Need(time.Duration) int
	// Do returns when every item is done, and how long all of them took together. So many workers begin at once, more join if needed.
	Do(items, workers int, f func(worker, item int)) time.Duration
	// Wake makes so many workers ready for a phase within a millisecond.
	Wake(workers int)
	// Rest is for when no phase follows soon.
	Rest()
}

// Background runs everything that is not part of a tick: loading, generating, saving, light of new chunks.
// It owns GOMAXPROCS/4 workers. A job must yield through slice at least every millisecond of CPU time.
type Background interface {
	Go(ctx context.Context, prio int, job func(ctx context.Context, slice func()))
}
