// Package tick runs the server loop.
package tick

import (
	"context"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// RegionShift: a region is 4x4 chunks of one dimension. It is a unit of scheduling, not of ownership across ticks.
const RegionShift = 2

type RegionKey struct {
	Dim  int16 // index into Level list, fixed at start
	X, Z int32
}

// IntentKind says how Apply treats an intent.
type IntentKind uint8

const (
	SetBlock IntentKind = iota
	MoveEntity
	Damage
	RemoveEntity
	SpawnEntity
	PlayWorldEvent
	Custom
)

// Intent is one wished change. The compute phase appends intents, only apply and commit execute them.
type Intent struct {
	Kind   IntentKind
	Local  bool // everything it touches lies inside its own 4x4 region, even when the region was split
	Pos    geom.BlockPos
	Expect registry.State // SetBlock: skipped when the block is something else by now
	State  registry.State
	Entity entity.ID // checked for Removed
	Other  entity.ID
	Amount float64
	Vec    geom.Vec3
	Do     func(*Tick) // Custom only; captured values must be handles, never pointers into the world
}

// Tick is valid for one tick.
type Tick struct {
	Number uint64
	Start  time.Duration // platform/clock.Now
	Levels []*Level      // by index, nil for those that were removed
	Still  bool          // time is frozen, only players move
}

// Level ties the parts of one dimension together.
type Level struct {
	Index  int16
	Dim    *world.Dimension
	Blocks world.Blocks
	Ents   entity.Store
}

// Open reports whether nothing is between a place and the sky.
func (l *Level) Open(p geom.BlockPos) bool {
	c := l.Blocks.Column(p.Chunk())
	return c != nil && l.Dim.SkyLight && c.LightValid && c.LightAt(world.Sky, p.X, p.Y, p.Z) == 15
}

// Serial systems run on the tick goroutine in registration order and may fire events and write at once.
type Serial interface {
	Name() string
	Run(*Tick)
}

// Parallel systems read the frozen world and append intents. They must not write, fire events or call the bridge.
type Parallel interface {
	Name() string
	// Regions lists the regions with work, cheapest description possible. Called on the tick goroutine.
	Regions(*Tick, []RegionKey) []RegionKey
	// Compute runs on worker w for the given chunks of r, in the given order. An expensive region is split over several
	// calls, so nothing may be carried from one chunk to the next. Append order is commit order.
	Compute(t *Tick, w int, r RegionKey, chunks []geom.ChunkPos, dst []Intent) []Intent
}

// Divisible is a Parallel system that lets several workers share one chunk, for chunks in which more happens than one of them
// gets done in time.
type Divisible interface {
	Parallel
	// Parts returns into how many parts the work on a chunk falls, and 0 where Compute has nothing to do. Called on the tick
	// goroutine, for the chunks of expensive regions.
	Parts(t *Tick, r RegionKey, chunk geom.ChunkPos) int
	// ComputePart is Compute for one part of a chunk. The parts of a chunk in their order append what Compute appends for it
	// and leave behind what Compute leaves behind, whichever workers run them and whenever. So nothing may be carried from
	// one part to the next either.
	ComputePart(t *Tick, w int, r RegionKey, chunk geom.ChunkPos, part int, dst []Intent) []Intent
}

// Loop is the public face of the engine.
type Loop interface {
	// Post queues f for the next top-level safe point: between ticks or at the start of one. Any goroutine, never blocks.
	Post(f func())
	// Reenter queues f so that it also runs while the tick goroutine waits for the JVM or for a chunk.
	// f must be short and must not fire events, call the bridge or wait. Plugin threads' sync ops use this.
	Reenter(f func())
	// Ask is Post plus waiting. It must not be called from the tick goroutine or a worker.
	Ask(ctx context.Context, f func()) error
	// Wait blocks the tick goroutine until done is closed and keeps serving Reenter calls meanwhile.
	Wait(ctx context.Context, done <-chan struct{}) error
	// OnTick reports whether the caller is the tick goroutine.
	OnTick() bool
	Stats() Stats
	Run(ctx context.Context) error
	Stop(reason string)
}

type Stats struct {
	Ticks, Skipped uint64
	MSPT           [3]time.Duration // average over 5, 10, 60 s
	Least, Most    [3]time.Duration // of the same ticks
	Phase          [12]time.Duration
	PluginWait     time.Duration
}
