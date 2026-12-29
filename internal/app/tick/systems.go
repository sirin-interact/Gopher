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

// Rule says how the intents of one kind take effect. Expect and Entity are checked before either function is called.
type Rule struct {
	// Events that Commit fires. While a plugin wants one of them, Apply is not used.
	Events []event.Kind
	// Apply runs for Local intents on the worker that owns their region and must not fire events. False leaves the intent to Commit.
	Apply func(*Tick, *Level, *Intent) bool
	// Commit runs on the tick goroutine and may fire events.
	Commit func(*Tick, *Level, *Intent)
}

type serial struct {
	sys  Serial
	name string
}

type batch struct {
	sys     Batch
	name    string
	run     func(worker, item int)
	perItem time.Duration // in the last run
	shared  shared
}

func newBatch(e *Engine, b Batch) *batch {
	return &batch{sys: b, name: b.Name(), run: func(w, item int) { b.Run(&e.tick, w, item) }}
}

type parallel struct {
	sys   Parallel
	name  string
	stage Stage
	keys  []RegionKey
}
