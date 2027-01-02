package tick

import (
	"time"

	"github.com/sirin-interact/gopher/internal/platform/work"
)

const (
	minMargin  = time.Millisecond
	maxMargin  = 4 * time.Millisecond
	wakeBefore = 300 * time.Microsecond // what the server thread of the plugin host needs to come back

	longestNap = 200 * time.Microsecond // Reenter calls wait that long
	minOvernap = 30 * time.Microsecond
	maxOvernap = time.Millisecond
	longTick   = time.Millisecond // before longer ticks nobody naps, as a processor that has just slept begins slowly

	overloadAfter = 2 * time.Second
	overloadEvery = 15 * time.Second
)

// idle serves both queues until the next tick is due, the loop stops or a detour is requested.
func (e *Engine) idle() {
	e.enter(&phaseNames[PhaseIdle])
	sleepUntil := e.due
	e.exact = e.pool.Workers() > 1 && e.online() > 0 // spinning would starve a machine with one or two CPUs
	if e.exact {
		sleepUntil -= e.margin
	}
	e.free = sleepUntil
	defer func() { e.free = 0 }()
	for slept := false; ; {
		e.serveWhileIdle()
		if e.detour != nil || e.reason.Load() != nil {
			return
		}
		now := e.clock.Now()
		if now >= sleepUntil {
			if slept {
				e.adjustMargin(now - sleepUntil)
			}
			break
		}
		if e.runPosted() {
			e.between(now)
			slept = false
			continue
		}
		slept = true
		e.timer.Reset(sleepUntil - now)
		select {
		case <-e.wake:
		case <-e.timer.C:
		}
	}
	e.free = 0
	if e.exact {
		e.spin()
	}
}

// Only time calls that are ready. The rest of the wait until the next
// tick does not count as work.
func (e *Engine) serveWhileIdle() {
	if e.Pending() {
		start := e.clock.Now()
		e.Serve()
		e.between(start)
	}
}

func (e *Engine) between(start time.Duration) {
	took := e.clock.Now() - start
	e.meter.phase[PhaseIdle] += took
	if e.survey != nil {
		e.survey.sum.Between += took
	}
}

// Left returns how long a posted function may take without holding up the next tick, 0 during a tick. Tick goroutine only.
func (e *Engine) Left() time.Duration {
	if e.free == 0 {
		return 0
	}
	return max(e.free-e.clock.Now(), 0)
}

// adjustMargin follows how late timers wake up here: quickly when it gets worse, over half a minute when it gets better.
func (e *Engine) adjustMargin(late time.Duration) {
	e.margin = min(max(late*3/2, e.margin-e.margin/512, minMargin), maxMargin)
}

// spin waits out the margin, because a timer alone would start the tick late.
func (e *Engine) spin() {
	for host, crew := false, false; ; {
		now := e.clock.Now()
		if !host && now >= e.due-wakeBefore {
			host = true
			e.plugins.Prewake()
			e.meter.phase[PhaseWake] += e.clock.Now() - now
		}
		if !crew && now >= e.due-work.Rising {
			crew = true
			e.callCrew()
			e.meter.phase[PhaseWake] += e.clock.Now() - now
		}
		if now >= e.due {
			return
		}
		e.serveWhileIdle()
		if !e.nap(e.due - work.Rising - now) {
			e.clock.Pause()
		}
	}
}

// nap sleeps through a part of the wait. It reports false when there is not enough left for that.
func (e *Engine) nap(left time.Duration) bool {
	d := min(left-e.overnap, longestNap)
	if e.clock.Nap == nil || d <= 0 || e.worked > longTick {
		return false
	}
	start := e.clock.Now()
	e.clock.Nap(d)
	late := e.clock.Now() - start - d
	e.overnap = min(max(late*3/2, e.overnap-e.overnap/64, minOvernap), maxOvernap)
	return true
}

// lag collects skipped time until it is worth a warning.
type lag struct {
	total, last, warned time.Duration
}

// advance sets the next deadline. A loop more than catchUp ticks behind skips the missed ones.
func (e *Engine) advance() {
	if e.sprinted() {
		return
	}
	e.due += e.period
	now := e.clock.Now()
	behind := now - e.due
	if behind <= time.Duration(e.catchUp)*e.period {
		return
	}
	e.due = now
	skipped := behind / e.period
	e.meter.skip(uint64(skipped))
	if e.quiet {
		return
	}
	if now-e.lag.last > overloadEvery {
		e.lag.total = 0
	}
	e.lag.total += behind
	e.lag.last = now
	if e.lag.total >= overloadAfter && (e.lag.warned == 0 || now-e.lag.warned >= overloadEvery) {
		e.log.Warnf("Can't keep up! Is the server overloaded? Running %dms or %d ticks behind", e.lag.total.Milliseconds(), e.lag.total/e.period)
		e.lag.total, e.lag.warned = 0, now
	}
}
