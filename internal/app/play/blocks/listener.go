package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Place is a block in a level.
type Place struct {
	Level *tick.Level
	Pos   geom.BlockPos
	State registry.State
	Cart  *entity.Entity // the vehicle there that is meant instead of the block, or nil
	Stash int32          // one more than the number of the inventory that a listener has put in its place, or 0
}

// Listener is told what is about to happen and forbids it by returning false. It may change what it is given by pointer,
// and the world.
type Listener interface {
	Minor

	// Wants returns the frequent events to report. It is asked once per tick.
	Wants() Frequent
	// Updating is asked before a block reacts to a change at from.
	Updating(at Place, from geom.BlockPos) bool
	// Noising is asked about everything that sculk may hear, when Wants has Noises. It may change how many blocks away it is heard.
	Noising(l *tick.Level, what registry.ID, at geom.Vec3, by *entity.Entity, radius *int32) bool
	// Hearing is asked before a sculk block takes up a noise, Blooming for each charge with which a catalyst begins to spread sculk, where that begins.
	Hearing(at Place, what registry.ID, by *entity.Entity) bool
	Blooming(at Place, charge *int32) bool
	// Refilling is asked when a player opens a container that it is time to fill again. allowed is what the settings say about this player.
	Refilling(at Place, by *entity.Entity, allowed bool) bool
	// Powering may change the new current of a block.
	Powering(at Place, old int, now *int)

	Damaging(p Player, at Place, side geom.Face, instant *bool) bool
	Breaking(p Player, b *Break) bool
	// Placing is asked when the new block is in the world already. against is the block that was clicked, more is what will follow
	// elsewhere, with the states that are there now.
	Placing(p Player, at Place, old registry.State, more []Change, against geom.BlockPos, off bool) bool
	// Using is asked for every click on a block. It says whether the block and the item may react.
	Using(p Player, at Place, c *Click) (block, item bool)
	Filling(p Player, at Place, clicked geom.BlockPos, side geom.Face, take, off bool, left *item.Stack) bool
	Writing(p Player, at Place, front bool, lines *[4]text.Text) bool

	// Becoming is asked before a block turns into another one by itself. from is where the change comes from.
	Becoming(at Place, to registry.State, why Reason, from geom.BlockPos) bool
	// Forming is asked before a being turns a block into another one, such as water into ice.
	Forming(at Place, to registry.State, by *entity.Entity) bool
	Flowing(at Place, to geom.BlockPos, side geom.Face) bool
	Decaying(at Place) bool
	Burning(at Place, from geom.BlockPos) bool
	Igniting(at Place, why Spark, by *entity.Entity, from geom.BlockPos) bool
	// Growing is asked before a plant becomes a tree or something as big.
	Growing(g *Growth) bool
	// Fertilizing is asked before bone meal does anything, after Growing. p is nil for dispensers and plugins. There are no changes when it
	// only lets something drop.
	Fertilizing(p Player, at Place, changes *[]Change) bool

	// Moving is asked before a piston moves or breaks blocks.
	Moving(at Place, way geom.Face, extend bool, blocks []geom.BlockPos) bool
	Exploding(b *Blast) bool
	Priming(e *entity.Entity, radius *float32, fire *bool) bool
	// Touching is asked before an entity changes a block, such as a falling block that lands.
	Touching(e *entity.Entity, at Place, to registry.State) bool
	// Triggering is asked before an entity makes a block react with its feet, such as a pressure plate.
	Triggering(e *entity.Entity, at Place) bool
	// Dispensing is asked before a dispenser uses an item. onto is who is about to get dressed with it, or nil.
	Dispensing(at Place, onto *entity.Entity, s *item.Stack, speed *geom.Vec3) bool
	// Cooking is asked before a campfire turns food into a meal, which it may change.
	Cooking(at Place, food item.Stack, meal *item.Stack, recipe key.Key) bool
	// Transferring is asked before a hopper or dropper moves one item, when Wants has Transfers, or a crafter a stack. pull is true for
	// a hopper that takes it. It may let something else arrive.
	Transferring(from, to Place, s *item.Stack, pull bool) bool
	// Searching is asked when a hopper looks for the container that it fills, or with pull empties, when Wants has Searches. found says whether
	// there is one. It may put another one there, or none, and then returns its slots and true.
	Searching(hopper Place, at *Place, pull, found bool) (slots []Inventory, other bool)
	// Offering is asked before a hopper chooses what it moves, when Wants has Offers. It may bar slots of from, one bit each.
	Offering(from, to Place, pull bool, barred *uint64)
	// Advancing is asked before a jukebox trades its record for the one in a slot of the chest above.
	Advancing(at, list Place, slot int, next, now item.Stack) bool
	// Lifted tells that a geyser throws somebody up from where it leaves the water, when Wants has Geysers. gain is what it adds to the speed.
	Lifted(at Place, e *entity.Entity, from geom.Vec3, gain float64)
	// Collecting is asked before a hopper takes an item from the ground.
	Collecting(at Place, dropped *entity.Entity) bool

	// Wearing is asked before the tool of a player loses points of its durability, of which there would be usual without
	// enchantments. It returns those that are lost.
	Wearing(p Player, off bool, usual, points int32) int32
	// Signing is asked before a player gets to write on a sign.
	Signing(p Player, at Place, front bool, why string) bool
	// Pouring is asked before a cauldron fills up or gets emptier. by is nil when nobody does it.
	Pouring(at Place, to *registry.State, why Pour, by *entity.Entity) bool
	// Ringing is asked before a bell rings. by is nil when a signal does it.
	Ringing(at Place, side geom.Face, by *entity.Entity) bool
	// Blessing is asked before a beacon gives an effect to a player. It may change the effect.
	Blessing(at Place, e *entity.Entity, x *Blessing) bool
	// Opening is asked before a nether portal appears, or the platform in the End. by is who needs it, nil when nobody is known.
	Opening(l *tick.Level, by *entity.Entity, what Doorway, changes *[]Change) bool
	// Storing is asked before a player puts a book on a lectern.
	Storing(p Player, at Place, book *item.Stack) bool
	// Harvesting is asked before a player takes something out of a block that stays, and Shearing before it does so with shears. Both may
	// change what it gets.
	Harvesting(p Player, at Place, off bool, drops *[]item.Stack) bool
	Shearing(p Player, at Place, tool item.Stack, off bool, drops *[]item.Stack) bool
	// Potting is asked before a player puts a plant into a flower pot or takes it out.
	Potting(p Player, at Place, plant item.Stack, in bool) bool
	// Crafting is asked before a crafter uses up its ingredients.
	Crafting(at Place, recipe key.Key, made *item.Stack) bool
	// Working returns who is asked about the furnace or brewing stand at a place, when Wants has Works.
	Working(at Place) Worker
}

