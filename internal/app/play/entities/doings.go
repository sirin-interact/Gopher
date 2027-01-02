package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Doings is the part of a Listener about what players do with what they hold and with themselves. False forbids it here, too.
type Doings interface {
	// Attacking is asked before a player hits an entity. can is false for one that nobody can hit.
	Attacking(p *Player, e *entity.Entity, can bool) bool
	// Resetting is asked before the pause between two hits of a player begins again. force is what was over of the last one, up to 1.
	Resetting(p *Player, e *entity.Entity, force float32) bool
	// Throwing is asked before what a player throws gets into the world. It may keep the item from being used up.
	Throwing(p *Player, e *entity.Entity, x *Throw) bool
	// Readying is asked whether a player may shoot an arrow with a bow.
	Readying(p *Player, bow, arrow item.Stack) bool
	// Loading is asked before an arrow gets into a crossbow. It may keep the arrow from being used up.
	Loading(e *entity.Entity, bow item.Stack, off bool, uses *bool) bool
	// Letting is told that a player lets go of what it has used for some ticks.
	Letting(p *Player, st item.Stack, ticks int32)
	// Cooling is asked before a player has to wait until it can use a group of items again. The stack is empty when no item is the reason.
	Cooling(p *Player, st item.Stack, group key.Key, ticks *int32) bool
	// Disabling is asked before a hit makes a shield useless for a while.
	Disabling(p *Player, by *entity.Entity, ticks *int32) bool
	// Exchanging is asked before a player puts on what it holds.
	Exchanging(p *Player, held item.Stack, gear uint8, worn item.Stack) bool
	// Homing is asked before a player gets another place to come back to.
	Homing(p *Player, x *Homing) bool
	// Dreaming is asked when a player has slept long enough for the night to end.
	Dreaming(p *Player) bool
	// Sated returns for how many ticks a player takes no more orbs.
	Sated(p *Player, ticks int32) int32
	// Tiring is asked before something makes a player hungrier, and returns by how much.
	Tiring(p *Player, why Effort, points float32) float32
	// Tires reports whether Tiring has anybody to ask. Several goroutines may call it at once.
	Tires() bool
}

// Throw is what a player throws.
type Throw struct {
	Item item.Stack
	Uses bool // it is one less afterwards
}

// Homing is a new place to come back to after a death.
type Homing struct {
	To    *Home // nil for the spawn of the world
	Why   Homecoming
	Tells bool
	Note  *text.Text // that the player gets when Tells is set, may be nil
}

// Homecoming says who has set such a place, in the words of the plugin API.
type Homecoming string

const (
	HomeByBed     Homecoming = "BED"
	HomeByAnchor  Homecoming = "RESPAWN_ANCHOR"
	HomeByCommand Homecoming = "COMMAND"
	HomeByPlugin  Homecoming = "PLUGIN"
	HomeIsGone    Homecoming = "PLAYER_RESPAWN"
)

// Effort is what makes somebody hungry, in the words of the plugin API.
type Effort string

const (
	Mining      Effort = "BLOCK_MINED"
	Hungering   Effort = "HUNGER_EFFECT"
	Suffering   Effort = "DAMAGED"
	Hitting     Effort = "ATTACK"
	SprintJumps Effort = "JUMP_SPRINT"
	Jumping     Effort = "JUMP"
	Swims       Effort = "SWIM"
	Dives       Effort = "WALK_UNDERWATER"
	Wades       Effort = "WALK_ON_WATER"
	Sprinting   Effort = "SPRINT"
	Walking     Effort = "WALK"
	Crouching   Effort = "CROUCH"
	Recovering  Effort = "REGEN"
	Enchanted   Effort = "ENCHANTMENT_EFFECT"
)

func (Quiet) Attacking(_ *Player, _ *entity.Entity, can bool) bool { return can }
func (Quiet) Resetting(*Player, *entity.Entity, float32) bool      { return true }
func (Quiet) Throwing(*Player, *entity.Entity, *Throw) bool        { return true }
func (Quiet) Readying(*Player, item.Stack, item.Stack) bool        { return true }
func (Quiet) Loading(*entity.Entity, item.Stack, bool, *bool) bool { return true }
func (Quiet) Letting(*Player, item.Stack, int32)                   {}
func (Quiet) Cooling(*Player, item.Stack, key.Key, *int32) bool    { return true }
func (Quiet) Disabling(*Player, *entity.Entity, *int32) bool       { return true }
func (Quiet) Exchanging(*Player, item.Stack, uint8, item.Stack) bool {
	return true
}
func (Quiet) Homing(*Player, *Homing) bool                       { return true }
func (Quiet) Dreaming(*Player) bool                              { return true }
func (Quiet) Sated(_ *Player, ticks int32) int32                 { return ticks }
func (Quiet) Tiring(_ *Player, _ Effort, points float32) float32 { return points }
func (Quiet) Tires() bool                                        { return false }
