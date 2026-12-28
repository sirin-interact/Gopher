package entities

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Listener is told what is about to happen and forbids it by returning false. It may change what it is given by pointer,
// and the world.
type Listener interface {
	Hurting(e *entity.Entity, h *Hit) bool
	// Dying is asked after the health ran out. A being that may not die gets its full health back.
	Dying(e *entity.Entity, d *Death) bool
	Healing(e *entity.Entity, amount *float32, why Heal) bool
	Burning(e *entity.Entity, ticks *int32) bool
	FoodChanging(p *Player, level *int32) bool
	ModeChanging(p *Player, to Mode) bool
	// Toggling is asked when a client sneaks, sprints, flies or glides, or stops to.
	Toggling(p *Player, what Stance, on bool) bool
	// Dropping and Appearing may remove the item, which then never gets into the world.
	Dropping(p *Player, dropped *entity.Entity) bool
	// Picking is asked before a being takes an item. left is what does not fit.
	Picking(e, dropped *entity.Entity, left int32) bool
	Appearing(dropped *entity.Entity, st item.Stack) bool
	Teleporting(e *entity.Entity, to *Place, cause string) bool
	Respawning(p *Player, to *Place)

	// Spawning is asked before a being that is no player appears.
	Spawning(e *entity.Entity, l *tick.Level, why Reason) bool
	// Changing is asked before a being replaces a block.
	Changing(e *entity.Entity, at geom.BlockPos, to registry.State) bool
	// Priming is asked before something explodes.
	Priming(e *entity.Entity, power *float32, fire *bool) bool
	// Touching is asked before a player uses its hand on an entity.
	Touching(p *Player, e *entity.Entity, t Touch) bool
	// Launching is asked before a projectile flies. by is nil when nobody shot it.
	Launching(e, by *entity.Entity) bool
	// Striking is asked before a projectile acts on what it hits.
	Striking(e *entity.Entity, h *Impact) bool
	Boarding(rider, vehicle *entity.Entity) bool
	Leaving(rider, vehicle *entity.Entity) bool
}

// Impact is what a projectile hits, an entity or a block.
type Impact struct {
	Entity *entity.Entity // nil for a block
	Block  geom.BlockPos
	Face   geom.Face
	At     geom.Vec3
}

// Hit is damage before armor and other protection count.
type Hit struct {
	Source
	Amount float32
}

// Death is what a being leaves behind.
type Death struct {
	Source     Source
	Message    *text.Text // nil when nobody is told
	Drops      []item.Stack
	Experience int32
	KeepItems  bool
	KeepLevels bool
}

// Heal says why health comes back, in the words of the plugin API.
type Heal string

const (
	Satiated  Heal = "SATIATED"
	Peaceful  Heal = "REGEN"
	ByCommand Heal = "CUSTOM"

	ByMagic         Heal = "MAGIC"
	ByMagicOverTime Heal = "MAGIC_REGEN"
)

// Stance is something a player does with its body.
type Stance uint8

const (
	Sneak Stance = iota
	Sprint
	Fly
	Glide
)

// Quiet is a listener that lets everything happen.
type Quiet struct{}

func (Quiet) Hurting(*entity.Entity, *Hit) bool               { return true }
func (Quiet) Dying(*entity.Entity, *Death) bool               { return true }
func (Quiet) Healing(*entity.Entity, *float32, Heal) bool     { return true }
func (Quiet) Burning(*entity.Entity, *int32) bool             { return true }
func (Quiet) FoodChanging(*Player, *int32) bool               { return true }
func (Quiet) ModeChanging(*Player, Mode) bool                 { return true }
func (Quiet) Toggling(*Player, Stance, bool) bool             { return true }
func (Quiet) Dropping(*Player, *entity.Entity) bool           { return true }
func (Quiet) Picking(_, _ *entity.Entity, _ int32) bool       { return true }
func (Quiet) Appearing(*entity.Entity, item.Stack) bool       { return true }
func (Quiet) Teleporting(*entity.Entity, *Place, string) bool { return true }
func (Quiet) Respawning(*Player, *Place)                      {}

func (Quiet) Spawning(*entity.Entity, *tick.Level, Reason) bool           { return true }
func (Quiet) Changing(*entity.Entity, geom.BlockPos, registry.State) bool { return true }
func (Quiet) Priming(*entity.Entity, *float32, *bool) bool                { return true }
func (Quiet) Touching(*Player, *entity.Entity, Touch) bool                { return true }
func (Quiet) Launching(_, _ *entity.Entity) bool                          { return true }
func (Quiet) Striking(*entity.Entity, *Impact) bool                       { return true }
func (Quiet) Boarding(_, _ *entity.Entity) bool                           { return true }
func (Quiet) Leaving(_, _ *entity.Entity) bool                            { return true }
