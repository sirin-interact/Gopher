package tick

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// Period is the length of a tick.
const Period = 50 * time.Millisecond

// Clock is the precise monotonic clock and the pause instruction for spin loops.
type Clock struct {
	Now   func() time.Duration
	Pause func()
	Nap   func(time.Duration) // sleeps for less than a millisecond, nil where the system cannot do that
}

// Logger is the part of platform/log that the engine and the server use.
type Logger interface {
	Infof(format string, args ...any)
	Warnf(format string, args ...any)
	Errorf(format string, args ...any)
}

type Options struct {
	Clock   Clock
	Pool    work.Pool
	Plugins port.Plugins
	Slots   world.Slots
	Online  func() int // with nobody online ticks may start a little late to save CPU
	Log     Logger
	CatchUp int  // ticks that follow each other without a pause after a slow one, before the rest is left out
	Quiet   bool // the log does not say when the rest is left out
}

// Engine implements Loop. Add systems, rules and levels on the tick goroutine, outside of a tick.
type Engine struct {
	clock   Clock
	pool    work.Pool
	plugins port.Plugins
	slots   world.Slots
	online  func() int
	log     Logger
	period  time.Duration
	catchUp int
	quiet   bool

	input, serial, end []*serial
	commits            [Stages][]*serial
	light, publish     []*batch
	parallel           []*parallel
	rules              [kinds]Rule

	posted, reentrant mailbox
	wake              chan struct{}
	timer             *time.Timer
	owner             atomic.Uint64
	reason            atomic.Pointer[string]
	ended             chan struct{}

	tick     Tick
	at       Phase // of the tick under way, PhaseIdle between two
	due      time.Duration
	free     time.Duration // until when posted functions may run, 0 during a tick
	exact    bool          // somebody would notice a late tick
	margin   time.Duration // time before due that the loop does not leave to a timer
	overnap  time.Duration // how much longer than asked naps take
	lap      time.Duration
	worked   time.Duration // in the last tick
	detour   func()
	where    atomic.Pointer[string]
	progress atomic.Uint64
	waits    atomic.Int32 // calls of Wait under way
	long     atomic.Int32 // those of them that may take any time
	lag      lag
	unruled  [256]bool // intent kinds already reported
	meter    meter
	over     event.TickEnd // reused by every tick
	survey   *survey       // nil while nobody asks
	pace     pacer
	plan     plan
	fanned   atomic.Bool
	crew     crew
}

var _ Loop = (*Engine)(nil)

func New(o Options) *Engine {
	e := &Engine{
		clock:   o.Clock,
		pool:    o.Pool,
		plugins: o.Plugins,
		slots:   o.Slots,
		online:  o.Online,
		log:     o.Log,
		period:  Period,
		catchUp: max(o.CatchUp, 1),
		quiet:   o.Quiet,
		margin:  maxMargin,
		overnap: maxOvernap,
		wake:    make(chan struct{}, 1),
		timer:   time.NewTimer(time.Hour),
		ended:   make(chan struct{}),
	}
	e.timer.Stop()
	e.pace.Rate = UsualRate
	e.plan.init(e)
	e.SetRule(SetBlock, Rule{Apply: applyBlock})
	e.SetRule(MoveEntity, Rule{Apply: applyMove, Commit: commitMove})
	e.SetRule(Custom, Rule{Apply: applyCustom})
	return e
}

// AddLevel sets l.Index.
func (e *Engine) AddLevel(l *Level) {
	l.Index = int16(len(e.tick.Levels))
	e.tick.Levels = append(e.tick.Levels, l)
}

// RemoveLevel takes a level away whose chunks and entities are gone. Its index is not used again.
func (e *Engine) RemoveLevel(l *Level) { e.tick.Levels[l.Index] = nil }

// SetRule replaces how intents of kind k take effect. Without Commit the tick goroutine uses Apply.
func (e *Engine) SetRule(k IntentKind, r Rule) {
	if r.Commit == nil && r.Apply != nil {
		r.Commit = func(t *Tick, l *Level, in *Intent) { r.Apply(t, l, in) }
	}
	e.rules[k] = r
}

// AddInput adds a system to phase 1, after the Post queue.
func (e *Engine) AddInput(s Serial) { e.input = append(e.input, newSerial(e, s)) }

// AddSerial adds a system to phase 3.
func (e *Engine) AddSerial(s Serial) { e.serial = append(e.serial, newSerial(e, s)) }

// AddParallel adds a system to phase 4. Its intents take effect in phase 5 or in the given stage of phase 6.
func (e *Engine) AddParallel(stage Stage, p Parallel) {
	parts, _ := p.(Divisible)
	if r, ok := p.(restingWorkers); ok {
		parts, _ = r.Parallel.(Divisible)
	}
	e.parallel = append(e.parallel, &parallel{sys: p, parts: parts, name: p.Name(), stage: stage})
}

// AddCommit adds a system to phase 6, after the intents of its stage.
func (e *Engine) AddCommit(stage Stage, s Serial) {
	e.commits[stage] = append(e.commits[stage], newSerial(e, s))
}

// AddLight adds a system to phase 7.
func (e *Engine) AddLight(b Batch) { e.light = append(e.light, newBatch(e, b)) }

// AddPublish adds a system to phase 8.
func (e *Engine) AddPublish(b Batch) { e.publish = append(e.publish, newBatch(e, b)) }

// AddEnd adds a system to phase 9.
func (e *Engine) AddEnd(s Serial) { e.end = append(e.end, newSerial(e, s)) }

