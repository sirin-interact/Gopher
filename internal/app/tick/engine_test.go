package tick

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

func TestPhasesRunInOrder(t *testing.T) {
	e := newEngine(t, 2)
	e.AddLevel(&Level{Blocks: newGrid(4)})
	var got []string
	step := func(name string) serialFunc {
		return serialFunc{name, func(*Tick) { got = append(got, name) }}
	}
	e.AddEnd(step("end"))
	for _, name := range []string{"publish", "light"} {
		add := map[string]func(Batch){"publish": e.AddPublish, "light": e.AddLight}[name]
		add(batchFunc{name, func(*Tick) int { got = append(got, name); return 3 }, func(*Tick, int, int) {
			if !e.InParallel() {
				t.Error("InParallel is false inside a batch")
			}
		}})
	}
	for s := range Stages {
		e.AddCommit(s, step(fmt.Sprint("commit ", s)))
	}
	e.AddParallel(Entities, parallelFunc{"compute", func(_ *Tick, dst []RegionKey) []RegionKey {
		got = append(got, "compute")
		return append(dst, RegionKey{})
	}, func(_ *Tick, _ int, _ RegionKey, _ []geom.ChunkPos, dst []Intent) []Intent {
		return append(dst, Intent{Kind: Custom, Do: func(*Tick) { got = append(got, "intent") }})
	}})
	e.AddSerial(step("serial 1"))
	e.AddSerial(step("serial 2"))
	e.AddInput(step("input"))
	e.Post(func() { got = append(got, "post"); e.Post(func() { got = append(got, "late post") }) })
	e.step()
	want := []string{"post", "input", "serial 1", "serial 2", "compute", "commit 0", "commit 1", "intent", "commit 2", "commit 3", "light", "publish", "end"}
	if !slices.Equal(got, want) {
		t.Errorf("order\n got %q\nwant %q", got, want)
	}
	if beats, reclaims := e.testPlugins.Beats.Load(), e.testSlots.reclaimed; beats != 1 || reclaims != 1 {
		t.Errorf("%d heartbeats, %d reclaims, want one each", beats, reclaims)
	}
}

// TestWorldsAreAtWorkInTheMiddleOfATick, when plugins had better not take one away.
func TestWorldsAreAtWorkInTheMiddleOfATick(t *testing.T) {
	e := newEngine(t, 1)
	var busy []string
	look := func(name string) serialFunc {
		return serialFunc{name, func(*Tick) {
			if e.Ticking() {
				busy = append(busy, name)
			}
		}}
	}
	e.AddInput(look("input"))
	e.AddSerial(look("serial"))
	for s := range Stages {
		e.AddCommit(s, look(fmt.Sprint("commit ", s)))
	}
	e.AddEnd(look("end"))
	e.Post(func() { look("post").run(nil) })
	look("before").run(nil)
	e.step()
	look("after").run(nil)
	if want := []string{"serial", "commit 0", "commit 1", "commit 2", "commit 3"}; !slices.Equal(busy, want) {
		t.Errorf("the worlds are at work in %q, not in %q", busy, want)
	}
}

// blockingPlugins waits inside Fire the way the plugin host adapter does: for its own answer and for the engine.
type blockingPlugins struct {
	fake.Plugins
	engine *Engine
	answer chan struct{}
	firing atomic.Bool
}

func (p *blockingPlugins) Fire(event.Event) {
	p.firing.Store(true)
	defer p.firing.Store(false)
	for {
		p.engine.Serve()
		select {
		case <-p.answer:
			return
		case <-p.engine.Signal():
		}
	}
}

