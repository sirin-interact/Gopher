//go:build race

// Package race tells tests whether the race detector slows them down ten times.
package race

import (
	"runtime"
	"sync"
)

const Enabled = true

// Apart calls do for every number below n, one after the other but each on another goroutine than the one before. The detector does
// not see that they wait for each other, so it reports whatever one of them changes and another one uses.
func Apart(n, workers int, do func(worker, i int)) {
	turns := make([]chan struct{}, min(workers, n))
	for w := range turns {
		turns[w] = make(chan struct{}, 1)
	}
	var all sync.WaitGroup
	for w := range turns {
		all.Go(func() {
			for i := w; i < n; i += len(turns) {
				unseen(func() { <-turns[w] })
				func() {
					defer unseen(func() { turns[(w+1)%len(turns)] <- struct{}{} })
					do(w, i)
				}()
			}
		})
	}
	if n > 0 {
		turns[0] <- struct{}{}
	}
	all.Wait()
}

func unseen(f func()) {
	runtime.RaceDisable()
	defer runtime.RaceEnable()
	f()
}
