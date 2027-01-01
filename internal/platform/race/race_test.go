package race

import (
	"sync/atomic"
	"testing"
)

func TestApartKeepsTheOrder(t *testing.T) {
	for n := range 9 {
		for workers := 1; workers <= 4; workers++ {
			var calls atomic.Int32
			Apart(n, workers, func(worker, i int) {
				if at := int(calls.Add(1)) - 1; at != i || worker != i%workers {
					t.Errorf("call %d of %d is for %d on worker %d of %d", at, n, i, worker, workers)
				}
			})
			if got := int(calls.Load()); got != n {
				t.Errorf("%d calls with %d workers, want %d", got, workers, n)
			}
		}
	}
}
