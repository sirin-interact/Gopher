package entities

import (
	"bytes"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Points of the anger of a warden, from 0 to wardenFury.
const (
	wardenFury     = 150
	wardenAngry    = 80 // it hunts from here on
	wardenAgitated = 40
	wardenNoticed  = 35 // for whom it feels, smells or touches
	wardenShot     = 10 // for the first projectile of somebody
	wardenHurt     = 100
	wardenRoared   = 20

	wardenShotsWithin = 5 * perSecond // ticks in which a second projectile counts in full
	wardenShotReach   = 30.0          // blocks to who shot it
	wardenHunts       = 24.0          // blocks around its box in which it hunts
	wardenRemembers   = 32            // beings at most
)

// wardenGrudge is how angry a warden is at somebody.
type wardenGrudge struct {
	who    entity.UUID
	id     entity.ID // of the last look
	points int32
}

func wardenByUUID(g wardenGrudge, who entity.UUID) int { return bytes.Compare(g.who[:], who[:]) }

// wardenMinds reports whether a warden can be angry at somebody.
func wardenMinds(e, o *entity.Entity) bool {
	switch l := o.Logic.(type) {
	case *Player:
		return !l.Dead() && !l.Abilities.Invulnerable && l.Mode != Spectator
	case *Mob:
		return !l.Dead() && !l.Invulnerable && o.Type != e.Type
	}
	return false
}

func (x *Warden) anger(who entity.UUID) int32 {
	if i, ok := slices.BinarySearchFunc(x.Grudges, who, wardenByUUID); ok {
		return x.Grudges[i].points
	}
	return 0
}

// top returns the anger at whom it hates most.
func (x *Warden) top() (most int32) {
	for i := range x.Grudges {
		most = max(most, x.Grudges[i].points)
	}
	return most
}

// adds makes a warden angrier at somebody. It forgets the least one when there are too many.
func (x *Warden) adds(who entity.UUID, points int32) {
	i, ok := slices.BinarySearchFunc(x.Grudges, who, wardenByUUID)
	if ok {
		x.Grudges[i].points = min(x.Grudges[i].points+points, wardenFury)
		return
	}
	x.Grudges = slices.Insert(x.Grudges, i, wardenGrudge{who: who, points: min(points, wardenFury)})
	if len(x.Grudges) > wardenRemembers {
		least := 0
		for i := range x.Grudges {
			if x.Grudges[i].points < x.Grudges[least].points {
				least = i
			}
		}
		x.Grudges = slices.Delete(x.Grudges, least, least+1)
	}
}

// shots returns the points for a projectile of somebody, and counts it.
func (x *Warden) shots(by entity.ID) int32 {
	points := int32(wardenShot)
	if x.recent > 0 && x.shooter == by {
		points = wardenNoticed
	}
	x.recent, x.shooter = wardenShotsWithin, by
	return points
}

// wardenAngers makes a warden angrier at somebody it minds.
func (s *Entities) wardenAngers(e *entity.Entity, m *Mob, o *entity.Entity, points int32) {
	if x := m.Nature.(*Warden); wardenMinds(e, o) {
		r, was := s.roomOf(e), x.anger(o.UUID)
		now := min(was+points, wardenFury)
		if !s.env.Listener.Fuming(e, o, was, &now) || !s.still(r, e, m) {
			return
		}
		x.adds(o.UUID, now-x.anger(o.UUID))
		x.calm = wardenCalm
		x.show(s, e)
	}
}

func wardenAngered(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	if o := s.roomOf(e).ents.ByID(d.other); alive(o) {
		s.wardenAngers(e, m, o, int32(d.n))
	}
}

// wardenCools takes a point off every grudge, and those against the dead and against who is in another level away.
func wardenCools(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Warden)
	x.Grudges = slices.DeleteFunc(x.Grudges, func(g wardenGrudge) bool {
		return g.points <= 1 || slices.ContainsFunc(s.rooms, func(r *room) bool {
			if r == nil {
				return false
			}
			o := r.ents.ByUUID(g.who)
			return o != nil && (o.Dim != e.Dim || !wardenMinds(e, o))
		})
	})
	for i := range x.Grudges {
		x.Grudges[i].points--
	}
	x.show(s, e)
}

