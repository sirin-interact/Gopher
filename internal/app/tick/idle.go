package tick

import "time"

const (
	minMargin  = time.Millisecond
	maxMargin  = 4 * time.Millisecond
	wakeBefore = 300 * time.Microsecond // what parked workers need to come back

	overloadAfter = 2 * time.Second
	overloadEvery = 15 * time.Second
)

// idle serves both queues until the next tick is due, the loop stops or a detour is requested.
func (e *Engine) idle() {
	e.enter(&phaseNames[PhaseIdle])
	sleepUntil := e.due
	exact := e.pool.Workers() > 1 && e.online() > 0 // spinning would starve a machine with one or two CPUs
	if exact {
		sleepUntil -= e.margin
	}
	e.free = sleepUntil
	defer func() { e.free = 0 }()
	for slept := false; ; {
		e.Serve()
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
			e.meter.phase[PhaseIdle] += e.clock.Now() - now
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
	if exact {
		e.spin()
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
	for woken := false; ; e.clock.Pause() {
		now := e.clock.Now()
		if !woken && now >= e.due-wakeBefore {
			woken = true
			e.pool.Wake()
			e.plugins.Prewake()
			e.meter.phase[PhaseWake] = e.clock.Now() - now
		}
		if now >= e.due {
			return
		}
		e.Serve()
	}
}

// lag collects skipped time until it is worth a warning.
type lag struct {
	total, last, warned time.Duration
}

// advance sets the next deadline. A loop more than one tick behind skips the missed ticks instead of catching up.
func (e *Engine) advance() {
	if e.sprinted() {
		return
	}
	e.due += e.period
	now := e.clock.Now()
	behind := now - e.due
	if behind <= e.period {
		return
	}
	e.due = now
	skipped := behind / e.period
	e.meter.skip(uint64(skipped))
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
