package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Minor is the part of a Listener for what few want to hear. False forbids what is about to happen here, too.
type Minor interface {
	// Fitting is asked whether a player may put a block at a place where nothing else speaks against it. fits is what the game says.
	Fitting(p Player, at Place, off, fits bool) bool
	// Yielding is asked about the items of a block that a player has broken, when Wants has Yields. They are not in the world yet.
	// It returns those that get there.
	Yielding(p Player, was Place, items []*entity.Entity) []*entity.Entity
	// Aborting tells that a player does not dig any more.
	Aborting(p Player, at Place)
	// Cracking tells how far a player has got with a block, in tenths.
	Cracking(p Player, at Place, stage int8)
	// Wrecking is asked before a block breaks by itself or because of a command.
	Wrecking(at Place, x *Wreck) bool
	// Ousting may change what a piston or a fluid gets out of a block.
	Ousting(at Place, by geom.BlockPos, drops *[]item.Stack, points *int32)
	// Levelling is asked before a fluid gets higher or lower, when Wants has Levels. It may choose another level.
	Levelling(at Place, to *registry.State) bool
	// Soaking is asked before a sponge takes up water.
	Soaking(at Place, changes *[]Change) bool
	// Playing is asked before others hear a note block. It may change its sound for this time.
	Playing(at Place, now *registry.State) bool
	// Lighting is asked before TNT is lit. from is Nowhere when nothing else is to blame.
	Lighting(at Place, why Fuse, by *entity.Entity, from geom.BlockPos) bool
	// Grilling is asked how long food stays on a campfire.
	Grilling(at Place, food item.Stack, recipe key.Key, ticks int32) int32
	// Aiming is asked before a target gives power because of a projectile.
	Aiming(at Place, side geom.Face, by *entity.Entity, power *int) bool
	// Composting is asked by how many layers an item raises a composter. by is nil for a hopper.
	Composting(at Place, s item.Stack, by *entity.Entity, layers *int32) bool
	// Shining tells that a beacon begins or stops to shine.
	Shining(at Place, on bool)
	// Choosing is asked before a dispenser uses the item in one of its slots, Missing when it has nothing. The latter returns
	// whether that can be heard.
	Choosing(at Place, slot int, s item.Stack) bool
	Missing(at Place) bool
	// Ejecting is asked before a vault or a trial spawner gives out loot. p may be nil.
	Ejecting(at Place, p Player, table key.Key, loot *[]item.Stack) bool
	// Displaying is asked before a vault shows an item, Turning before it changes its state.
	Displaying(at Place, s *item.Stack) bool
	Turning(at Place, p Player, to int) bool
	// Bursting is asked before a bed breaks because nobody can sleep there, with a bang or, if it is made of straw, without one.
	Bursting(p Player, bed Place, bang bool) bool

	// Entering is asked in every tick in which something touches a portal.
	Entering(e *entity.Entity, at Place) bool
	// Crossing is asked before a block does something to what is inside of it, when Wants has Insides.
	Crossing(e *entity.Entity, at Place) bool
}

// Nowhere stands for a missing place.
var Nowhere = geom.BlockPos{Y: -1 << 31}

// Wreck is what a broken block leaves.
type Wreck struct {
	To         registry.State // what stays there, such as water
	Pieces     registry.State // of what clients see the pieces
	Experience int32
	Drops      bool
	Shown      bool // whether clients see and hear anything
}

// Fuse says what lights TNT, in the order of the plugin API.
type Fuse uint8

const (
	FuseByFire Fuse = iota
	FuseBySignal
	FuseByPlayer
	FuseByBlast
	FuseByProjectile
	FuseByDigging
	FuseByDispenser
)

func (Quiet) Fitting(_ Player, _ Place, _, fits bool) bool { return fits }
func (Quiet) Yielding(_ Player, _ Place, items []*entity.Entity) []*entity.Entity {
	return items
}
func (Quiet) Aborting(Player, Place)                                       {}
func (Quiet) Cracking(Player, Place, int8)                                 {}
func (Quiet) Wrecking(Place, *Wreck) bool                                  { return true }
func (Quiet) Ousting(Place, geom.BlockPos, *[]item.Stack, *int32)          {}
func (Quiet) Levelling(Place, *registry.State) bool                        { return true }
func (Quiet) Soaking(Place, *[]Change) bool                                { return true }
func (Quiet) Playing(Place, *registry.State) bool                          { return true }
func (Quiet) Lighting(Place, Fuse, *entity.Entity, geom.BlockPos) bool     { return true }
func (Quiet) Grilling(_ Place, _ item.Stack, _ key.Key, ticks int32) int32 { return ticks }
func (Quiet) Aiming(Place, geom.Face, *entity.Entity, *int) bool           { return true }
func (Quiet) Composting(Place, item.Stack, *entity.Entity, *int32) bool    { return true }
func (Quiet) Shining(Place, bool)                                          {}
func (Quiet) Choosing(Place, int, item.Stack) bool                         { return true }
func (Quiet) Missing(Place) bool                                           { return true }
func (Quiet) Ejecting(Place, Player, key.Key, *[]item.Stack) bool          { return true }
func (Quiet) Displaying(Place, *item.Stack) bool                           { return true }
func (Quiet) Entering(*entity.Entity, Place) bool                          { return true }
func (Quiet) Crossing(*entity.Entity, Place) bool                          { return true }
func (Quiet) Bursting(Player, Place, bool) bool                            { return true }
func (Quiet) Turning(Place, Player, int) bool                              { return true }