func TestFireWaitsForReenterButNotForPost(t *testing.T) {
	p := &blockingPlugins{answer: make(chan struct{})}
	e := newEngineWith(t, 2, p)
	p.engine = e.Engine
	fired := make(chan struct{})
	e.AddSerial(serialFunc{"fire once", func(tk *Tick) {
		if tk.Number == 1 {
			close(fired)
			p.Fire(&blockEvent{})
		}
	}})
	stop := e.start(t)
	defer stop()
	receive(t, fired, "Fire")
	posted := make(chan bool, 1)
	e.Post(func() { posted <- p.firing.Load() })
	if !e.TryReenter(func() {
		if !p.firing.Load() {
			t.Error("Reenter ran after Fire")
		}
		close(p.answer)
	}) {
		t.Fatal("TryReenter refused the first call")
	}
	if receive(t, posted, "Post") {
		t.Error("Post ran inside Fire")
	}
}

func TestWaitServesReenterOnly(t *testing.T) {
	e := newEngine(t, 1)
	stop := e.start(t)
	defer stop()
	entered, chunk := make(chan struct{}), make(chan struct{})
	result := make(chan error, 2)
	waiting := false
	e.Post(func() {
		waiting = true
		close(entered)
		result <- e.Wait(t.Context(), chunk)
		ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
		defer cancel()
		result <- e.Wait(ctx, make(chan struct{}))
		waiting = false
	})
	receive(t, entered, "Wait")
	posted := make(chan bool, 1)
	e.Post(func() { posted <- waiting })
	for range 100 {
		served := make(chan bool)
		e.Reenter(func() { served <- waiting })
		if !receive(t, served, "Reenter during Wait") {
			t.Fatal("Reenter ran outside of Wait")
		}
	}
	close(chunk)
	if err := receive(t, result, "Wait to end"); err != nil {
		t.Errorf("Wait = %v", err)
	}
	if err := receive(t, result, "Wait to time out"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Wait = %v, want deadline exceeded", err)
	}
	if receive(t, posted, "Post") {
		t.Error("Post ran inside Wait")
	}
}

func TestWaitPrefersTheResult(t *testing.T) {
	e := newEngine(t, 1)
	done := make(chan struct{})
	close(done)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for range 100 {
		if err := e.Wait(ctx, done); err != nil {
			t.Fatalf("Wait = %v although the result is there", err)
		}
	}
}

func TestReenterIsServedBetweenPhasesAndTicks(t *testing.T) {
	e := newEngine(t, 1)
	e.period = time.Hour
	stop := e.start(t)
	defer stop()
	for range 1000 {
		done := make(chan struct{})
		e.Reenter(func() { close(done) })
		receive(t, done, "Reenter between ticks")
	}
}

func TestBusyReenterCallersDoNotHoldUpTheTick(t *testing.T) {
	e := newEngine(t, 1)
	stop := e.start(t)
	var quit atomic.Bool
	var again func()
	again = func() {
		if !quit.Load() {
			e.Reenter(again)
			e.Reenter(func() {})
		}
	}
	e.Reenter(again)
	for start := e.Stats().Ticks; e.Stats().Ticks < start+20; {
		time.Sleep(time.Millisecond)
	}
	quit.Store(true)
	stop()
}

func TestReenterLimit(t *testing.T) {
	e := newEngine(t, 1)
	n := 0
	for range ReenterLimit {
		if !e.TryReenter(func() { n++ }) {
			t.Fatal("refused below the limit")
		}
	}
	if e.TryReenter(func() { n++ }) {
		t.Error("accepted above the limit")
	}
	e.Serve()
	if n != ReenterLimit || e.Pending() {
		t.Errorf("%d calls ran, pending %v", n, e.Pending())
	}
	if !e.TryReenter(func() {}) {
		t.Error("refused after the queue was served")
	}
}