// Worker is asked by a furnace or brewing stand.
type Worker interface {
	// Burning is asked before a fuel is lit, which lasts for some ticks. uses says whether that takes one away.
	Burning(fuel item.Stack, ticks int32) (lasts int32, uses, ok bool)
	Starting(in item.Stack, recipe key.Key, ticks int32) int32
	Cooking(in item.Stack, recipe key.Key, made item.Stack) (item.Stack, bool)
	// Fueling is Burning for a brewing stand, whose fuel is good for some times.
	Fueling(fuel item.Stack, times int32) (lasts int32, uses, ok bool)
	// Mixing is asked how many ticks a brewing stand needs that begins.
	Mixing(reagent item.Stack, ticks int32) int32
	Brewing(made []item.Stack, fuel int32) bool
}

// Blessing is an effect of a beacon.
type Blessing struct {
	Effect       key.Key
	Level, Ticks int32 // the first level is 0
	Primary      bool
}

// Pour says why a cauldron changes, in the order of the plugin API.
type Pour uint8

const (
	BucketFill Pour = iota
	BucketEmpty
	BottleFill
	BottleEmpty
	BannerWash
	ArmorWash
	ShulkerWash
	Extinguish
	Evaporate
	NaturalFill
)

// Frequent is a set of events that are too frequent to report them to nobody.
type Frequent uint16

const (
	Updates Frequent = 1 << iota
	Currents
	Works
	Noises
	Hearings // of single blocks
	Yields
	Insides
	Levels
	Transfers
	Searches
	Offers
	Geysers
)

// Doorway is what appears for somebody who goes to another dimension, in the order of the plugin API.
type Doorway uint8

const (
	LitFrame Doorway = iota
	PairedPortal
	Platform
)

// Reason says how a block turns into another one.
type Reason uint8

const (
	Fades Reason = iota
	Forms
	Grows
	Spreads
	Dries
)

// Spark says what lit a fire, in the order of the plugin API.
type Spark uint8

const (
	ByLava Spark = iota
	ByFlint
	BySpread
	ByLightning
	ByFireball
	ByCrystal
	ByExplosion
	ByArrow
)

// Growth is a plant that is about to become something big.
type Growth struct {
	Place
	Species int    // in the order of the plugin API
	Fed     bool   // with bone meal
	By      Player // who used that, or nil
	Changes []Change
}

// Break is a block a player is about to destroy.
type Break struct {
	Place
	Experience int32
	Drops      bool // what it usually drops, which is only the content in creative mode
}

