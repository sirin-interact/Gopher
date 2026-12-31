package cmds

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Parts are what only execute, data, loot and function need. The words that need a missing part are left out.
type Parts struct {
	Saved     func(name key.Key) (*nbt.Compound, error) // a file of the world, nil when there is none
	BlockData BlockData
	Rewriter  Rewriter
	Drops     Drops
	Slots     Slots
	Loot      *loot.Tables
	Subject   func(*entity.Entity) loot.Entity
	Remains   func(*entity.Entity) (table key.Key, ok bool) // what an entity leaves when it dies, not ok when that is not there
	// Related returns who has a relation to e, such as its owner or target. Those that ride are known without it.
	Related func(e *entity.Entity, relation string) []*entity.Entity
	// Active reports whether everything in a chunk moves. Without it a loaded chunk is enough.
	Active func(*tick.Level, geom.ChunkPos) bool
	// Raining and Thundering tell loot tables and predicates about the weather. Without them the sky is clear.
	Raining    func(*tick.Level) bool
	Thundering func(*tick.Level) bool
	Bars       Bars
	Stopwatch  func(name key.Key) (seconds float64, ok bool)
	// Stopwatches lists the names of all stopwatches, which only completion needs.
	Stopwatches func() []key.Key
	// Repaint shows clients the biomes of a chunk that has got others. Nil leaves out fillbiome.
	Repaint func(l *tick.Level, at geom.ChunkPos)
	// Swing shows the movement of an arm. Nil leaves out swing.
	Swing func(e *entity.Entity, off bool)
	// SwingAs is Swing with a kind of movement and its duration, both as in out.ArmSwing. Nil leaves out these arguments.
	SwingAs func(e *entity.Entity, off bool, kind uint8, ticks int32)
	// PaintsWritten tells that Painter takes features that a line writes out.
	PaintsWritten bool
	// FunctionLevel is the operator level of functions, nil for the usual one.
	FunctionLevel *int
}

// BlockData changes what blocks know.
type BlockData interface {
	// SetSaved replaces the data of a block entity. It reports false when there is none.
	SetSaved(l *tick.Level, at geom.BlockPos, data *nbt.Compound) bool
	// Inventory returns the parts of a container, both halves of a double chest when whole, or nothing.
	Inventory(l *tick.Level, at geom.BlockPos, whole bool) []*inventory.Inventory
	// Stow puts a stack into the slots of a container that take it, and returns the rest.
	Stow(l *tick.Level, at geom.BlockPos, s item.Stack) (rest item.Stack)
}

// Rewriter changes what entities know.
type Rewriter interface {
	// Rewrite keeps the identity, the place and the riders. It takes over data.
	Rewrite(e *entity.Entity, data *nbt.Compound) error
	SetVelocity(e *entity.Entity, v geom.Vec3)
}

// Drops puts items into the world.
type Drops interface {
	// DropItem returns nil when nothing was dropped.
	DropItem(l *tick.Level, at, speed geom.Vec3, s item.Stack, delay int32) *entity.Entity
}

// Slots are the items an entity carries, by the numbers in package command.
type Slots interface {
	// Slot reports false when e has no such slot.
	Slot(e *entity.Entity, n int) (item.Stack, bool)
	// SetSlot reports false when the slot is not there or cannot take the stack.
	SetSlot(e *entity.Entity, n int, s item.Stack) bool
}

// Bars are the boss bars that commands made.
type Bars interface {
	Names() []key.Key
	// SetBar changes the largest value of a bar, or how much of it is full. It reports false when there is no such bar.
	SetBar(name key.Key, most bool, value int32) bool
}
