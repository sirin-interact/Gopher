package tick

import (
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
)

// Phase is an index into Stats.Phase.
type Phase uint8

const (
	PhaseWake Phase = iota
	PhaseInput
	PhasePlugins
	PhaseSerial
	PhaseCompute
	PhaseApply
	PhaseCommit
	PhaseLight
	PhasePublish
	PhaseEnd
	PhaseIdle // work done between ticks
	Phases
)

var phaseNames = [Phases]string{"wake", "input", "plugins", "serial", "compute", "apply", "commit", "light", "publish", "end", "idle"}

func (p Phase) String() string {
	if p < Phases {
		return phaseNames[p]
	}
	return "unknown"
}

// Stage orders the commit phase.
type Stage uint8

const (
	RandomTicks Stage = iota // random ticks and spawns
	BlockEvents              // pistons
	Entities
	BlockEntities
	Stages
)

// Batch systems prepare independent items on the tick goroutine and then work on them on all workers.
type Batch interface {
	Name() string
	// Items runs on the tick goroutine and returns the number of items.
	Items(*Tick) int
	Run(t *Tick, worker, item int)
}

// Settled is a Batch that has to do something when all items are done and plugins have not changed anything yet.
type Settled interface {
	Batch
	// Settle runs on the tick goroutine, also after no items at all. It must not fire events.
	Settle(*Tick)
}

// Ahead is a Serial system that lets the workers take items off it right before it runs. They may change only what belongs to
// their item and nobody else reads meanwhile, and must not fire events.
type Ahead interface {
	Serial
	// Items runs on the tick goroutine and returns the number of items.
	Items(*Tick) int
	Ahead(t *Tick, worker, item int)
}

type vanguard struct{ Ahead }

func (v vanguard) Run(t *Tick, worker, item int) { v.Ahead.Ahead(t, worker, item) }

// Rule says how the intents of one kind take effect. Expect and Entity are checked before either function is called.
type Rule struct {
	// Events that require Commit for every intent of this kind. If only some intents can
	// fire an event, let Apply check those individually and return false for them.
	Events []event.Kind
	// Apply runs for Local intents on the worker that owns their region and must not fire events. False leaves the intent to Commit.
	Apply func(*Tick, *Level, *Intent) bool
	// Commit runs on the tick goroutine and may fire events.
	Commit func(*Tick, *Level, *Intent)
}

type serial struct {
	sys   Serial
	name  string
	ahead *batch // nil for most
}

func newSerial(e *Engine, s Serial) *serial {
	x := &serial{sys: s, name: s.Name()}
	if a, ok := s.(Ahead); ok {
		x.ahead = newBatch(e, vanguard{a})
	}
	return x
}

type batch struct {
	sys     Batch
	name    string
	run     func(worker, item int)
	settle  func(*Tick)   // nil for most
	perItem time.Duration // in the last run
	shared  shared
}

func newBatch(e *Engine, b Batch) *batch {
	x := &batch{sys: b, name: b.Name(), run: func(w, item int) { b.Run(&e.tick, w, item) }}
	if s, ok := b.(Settled); ok {
		x.settle = s.Settle
	}
	return x
}

type parallel struct {
	sys   Parallel
	parts Divisible // the same system if it shares chunks, or nil
	name  string
	stage Stage
	keys  []RegionKey
}
