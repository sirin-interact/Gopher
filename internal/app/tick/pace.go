package tick

import (
	"slices"
	"time"
)

// Pace says how time passes.
type Pace struct {
	Rate   float64 // ticks per second
	Frozen bool    // only players move
	Steps  int     // ticks to come that count although time is frozen
	Sprint int     // ticks to come that follow each other without a pause
}

const (
	UsualRate = float64(time.Second / Period)
	SlowRate  = 1
	FastRate  = 10000
)

// Normal reports whether everything moves in the next tick.
func (p *Pace) Normal() bool { return !p.Frozen || p.Steps > 0 }

// pacer changes how time passes. Only the tick goroutine uses it.
type pacer struct {
	Pace
	resting  bool // nobody is there
	before   bool // time was frozen when the sprint began
	ran      int  // ticks of the sprint so far
	since    time.Duration
	Changed  func(p Pace, steps bool)            // hears of a new rate, of frost, and of steps
	Finished func(ticks int, took time.Duration) // hears of the end of a sprint
}

// Pace returns how time passes, for those who change it. Tick goroutine only.
func (e *Engine) Pace() Pace { return e.pace.Pace }

// OnPace sets who hears of changes, and of the end of a sprint.
func (e *Engine) OnPace(changed func(p Pace, steps bool), finished func(ticks int, took time.Duration)) {
	e.pace.Changed, e.pace.Finished = changed, finished
}

func (e *Engine) told(steps bool) {
	if e.pace.Changed != nil {
		e.pace.Changed(e.pace.Pace, steps)
	}
}

// SetRate changes how many ticks a second has.
func (e *Engine) SetRate(perSecond float64) {
	e.pace.Rate = min(max(perSecond, SlowRate), FastRate)
	e.period = time.Duration(float64(time.Second) / e.pace.Rate)
	e.told(false)
}

// Freeze stops everything but players, or lets it go on.
func (e *Engine) Freeze(on bool) {
	e.pace.Frozen = on
	e.told(false)
}

// Rest stops everything but players as well, and is not part of the pace that commands show and change.
func (e *Engine) Rest(on bool) { e.pace.resting = on }

// Step lets some ticks count although time is frozen. It reports false when it is not.
func (e *Engine) Step(ticks int) bool {
	if !e.pace.Frozen {
		return false
	}
	e.pace.Steps = max(ticks, 0)
	e.told(true)
	return true
}

// StopStep reports false when there were no steps to come.
func (e *Engine) StopStep() bool {
	if e.pace.Steps == 0 {
		return false
	}
	e.pace.Steps = 0
	e.told(true)
	return true
}

// Sprint runs some ticks as fast as they can. It reports whether that ends another sprint.
func (e *Engine) Sprint(ticks int) bool {
	again := e.pace.Sprint > 0
	if !again {
		e.pace.before = e.pace.Frozen
	}
	e.pace.Sprint, e.pace.ran, e.pace.since = max(ticks, 1), 0, e.clock.Now()
	e.Freeze(false)
	return again
}

// StopSprint reports false when there was none.
func (e *Engine) StopSprint() bool {
	if e.pace.Sprint == 0 {
		return false
	}
	e.finishSprint()
	return true
}

func (e *Engine) finishSprint() {
	p := &e.pace
	ran, took := p.ran, e.clock.Now()-p.since
	p.Sprint = 0
	e.Freeze(p.before)
	e.due = e.clock.Now()
	if p.Finished != nil {
		p.Finished(ran, took)
	}
}

// begin decides what the next tick does.
func (p *pacer) begin(t *Tick) {
	if t.Still = p.resting || !p.Normal(); p.Steps > 0 {
		p.Steps--
	}
}

// sprinted counts a tick of a sprint, and reports whether the next one follows at once.
func (e *Engine) sprinted() bool {
	if e.pace.Sprint == 0 {
		return false
	}
	e.pace.ran++
	if e.pace.Sprint--; e.pace.Sprint == 0 {
		e.finishSprint()
		return false
	}
	e.due = e.clock.Now()
	return true
}

// Resting wraps a system that has nothing to do while time is frozen.
func Resting(s Serial) Serial { return resting{s} }

type resting struct{ Serial }

func (r resting) Run(t *Tick) {
	if !t.Still {
		r.Serial.Run(t)
	}
}

// RestingWorkers is Resting for a system of the compute phase.
func RestingWorkers(p Parallel) Parallel { return restingWorkers{p} }

type restingWorkers struct{ Parallel }

func (r restingWorkers) Regions(t *Tick, dst []RegionKey) []RegionKey {
	if t.Still {
		return dst
	}
	return r.Parallel.Regions(t, dst)
}

// Recent returns how long the last ticks took, the newest first. Any goroutine.
func (e *Engine) Recent() []time.Duration {
	m := &e.meter
	m.mu.Lock()
	defer m.mu.Unlock()
	list := make([]time.Duration, min(m.ticks, shortWindow))
	for i := range list {
		list[i] = m.work[(m.ticks-1-uint64(i))%longWindow]
	}
	return list
}

// Percentiles returns the times below which 50, 95 and 99 percent of the last ticks stay, and how many those are.
func (e *Engine) Percentiles() (half, most, nearly time.Duration, sample int) {
	list := e.Recent()
	if len(list) == 0 {
		return 0, 0, 0, 0
	}
	slices.Sort(list)
	at := func(share float64) time.Duration { return list[int(share*float64(len(list)-1))] }
	return at(0.5), at(0.95), at(0.99), len(list)
}
