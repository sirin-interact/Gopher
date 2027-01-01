package tick

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/platform/work"
)

// scriptPool writes down what the engine wants. Its clock only moves when somebody works.
type scriptPool struct {
	inlinePool
	now *time.Duration
	log *[]string
}

func (p scriptPool) add(format string, args ...any) {
	*p.log = append(*p.log, fmt.Sprintf(format, args...))
}
func (p scriptPool) Wake(n int) { p.add("wake %d", n) }
func (p scriptPool) Rest()      { p.add("rest") }
func (p scriptPool) Do(items, workers int, f func(worker, item int)) time.Duration {
	p.add("%d items for %d", items, workers)
	start := *p.now
	p.inlinePool.Do(items, workers, f)
	spent := *p.now - start
	*p.now = start + spent/time.Duration(workers)
	return spent
}

func newScript(t *testing.T) (e *testEngine, now *time.Duration, log *[]string) {
	e, now, log = newEngine(t, 8), new(time.Duration), new([]string)
	*now = time.Hour
	e.pool = scriptPool{inlinePool{8}, now, log}
	e.clock.Now = func() time.Duration { return *now }
	e.clock.Pause = func() { *now += time.Microsecond }
	e.period = Period
	e.exact = true
	return e, now, log
}

func TestWorkersFollowTheWork(t *testing.T) {
	const us = time.Microsecond
	e, now, log := newScript(t)
	var before, between time.Duration
	first, second := 0, 0
	each := 5 * us
	work := func(*Tick, int, int) { *now += each }
	e.AddSerial(serialFunc{"before", func(*Tick) { *now += before }})
	e.AddLight(batchFunc{"first", func(*Tick) int { return first }, work})
	e.AddPublish(batchFunc{"between", func(*Tick) int { *now += between; return 0 }, nil})
	e.AddPublish(batchFunc{"second", func(*Tick) int { return second }, work})
	for _, c := range []struct {
		name                        string
		before, between, workerTime time.Duration
		first, second               int
		want                        []string
	}{
		{"nothing to do", 0, 0, 5 * us, 0, 0, []string{"rest"}},
		{"nothing is known yet", 0, 20 * us, 5 * us, 12, 6, []string{"12 items for 8", "6 items for 8", "rest"}},
		{"both are known", 0, 20 * us, 5 * us, 12, 6, []string{"wake 7", "wake 7", "12 items for 7", "wake 4", "6 items for 4", "rest", "rest"}},
		{"less than it is worth", 0, 20 * us, 5 * us, 12, 2, []string{"wake 7", "wake 7", "12 items for 7", "wake 4", "rest"}},
		{"one is left", 0, 20 * us, 5 * us, 12, 0, []string{"wake 7", "wake 7", "12 items for 7", "rest", "rest"}},
		{"a long break", 0, 300 * us, 5 * us, 12, 12, []string{"wake 7", "wake 7", "12 items for 7", "rest", "12 items for 7", "rest", "rest"}},
		{"the break is known", 0, 300 * us, 5 * us, 12, 12, []string{"wake 7", "wake 7", "12 items for 7", "rest", "wake 7", "12 items for 7", "rest", "rest"}},
		{"it begins late", 900 * us, 20 * us, 5 * us, 12, 12, []string{"wake 7", "wake 7", "12 items for 7", "rest", "wake 7", "12 items for 7", "rest", "rest"}},
		{"nobody comes too early", 900 * us, 20 * us, 5 * us, 12, 12, []string{"wake 7", "12 items for 7", "wake 7", "12 items for 7", "rest", "rest"}},
	} {
		before, between, each, first, second = c.before, c.between, c.workerTime, c.first, c.second
		*log = (*log)[:0]
		e.due = *now + time.Millisecond
		e.spin()
		e.step()
		if !slices.Equal(*log, c.want) {
			t.Errorf("%s: %q\nwant %q", c.name, *log, c.want)
		}
	}
}

func TestWorkersRestAfterABurst(t *testing.T) {
	e, now, log := newScript(t)
	s := &aheadFunc{serialFunc{"burst", func(*Tick) {}}, 8, func(_, _ int) { *now += 50 * time.Microsecond }}
	e.AddSerial(s)
	e.step()
	if !slices.Contains(*log, "8 items for 8") {
		t.Fatal("the burst was not shared", *log)
	}
	s.items = 0
	e.step() // discover the gap
	*log = (*log)[:0]
	e.step()
	if !slices.Equal(*log, []string{"rest"}) {
		t.Fatal("kept waking workers without work", *log)
	}
}

func TestNapsEndInTime(t *testing.T) {
	const late = 70 * time.Microsecond
	e, now, _ := newScript(t)
	naps, awake := 0, time.Duration(0)
	e.clock.Pause = func() { *now += time.Microsecond; awake += time.Microsecond }
	e.clock.Nap = func(d time.Duration) {
		if d <= 0 || d > longestNap {
			t.Errorf("a nap of %v", d)
		}
		*now += d + late
		naps++
	}
	for n := range 200 {
		naps, awake = 0, 0
		e.due = *now + 2*time.Millisecond
		e.spin()
		if delay := *now - e.due; delay < 0 || delay > time.Microsecond {
			t.Fatalf("tick %d is %v late", n, delay)
		}
		if n > 100 && (naps == 0 || awake > work.Rising+2*late) {
			t.Fatalf("tick %d: %d naps, awake for %v", n, naps, awake)
		}
	}
	e.worked = longTick + 1
	if e.nap(time.Millisecond) {
		t.Error("a nap before a tick that needs a fast processor")
	}
	e.worked = longTick
	e.clock.Nap = func(d time.Duration) { *now += d + time.Second }
	e.nap(time.Millisecond)
	if e.overnap != maxOvernap {
		t.Errorf("naps are said to last %v longer after a stall", e.overnap)
	}
}
