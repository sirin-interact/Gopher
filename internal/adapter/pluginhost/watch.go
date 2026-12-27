package pluginhost

import (
	"fmt"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/gen"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/platform/clock"
)

// suspended is how far apart two looks of the watchdog must be to mean that this whole process, or the machine, stood still.
const suspended = 3 * time.Second

// dump asks the host for its thread stacks. It uses the async channel, because the server thread may be the one that hangs.
func (s *session) dump() { s.async.send(ring.Header{Kind: ring.Oneway, Method: gen.CallDump}, nil) }

// hang measures how long the host has been working on one handler.
type hang struct {
	turn    uint64
	handler ring.Status
	started time.Duration
	seen    time.Duration
}

// look returns the working time of the current handler, and whether it is another one than last time.
func (h *hang) look(t time.Duration, turn uint64, status ring.Status) (stuck time.Duration, fresh bool) {
	status.Heartbeat = 0
	fresh = turn>>1 != h.turn || status != h.handler
	switch {
	case fresh:
		h.turn, h.handler, h.started = turn>>1, status, t
	case turn&1 == 0, t-h.seen > suspended:
		h.started += t - h.seen
	}
	h.seen = t
	return t - h.started, fresh
}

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
	h, next := hang{seen: clock.Now()}, first
	for {
		select {
		case <-s.ended:
			return
		case <-tick.C:
		}
		t, turn := clock.Now(), s.turn.Load()
		if turn>>1 != h.turn {
			s.turnSeen.Store(&turnStart{turn >> 1, t})
		}
		stuck, fresh := h.look(t, turn, s.region.Status())
		if fresh {
			next = first
		}
		if h.turn == 0 || stuck < next || !s.enabled.Load() {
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
