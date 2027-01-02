package entities

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Listener is told what is about to happen and forbids it by returning false. It may change what it is given by pointer,
// and the world.
type Listener interface {
	Details
	Minor
	Doings
	Habits
	Acts

	Hurting(e *entity.Entity, h *Hit) bool
	// Dying is asked after the health ran out. A being that may not die gets its full health back.
	Dying(e *entity.Entity, d *Death) bool
	Healing(e *entity.Entity, amount *float32, why Heal) bool
	Burning(e *entity.Entity, ticks *int32, by Spark) bool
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
	Respawning(p *Player, to *Place, lost bool) // lost says that the bed or anchor of the player is gone

	// Spawning is asked before a being that is no player appears.
	Spawning(e *entity.Entity, l *tick.Level, why Reason) bool
	// Releasing is asked before that for everything a spawner lets out.
	Releasing(e *entity.Entity, l *tick.Level, cage geom.BlockPos) bool
	// Changing is asked before a being replaces a block.
	Changing(e *entity.Entity, at geom.BlockPos, to registry.State) bool
	// Trampling is asked before Changing when a being breaks a block with its feet.
	Trampling(e *entity.Entity, at geom.BlockPos) bool
	// Priming is asked before something explodes.
	Priming(e *entity.Entity, power *float32, fire *bool) bool
	// Touching is asked before a player uses its hand on an entity.
	Touching(p *Player, e *entity.Entity, t Touch) bool
	// Launching is asked before a projectile flies. by is nil when nobody shot it.
	Launching(e, by *entity.Entity) bool
	// Striking is asked before a projectile acts on what it hits.
	Striking(e *entity.Entity, h *Impact) bool
	// Reviving is asked when somebody would die, with the hand that holds a totem or NoTotem. It returns whether the being lives on.
	Reviving(e *entity.Entity, hand uint8) bool
	Boarding(rider, vehicle *entity.Entity) bool
	Leaving(rider, vehicle *entity.Entity) bool

	// Targeting is asked before a being hunts somebody or follows its food. to is nil when it gives up, and may become somebody else.
	Targeting(e *entity.Entity, to **entity.Entity, why Aim) bool
	// Bending is asked before an arrow leaves a bow or crossbow.
	Bending(by, arrow *entity.Entity, x *BowShot) bool
	// Splashing is asked before a thrown potion reaches those around. It may change the shares.
	Splashing(e *entity.Entity, wet []Splash) bool
	// Consuming is asked before a player has eaten or drunk something. left takes its place when it is not nil.
	Consuming(p *Player, st *item.Stack, off bool, left **item.Stack) bool
	// Cracking is asked before somebody damages a boat or minecart.
	Cracking(e, by *entity.Entity, points *float32) bool
	// Placing is asked before a player puts up a frame, a painting, a knot or an armor stand. side is above East where none was clicked.
	Placing(p *Player, e *entity.Entity, on geom.BlockPos, side geom.Face, off bool, st item.Stack) bool
	// Unhanging is asked before something comes off its wall, or a cushion breaks. by may be nil.
	Unhanging(e, by *entity.Entity, why Unhanging) bool
	// Framing is asked before a player changes what is in an item frame. It may exchange the item.
	Framing(p *Player, e *entity.Entity, st *item.Stack, how FrameDeed) bool
	// Arming is asked before a player exchanges what it holds with a piece of an armor stand.
	Arming(p *Player, stand *entity.Entity, held, worn item.Stack, gear uint8, off bool) bool
	// Tying is asked before a player gives the lead of an entity to a holder.
	Tying(e, holder *entity.Entity, p *Player, off bool) bool
	// Untying is asked before a lead comes off. p is nil when no player takes it off. It may change whether the lead drops.
	Untying(e *entity.Entity, p *Player, why Untying, off bool, drops *bool) bool
	// Rolls reports whether anybody wants to hear of the ways of vehicles, Rolled tells of one.
	Rolls() bool
	Rolled(e *entity.Entity, from entity.Body)
	// Blasting is asked before a firework rocket explodes. One that may not goes without a bang.
	Blasting(rocket *entity.Entity) bool
	// Boosting is asked before a rocket pulls a player along who glides. It may keep the item from being used up.
	Boosting(p *Player, rocket *entity.Entity, st item.Stack, off bool, uses *bool) bool
	// Resting is asked before a player goes to bed, with what speaks against it. light is true while nobody may sleep there, whatever becomes of this
	// one. It returns what is to happen.
	Resting(p *Player, bed geom.BlockPos, how BedResult, light bool) BedResult

	// Fishing is asked before something happens on the line of a fishing rod. It may change the experience of a catch.
	Fishing(p *Player, c *Catch) bool
}

// Aim says why a being hunts somebody, in the words of the plugin API.
type Aim string

const (
	AtPlayer    Aim = "CLOSEST_PLAYER"
	AtPrey      Aim = "CLOSEST_ENTITY"
	AtAttacker  Aim = "TARGET_ATTACKED_ENTITY"
	ForOthers   Aim = "TARGET_ATTACKED_NEARBY_ENTITY"
	AtFood      Aim = "TEMPT"
	AimByPlugin Aim = "CUSTOM"

	// Why it does not any more.
	Forgotten       Aim = "FORGOT_TARGET"
	TargetDied      Aim = "TARGET_DIED"
	TargetBarred    Aim = "TARGET_INVALID" // nobody may hunt it, such as somebody in creative mode
	TargetElsewhere Aim = "TARGET_OTHER_LEVEL"
)

// BedResult is what comes of going to bed.
type BedResult uint8