// Stop ends Run after the current tick. Any goroutine; only the first reason counts.
func (e *Engine) Stop(reason string) {
	if e.reason.CompareAndSwap(nil, &reason) {
		e.signal()
	}
}

// Detour makes the loop skip the rest of the current tick and run f in its place. Tick goroutine only.
func (e *Engine) Detour(f func()) { e.detour = f }

// InParallel reports whether workers are running, which is when nothing may fire events.
func (e *Engine) InParallel() bool { return e.fanned.Load() }

// Ticking reports whether the worlds are at work. Messages of clients and the tasks of plugins have their turn before that, and what has
// changed is sent afterwards. Tick goroutine only.
func (e *Engine) Ticking() bool { return e.at >= PhaseSerial && e.at <= PhaseCommit }

// Progress changes whenever the tick goroutine gets on, at least once per tick.
func (e *Engine) Progress() uint64 { return e.progress.Load() }

// Where names the system that runs now.
func (e *Engine) Where() string {
	if w := e.where.Load(); w != nil {
		return *w
	}
	return ""
}

func (e *Engine) enter(name *string) {
	e.where.Store(name)
	e.progress.Add(1)
	if e.survey != nil {
		e.survey.turn(e.clock.Now(), name)
	}
}

func (e *Engine) Run(ctx context.Context) error {
	e.Bind()
	defer close(e.ended)
	defer context.AfterFunc(ctx, func() { e.Stop(context.Cause(ctx).Error()) })()
	e.due = e.clock.Now()
	for {
		e.idle()
		switch {
		case e.detour != nil:
			f := e.detour
			e.detour = nil
			f()
			e.due = e.clock.Now()
		case e.reason.Load() != nil:
			return ctx.Err()
		default:
			e.step()
			e.advance()
		}
	}
}

func (e *Engine) step() {
	t := &e.tick
	t.Number++
	t.Start = e.clock.Now()
	e.pace.begin(t)
	e.lap = t.Start
	for p := PhaseInput; p <= PhaseEnd && e.detour == nil; p++ {
		e.at = p
		e.enter(&phaseNames[p])
		e.phase(p, t)
		e.Serve()
		now := e.clock.Now()
		e.meter.phase[p] = now - e.lap
		e.lap = now
	}
	e.at = PhaseIdle
	e.worked = e.lap - t.Start
	e.meter.record(e.worked + e.meter.phase[PhaseIdle])
	e.dismiss()
	if v := e.survey; v != nil {
		if v.tick(e.lap, e.worked, e.parallel); e.lap >= v.until {
			e.survey = nil
			v.finish(e.lap)
		}
	}
}

func (e *Engine) phase(p Phase, t *Tick) {
	switch p {
	case PhaseInput:
		for n := e.posted.len(); n > 0 && e.detour == nil; n-- {
			e.runPosted()
			e.Serve()
		}
		e.runSerial(e.input, t)
	case PhasePlugins:
		e.plugins.Heartbeat(t.Number)
	case PhaseSerial:
		e.runSerial(e.serial, t)
	case PhaseCompute:
		e.plan.compute(t)
	case PhaseApply:
		e.plan.apply()
	case PhaseCommit:
		for s := RandomTicks; s < Stages && e.detour == nil; s++ {
			e.plan.commit(t, s)
			e.runSerial(e.commits[s], t)
		}
	case PhaseLight:
		e.runBatches(e.light, t)
	case PhasePublish:
		e.runBatches(e.publish, t)
	case PhaseEnd:
		e.runSerial(e.end, t)
		if e.detour == nil {
			e.slots.Reclaim()
			e.tellEnd(t)
		}
	}
}

// tellEnd is for plugins that watch how the server keeps up, or finish something that they have collected.
func (e *Engine) tellEnd(t *Tick) {
	if !e.plugins.Wants(event.KindTickEnd) {
		return
	}
	now := e.clock.Now()
	e.over = event.TickEnd{Tick: int64(t.Number), Took: int64(now - t.Start), Left: int64(e.due + e.period - now)}
	e.plugins.Fire(&e.over)
}

func (e *Engine) runPosted() bool {
	f := e.posted.pop()
	if f == nil {
		return false
	}
	e.progress.Add(1)
	f()
	return true
}

func (e *Engine) runSerial(list []*serial, t *Tick) {
	for _, s := range list {
		if e.detour != nil {
			return
		}
		e.enter(&s.name)
		if s.ahead != nil {
			e.runBatch(s.ahead, t)
		}
		s.sys.Run(t)
		e.Serve()
	}
}

func (e *Engine) runBatches(list []*batch, t *Tick) {
	for _, b := range list {
		if e.detour != nil {
			return
		}
		e.enter(&b.name)
		e.runBatch(b, t)
		e.Serve()
	}
}

// Together returns what a system calls in Run or Regions to let the workers do the items of b before it goes on.
func (e *Engine) Together(b Batch) func() {
	x := newBatch(e, b)
	return func() { e.runBatch(x, &e.tick) }
}

func (e *Engine) runBatch(b *batch, t *Tick) {
	e.expect(&b.shared)
	if n := b.sys.Items(t); n > 0 {
		b.perItem = max(e.fan(n, b.perItem*time.Duration(n), &b.shared, b.run)/time.Duration(n), 1)
	} else {
		// A burst of work (for example, a piston event) must not
		// keep waking workers every tick after it ends.
		b.shared.workers = 0
	}
	if b.settle != nil {
		b.settle(t)
	}
}
