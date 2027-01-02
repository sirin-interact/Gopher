package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Fury is anger that ends by itself. Natures of those that get angry embed it.
type Fury struct {
	Until int64 // age of the world, -1 while calm
	At    entity.UUID
}

const calm int64 = -1

const (
	rage     = 400 // ticks that iron golems and polar bears are angry, at least
	rageMore = 380
	sulks    = 4671 // the last version of data in which they stay angry at a player who turns creative
)

// rages makes a being angry at somebody for some ticks.
func (x *Fury) rages(now int64, ticks int32, o *entity.Entity) {
	x.Until, x.At = now+int64(ticks), o.UUID
}

// ragesOn keeps a being angry at its target for some ticks more. At a new one it gets angry later in the tick, unless a
// listener refuses that one.
func (x *Fury) ragesOn(t *thought, now int64, ticks int32, o *entity.Entity) {
	if t.found == 0 && x.At == o.UUID {
		x.rages(now, ticks, o)
	} else {
		t.plan(deed{do: getsAngry, other: o.ID, n: float32(ticks)})
	}
}

// fumes draws anew in every tick how long an iron golem or a polar bear is angry at its target.
func (x *Fury) fumes(t *thought) {
	if x.Until != calm && t.w.s.data.Version.Data > sulks {
		if p, ok := t.w.s.playerOf(t.w.room.ents.ByUUID(x.At)); ok && !p.Dead() && (p.Abilities.Invulnerable || p.Mode == Spectator) {
			x.calmsDown()
		}
	}
	if o := t.prey(); o != nil {
		x.ragesOn(t, t.w.s.now(t.w.room.Level, t.e), rage+t.m.mind.dice.below(rageMore+1), o)
	}
}

func getsAngry(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if p := s.PlayerByID(d.other); p != nil { // who may be in another level
		o = p.Entity
	}
	if x, ok := m.Nature.(interface{ fury() *Fury }); ok && o != nil {
		x.fury().rages(s.now(s.Level(e), e), int32(d.n), o)
	}
}

func (x *Fury) fury() *Fury { return x }

func (x *Fury) calmsDown() { *x = Fury{Until: calm} }

// raging reports whether a being is angry at a time.
func (x *Fury) raging(now int64) bool { return x.Until > now }

// load ends the anger where nobody counts the age of the world, because that of a being starts again.
func (x *Fury) load(s *Entities, c *nbt.Compound) {
	x.Until = calm
	if v, ok := c.Int64("anger_end_time"); ok && s.env.Clock != nil {
		x.Until = v
	}
	v, _ := c.Get("angry_at")
	x.At, _ = entity.ReadUUID(v)
}

func (x *Fury) save(c *nbt.Compound) {
	c.Put("anger_end_time", x.Until)
	if x.At != (entity.UUID{}) {
		c.Put("angry_at", uuidInts(x.At))
	} else {
		c.Delete("angry_at")
	}
}
