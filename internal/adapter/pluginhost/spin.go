package pluginhost

import (
	"runtime"
	"time"

	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/spin"
)

const (
	missesAllowed = 3
	waitsSkipped  = 32
)

// spinBudget is how long a side may spin before it sleeps. With few CPUs a long spin takes time from the other side.
func spinBudget(cpus int) time.Duration {
	switch {
	case cpus <= 1:
		return 0
	case cpus == 2:
		return 20 * time.Microsecond
	case cpus == 3:
		return 50 * time.Microsecond
	}
	return 200 * time.Microsecond
}

// spinner switches itself off for a while when spinning keeps failing.
type spinner struct {
	budget time.Duration
	misses int
	skip   int
}

func newSpinner() spinner { return spinner{budget: spinBudget(runtime.GOMAXPROCS(0))} }

// until spins until ready reports true or the budget is used up, and returns what ready said last.
func (s *spinner) until(ready func() bool) bool {
	if s.budget == 0 {
		return false
	}
	if s.skip > 0 {
		s.skip--
		return false
	}
	var end time.Duration
	for i := 0; ; i++ {
		if ready() {
			s.misses = 0
			return true
		}
		spin.Pause(1)
		if i&15 != 15 {
			continue
		}
		t := clock.Now()
		if end == 0 {
			end = t + s.budget
		}
		if t >= end {
			break
		}
	}
	if s.misses++; s.misses >= missesAllowed {
		s.skip = waitsSkipped
	}
	return false
}
