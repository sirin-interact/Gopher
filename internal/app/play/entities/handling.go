package entities

import (
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// handling is what a being that is no player uses because a plugin wants it to. What its own goals use, they also end.
type handling struct {
	st    item.Stack
	off   bool
	ticks int32 // so far
	lasts int32 // 0 for one that never ends by itself
	wound int   // sounds of a crossbow so far
}

// handler is somebody in the list of those whose handling goes on in each tick.
type handler struct {
	e *entity.Entity
	h *handling
}

// Begins lets somebody begin to use what is in a hand, without what a click does besides: nobody throws a pearl or shoots with a loaded crossbow.
// It returns false for an empty hand and for one that uses something already.
func (s *Entities) Begins(e *entity.Entity, off bool) bool {
	l := LivingOf(e)
	if l == nil || !alive(e) || l.Dead() || e.Flag(s.known.living, usesItem) {
		return false
	}
	if p, ok := e.Logic.(*Player); ok {
		return s.takesUp(p, off)
	}
	st := l.Gear[handOf(off)]
	if st.Count <= 0 {
		return false
	}
	l.handles = &handling{st: st, off: off, lasts: s.lasting(st)}
	s.handlers = append(s.handlers, handler{e, l.handles})
	s.holdsUp(e, st, off)
	return true
}

func (s *Entities) holdsUp(e *entity.Entity, st item.Stack, off bool) {
	e.SetFlag(s.known.living, usesItem, true)
	e.SetFlag(s.known.living, otherHand, off)
	if s.audible(st) {
		s.noise(e, noise.UseStart)
	}
}

// grasp lets a mob use what is in its main hand because one of its goals wants it to, or stop. What a plugin has begun goes on as the goal's own.
func (s *Entities) grasp(e *entity.Entity, m *Mob, on bool) {
	switch h := m.handles; {
	case !on:
		s.letsGo(e, &m.Living)
	case h != nil:
		m.grasped, m.handles = e.Age-h.ticks-1, nil
	case !e.Flag(s.known.living, usesItem):
		m.grasped = e.Age
		s.holdsUp(e, m.Gear[MainHand], false)
	}
}

// letsGo ends the use of an item. Others still see which hand it was.
func (s *Entities) letsGo(e *entity.Entity, l *Living) {
	st := l.Gear[handOf(e.Flag(s.known.living, otherHand))]
	if l.handles != nil {
		st, l.handles = l.handles.st, nil
	}
	if e.Flag(s.known.living, usesItem) {
		e.SetFlag(s.known.living, usesItem, false)
		if s.audible(st) {
			s.noise(e, noise.UseFinish)
		}
	}
}

// Ends lets somebody stop to use an item, without any effect.
func (s *Entities) Ends(e *entity.Entity) {
	switch x := e.Logic.(type) {
	case *Player:
		s.StopUsing(x)
	case *Mob:
		if x.mind.strafe == loading && s.isItem(x.Gear[MainHand], crossbow) && e.Flag(s.known.living, usesItem) {
			x.mind.strafe, x.mind.aiming = unloaded, 0
			s.cranking(e, false)
		}
		s.letsGo(e, &x.Living)
	case being:
		s.letsGo(e, x.living())
	}
}

// Completes ends the use as if its time was over: a meal or a drink works. Nobody shoots, and a crossbow is not loaded any sooner.
func (s *Entities) Completes(e *entity.Entity) {
	if p, ok := e.Logic.(*Player); ok {
		s.Finish(p)
		return
	}
	l := LivingOf(e)
	if l == nil {
		return
	}
	h := l.handles
	if s.Ends(e); h != nil && alive(e) {
		s.devours(e, l, h)
	}
}

// InUse returns for how many ticks somebody has used an item, and how many are left: less than none of one that has no end.
func (s *Entities) InUse(e *entity.Entity) (ticks, left int32) {
	if p, ok := e.Logic.(*Player); ok {
		_, ticks, left = p.Using()
		return ticks, left
	}
	l := LivingOf(e)
	if l == nil || !e.Flag(s.known.living, usesItem) {
		return 0, 0
	}
	if h := l.handles; h != nil {
		return h.ticks, h.lasts - h.ticks
	}
	if m, ok := e.Logic.(*Mob); ok {
		ticks = e.Age - m.grasped
	}
	return ticks, s.lasting(l.Gear[MainHand]) - ticks
}

// SetLeft changes how many ticks are left. One whose time is over already goes on without an end.
func (s *Entities) SetLeft(e *entity.Entity, left int32) {
	ticks, was := s.InUse(e)
	gone := max(ticks+was-left, 0)
	switch x := e.Logic.(type) {
	case *Player:
		if x.using.what != idle {
			x.using.ticks = gone
		}
	case being:
		if h := x.living().handles; h != nil {
			h.ticks = gone
		} else if m, ok := e.Logic.(*Mob); ok {
			m.grasped = e.Age - gone
		}
	}
}

func handOf(off bool) uint8 {
	if off {
		return OffHand
	}
	return MainHand
}

// lasting returns for how many ticks an item can be used, 0 for one that is used at once or not at all.
func (s *Entities) lasting(st item.Stack) int32 {
	switch {
	case st.Count <= 0:
		return 0
	case s.part(st, consumablePart) != nil:
		return s.mealtime(st)
	case s.isItem(st, bow), s.isItem(st, crossbow), s.isItem(st, trident), s.part(st, shieldPart) != nil, s.part(st, kineticPart) != nil:
		return forEver
	case s.isItem(st, "minecraft:spyglass"):
		return spyglass
	case s.part(st, bundlePart) != nil:
		return shaking
	case s.part(st, hornPart) != nil:
		return s.toots(st)
	case s.isItem(st, brushItem):
		return brushing
	}
	return 0
}

// takesUp is Begins for a player.
func (s *Entities) takesUp(p *Player, off bool) bool {
	st := p.Inventory.Get(p.slot(off))
	if st.Count <= 0 || p.using.what != idle {
		return false
	}
	u := using{what: shows, off: off, st: st, lasts: s.lasting(st)}
	switch {
	case s.part(st, consumablePart) != nil:
		u.what = consumes
	case s.isItem(st, bow):
		u.what = drawsBow
	case s.isItem(st, crossbow):
		u.what = loadsCrossbow
	case s.isItem(st, trident):
		u.what = aimsTrident
	case s.part(st, shieldPart) != nil:
		u.what, u.ready = holdsShield, s.raised(st)
	case s.part(st, kineticPart) != nil:
		u.what, p.touched = holdsSpear, touched{}
	case s.part(st, bundlePart) != nil:
		u.what = empties
	case s.isItem(st, brushItem):
		u.what = brushes
	}
	return s.begin(p, u)
}

// tickHandling goes on with what plugins let beings use. Whoever hears of that may end it or begin something else.
func (s *Entities) tickHandling(*tick.Tick) {
	for _, x := range s.handlers[:len(s.handlers):len(s.handlers)] {
		if l := LivingOf(x.e); l != nil && l.handles == x.h && alive(x.e) {
			s.handle(x.e, l, x.h)
		}
	}
	kept := s.handlers[:0]
	for _, x := range s.handlers {
		if l := LivingOf(x.e); l != nil && l.handles == x.h && alive(x.e) {
			kept = append(kept, x)
		}
	}
	clear(s.handlers[len(kept):])
	s.handlers = kept
}

func (s *Entities) handle(e *entity.Entity, l *Living, h *handling) {
	now := l.Gear[handOf(h.off)]
	if now.Count <= 0 || now.Item != h.st.Item || l.Dead() || s.isItem(now, brushItem) { // only players brush
		s.Ends(e)
		return
	}
	h.st = now
	switch {
	case s.part(now, consumablePart) != nil:
		if chews(h.ticks, h.lasts) {
			s.chew(e, now)
		}
	case s.isItem(now, crossbow):
		if s.cocks(e, l, h); l.handles != h || !alive(e) {
			return
		}
	}
	if h.lasts-h.ticks == 1 {
		s.Completes(e)
		return
	}
	h.ticks++
}

// cocks lets everybody hear how a crossbow is drawn, and loads it as soon as that is done. Who uses it goes on all the same.
func (s *Entities) cocks(e *entity.Entity, l *Living, h *handling) {
	part := float32(h.ticks) / float32(max(s.loadTime(h.st), 1))
	if part >= windStart && h.wound == 0 || part >= windMiddle && h.wound == 1 {
		s.creaks(e, h.st, h.wound)
		h.wound++
	}
	if part >= 1 && !s.loaded(h.st) {
		s.arms(e, l, h.off)
	}
}

// devours lets what a being has consumed work, as far as it does for those who are never hungry. It keeps what is left of the last one.
func (s *Entities) devours(e *entity.Entity, l *Living, h *handling) {
	gear := handOf(h.off)
	st := l.Gear[gear]
	if s.part(st, consumablePart) == nil || l.Dead() {
		return
	}
	if s.chew(e, st); s.part(st, foodPart) != nil {
		s.swallow(e, st)
	}
	s.hearsMeal(e, st)
	if s.digests(e, st.WithCount(1)); !alive(e) || LivingOf(e) != l || l.Gear[gear] != st {
		return
	}
	left := st.WithCount(st.Count - 1)
	if left.Count <= 0 {
		left = s.petScraps(st)
	}
	s.wear(e, l, gear, left)
}
