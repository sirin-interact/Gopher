package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// grasp shows others that a mob uses what it holds in its main hand, or that it has stopped.
func (s *Entities) grasp(e *entity.Entity, m *Mob, on bool) {
	if on && !e.Flag(s.known.living, usesItem) {
		m.grasped = e.Age
	}
	m.loosens = 0
	e.SetFlag(s.known.living, usesItem, on)
	e.SetFlag(s.known.living, otherHand, false)
}

// Begins lets a being begin to use what it holds: a player as with a click, while a mob draws its bow, loads its crossbow or only shows it.
func (s *Entities) Begins(e *entity.Entity, off bool) bool {
	if p, ok := e.Logic.(*Player); ok {
		return s.UseItem(p, off)
	}
	m, ok := e.Logic.(*Mob)
	if !ok || !alive(e) || m.Dead() || e.Flag(s.known.living, usesItem) {
		return false
	}
	st := m.Gear[graspedBy(off)]
	lasts := s.usable(st)
	if lasts <= 0 {
		return false
	}
	if !off && s.isItem(st, crossbow) {
		if len(s.bolts(st)) > 0 {
			return false
		}
		m.mind.strafe = loading
		cranks(s, e, m, &deed{n: 2})
		return true
	}
	s.grasp(e, m, true)
	e.SetFlag(s.known.living, otherHand, off)
	if lasts < forEver {
		m.loosens = e.Age + lasts
	}
	if !off && s.isItem(st, bow) && s.archer(e) {
		m.mind.aiming = 1
	}
	return true
}

// Ends lets a being stop to use what it holds, without any effect.
func (s *Entities) Ends(e *entity.Entity) {
	switch x := e.Logic.(type) {
	case *Player:
		s.StopUsing(x)
	case *Mob:
		if e.Flag(s.known.living, usesItem) {
			if x.mind.aiming = 0; s.isItem(x.Gear[MainHand], crossbow) {
				x.mind.strafe = unloaded
			}
			s.cranking(e, false)
		}
	}
}

// Completes ends the use as it ends by itself: a mob shoots with the bow that it has drawn, and has its crossbow loaded.
func (s *Entities) Completes(e *entity.Entity) {
	if p, ok := e.Logic.(*Player); ok {
		s.Finish(p)
		return
	}
	m, ok := e.Logic.(*Mob)
	if !ok || !e.Flag(s.known.living, usesItem) {
		return
	}
	off := e.Flag(s.known.living, otherHand)
	ticks, _ := s.InUse(e)
	s.Ends(e)
	switch st := m.Gear[MainHand]; {
	case off || !alive(e) || m.Dead():
	case s.isItem(st, bow) && s.archer(e):
		d := deed{n: drawn(ticks)}
		if o := s.roomOf(e).ents.ByID(m.mind.target); alive(o) {
			d.other = o.ID
		}
		shootsArrow(s, e, m, &d)
		if m.kind != nil {
			m.mind.rest = m.kind.reloads(s.env.Rules.Difficulty(s.Level(e)))
		}
	case s.isItem(st, crossbow):
		m.mind.strafe, m.mind.rest = ready, crossbowWait
		loadsBolt(s, e, m, nil)
	}
}

// InUse returns for how many ticks a being has used what it holds, and how many are left.
func (s *Entities) InUse(e *entity.Entity) (ticks, left int32) {
	switch x := e.Logic.(type) {
	case *Player:
		_, ticks, left = x.Using()
	case *Mob:
		if e.Flag(s.known.living, usesItem) {
			ticks = e.Age - x.grasped
			left = max(s.usable(x.Gear[graspedBy(e.Flag(s.known.living, otherHand))])-ticks, 0)
		}
	}
	return ticks, left
}

func graspedBy(off bool) uint8 {
	if off {
		return OffHand
	}
	return MainHand
}

// usable returns for how many ticks somebody can use an item, 0 for one that is used at once or not at all.
func (s *Entities) usable(st item.Stack) int32 {
	switch {
	case st.Count <= 0:
		return 0
	case s.part(st, consumablePart) != nil:
		return s.mealtime(st)
	case s.isItem(st, bow), s.isItem(st, crossbow), s.isItem(st, trident), s.part(st, shieldPart) != nil, s.part(st, kineticPart) != nil:
		return forEver
	case s.isItem(st, "minecraft:spyglass"):
		return spyglass
	}
	return 0
}

// archer reports whether a mob shoots arrows.
func (s *Entities) archer(e *entity.Entity) bool {
	about := s.Types.Info(e.Type)
	return about.Is("AbstractSkeleton") || about.Is("Illusioner")
}
