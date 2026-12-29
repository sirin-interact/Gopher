package tick

import (
	"time"

	"github.com/sirin-interact/gopher/internal/platform/work"
)

const worthWaking = 30 * time.Microsecond

// shared remembers how some work was shared the last time, so that workers only stay awake when it pays.
type shared struct {
	workers int           // that it was worth, 0 or 1 without help
	rest    time.Duration // until the next shared work
}

// crew knows what the workers did in the last tick.
type crew struct {
	first *shared       // shared work of a tick, nil when there was none
	early time.Duration // it came so long after the start of the tick
	last  *shared       // in the running tick
	ended time.Duration
}

// fan runs f for every item, with as many workers as the estimate is worth, or alone when waking them takes longer than the
// work. An estimate of 0 means unknown. It returns how long all items took together.
func (e *Engine) fan(items int, estimate time.Duration, s *shared, f func(worker, item int)) (spent time.Duration) {
	if items == 0 {
		return 0
	}
	e.fanned.Store(true)
	defer e.fanned.Store(false)
	start := e.clock.Now()
	if items == 1 || estimate > 0 && estimate < worthWaking {
		for i := range items {
			f(0, i)
		}
		s.workers = 1
		return e.clock.Now() - start
	}
	c := &e.crew
	if c.last != nil {
		c.last.rest = start - c.ended
	} else {
		c.first, c.early = s, start-e.tick.Start
	}
	c.last = s
	workers := e.pool.Workers()
	if estimate > 0 {
		workers = e.pool.Need(estimate)
	}
	spent = e.pool.Do(items, workers, f)
	c.ended = e.clock.Now()
	s.workers = min(e.pool.Need(spent), items)
	if s.rest > work.Patience {
		e.pool.Rest()
	}
	return spent
}

// expect wakes the workers for work that is still being prepared.
func (e *Engine) expect(s *shared) {
	if s.workers > 1 && e.exact {
		e.pool.Wake(s.workers)
	}
}

// callCrew wakes the workers for a tick that is about to start, unless their first work comes much later.
func (e *Engine) callCrew() {
	if c := &e.crew; c.first != nil && c.early < work.Patience {
		e.expect(c.first)
	}
}

// dismiss ends the shared work of a tick.
func (e *Engine) dismiss() {
	c := &e.crew
	if c.last == nil {
		c.first = nil
	} else {
		c.last.rest, c.last = e.period, nil
	}
	e.pool.Rest()
}
