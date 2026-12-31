package work

import (
	"context"
	"sync"
	"sync/atomic"
)

// Each calls do for every number below n, from up to workers goroutines and in no order. After the first error, which it returns, and when ctx
// ends it begins no more calls. It returns when all calls have.
func Each(ctx context.Context, workers, n int, do func(i int) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var next atomic.Int64
	var all sync.WaitGroup
	for range min(workers, n) {
		all.Go(func() {
			for ctx.Err() == nil {
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				if err := do(i); err != nil {
					cancel(err)
				}
			}
		})
	}
	all.Wait()
	return context.Cause(ctx)
}
