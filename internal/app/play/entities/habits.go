package entities

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Habits is the part of a Listener that is asked about what mobs do in ways of their own.
type Habits interface {
	// Bartering is asked before a piglin pays. It may change what the piglin throws.
	Bartering(e *entity.Entity, paid item.Stack, got *[]item.Stack) bool
	// Vaulting is asked before the mount of a player jumps or dashes, with a share of its strength.
	Vaulting(e *entity.Entity, share float32) bool
	// Hiding is asked before a being disappears in a block, such as a bee in its hive.
	Hiding(e *entity.Entity, at geom.BlockPos) bool
	// Casting is asked before an illager casts a spell, which has the number that clients know.
	Casting(e *entity.Entity, spell uint8) bool
	// Raging is asked before a zombified piglin gets angry at somebody for some ticks.
	Raging(e, target *entity.Entity, ticks *int32) bool
	// Fuming is asked before a warden is angrier or less angry at somebody.
	Fuming(e, target *entity.Entity, was int32, now *int32) bool
	// Roosting is asked before a bat falls asleep or wakes up.
	Roosting(e *entity.Entity, on bool) bool
	// Shivering is asked before a strider gets cold or warm.
	Shivering(e *entity.Entity, on bool) bool
	// Hopping is asked before a mob jumps from the ground, when Wants has Hops.
	Hopping(e *entity.Entity) bool
	// Kindling is asked before a player lights a creeper, Springing before a skeleton horse springs its trap because of these players.
	Kindling(e *entity.Entity) bool
	// Igniting is asked when the TNT on a minecart or in a sulfur cube is about to burn. Its fuse has that many ticks already, and may get others.
	Igniting(e *entity.Entity, fuse *int32) bool
	Springing(e *entity.Entity, near []*Player) bool
	// Visiting is asked before a copper golem opens a chest.
	Visiting(e *entity.Entity, at geom.BlockPos) bool
	// Routing is asked before a mob goes to a place, when Wants has Ways. after is whom it follows, or nil.
	Routing(e, after *entity.Entity, to geom.Vec3) bool
	// Lunging is asked before a spear pulls somebody forward. It may change the level of the enchantment.
	Lunging(e *entity.Entity, level *int32) bool
	// Bouncing is asked before a slime begins something, when Wants has Bounces. target is nil unless it hunts, and yaw is only for turning.
	Bouncing(e *entity.Entity, what Bounce, target *entity.Entity, yaw *float32) bool
	// Haunting is asked before a phantom comes for a player. stop keeps the others of its group away, too.
	Haunting(l *tick.Level, at geom.Vec3, about *Player) (ok, stop bool)
	// Daring is asked whether an enderman attacks a player nearby, when Wants has Stares. stared is the answer of the game.
	Daring(e *entity.Entity, p *Player, stared bool) bool
	// Rooting is asked before a player keeps an animal from growing up, or lets it grow again.
	Rooting(p *Player, e *entity.Entity, st item.Stack, off, locks bool) bool
	// Phasing is asked before a dragon does something else. It may choose another phase.
	Phasing(e *entity.Entity, was uint8, now *uint8) bool
}

// Bounce is what a slime begins, with the numbers of the plugin API.
type Bounce uint8

const (
	Leaps Bounce = iota
	Pounces
	Paddles
	Turns
)

func (Quiet) Routing(_, _ *entity.Entity, _ geom.Vec3) bool                  { return true }
func (Quiet) Lunging(*entity.Entity, *int32) bool                            { return true }
func (Quiet) Bouncing(*entity.Entity, Bounce, *entity.Entity, *float32) bool { return true }
func (Quiet) Haunting(*tick.Level, geom.Vec3, *Player) (ok, stop bool)       { return true, false }
func (Quiet) Daring(_ *entity.Entity, _ *Player, stared bool) bool           { return stared }
func (Quiet) Rooting(*Player, *entity.Entity, item.Stack, bool, bool) bool   { return true }

func (Quiet) Bartering(*entity.Entity, item.Stack, *[]item.Stack) bool { return true }
func (Quiet) Vaulting(*entity.Entity, float32) bool                    { return true }
func (Quiet) Hiding(*entity.Entity, geom.BlockPos) bool                { return true }
func (Quiet) Casting(*entity.Entity, uint8) bool                       { return true }
func (Quiet) Raging(_, _ *entity.Entity, _ *int32) bool                { return true }
func (Quiet) Fuming(_, _ *entity.Entity, _ int32, _ *int32) bool       { return true }
func (Quiet) Roosting(*entity.Entity, bool) bool                       { return true }
func (Quiet) Shivering(*entity.Entity, bool) bool                      { return true }
func (Quiet) Hopping(*entity.Entity) bool                              { return true }
func (Quiet) Kindling(*entity.Entity) bool                             { return true }
func (Quiet) Igniting(*entity.Entity, *int32) bool                     { return true }
func (Quiet) Springing(*entity.Entity, []*Player) bool                 { return true }
func (Quiet) Visiting(*entity.Entity, geom.BlockPos) bool              { return true }
func (Quiet) Phasing(*entity.Entity, uint8, *uint8) bool               { return true }

// AskMove is for beings that somebody else moves. It asks whether e may go to where Next is, and may change that.
func (s *Entities) AskMove(l *tick.Level, e *entity.Entity) {
	if s.asksMove(e) {
		s.askMove(l, e)
	}
}

// askHop keeps a being on the ground that somebody does not want to jump.
func (s *Entities) askHop(e *entity.Entity) {
	if s.env.Listener.Hopping(e) {
		return
	}
	if e.Next.Pos.Y > e.Body.Pos.Y {
		e.Next.Pos = e.Body.Pos
	}
	e.Next.Vel.Y, e.Next.OnGround = min(e.Next.Vel.Y, 0), true
}

// Explosive reports whether a cube has swallowed something that explodes. With lights it is lit as well, unless it is already
// or a rule keeps it from that.
func (s *Entities) Explosive(e *entity.Entity, lights bool) bool {
	m, ok := e.Logic.(*Mob)
	if !ok {
		return false
	}
	x, ok := m.Nature.(*SulfurCube)
	if !ok || x.trait == nil || x.trait.fuse <= 0 || lights && (x.Fuse >= 0 || m.Dead()) {
		return false
	}
	return !lights || s.sulfurLights(e, x, x.trait.fuse)
}

const savedTamed = "Gopher.Tame" // files of the game only know an owner

// Heed lets a pet sit, get up, be tame or wild again, as somebody has just set it in its flags.
func (s *Entities) Heed(e *entity.Entity) {
	m, ok := e.Logic.(*Mob)
	slot := s.petFlags(e)
	if !ok || slot == entity.NoSlot {
		return
	}
	x, ok := m.Nature.(pet)
	if !ok {
		return
	}
	p := x.pet()
	if e.Extra == nil {
		e.Extra = nbt.NewCompound()
	}
	if p.tamed = e.Flag(slot, belonging) && !p.owned(); p.tamed {
		e.Extra.PutBool(savedTamed, true)
	} else {
		e.Extra.Delete(savedTamed)
	}
	if _, ok := m.Nature.(petOwn); ok {
		petAdopts(s, e, m, nil)
	} else {
		obeysFlags(s, e, m, nil)
	}
}
