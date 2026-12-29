package tick

import (
	"testing"
	"time"
)

func TestFrozenTicks(t *testing.T) {
	e := newEngine(t, 1)
	moved, players, changes := 0, 0, 0
	e.AddSerial(Resting(serialFunc{"world", func(*Tick) { moved++ }}))
	e.AddSerial(serialFunc{"players", func(*Tick) { players++ }})
	e.OnPace(func(Pace, bool) { changes++ }, nil)
	run := func(ticks, wantMoved int) {
		t.Helper()
		moved, players = 0, 0
		for range ticks {
			e.step()
		}
		if moved != wantMoved || players != ticks {
			t.Errorf("in %d ticks the world moved %d times and players %d times, want %d", ticks, moved, players, wantMoved)
		}
	}
	run(3, 3)
	if e.Step(5) || e.StopStep() || e.StopSprint() {
		t.Error("there is something to step or to stop")
	}
	e.Freeze(true)
	run(3, 0)
	if !e.Step(2) {
		t.Error("no steps although time is frozen")
	}
	run(5, 2)
	e.Step(10)
	run(1, 1)
	if !e.StopStep() {
		t.Error("the steps cannot be stopped")
	}
	run(3, 0)
	e.Freeze(false)
	run(2, 2)
	if changes != 5 {
		t.Errorf("%d changes were told", changes)
	}
}

func TestRates(t *testing.T) {
	e := newEngine(t, 1)
	for rate, want := range map[float64]time.Duration{20: 50 * time.Millisecond, 100: 10 * time.Millisecond, 0: time.Second, 1e9: 100 * time.Microsecond} {
		if e.SetRate(rate); e.period != want {
			t.Errorf("at a rate of %v a tick takes %v, want %v", rate, e.period, want)
		}
	}
}

// TestSprint has a rate of one tick in a second, so that only a sprint can end soon.
func TestSprint(t *testing.T) {
	e := newEngine(t, 1)
	e.SetRate(SlowRate)
	done := make(chan int, 2)
	e.OnPace(nil, func(ticks int, _ time.Duration) { done <- ticks })
	defer e.start(t)()
	e.Post(func() { e.Freeze(true); e.Sprint(200) })
	if n := receive(t, done, "the end of the sprint"); n != 200 {
		t.Errorf("the sprint had %d ticks", n)
	}
	frozen := make(chan Pace, 1)
	e.Post(func() { frozen <- e.Pace() })
	if p := receive(t, frozen, "the pace"); !p.Frozen || p.Sprint != 0 {
		t.Errorf("afterwards it is %+v", p)
	}
	e.Post(func() { e.Sprint(1 << 30); e.StopSprint() })
	if n := receive(t, done, "the end of the second sprint"); n != 0 {
		t.Errorf("the second sprint had %d ticks", n)
	}
}
