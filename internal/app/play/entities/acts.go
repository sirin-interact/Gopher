package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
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
	// Clashing is asked before something is pushed away from what it touches, when Wants has Clashes.
	Clashing(e, other *entity.Entity) bool
	// Landing is asked before a being feels the end of a fall, when Wants has Landings. It may change how deep that was.
	Landing(e *entity.Entity, at geom.BlockPos, fallen *float64) bool
	// Aching is asked each time before an effect works, when Wants has Pangs.
	Aching(e *entity.Entity, effect registry.ID, level int32) bool
	// Scuffing is asked before something wears off that a being has which is no player. It returns by how much.
	Scuffing(e *entity.Entity, st item.Stack, points int32) int32
	// Drenching is asked before a bottle of water does something to the beings around. It may change to whom.
	Drenching(bottle *entity.Entity, x *Drench) bool
}

// Drench is whom a bottle of water hurts, whose flames it puts out, and who gets wet that would dry up.
type Drench struct{ Hurts, Quenches, Wets []*entity.Entity }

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

func (Quiet) Clashing(_, _ *entity.Entity) bool                           { return true }
func (Quiet) Landing(*entity.Entity, geom.BlockPos, *float64) bool        { return true }
func (Quiet) Aching(*entity.Entity, registry.ID, int32) bool              { return true }
func (Quiet) Scuffing(_ *entity.Entity, _ item.Stack, points int32) int32 { return points }
func (Quiet) Drenching(*entity.Entity, *Drench) bool                      { return true }

// clash reports whether e is pushed away from something that it touches.
func (s *Entities) clash(e, o *entity.Entity) bool {
	return s.hears&Clashes == 0 || s.env.Listener.Clashing(e, o) && alive(e)
}

// clashes is what crowd does when somebody has a say in it. n is the strength of the push.
func clashes(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	if o := s.roomOf(e).ents.ByID(d.other); alive(o) && s.clash(e, o) {
		push := apart(e.Body.Pos, o.Body.Pos, float64(d.n))
		edit(e, func(b *entity.Body) { b.Vel = plus(b.Vel, push) })
	}
}

// feelsFall asks whether a being feels the end of a fall, and remembers how deep that was after all.
func (s *Entities) feelsFall(e *entity.Entity, l *Living) bool {
	if s.hears&Landings == 0 {
		return true
	}
	at := e.Body.Pos
	at.Y -= sole
	deep := l.Fallen
	if !s.env.Listener.Landing(e, blockAt(at), &deep) || !(deep > 0) {
		deep = 0
	}
	l.Fallen, l.felt = deep, deep
	return deep > 0 && alive(e) && !l.Dead()
}

// Felt returns how deep a player has fallen in the opinion of others when it was fallen blocks.
func (s *Entities) Felt(p *Player, fallen float64) float64 {
	if p.felt < 0 {
		return fallen
	}
	return p.felt
}

// comesToGround is the end of the fall of a mob when somebody has a say in it.
func comesToGround(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r := s.roomOf(e)
	was, fell := m.Fallen, m.dropped
	m.Fallen, m.dropped = fell.fallen, drop{}
	if !s.feelsFall(e, &m.Living) || !s.still(r, e, m) {
		m.Fallen = was
		return
	}
	deep := m.Fallen
	if state, _ := r.Blocks.Get(blockAt(d.at)); s.feeling != nil && s.touches[s.data.States[state].Block].hit {
		s.feeling.Land(r.Level, blockAt(d.at), e, deep)
	}
	if !s.still(r, e, m) {
		return
	}
	damage, points, on := s.impact(r.space, e, &e.Body, &m.Living, geom.Vec3{Y: -deep})
	m.Fallen = was
	if points <= 0 {
		s.raiseDust(e, fell.dust)
		return
	}
	fell.fallen = deep
	m.dropped = fell
	hit := hurtLater(e.ID, s.Damage(damage).Type, points)
	if damage == stalagmite {
		hit = touchedLater(e.ID, s.Damage(damage).Type, points, on)
	}
	s.commitDamage(nil, r.Level, &hit)
}

// scuffs is wornDown for a piece of the gear of a being that is no player, when st is left of it otherwise. It is not ok when a listener has
// ended the being or taken the piece away.
func (s *Entities) scuffs(e *entity.Entity, m *Mob, gear uint8, st item.Stack, points int32) (left item.Stack, broke, ok bool) {
	return s.scratches(e, m, gear, st, s.wearOf(st, points))
}

// scratches is scuffs for so many points that the item loses, whatever its enchantments.
func (s *Entities) scratches(e *entity.Entity, m *Mob, gear uint8, st item.Stack, lost int32) (left item.Stack, broke, ok bool) {
	r, was := s.roomOf(e), m.Gear[gear]
	if lost > 0 {
		if lost = s.env.Listener.Scuffing(e, st, lost); !s.still(r, e, m) || m.Gear[gear] != was {
			return st, false, false
		}
	}
	left, broke = s.lessened(st, min(lost, math.MaxInt32/2))
	return left, broke, true
}
