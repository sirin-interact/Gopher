package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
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
}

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
