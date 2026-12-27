// Package work holds the two worker pools.
package work

import "context"

// Pool runs the parallel phases. Worker 0 is the calling (tick) goroutine. Do returns when every item is done.
type Pool interface {
	Workers() int
	Do(items int, f func(worker, item int))
	Wake()
}

// Background runs everything that is not part of a tick: loading, generating, saving, light of new chunks.
// It owns GOMAXPROCS/4 workers. A job must yield through slice at least every millisecond of CPU time.
type Background interface {
	Go(ctx context.Context, prio int, job func(ctx context.Context, slice func()))
}
