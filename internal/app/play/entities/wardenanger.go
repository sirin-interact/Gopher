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
	wardenKnows       = 24.0          // blocks around its box in which it knows of others
	wardenLunges      = 2             // ticks until it can hit a new target
	wardenRemembers   = 32            // beings at most
	wardenForgives    = 4903          // the version of data since which files say nothing of a warden that is angry at nobody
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

// top returns the anger at whom it hates most, nothing before it knows them again.
func (x *Warden) top() (most int32) {
	if x.strange > 0 {
		return 0
	}
	for i := range x.Grudges {
		most = max(most, x.Grudges[i].points)
	}
	return most
}

// adds makes a warden angrier at somebody. It forgets the least one when there are too many.
func (x *Warden) adds(who entity.UUID, points int32) {
	i, ok := slices.BinarySearchFunc(x.Grudges, who, wardenByUUID)
	if !ok {
		x.Grudges = slices.Insert(x.Grudges, i, wardenGrudge{who: who})
	}
	if x.Grudges[i].points += points; x.strange == 0 { // it does not mind its limit before it knows them again
		x.Grudges[i].points = min(x.Grudges[i].points, wardenFury)
	}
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
	x.recent, x.shooter = wardenShotsWithin+1, by
	return points
}

// wardenAngers makes a warden angrier at somebody it minds.
func (s *Entities) wardenAngers(e *entity.Entity, m *Mob, o *entity.Entity, points int32) {
	if x := m.Nature.(*Warden); wardenMinds(e, o) {
		r, was := s.roomOf(e), x.anger(o.UUID)
		now := was + points
		if x.strange == 0 {
			now = min(now, wardenFury)
		}
		if !s.env.Listener.Fuming(e, o, was, &now) || !s.still(r, e, m) {
			return
		}
		x.adds(o.UUID, now-x.anger(o.UUID))
		if x.calm = wardenCalm; x.spared == o.ID {
			x.spared = 0
		}
	}
}

func wardenAngered(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	if o := s.roomOf(e).ents.ByID(d.other); alive(o) {
		s.wardenAngers(e, m, o, int32(d.n))
	}
}

// wardenCools takes a point off every grudge, and those against who is in another level away. Then clients hear how angry a warden is.
func wardenCools(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Warden)
	x.Grudges = slices.DeleteFunc(x.Grudges, func(g wardenGrudge) bool {
		return g.points <= 1 || slices.ContainsFunc(s.rooms, func(r *room) bool { return r != nil && r.ents != nil && wardenGone(e, r.ents.ByUUID(g.who)) })
	})
	for i := range x.Grudges {
		x.Grudges[i].points--
	}
	if slot := s.Types.Slot("Warden", "CLIENT_ANGER_LEVEL"); x.top() > 0 || int(slot) < len(e.Meta) && e.Meta[slot] != nil {
		s.mark(e, "Warden", "CLIENT_ANGER_LEVEL", x.top())
	}
}

// wardenGone reports whether somebody that a warden was angry at is dead, protected or in another level.
func wardenGone(e, o *entity.Entity) bool { return o != nil && (o.Dim != e.Dim || !wardenMinds(e, o)) }

func (t *thought) wardenLost(x *Warden) bool {
	for i := range x.Grudges {
		if g := &x.Grudges[i]; wardenGone(t.e, t.w.room.owner(&g.id, g.who)) {
			return true
		}
	}
	return false
}

// wardenForgets takes the grudges against the dead away.
func wardenForgets(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x, r := m.Nature.(*Warden), s.roomOf(e)
	x.Grudges = slices.DeleteFunc(x.Grudges, func(g wardenGrudge) bool { return wardenGone(e, r.ents.ByUUID(g.who)) })
}

// wardenFoe returns whom a warden hates most, players first.
func (r *room) wardenFoe(e *entity.Entity, x *Warden) (foe *entity.Entity) {
	most := int32(0)
	for i := range x.Grudges {
		g := &x.Grudges[i]
		if g.points < wardenAngry {
			continue
		}
		o := r.owner(&g.id, g.who)
		if o == nil || !wardenMinds(e, o) || o.ID == x.spared {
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

// wardenHates makes a warden hunt who has just hit it, or at whom it has roared.
func wardenHates(rank int8) goal {
	return goal{rank: rank, uses: aims, begin: func(t *thought) bool {
		x := t.m.Nature.(*Warden)
		who := x.struck
		if who == 0 && x.raves && x.busy[wardenRoars] == 0 {
			who = x.foe
		}
		if who == 0 || x.buried() {
			return false
		}
		x.struck, x.foe, x.raves, x.busy[wardenRoars], x.sulks = 0, 0, false, 0, wardenBreath
		o := t.fair(t.w.room.ents.ByID(who))
		if o == nil {
			return false
		}
		why := AtPrey
		if isPlayer(o) {
			why = AtPlayer
		}
		t.aim(o, why)
		x.hunted, x.booms, x.spared, t.m.mind.rest = o.ID, sonicWait, o.ID, wardenLunges
		t.plan(deed{do: wardenHunting, other: o.ID})
		return true
	}, stay: func(t *thought) bool {
		x, o := t.m.Nature.(*Warden), t.prey()
		if o == nil {
			return false
		}
		if x.hunted != o.ID { // somebody else has chosen it
			x.hunted, x.booms = o.ID, sonicWait
			t.plan(deed{do: wardenAngered, other: o.ID, n: wardenHurt})
			return true
		}
		return x.anger(o.UUID) >= wardenAngry && (isPlayer(o) || !isPlayer(t.w.room.wardenFoe(t.e, x)))
	}, end: gives}
}

// wardenHunting comes about only when nobody objects to a target.
func wardenHunting(_ *Entities, _ *entity.Entity, m *Mob, _ *deed) { m.Nature.(*Warden).spared = 0 }

// wardenNearest returns the closest being that a warden knows of, players first.
func (r *room) wardenNearest(e *entity.Entity) (found *entity.Entity) {
	most := math.Inf(1)
	r.ents.InBox(entity.Grow(e.Body.Box(), wardenKnows, wardenKnows, wardenKnows), func(o *entity.Entity) bool {
		if !wardenMinds(e, o) {
			return true
		}
		far := between(o.Body.Pos, e.Body.Pos)
		if !isPlayer(o) {
			far += 4 * 3 * wardenKnows * wardenKnows // farther than any player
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
	x.Grudges, x.unread, x.strange = nil, nil, 1
	for one := range compounds(first(saved.List("suspects"))) {
		v, _ := one.Get("uuid")
		who, ok := entity.ReadUUID(v)
		points := number(one, "anger", 0)
		if !ok || points <= 0 || len(x.Grudges) >= wardenRemembers {
			x.unread = append(x.unread, one)
			continue
		}
		x.adds(who, points)
	}
}

func (x *Warden) saveAnger(s *Entities, c *nbt.Compound) {
	saved, known := c.Compound("anger")
	if len(x.Grudges)+len(x.unread) == 0 && s.data.Version.Data >= wardenForgives {
		if known {
			saved.Delete("suspects")
		} else {
			c.Put("anger", nbt.NewCompound())
		}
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
