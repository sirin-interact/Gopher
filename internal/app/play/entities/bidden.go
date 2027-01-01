package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// More of what plugins tell single kinds of mobs to do, and ask them.

// Provoke makes a creaking hunt a player. With nil it forgets whom it hunts, and sleeps. It returns false for everything else and for one that falls
// apart.
func (s *Entities) Provoke(e *entity.Entity, p *Player) bool {
	x, ok := natureIn[*Creaking](e)
	r := s.roomOf(e)
	if !ok || r == nil || x.crumbs > 0 || p != nil && s.roomOf(p.Entity) != r {
		return false
	}
	m := e.Logic.(*Mob)
	if m.Dead() {
		return false
	}
	if m.mind.target = 0; p != nil {
		if !slices.Contains(x.knows, p.ID) { // or it would sleep again at once, because nobody whom it knows is near
			x.knows = append(x.knows, p.ID)
		}
		m.hunt(p.Entity)
	}
	if x.awake != (p != nil) {
		creakingWakes(s, e, m, &deed{n: float32(switched(p != nil))})
	}
	return true
}

// Disturb makes a warden mind a place as if it had heard something there. It returns false for everything else.
func (s *Entities) Disturb(e *entity.Entity, at geom.Vec3) bool {
	_, ok := natureIn[*Warden](e)
	if ok = ok && s.roomOf(e) != nil; ok {
		s.wardenNotices(e, e.Logic.(*Mob), nil, 0, &at)
	}
	return ok
}

// TreasureOf returns where a dolphin leads players, or nil when it does not.
func TreasureOf(e *entity.Entity) *geom.BlockPos {
	if x, ok := natureIn[*Dolphin](e); ok {
		return x.treasure
	}
	return nil
}

// SetTreasure changes where a dolphin leads players, nil for nowhere. One that does not do so now finds a place itself later. It returns false for
// what is no dolphin.
func (s *Entities) SetTreasure(e *entity.Entity, at *geom.BlockPos) bool {
	x, ok := natureIn[*Dolphin](e)
	if ok && x.treasure != nil {
		x.treasure = at
		s.Stay(e)
	}
	return ok
}

// ExploredBy returns the places where a sniffer has dug, the oldest first.
func ExploredBy(e *entity.Entity) []Spot {
	if x, ok := natureIn[*Sniffer](e); ok {
		return slices.Clone(x.dug)
	}
	return nil
}

// Explore lets a sniffer believe that it has dug at a place, or that it has not. It returns false for everything else.
func Explore(e *entity.Entity, at Spot, on bool) bool {
	x, ok := natureIn[*Sniffer](e)
	if !ok {
		return false
	}
	if x.dug = slices.DeleteFunc(x.dug, func(o Spot) bool { return o == at }); on {
		x.remembers(at)
	}
	return true
}

// CanDig reports whether a sniffer could dig where its nose is now.
func (s *Entities) CanDig(e *entity.Entity) bool {
	_, ok := natureIn[*Sniffer](e)
	t := s.scouts(e)
	if !ok || t == nil || t.m.Baby() || !t.b.OnGround || !t.snifferMay() {
		return false
	}
	look := geom.Rot{Yaw: t.b.Rot.Yaw}.Direction()
	return t.snifferDiggable(blockAt(plus(t.b.Pos, geom.Vec3{X: look.X * snifferReach, Z: look.Z * snifferReach})))
}

// PlaceToDig looks for a place around a sniffer where it could dig and has not yet.
func (s *Entities) PlaceToDig(e *entity.Entity) (at geom.BlockPos, ok bool) {
	x, ok := natureIn[*Sniffer](e)
	t := s.scouts(e)
	if !ok || t == nil {
		return at, false
	}
	return t.snifferPlace(x)
}

// Sips returns for how many ticks a witch still drinks, 0 when she does not. ok is false for everything else.
func Sips(e *entity.Entity) (ticks int32, ok bool) {
	x, ok := natureIn[*Witch](e)
	if !ok {
		return 0, false
	}
	return x.drinks, true
}

// SetSips changes that for a witch who drinks.
func SetSips(e *entity.Entity, ticks int32) bool {
	x, ok := natureIn[*Witch](e)
	if ok && x.drinks > 0 {
		x.drinks = max(ticks, 1)
	}
	return ok
}

// Serve makes a witch drink something. With an empty stack she stops, and puts away what she has not drunk. It returns false for everything else.
func (s *Entities) Serve(e *entity.Entity, potion item.Stack) bool {
	x, ok := natureIn[*Witch](e)
	if !ok || s.roomOf(e) == nil {
		return false
	}
	m := e.Logic.(*Mob)
	switch {
	case m.Dead():
		return false
	case potion.Count > 0:
		s.witchUncorks(e, m, potion.WithCount(1))
	case x.drinks > 0:
		s.witchSobers(e, m)
		s.rearm(e, m, MainHand, item.Stack{})
	}
	return true
}

// WoolOf returns the sheep that an evoker dyes, or is about to dye.
func (s *Entities) WoolOf(e *entity.Entity) *entity.Entity {
	x, ok := natureIn[*Caster](e)
	if r := s.roomOf(e); ok && r != nil {
		return r.ents.ByID(x.wool)
	}
	return nil
}

// SetWool lets the spell of an evoker be about another sheep, or the next one when it does not cast it now. With nil it chooses one itself. It
// returns false when that does not go.
func (s *Entities) SetWool(e, o *entity.Entity) bool {
	x, ok := natureIn[*Caster](e)
	if !ok {
		return false
	}
	if o != nil {
		if _, is := natureIn[*Sheep](o); !is || s.roomOf(o) != s.roomOf(e) {
			return false
		}
	}
	if x.wool = 0; o != nil {
		x.wool = o.ID
	}
	if x.spell == &evokerDyes {
		x.about = x.wool
	}
	return true
}

// hopperIn returns nil for what does not get around in hops.
func hopperIn(e *entity.Entity) *hopper {
	if x, ok := natureIn[*Slime](e); ok {
		return &x.hopper
	}
	if x, ok := natureIn[*SulfurCube](e); ok {
		return &x.hopper
	}
	return nil
}

// Roams reports whether a cube hops around when it has nothing to do. ok is false for everything else.
func Roams(e *entity.Entity) (roams, ok bool) {
	x := hopperIn(e)
	return x != nil && !x.Homely, x != nil
}

func SetRoams(e *entity.Entity, on bool) bool {
	x := hopperIn(e)
	if x != nil {
		x.Homely = !on
	}
	return x != nil
}

// Swallow puts a block into a sulfur cube, and the one that it had falls down. An empty stack only takes that out. It returns whether anything has
// changed, which it does not for small cubes and for those that are about to explode.
func (s *Entities) Swallow(e *entity.Entity, st item.Stack) bool {
	x, ok := natureIn[*SulfurCube](e)
	if !ok || s.roomOf(e) == nil {
		return false
	}
	m := e.Logic.(*Mob)
	if m.Dead() || m.Baby() || x.Fuse >= 0 || item.Same(m.Gear[BodyArmor], st) {
		return false
	}
	stays := m.Stays
	if s.sulfurSwallows(e, m, st.WithCount(min(st.Count, 1))); st.Empty() {
		m.Stays = stays
	}
	return true
}

// takesOver lets a spell go on when something else of its caster changes.
func (x *Caster) takesOver(s *Entities, was nature) {
	x.Raider.takesOver(s, was)
	if old, ok := was.(*Caster); ok {
		x.spell, x.warm, x.about, x.from, x.blinded, x.wool = old.spell, old.warm, old.about, old.from, old.blinded, old.wool
	}
}