func TestQueuesKeepTheOrderOfEachProducer(t *testing.T) {
	e := newEngine(t, 1)
	stop := e.start(t)
	const producers, each = 8, 5000
	var last [producers][2]int
	var wg sync.WaitGroup
	for p := range producers {
		wg.Go(func() {
			for i := range each {
				for q, put := range []func(func()){e.Post, e.Reenter} {
					put(func() {
						if last[p][q] != i {
							t.Errorf("producer %d, queue %d: call %d after %d", p, q, i, last[p][q])
						}
						last[p][q] = i + 1
					})
				}
			}
		})
	}
	wg.Wait()
	if err := e.Ask(t.Context(), func() {}); err != nil {
		t.Fatal(err)
	}
	stop()
	for p := range last {
		if last[p] != [2]int{each, each} {
			t.Errorf("producer %d: %v calls ran, want %d of each", p, last[p], each)
		}
	}
}

func TestAsk(t *testing.T) {
	e := newEngine(t, 1)
	stop := e.start(t)
	defer stop()
	ran := false
	if err := e.Ask(t.Context(), func() {
		ran = e.OnTick()
		if err := e.Ask(t.Context(), func() {}); !errors.Is(err, ErrOnTick) {
			t.Errorf("Ask on the tick goroutine = %v", err)
		}
	}); err != nil || !ran {
		t.Errorf("Ask = %v, on the tick goroutine: %v", err, ran)
	}
	if e.OnTick() {
		t.Error("OnTick is true on the test goroutine")
	}

	entered, leave := make(chan struct{}), make(chan struct{})
	e.Post(func() { close(entered); <-leave })
	receive(t, entered, "Post")
	ctx, cancel := context.WithCancel(t.Context())
	late := make(chan error)
	go func() { late <- e.Ask(ctx, func() { t.Error("ran after its context had ended") }) }()
	cancel()
	if err := receive(t, late, "Ask to give up"); !errors.Is(err, context.Canceled) {
		t.Errorf("Ask = %v, want canceled", err)
	}
	orphan := make(chan error)
	go func() { orphan <- e.Ask(t.Context(), func() {}) }()
	for e.posted.len() < 2 {
		runtime.Gosched()
	}
	e.Stop("over")
	close(leave)
	if err := receive(t, orphan, "Ask to notice the end"); !errors.Is(err, ErrStopped) {
		t.Errorf("Ask = %v, want ErrStopped", err)
	}
	if err := e.Ask(t.Context(), func() { t.Error("ran after the end") }); !errors.Is(err, ErrStopped) {
		t.Errorf("Ask after the end = %v", err)
	}
}

