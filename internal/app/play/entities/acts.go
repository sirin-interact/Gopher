package entities

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Acts is the part of a Listener that is asked before single kinds of mobs do what only they do.
type Acts interface {
	// Escaping is asked before an enderman jumps away, not when it jumps to somebody.
	Escaping(e *entity.Entity, from Scare) bool
	// Homebound is asked before a turtle with eggs goes home, Digging before it digs a nest, and Laying before the eggs are in it.
	Homebound(e *entity.Entity) bool
	Digging(e *entity.Entity, at geom.BlockPos) bool
	Laying(e *entity.Entity, at geom.BlockPos, eggs *int) bool
	// Potioning is asked before a witch does something with a potion, which it may exchange. at is whom it throws it at, or nil.
	Potioning(e, at *entity.Entity, how Potioning, potion *item.Stack) bool
	// Puffing is asked before a pufferfish has another size, from 0 to 2.
	Puffing(e *entity.Entity, size int32) bool
	// Spitting is asked before a dragon spits a fireball, Splitting before that leaves a cloud among those near it, and Flaming
	// before the breath of a dragon does.
	Spitting(dragon, ball *entity.Entity) bool
	Splitting(ball, cloud *entity.Entity, near []*entity.Entity) bool
	Flaming(dragon, cloud *entity.Entity) bool
	// Cursing is asked before an elder guardian appears to a player and makes it tired.
	Cursing(e *entity.Entity, p *Player) bool
	// Doubling is asked before a shulker leaves another one behind.
	Doubling(e, child *entity.Entity) bool
	// Swallowing is asked before a player gives a sulfur cube a block. For another one the player pays nothing.
	Swallowing(e *entity.Entity, p *Player, was item.Stack, st *item.Stack) bool
	// Fertilizing is asked before an animal carries an egg, or lays one that somebody has to place. by is nil when nobody has fed the two.
	Fertilizing(mother, father, by *entity.Entity, meal item.Stack, points *int32) bool
	// Sitting is asked before a being sits down or gets up.
	Sitting(e *entity.Entity, down bool) bool
	// Mourning is asked before the owner of a pet hears of its death.
	Mourning(e *entity.Entity, why *text.Text) bool
	// Bobbing tells that the float of a fishing rod is about to be in another state.
	Bobbing(e *entity.Entity, now HookState)
	// Constructing is asked before a being appears that somebody has built of blocks, also of those that have to be empty.
	Constructing(e *entity.Entity, l *tick.Level, of []geom.BlockPos) bool
	// Sorting is asked whether a copper golem puts something into a chest. It returns usual unless somebody has another answer.
	Sorting(e *entity.Entity, l *tick.Level, chest geom.BlockPos, st item.Stack, usual func() bool) bool
}

// HookState is what a fishing rod has got hold of, with the numbers of the plugin API.
type HookState uint8

const (
	InTheAir HookState = iota
	OnSomebody
	OnWater
)

// Scare is what an enderman jumps away from, with the numbers of the plugin API.
type Scare uint8

const (
	FromDaylight Scare = iota
	FromShots
	FromHarm
	FromStares
	FromWater
)

// Potioning is what a witch does with a potion.
type Potioning uint8

const (
	Uncorks Potioning = iota
	Drinks
	Hurls
)

func (Quiet) Escaping(*entity.Entity, Scare) bool                            { return true }
func (Quiet) Homebound(*entity.Entity) bool                                  { return true }
func (Quiet) Digging(*entity.Entity, geom.BlockPos) bool                     { return true }
func (Quiet) Laying(*entity.Entity, geom.BlockPos, *int) bool                { return true }
func (Quiet) Potioning(_, _ *entity.Entity, _ Potioning, _ *item.Stack) bool { return true }
func (Quiet) Puffing(*entity.Entity, int32) bool                             { return true }
func (Quiet) Spitting(_, _ *entity.Entity) bool                              { return true }
func (Quiet) Splitting(_, _ *entity.Entity, _ []*entity.Entity) bool         { return true }
func (Quiet) Flaming(_, _ *entity.Entity) bool                               { return true }

func (Quiet) Cursing(*entity.Entity, *Player) bool                             { return true }
func (Quiet) Doubling(_, _ *entity.Entity) bool                                { return true }
func (Quiet) Swallowing(*entity.Entity, *Player, item.Stack, *item.Stack) bool { return true }
func (Quiet) Fertilizing(_, _, _ *entity.Entity, _ item.Stack, _ *int32) bool  { return true }
func (Quiet) Sitting(*entity.Entity, bool) bool                                { return true }
func (Quiet) Mourning(*entity.Entity, *text.Text) bool                         { return true }
func (Quiet) Bobbing(*entity.Entity, HookState)                                {}
func (Quiet) Constructing(*entity.Entity, *tick.Level, []geom.BlockPos) bool   { return true }
func (Quiet) Sorting(_ *entity.Entity, _ *tick.Level, _ geom.BlockPos, _ item.Stack, usual func() bool) bool {
	return usual()
}