// Blast is what an explosion is about to do.
type Blast struct {
	Level  *tick.Level
	At     geom.Vec3
	Source *entity.Entity // nil when a block exploded
	Block  registry.State // of the block that exploded
	Blocks []geom.BlockPos
	Yield  float32 // share of the blocks that drop something
	How    BlastKind
}

// BlastKind is what an explosion does to blocks, in the order of the plugin API.
type BlastKind uint8

const (
	KeepsBlocks BlastKind = iota
	BreaksBlocks
	LosesDrops
	WorksBlocks
)

// Quiet is a listener that lets everything happen.
type Quiet struct{}

func (Quiet) Wants() Frequent                                                          { return 0 }
func (Quiet) Updating(Place, geom.BlockPos) bool                                       { return true }
func (Quiet) Noising(*tick.Level, registry.ID, geom.Vec3, *entity.Entity, *int32) bool { return true }
func (Quiet) Hearing(Place, registry.ID, *entity.Entity) bool                          { return true }
func (Quiet) Refilling(_ Place, _ *entity.Entity, allowed bool) bool                   { return allowed }
func (Quiet) Blooming(Place, *int32) bool                                              { return true }
func (Quiet) Powering(Place, int, *int)                                                {}
func (Quiet) Damaging(Player, Place, geom.Face, *bool) bool                            { return true }
func (Quiet) Breaking(Player, *Break) bool                                             { return true }
func (Quiet) Placing(Player, Place, registry.State, []Change, geom.BlockPos, bool) bool {
	return true
}
func (Quiet) Using(Player, Place, *Click) (bool, bool) { return true, true }
func (Quiet) Filling(Player, Place, geom.BlockPos, geom.Face, bool, bool, *item.Stack) bool {
	return true
}
func (Quiet) Writing(Player, Place, bool, *[4]text.Text) bool                { return true }
func (Quiet) Becoming(Place, registry.State, Reason, geom.BlockPos) bool     { return true }
func (Quiet) Forming(Place, registry.State, *entity.Entity) bool             { return true }
func (Quiet) Flowing(Place, geom.BlockPos, geom.Face) bool                   { return true }
func (Quiet) Decaying(Place) bool                                            { return true }
func (Quiet) Burning(Place, geom.BlockPos) bool                              { return true }
func (Quiet) Igniting(Place, Spark, *entity.Entity, geom.BlockPos) bool      { return true }
func (Quiet) Growing(*Growth) bool                                           { return true }
func (Quiet) Fertilizing(Player, Place, *[]Change) bool                      { return true }
func (Quiet) Moving(Place, geom.Face, bool, []geom.BlockPos) bool            { return true }
func (Quiet) Exploding(*Blast) bool                                          { return true }
func (Quiet) Priming(*entity.Entity, *float32, *bool) bool                   { return true }
func (Quiet) Touching(*entity.Entity, Place, registry.State) bool            { return true }
func (Quiet) Triggering(*entity.Entity, Place) bool                          { return true }
func (Quiet) Transferring(Place, Place, *item.Stack, bool) bool              { return true }
func (Quiet) Searching(Place, *Place, bool, bool) ([]Inventory, bool)        { return nil, false }
func (Quiet) Offering(_, _ Place, _ bool, _ *uint64)                         {}
func (Quiet) Lifted(Place, *entity.Entity, geom.Vec3, float64)               {}
func (Quiet) Advancing(_, _ Place, _ int, _, _ item.Stack) bool              { return true }
func (Quiet) Collecting(Place, *entity.Entity) bool                          { return true }
func (Quiet) Cooking(Place, item.Stack, *item.Stack, key.Key) bool           { return true }
func (Quiet) Dispensing(Place, *entity.Entity, *item.Stack, *geom.Vec3) bool { return true }
func (Quiet) Wearing(_ Player, _ bool, _, points int32) int32                { return points }
func (Quiet) Signing(Player, Place, bool, string) bool                       { return true }
func (Quiet) Pouring(Place, *registry.State, Pour, *entity.Entity) bool      { return true }
func (Quiet) Ringing(Place, geom.Face, *entity.Entity) bool                  { return true }
func (Quiet) Blessing(Place, *entity.Entity, *Blessing) bool                 { return true }
func (Quiet) Opening(*tick.Level, *entity.Entity, Doorway, *[]Change) bool   { return true }
func (Quiet) Storing(Player, Place, *item.Stack) bool                        { return true }
func (Quiet) Harvesting(Player, Place, bool, *[]item.Stack) bool             { return true }
func (Quiet) Shearing(Player, Place, item.Stack, bool, *[]item.Stack) bool   { return true }
func (Quiet) Potting(Player, Place, item.Stack, bool) bool                   { return true }
func (Quiet) Crafting(Place, key.Key, *item.Stack) bool                      { return true }
func (Quiet) Working(Place) Worker                                           { return nil }