const (
	Sleeps BedResult = iota
	NotHere
	NotNow
	TooFar
	Obstructed
	NotSafe
	NoReason // somebody does not want it
	BedExplodes
)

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
	Amount  float32
	Refused bool // it does nothing unless a listener takes this back
	Warded  bool // it does nothing by the rules of the game, so an explosion still pushes who is hit
	Unseen  bool // clients hear nothing of it

	// Done is told when a hit on a living being is over, also when a shield held off all of it. It hears nothing of hits that
	// somebody refused, or of those on stands and things. Nil when nobody asks.
	Done func(Harm)

	felt bool // it hurts nobody, but counts as a hit

	layering
}

// Harm is what a hit was before armor, enchantments and effects count.
type Harm struct {
	Dealt   float32 // as strong as it came
	Taken   float32 // what a shield and a helmet have left, or more for those who suffer from the cold
	Blocked bool    // by a shield, also when it came without damage
}

// Death is what a being leaves behind.
type Death struct {
	Source     Source
	Message    *text.Text // nil without one
	Screen     *text.Text // what the client of the dead shows instead, or nil
	Shown      bool       // whether anybody gets to see the message
	Drops      []item.Stack
	Kept       []item.Stack // of the items of a player, or what it gets besides them
	Experience int32
	KeepItems  bool
	KeepLevels bool
	Next       Legacy
	Health     float64 // of who lives on after all
	Cry        Cry
	Unseen     bool // clients do not see it fall

	shed  [gearSlots]bool // pieces of equipment that are among the drops
	worth int32           // what a catalyst gets out of it, also when no player had a part in it
}

// Legacy is the experience that a player begins its next life with.
type Legacy struct{ Level, Total, Points int32 }

// Cry is the sound of a death.
type Cry struct {
	Plays         bool
	Name          key.Key
	Source        uint8
	Volume, Pitch float32
}

// Heal says why health comes back, in the words of the plugin API.
type Heal string

const (
	Satiated  Heal = "SATIATED"
	Peaceful  Heal = "REGEN"
	Eating    Heal = "EATING"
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
func (Quiet) Burning(*entity.Entity, *int32, Spark) bool      { return true }
func (Quiet) FoodChanging(*Player, *int32) bool               { return true }
func (Quiet) ModeChanging(*Player, Mode) bool                 { return true }
func (Quiet) Toggling(*Player, Stance, bool) bool             { return true }
func (Quiet) Dropping(*Player, *entity.Entity) bool           { return true }
func (Quiet) Picking(_, _ *entity.Entity, _ int32) bool       { return true }
func (Quiet) Appearing(*entity.Entity, item.Stack) bool       { return true }
func (Quiet) Teleporting(*entity.Entity, *Place, string) bool { return true }
func (Quiet) Respawning(*Player, *Place, bool)                {}

func (Quiet) Releasing(*entity.Entity, *tick.Level, geom.BlockPos) bool   { return true }
func (Quiet) Spawning(*entity.Entity, *tick.Level, Reason) bool           { return true }
func (Quiet) Changing(*entity.Entity, geom.BlockPos, registry.State) bool { return true }
func (Quiet) Trampling(*entity.Entity, geom.BlockPos) bool                { return true }
func (Quiet) Priming(*entity.Entity, *float32, *bool) bool                { return true }
func (Quiet) Touching(*Player, *entity.Entity, Touch) bool                { return true }
func (Quiet) Launching(_, _ *entity.Entity) bool                          { return true }
func (Quiet) Striking(*entity.Entity, *Impact) bool                       { return true }
func (Quiet) Reviving(_ *entity.Entity, hand uint8) bool                  { return hand != NoTotem }
func (Quiet) Boarding(_, _ *entity.Entity) bool                           { return true }
func (Quiet) Leaving(_, _ *entity.Entity) bool                            { return true }

func (Quiet) Targeting(*entity.Entity, **entity.Entity, Aim) bool                 { return true }
func (Quiet) Bending(_, _ *entity.Entity, _ *BowShot) bool                        { return true }
func (Quiet) Splashing(*entity.Entity, []Splash) bool                             { return true }
func (Quiet) Consuming(*Player, *item.Stack, bool, **item.Stack) bool             { return true }
func (Quiet) Cracking(_, _ *entity.Entity, _ *float32) bool                       { return true }
func (Quiet) Rolls() bool                                                         { return false }
func (Quiet) Rolled(*entity.Entity, entity.Body)                                  {}
func (Quiet) Blasting(*entity.Entity) bool                                        { return true }
func (Quiet) Boosting(*Player, *entity.Entity, item.Stack, bool, *bool) bool      { return true }
func (Quiet) Resting(_ *Player, _ geom.BlockPos, how BedResult, _ bool) BedResult { return how }
func (Quiet) Placing(*Player, *entity.Entity, geom.BlockPos, geom.Face, bool, item.Stack) bool {
	return true
}
func (Quiet) Unhanging(_, _ *entity.Entity, _ Unhanging) bool                           { return true }
func (Quiet) Framing(*Player, *entity.Entity, *item.Stack, FrameDeed) bool              { return true }
func (Quiet) Arming(_ *Player, _ *entity.Entity, _, _ item.Stack, _ uint8, _ bool) bool { return true }
func (Quiet) Tying(_, _ *entity.Entity, _ *Player, _ bool) bool                         { return true }
func (Quiet) Untying(*entity.Entity, *Player, Untying, bool, *bool) bool                { return true }

func (Quiet) Fishing(*Player, *Catch) bool { return true }
