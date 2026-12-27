package pluginhost

import (
	"fmt"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/gen"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/platform/clock"
)

// dump asks the host for its thread stacks. It uses the async channel, because the server thread may be the one that hangs.
func (s *session) dump() { s.async.send(ring.Header{Kind: ring.Oneway, Method: gen.CallDump}, nil) }

// watch reports a handler that does not return and finally ends the host. Time the core spends on an op does not count,
// nor do starting and stopping, which their callers limit.
func (s *session) watch(warn, repeat, kill time.Duration) {
	first := warn
	if kill > 0 {
		first = min(warn, kill)
	}
	step := min(max(min(first, repeat)/10, 5*time.Millisecond), time.Second)
	tick := time.NewTicker(step)
	defer tick.Stop()
	var (
		handler ring.Status
		turn    uint64
		started time.Duration
		next    time.Duration
		before  = clock.Now()
	)
	for {
		select {
		case <-s.ended:
			return
		case <-tick.C:
		}
		t := clock.Now()
		current, status := s.turn.Load(), s.region.Status()
		status.Heartbeat = 0
		if current>>1 != turn {
			turn = current >> 1
			started, handler, next = t, status, first
			s.turnSeen.Store(&turnStart{turn, t})
		}
		switch {
		case status != handler:
			started, handler, next = t, status, first
		case current&1 == 0:
			started += t - before
		}
		before = t
		stuck := t - started
		if turn == 0 || stuck < next || !s.enabled.Load() {
			continue
		}
		if kill > 0 && stuck >= kill {
			s.lose(fmt.Errorf("%w: no progress for %v in %s", ErrLost, stuck.Round(time.Millisecond), s.where()))
			return
		}
		s.log.Error("a plugin blocks the server", "for", stuck.Round(time.Millisecond), "in", s.where())
		s.dump()
		next = stuck + repeat
		if kill > 0 {
			next = min(next, kill)
		}
	}
}

// busyFor returns how long the host has been working on the current call, as precisely as watch looks.
func (s *session) busyFor() time.Duration {
	turn, seen := s.turn.Load()>>1, s.turnSeen.Load()
	if turn == 0 || seen == nil || seen.turn != turn {
		return 0
	}
	return clock.Now() - seen.at
}
