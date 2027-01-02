package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Details is the part of a Listener for what few want to hear. False forbids what is about to happen here, too.
type Details interface {
	// Taking is asked before a player takes an arrow that is stuck. It returns what the player gets for it.
	Taking(p *Player, arrow *entity.Entity, st item.Stack, left int32) (item.Stack, bool)
	// Bursting may change what comes out of an egg or a bottle with experience. p is nil for bottles, and for eggs of nobody.
	Bursting(e *entity.Entity, p *Player, victim *entity.Entity, x *Burst)
	Shearing(e *entity.Entity, x *Shears) bool
	Dyeing(e *entity.Entity, p *Player, color *uint8) bool
	// Bucketing is asked before a player catches a being with a bucket. into is the bucket with the being.
	Bucketing(p *Player, e *entity.Entity, bucket item.Stack, into *item.Stack, off bool) bool
	// Milking is asked before a player fills a bucket with milk. What it is given then may be changed.
	Milking(p *Player, e *entity.Entity, bucket item.Stack, full *item.Stack, off bool) bool
	// Smashing is asked about hits with a mace. usual says whether one counts as a smash. It returns whether it does.
	Smashing(e, target *entity.Entity, weapon item.Stack, usual bool) bool
	// Spinning is asked before somebody who spins with a trident hits a being, Whirling before the trident pulls a player along.
	Spinning(e, target *entity.Entity) bool
	Whirling(p *Player, st item.Stack, v geom.Vec3) bool
	Regrowing(e *entity.Entity) bool
	Courting(e *entity.Entity, p *Player, ticks *int32) bool
	// Naming is asked before a player uses a name tag. It may change everything about it.
	Naming(p *Player, x *Naming) bool
	Breeding(child, mother, father *entity.Entity, by *entity.Entity, meal item.Stack, points *int32) bool
	// Dividing is asked before a slime falls apart into some others, Transforming before those appear.
	Dividing(e *entity.Entity, count *int32) bool
	Transforming(e *entity.Entity, into []*entity.Entity, why string) bool

	// Flashing is asked before lightning strikes, Zapping before it turns a being into another one, and Charging before it
	// supercharges a creeper.
	Flashing(bolt *entity.Entity, why Thunder) bool
	Zapping(e, bolt, into *entity.Entity) bool
	// Refilling is asked when a player opens a vehicle that it is time to fill again. allowed is what the settings say about this player.
	Refilling(e *entity.Entity, by *Player, allowed bool) bool
	Charging(e, bolt *entity.Entity) bool

	Wrecking(e, by *entity.Entity) bool
	// Setting is asked before the boat or minecart of a player gets into the world.
	Setting(p *Player, e *entity.Entity, at geom.BlockPos, side geom.Face, off bool) bool

	// Wearing is asked before an item of a player loses points of its durability, of which there would be usual without
	// enchantments.
	// It returns those that are lost.
	Wearing(p *Player, st item.Stack, gear uint8, usual, points int32) int32
	Mending(p *Player, orb *entity.Entity, st item.Stack, gear uint8, uses int32, points *int32) bool
	Gathering(p *Player, orb *entity.Entity) bool
	// Learning returns how many points an orb gives to a player.
	Learning(p *Player, orb *entity.Entity, points int32) int32
	Levelled(p *Player, was int32)

	// Afflicting is asked before an effect begins, changes or ends. was or now have no ticks without one. replace says whether
	// the new effect counts instead of the old one.
	Afflicting(e *entity.Entity, was, now Effect, x Affliction, replace bool) (replaces, ok bool)
	// Lingering is asked before a thrown potion leaves a cloud. bare says whether the cloud stays without any effects.
	Lingering(potion, cloud, victim *entity.Entity, bare *bool) bool
	Clouding(cloud *entity.Entity, near []*entity.Entity) []*entity.Entity

	Merging(e, into *entity.Entity) bool
	Vanishing(e *entity.Entity) bool
	Swimming(e *entity.Entity, on bool) bool
	Rising(p *Player, bed geom.BlockPos) bool
	// Shoving may change what a push adds to the speed of a being.
	Shoving(e, by *entity.Entity, why Shove, strength float64, push geom.Vec3) (geom.Vec3, bool)
	// Hurling is asked before the client of a player hears of a new speed.
	Hurling(p *Player, v geom.Vec3) (geom.Vec3, bool)
	// Dresses reports whether anybody wants to hear of what beings wear, Dressed tells of it.
	Dresses() bool
	Dressed(e *entity.Entity, slots []uint8, was, now []item.Stack)
}

// Burst is what comes out of something that breaks: N chicks of a kind, or points. Shown says whether there is anything of it.
type Burst struct {
	N     int32
	Shown bool
	Kind  registry.ID
}

// Naming is what a name tag is about to do.
type Naming struct {
	Of    *entity.Entity
	Name  *text.Text // nil takes the name away
	Stays bool       // it does not vanish any more
}

// Shears is who takes the wool of an animal: a player, or a dispenser at a place.
type Shears struct {
	By    *Player
	Off   bool
	At    geom.BlockPos
	Tool  item.Stack
	Drops []item.Stack
}

