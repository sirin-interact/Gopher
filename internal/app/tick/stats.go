package tick

import (
	"sync"
	"time"
)

const (
	shortWindow = 100 // ticks in 5 seconds
	longWindow  = 1200
)

var windows = [3]uint64{shortWindow, 200, longWindow}

// meter keeps rolling averages. The tick goroutine writes, anyone may read them through Stats.
type meter struct {
	phase  [12]time.Duration // the running tick
	wait   time.Duration
	mu     sync.Mutex
	ticks  uint64
	missed uint64

	work    [longWindow]time.Duration
	workSum [len(windows)]time.Duration

	phases   [shortWindow][12]time.Duration
	phaseSum [12]time.Duration
	waits    [shortWindow]time.Duration
	waitSum  time.Duration
}

func (m *meter) record(work time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := m.ticks
	for i, w := range windows {
		if n >= w {
			m.workSum[i] -= m.work[(n-w)%longWindow]
		}
		m.workSum[i] += work
	}
	m.work[n%longWindow] = work

	slot := n % shortWindow
	for i, d := range m.phase {
		m.phaseSum[i] += d - m.phases[slot][i]
	}
	m.phases[slot] = m.phase
	m.waitSum += m.wait - m.waits[slot]
	m.waits[slot] = m.wait

	m.ticks++
	m.phase = [12]time.Duration{}
	m.wait = 0
}

func (m *meter) skip(n uint64) {
	m.mu.Lock()
	m.missed += n
	m.mu.Unlock()
}

// AddPluginWait counts time the tick goroutine spent waiting for plugins.
func (e *Engine) AddPluginWait(d time.Duration) {
	e.meter.wait += d
	if e.survey != nil {
		e.survey.plugins(d)
	}
}

// TickTimes returns the durations of up to 100 completed ticks, oldest first, in nanoseconds.
func (e *Engine) TickTimes() []int64 {
	m := &e.meter
	m.mu.Lock()
	defer m.mu.Unlock()
	times := make([]int64, min(m.ticks, shortWindow))
	oldest := m.ticks - uint64(len(times))
	for i := range times {
		times[i] = int64(m.work[(oldest+uint64(i))%longWindow])
	}
	return times
}

// Stats may be called from any goroutine. Phase and PluginWait are averages over 5 s.
func (e *Engine) Stats() Stats {
	m := &e.meter
	m.mu.Lock()
	defer m.mu.Unlock()
	s := Stats{Ticks: m.ticks, Skipped: m.missed}
	if m.ticks == 0 {
		return s
	}
	for i, w := range windows {
		n := min(m.ticks, w)
		s.MSPT[i], s.Least[i] = m.workSum[i]/time.Duration(n), m.work[(m.ticks-1)%longWindow]
		for back := range n {
			took := m.work[(m.ticks-1-back)%longWindow]
			s.Least[i], s.Most[i] = min(s.Least[i], took), max(s.Most[i], took)
		}
	}
	recent := time.Duration(min(m.ticks, shortWindow))
	for i, sum := range m.phaseSum {
		s.Phase[i] = sum / recent
	}
	s.PluginWait = m.waitSum / recent
	return s
}