// wardenFoe returns whom a warden hates most of those it can hunt, players first.
func (t *thought) wardenFoe(x *Warden) (foe *entity.Entity) {
	most := int32(0)
	for i := range x.Grudges {
		g := &x.Grudges[i]
		if g.points < wardenAngry {
			continue
		}
		o := t.fair(t.w.room.owner(&g.id, g.who))
		if o == nil || !t.wardenTracks(o) {
			continue
		}
		points := g.points
		if isPlayer(o) {
			points += wardenFury
		}
		if points > most {
			foe, most = o, points
		}
	}
	return foe
}

func (t *thought) wardenTracks(o *entity.Entity) bool {
	return entity.Overlap(entity.Grow(t.b.Box(), wardenHunts, wardenHunts, wardenHunts), o.Body.Box())
}

// wardenHates makes a warden hunt whom it is angry at.
func wardenHates(rank int8) goal {
	return goal{rank: rank, uses: aims, begin: func(t *thought) bool {
		x := t.m.Nature.(*Warden)
		if len(x.Grudges) == 0 || x.buried() || t.m.mind.dice.below(huntOdds) != 0 {
			return false
		}
		o := t.wardenFoe(x)
		if o == nil {
			return false
		}
		why := AtPrey
		if isPlayer(o) {
			why = AtPlayer
		}
		t.aim(o, why)
		x.hunted, x.booms = o.ID, sonicWait
		return true
	}, stay: func(t *thought) bool {
		x, o := t.m.Nature.(*Warden), t.prey()
		if o == nil || !t.wardenTracks(o) {
			return false
		}
		if x.hunted != o.ID { // somebody else has chosen it
			x.hunted, x.booms = o.ID, sonicWait
			t.plan(deed{do: wardenAngered, other: o.ID, n: wardenHurt})
			return true
		}
		return x.anger(o.UUID) >= wardenAngry && (isPlayer(o) || !isPlayer(t.wardenFoe(x)))
	}, end: gives}
}

// wardenSmelled returns the closest being that a warden smells, players first.
func (r *room) wardenSmelled(e *entity.Entity) (found *entity.Entity) {
	most := math.Inf(1)
	r.ents.InBox(entity.Grow(e.Body.Box(), wardenSmellSide, wardenSmellUp, wardenSmellSide), func(o *entity.Entity) bool {
		dx, dz := o.Body.Pos.X-e.Body.Pos.X, o.Body.Pos.Z-e.Body.Pos.Z
		far := dx*dx + dz*dz
		if far > wardenSmellSide*wardenSmellSide || math.Abs(o.Body.Pos.Y-e.Body.Pos.Y) > wardenSmellUp || !wardenMinds(e, o) {
			return true
		}
		if !isPlayer(o) {
			far += wardenSmellSide * wardenSmellSide
		}
		if far < most {
			found, most = o, far
		}
		return true
	})
	return found
}

func (x *Warden) loadAnger(c *nbt.Compound) {
	saved, _ := c.Compound("anger")
	for one := range compounds(first(saved.List("suspects"))) {
		v, _ := one.Get("uuid")
		who, ok := uuidOf(v)
		points := number(one, "anger", 0)
		if !ok || points <= 0 || len(x.Grudges) >= wardenRemembers {
			x.unread = append(x.unread, one)
			continue
		}
		x.adds(who, points)
	}
}

func (x *Warden) saveAnger(c *nbt.Compound) {
	saved, known := c.Compound("anger")
	if !known && len(x.Grudges) == 0 {
		return
	}
	list := nbt.NewList(nbt.CompoundKind)
	for _, g := range x.Grudges {
		list.Append(nbt.NewCompound().Put("uuid", uuidInts(g.who)).Put("anger", g.points))
	}
	for _, one := range x.unread {
		list.Append(one)
	}
	if !known {
		saved = nbt.NewCompound()
	}
	c.Put("anger", saved.Put("suspects", list))
}