func TestStopFinishesTheTick(t *testing.T) {
	e := newEngine(t, 1)
	ended := 0
	e.AddSerial(serialFunc{"stop", func(tk *Tick) {
		if tk.Number == 3 {
			e.Stop("enough")
		}
	}})
	e.AddEnd(serialFunc{"end", func(*Tick) { ended++ }})
	if err := e.Run(t.Context()); err != nil || ended != 3 {
		t.Errorf("Run = %v after %d ticks", err, ended)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := newEngine(t, 1).Run(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Run with an ended context = %v", err)
	}
}

func TestDetourReplacesTheRestOfTheTick(t *testing.T) {
	e := newEngine(t, 2)
	e.AddLevel(&Level{Blocks: newGrid(4)})
	var got []string
	log := func(s string) { got = append(got, s) }
	lose := func(where string) { e.Detour(func() { log("detour after " + where) }) }
	e.AddInput(serialFunc{"input", func(*Tick) { log("tick") }})
	e.AddSerial(serialFunc{"serial", func(tk *Tick) {
		if tk.Number == 1 {
			lose("serial")
		}
	}})
	emit(e,
		Intent{Kind: Custom, Do: func(tk *Tick) { log("intent 1") }},
	)
	e.AddParallel(Entities, parallelFunc{"two", oneRegion, func(tk *Tick, _ int, _ RegionKey, _ []geom.ChunkPos, dst []Intent) []Intent {
		return append(dst,
			Intent{Kind: Custom, Do: func(*Tick) { lose("commit") }},
			Intent{Kind: Custom, Do: func(*Tick) { log("intent after the detour") }})
	}})
	e.AddCommit(BlockEntities, serialFunc{"commit", func(*Tick) { log("commit after the detour") }})
	e.AddEnd(serialFunc{"end", func(*Tick) { log("end") }})
	e.AddInput(serialFunc{"stop", func(tk *Tick) {
		if tk.Number == 2 {
			e.Stop("enough")
		}
	}})
	if err := e.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	want := []string{"tick", "detour after serial", "tick", "intent 1", "detour after commit"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestWorkersGoAheadOfASystem(t *testing.T) {
	e := newEngine(t, 4)
	var done [100]atomic.Bool
	var before, after bool
	e.AddCommit(Entities, serialFunc{"before", func(*Tick) { before = true }})
	e.AddCommit(Entities, aheadFunc{serialFunc{"system", func(*Tick) {
		for i := range done {
			if !done[i].Load() {
				t.Errorf("item %d is not done", i)
			}
		}
		if e.InParallel() || after {
			t.Error("the system does not run alone")
		}
	}}, len(done), func(_, item int) {
		if !before || after || !e.InParallel() || done[item].Swap(true) {
			t.Errorf("item %d comes at the wrong time", item)
		}
	}})
	e.AddCommit(Entities, serialFunc{"after", func(*Tick) { after = true }})
	if e.step(); !after {
		t.Error("the stage has not ended")
	}
}

// TestBatchesSettleBeforePluginsCall, or a plugin could change something in between that nobody would notice.
func TestBatchesSettleBeforePluginsCall(t *testing.T) {
	for _, items := range []int{0, 1, 100} {
		e := newEngine(t, 4)
		var got []string
		var done atomic.Int32
		e.AddPublish(settledFunc{batchFunc{"work", func(*Tick) int {
			e.Reenter(func() { got = append(got, "call") })
			return items
		}, func(*Tick, int, int) { done.Add(1) }}, func() {
			if e.InParallel() || int(done.Load()) != items {
				t.Errorf("settles after %d of %d items, parallel %v", done.Load(), items, e.InParallel())
			}
			got = append(got, "settled")
		}})
		if e.step(); !slices.Equal(got, []string{"settled", "call"}) {
			t.Errorf("%d items: %q", items, got)
		}
	}
}

// TestSystemsShareTheirPreparation has a system that needs the workers before it can tell its regions.
func TestSystemsShareTheirPreparation(t *testing.T) {
	e := newEngine(t, 4)
	e.AddLevel(&Level{Blocks: newGrid(8)})
	items, done, ready := 100, atomic.Int32{}, int32(0)
	prepare := e.Together(batchFunc{"parts", func(*Tick) int { return items }, func(t *Tick, _, item int) {
		if t.Number == 0 || item >= items {
			panic("nobody asked for that")
		}
		done.Add(1)
	}})
	e.AddParallel(Entities, parallelFunc{"system", func(t *Tick, dst []RegionKey) []RegionKey {
		prepare()
		ready = done.Load()
		return newGrid(8).regions(t, dst)
	}, func(_ *Tick, _ int, _ RegionKey, _ []geom.ChunkPos, dst []Intent) []Intent {
		if ready != done.Load() {
			t.Error("somebody prepares something while the system works")
		}
		return dst
	}})
	for i, want := range []int32{100, 200, 200, 300} {
		items = 100
		if i == 2 {
			items = 0
		}
		if e.step(); ready != want {
			t.Errorf("tick %d: %d parts are ready, want %d", i, ready, want)
		}
	}
}

func TestWorkerPanicEndsTheLoop(t *testing.T) {
	e := newEngine(t, 4)
	e.AddPublish(batchFunc{"broken", func(*Tick) int { return 100 }, func(_ *Tick, _, item int) {
		if item == 42 {
			panic("item 42")
		}
	}})
	defer func() {
		if p, ok := recover().(*work.Panic); !ok || p.Value != "item 42" {
			t.Errorf("recovered %v", p)
		}
		if e.InParallel() || e.Where() != "broken" {
			t.Errorf("after the panic: parallel %v, in %q", e.InParallel(), e.Where())
		}
		asked := make(chan error)
		go func() { asked <- e.Ask(t.Context(), func() {}) }()
		if err := receive(t, asked, "Ask after the panic"); !errors.Is(err, ErrStopped) {
			t.Errorf("Ask after the panic = %v", err)
		}
	}()
	e.Run(t.Context())
}

func TestWithoutPlayersTheLoopDoesNotSpin(t *testing.T) {
	e := newEngine(t, 2)
	e.period = 10 * time.Millisecond
	e.AddPublish(batchFunc{"work", func(*Tick) int { return 2 }, func(*Tick, int, int) { time.Sleep(time.Millisecond) }})
	var pauses atomic.Int64
	e.clock.Pause = func() { pauses.Add(1); runtime.Gosched() }
	stop := e.start(t)
	defer stop()
	run := func(ticks uint64) {
		for start := e.Stats().Ticks; e.Stats().Ticks < start+ticks; {
			time.Sleep(time.Millisecond)
		}
	}
	run(5)
	if n := pauses.Load() + e.testPool.wakes.Load() + int64(e.testPlugins.Prewakes.Load()); n != 0 {
		t.Errorf("%d pauses and wake-ups with nobody online", n)
	}
	e.players.Store(1)
	run(20)
	if pauses.Load() == 0 || e.testPool.wakes.Load() == 0 || e.testPlugins.Prewakes.Load() == 0 {
		t.Errorf("with a player: %d pauses, %d pool wake-ups, %d prewakes", pauses.Load(), e.testPool.wakes.Load(), e.testPlugins.Prewakes.Load())
	}
}

func TestLateTicksWakeEverybodyToo(t *testing.T) {
	e := newEngine(t, 2)
	e.players.Store(1)
	e.crew.first = &shared{workers: 2}
	e.due = e.clock.Now() - time.Second
	e.idle()
	if pool, plugins := e.testPool.wakes.Load(), e.testPlugins.Prewakes.Load(); pool != 1 || plugins != 1 {
		t.Errorf("%d pool wake-ups and %d prewakes before a late tick, want one each", pool, plugins)
	}
}

func TestTimeLeftBetweenTicks(t *testing.T) {
	e := newEngine(t, 1)
	e.period = 50 * time.Millisecond
	var between, inside time.Duration
	asked := make(chan struct{})
	e.AddInput(serialFunc{"input", func(tk *Tick) {
		if tk.Number == 2 {
			inside = e.Left()
			e.Post(func() { between = e.Left(); close(asked) })
		}
	}})
	stop := e.start(t)
	receive(t, asked, "a posted function")
	stop()
	if inside != 0 || between <= 0 || between > e.period {
		t.Errorf("%v left in a tick and %v after it", inside, between)
	}
}

func TestSmallBatchesStayOnTheTickGoroutine(t *testing.T) {
	const each = 5 * time.Microsecond
	e := newEngine(t, 8)
	var now atomic.Int64
	e.clock.Now = func() time.Duration { return time.Duration(now.Load()) }
	items := 0
	e.AddPublish(batchFunc{"batch", func(*Tick) int { return items }, func(*Tick, int, int) { now.Add(int64(each)) }})
	e.publish[0].perItem = each
	for i, c := range []struct {
		items    int
		parallel bool
	}{{4, false}, {4, false}, {500, true}} {
		items = c.items
		before := e.testPool.runs.Load()
		e.step()
		if parallel := e.testPool.runs.Load() > before; parallel != c.parallel {
			t.Errorf("tick %d with %d items of %v: on all workers %v, want %v", i, c.items, each, parallel, c.parallel)
		}
	}
}

func TestMarginFollowsTheTimers(t *testing.T) {
	e := newEngine(t, 2)
	adjust := func(ticks int, late time.Duration) time.Duration {
		for range ticks {
			e.adjustMargin(late)
		}
		return e.margin
	}
	if m := adjust(2000, 500*time.Microsecond); m != minMargin {
		t.Errorf("margin %v with punctual timers", m)
	}
	if m := adjust(1, 2*time.Millisecond); m != 3*time.Millisecond {
		t.Errorf("margin %v after a timer was 2 ms late", m)
	}
	if m := adjust(100, 500*time.Microsecond); m < 2*time.Millisecond {
		t.Errorf("margin %v only 5 seconds later", m)
	}
	if m := adjust(1, time.Second); m != maxMargin {
		t.Errorf("margin %v after a stall", m)
	}
}

func TestSlowTicksAreMadeUpFor(t *testing.T) {
	e := newEngine(t, 1)
	now := time.Hour
	e.clock.Now = func() time.Duration { return now }
	e.period, e.due, e.catchUp = Period, now, 5
	now += 260 * time.Millisecond
	e.advance()
	quick := 0
	for ; e.due <= now; quick++ {
		e.advance()
	}
	if quick != 5 || e.Stats().Skipped != 0 {
		t.Errorf("%d quick ticks follow, %d are skipped", quick, e.Stats().Skipped)
	}
	now += 2 * time.Second
	if e.advance(); e.Stats().Skipped == 0 || e.due != now {
		t.Error("two seconds are made up for")
	}
}

func TestSlowTicksAreSkippedAndReported(t *testing.T) {
	e := newEngine(t, 1)
	now := time.Hour
	e.clock.Now = func() time.Duration { return now }
	e.period = Period
	e.due = now
	tick := func(took time.Duration) { now = max(now, e.due) + took; e.advance() }
	tick(90 * time.Millisecond)
	if e.Stats().Skipped != 0 || e.due != time.Hour+50*time.Millisecond {
		t.Fatalf("less than one tick behind: skipped %d, due %v", e.Stats().Skipped, e.due)
	}
	tick(0)
	tick(1050 * time.Millisecond)
	if e.Stats().Skipped != 20 || e.due != now {
		t.Fatalf("one second behind: skipped %d, due in %v", e.Stats().Skipped, e.due-now)
	}
	if log := e.testLog.lines; len(log) != 0 {
		t.Errorf("warned too early: %q", log)
	}
	tick(1050 * time.Millisecond)
	want := []string{"Can't keep up! Is the server overloaded? Running 2000ms or 40 ticks behind"}
	if log := e.testLog.lines; !slices.Equal(log, want) {
		t.Errorf("log: %q", log)
	}
	for range 10 {
		tick(1050 * time.Millisecond)
	}
	if n := len(e.testLog.lines); n != 1 {
		t.Errorf("%d warnings within 15 seconds", n)
	}
	e.quiet, e.testLog.lines = true, nil
	now += time.Minute
	for range 10 {
		tick(1050 * time.Millisecond)
	}
	if log := e.testLog.lines; len(log) != 0 {
		t.Errorf("the owner does not want to hear of it: %q", log)
	}
}

func TestPluginsHearOfTheEndOfATick(t *testing.T) {
	e := newEngine(t, 1)
	e.period = 200 * time.Millisecond
	slow := func(*Tick) {
		for start := e.clock.Now(); e.clock.Now()-start < 5*time.Millisecond; {
			runtime.Gosched()
		}
	}
	e.AddEnd(serialFunc{"end", slow})
	var heard []event.TickEnd
	e.testPlugins.On(event.KindTickEnd, func(x event.Event) {
		heard = append(heard, *x.(*event.TickEnd))
		if len(heard) == 2 {
			e.Stop("enough")
		}
	})
	if err := e.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	for i, x := range heard {
		if x.Tick != int64(i+1) || x.Took < int64(5*time.Millisecond) || x.Left > int64(e.period)-x.Took || x.Left < int64(e.period)-x.Took-int64(e.period/2) {
			t.Errorf("end of tick %d: %+v", i+1, x)
		}
	}
	if len(heard) != 2 || time.Duration(heard[1].Took) > e.Stats().MSPT[0]*2 {
		t.Errorf("heard %+v, the server says %v", heard, e.Stats().MSPT)
	}
}

func TestStatsCountWorkBetweenTicksOnce(t *testing.T) {
	e := newEngine(t, 1)
	const ms = time.Millisecond
	now := time.Hour
	e.clock.Now = func() time.Duration { return now }
	e.due = now + 7*ms
	e.Reenter(func() { now += 2 * ms })
	e.Post(func() { now += 5 * ms })
	e.AddEnd(serialFunc{"end", func(*Tick) { now += ms }})
	e.testPlugins.On(event.KindTickEnd, func(event.Event) { now += 3 * ms })
	e.idle()
	e.step()
	if s := e.Stats(); s.MSPT[0] != 11*ms || s.Phase[PhaseIdle] != 7*ms || s.Phase[PhaseEnd] != 4*ms {
		t.Errorf("first tick: %+v", s)
	}
	now += 40 * ms
	e.step()
	if s := e.Stats(); s.MSPT[0] != 7500*time.Microsecond || s.Least[0] != 4*ms {
		t.Errorf("second tick: %+v", s)
	}
}

func TestSpinCountsOnlyTheWork(t *testing.T) {
	e := newEngine(t, 1)
	now := time.Hour
	e.clock.Now = func() time.Duration { return now }
	e.clock.Pause = func() { now += time.Millisecond }
	e.due = now + 5*time.Millisecond
	e.Reenter(func() { now += 2 * time.Millisecond })
	e.spin()
	e.step()
	if s := e.Stats(); s.MSPT[0] != 2*time.Millisecond || s.Phase[PhaseIdle] != s.MSPT[0] {
		t.Errorf("work in the spin: %+v", s)
	}
}

func TestTickTimesOfCompletedTicks(t *testing.T) {
	e := newEngine(t, 1)
	if got := e.TickTimes(); len(got) != 0 {
		t.Fatalf("before the first tick: %v", got)
	}
	for n := 1; n <= longWindow+7; n++ {
		e.meter.record(time.Duration(n))
	}
	times := e.TickTimes()
	if len(times) != shortWindow {
		t.Fatalf("got %d samples", len(times))
	}
	for i, d := range times {
		if want := int64(longWindow + 8 - shortWindow + i); d != want {
			t.Fatalf("sample %d: got %d, want %d", i, d, want)
		}
	}
	times[0] = -1
	if e.TickTimes()[0] != longWindow+8-shortWindow {
		t.Error("the caller changed the samples")
	}
}

func TestStats(t *testing.T) {
	e := newEngine(t, 1)
	if s := e.Stats(); s != (Stats{}) {
		t.Errorf("before the first tick: %+v", s)
	}
	record := func(n int, work time.Duration) {
		for range n {
			e.meter.phase[PhaseSerial] = work / 2
			e.AddPluginWait(work / 4)
			e.meter.record(work)
		}
	}
	const ms = time.Millisecond
	record(10, 4*ms)
	if s := e.Stats(); s.MSPT != [3]time.Duration{4 * ms, 4 * ms, 4 * ms} || s.Phase[PhaseSerial] != 2*ms || s.PluginWait != ms {
		t.Errorf("after 10 ticks: %+v", s)
	}
	record(1190, 4*ms)
	record(100, 16*ms)
	if s := e.Stats(); s.MSPT != [3]time.Duration{16 * ms, 10 * ms, 5 * ms} || s.Phase[PhaseSerial] != 8*ms || s.PluginWait != 4*ms || s.Ticks != 1300 {
		t.Errorf("after 1300 ticks: %+v", s)
	}
	record(5000, 8*ms)
	if s := e.Stats(); s.MSPT != [3]time.Duration{8 * ms, 8 * ms, 8 * ms} {
		t.Errorf("after 6300 ticks: %+v", s)
	}
}