// Affliction says why an effect changes.
type Affliction struct {
	Why   Dose
	By    *entity.Entity
	Clear bool // together with all others
}

// Dose says where an effect comes from or why it ends, in the words of the plugin API.
type Dose string

const (
	ByArrow    Dose = "ARROW"
	ByCloud    Dose = "AREA_EFFECT_CLOUD"
	ByOrder    Dose = "COMMAND"
	ByDeath    Dose = "DEATH"
	ByEnd      Dose = "EXPIRATION"
	ByFood     Dose = "FOOD"
	ByMilk     Dose = "MILK"
	FromPlugin Dose = "PLUGIN"
	ByDrink    Dose = "POTION_DRINK"
	BySplash   Dose = "POTION_SPLASH"
	ByTotem    Dose = "TOTEM"
	ByHit      Dose = "ATTACK"
	ByUnknown  Dose = "UNKNOWN"
)

// Shove says why a being is pushed, in the words of the plugin API.
type Shove string

const (
	ShovedByHit    Shove = "ENTITY_ATTACK"
	ShovedBySweep  Shove = "SWEEP_ATTACK" // after the push of the hit itself
	ShovedByDamage Shove = "DAMAGE"
)

func (Quiet) Taking(_ *Player, _ *entity.Entity, st item.Stack, _ int32) (item.Stack, bool) {
	return st, true
}
func (Quiet) Bursting(*entity.Entity, *Player, *entity.Entity, *Burst)              {}
func (Quiet) Shearing(*entity.Entity, *Shears) bool                                 { return true }
func (Quiet) Dyeing(*entity.Entity, *Player, *uint8) bool                           { return true }
func (Quiet) Smashing(_, _ *entity.Entity, _ item.Stack, usual bool) bool           { return usual }
func (Quiet) Spinning(_, _ *entity.Entity) bool                                     { return true }
func (Quiet) Whirling(*Player, item.Stack, geom.Vec3) bool                          { return true }
func (Quiet) Bucketing(*Player, *entity.Entity, item.Stack, *item.Stack, bool) bool { return true }
func (Quiet) Milking(*Player, *entity.Entity, item.Stack, *item.Stack, bool) bool   { return true }
func (Quiet) Regrowing(*entity.Entity) bool                                         { return true }
func (Quiet) Courting(*entity.Entity, *Player, *int32) bool                         { return true }
func (Quiet) Naming(*Player, *Naming) bool                                          { return true }
func (Quiet) Breeding(_, _, _, _ *entity.Entity, _ item.Stack, _ *int32) bool {
	return true
}
func (Quiet) Dividing(*entity.Entity, *int32) bool                                 { return true }
func (Quiet) Transforming(*entity.Entity, []*entity.Entity, string) bool           { return true }
func (Quiet) Flashing(*entity.Entity, Thunder) bool                                { return true }
func (Quiet) Refilling(_ *entity.Entity, _ *Player, allowed bool) bool             { return allowed }
func (Quiet) Zapping(_, _, _ *entity.Entity) bool                                  { return true }
func (Quiet) Charging(_, _ *entity.Entity) bool                                    { return true }
func (Quiet) Wrecking(_, _ *entity.Entity) bool                                    { return true }
func (Quiet) Setting(*Player, *entity.Entity, geom.BlockPos, geom.Face, bool) bool { return true }
func (Quiet) Wearing(_ *Player, _ item.Stack, _ uint8, _, points int32) int32      { return points }
func (Quiet) Mending(*Player, *entity.Entity, item.Stack, uint8, int32, *int32) bool {
	return true
}
func (Quiet) Gathering(*Player, *entity.Entity) bool                   { return true }
func (Quiet) Learning(_ *Player, _ *entity.Entity, points int32) int32 { return points }
func (Quiet) Levelled(*Player, int32)                                  {}
func (Quiet) Afflicting(_ *entity.Entity, _, _ Effect, _ Affliction, replace bool) (bool, bool) {
	return replace, true
}
func (Quiet) Lingering(_, _, _ *entity.Entity, _ *bool) bool                    { return true }
func (Quiet) Clouding(_ *entity.Entity, near []*entity.Entity) []*entity.Entity { return near }
func (Quiet) Merging(_, _ *entity.Entity) bool                                  { return true }
func (Quiet) Vanishing(*entity.Entity) bool                                     { return true }
func (Quiet) Swimming(*entity.Entity, bool) bool                                { return true }
func (Quiet) Rising(*Player, geom.BlockPos) bool                                { return true }
func (Quiet) Shoving(_, _ *entity.Entity, _ Shove, _ float64, push geom.Vec3) (geom.Vec3, bool) {
	return push, true
}
func (Quiet) Hurling(_ *Player, v geom.Vec3) (geom.Vec3, bool)            { return v, true }
func (Quiet) Dresses() bool                                               { return false }
func (Quiet) Dressed(*entity.Entity, []uint8, []item.Stack, []item.Stack) {}
