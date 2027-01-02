package encounters

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// witherMind is what a wither knows until the server stops.
type witherMind struct {
	heads  [3]witherHead // the middle, the left and the right one
	breaks int32         // ticks until it breaks the blocks around it, 0 when nothing has hurt it
	foe    entity.ID     // who hurt it since it looked for somebody the last time
	kept   entity.ID     // the target that somebody does not let it give up, however far away it is
	grudge int32         // ticks until it gives up a target that has hurt it and that it does not see, 0 for other targets
	seen   int32         // ticks since it sees its target
	way    witherWay
	look   witherLook
	went   float64 // steps since the last one that was heard
	cries  bool    // it has been hurt, and nobody has heard of it yet
	quiet  int32   // ticks since it has said something, from below 0 on
	age    uint64  // ticks since it was loaded
	starts uint64  // age from which on it goes and looks to a target
	empty  float32 // share of its bar, which changes only while it does something by itself
}

type witherHead struct {
	target entity.ID // 0 for nobody
	next   uint64    // age at its next turn
	idle   int32     // turns without a shot, more when somebody hurts it
}

const (
	witherChargeKey       = "Invul"
	witherCharge    int32 = 220 // ticks before a new wither begins

	witherPower = 7  // of the explosion after that
	witherGrows = 10 // health for every 10 ticks before it

	witherLooks       = 2  // ticks until it looks for somebody else
	witherLeastSight  = 2  // blocks from which it notices everybody
	witherHeals       = 20 // ticks for a point of health
	witherRests       = 80 // ticks after a sound in which it says nothing
	witherBreaksAfter = 20 // ticks after a hit
	witherAngers      = 3  // turns that a side head waits less for its blue skull after a hit

	witherGrudge = 302 // ticks until it gives up who hurt it and hides

	witherPoints  = 50 // experience for a player
	witherStarAge = -6000
)

func (s *Service) runWithers(l *land) {
	for _, e := range l.withers.list {
		if s.here(l, e) {
			if l.witherBar(e).id == ([16]byte{}) { // others see it full before the wither does anything
				s.showWither(l, e)
			}
			s.runWither(l, e, l.withers.mind(e))
		}
	}
	s.showWithers(l)
}

// witherSteps is what a wither does in a tick, in this order.
var witherSteps = [...]func(*Service, *land, *entity.Entity, *witherMind){
	(*Service).witherSeeks, (*Service).witherSteers, (*Service).witherShoots, (*Service).witherBreaks, (*Service).witherMends, (*Service).witherFlies,
}

// chargeSteps are witherSteps before it has begun.
var chargeSteps = [...]func(*Service, *land, *entity.Entity, *witherMind){
	(*Service).witherSeeks, (*Service).witherCharges, (*Service).witherFlies,
}

func (s *Service) runWither(l *land, e *entity.Entity, m *witherMind) {
	x, ok := e.Logic.(*entities.Mob)
	if !ok {
		return
	}
	left := witherChargeLeft(e)
	if _, ok := e.Extra.Int32(witherChargeKey); !ok {
		extra(e).Put(witherChargeKey, left)
	}
	if e.SetInt(s.known.charge, left); !s.active(l, e.Body.Pos) {
		return
	}
	if m.age++; m.age == 1 || x.Shrugs == nil { // hits that do no harm make it angry all the same
		x.Shrugs = func(h *entities.Hit) {
			if l := s.landWith(e); l != nil && s.hitsWither(l, e, h) {
				l.withers.mind(e).anger()
			}
		}
	}
	if x.Dead() {
		return
	}
	if most := s.mostHealth(e); x.Health > most { // somebody has just lowered that
		s.env.Entities().SetHealth(e, most)
	}
	if m.cries {
		m.cries = false
		s.witherSays(l, e, "hurt")
		defer func() { s.env.Audience.Watchers(e, &out.EntityVelocity{ID: int32(e.ID), Vel: e.Body.Vel}) }() // the only time that clients hear of it
	}
	if m.quiet++; s.rand.Int32N(1000) < m.quiet {
		m.quiet = -witherRests
		s.witherSays(l, e, "ambient")
	}
	ents := s.env.Entities()
	if damage, ok := ents.Void(l.Level, e.Body.Pos.Y); ok {
		ents.Hurt(e, ents.Damage("minecraft:out_of_world"), damage)
	}
	if ents.Stifled(l.space, e) {
		ents.Hurt(e, ents.Damage("minecraft:in_wall"), 1)
	}
	if !s.Stays(e) { // only then do blocks have to know where it is
		s.env.Blocks().Inside(l.Level, e)
	}
	if !s.lives(l, e) || x.Still {
		return
	}
	steps := witherSteps[:]
	if left > 0 {
		steps = chargeSteps[:]
	}
	for _, step := range steps {
		if step(s, l, e, m); !s.lives(l, e) {
			return
		}
	}
	entities.Hunts(e, m.heads[0].target)
	if left > 0 {
		return
	}
	for i, h := range m.heads {
		e.SetInt(s.known.followed[i], int32(h.target))
	}
	m.empty = 1 - entities.LivingOf(e).Health/s.mostHealth(e)
}

// witherChargeLeft returns the ticks that a new wither still charges.
func witherChargeLeft(e *entity.Entity) int32 {
	left, _ := e.Extra.Int32(witherChargeKey)
	return max(left, 0)
}

func (s *Service) witherCharges(l *land, e *entity.Entity, m *witherMind) {
	left := witherChargeLeft(e) - 1
	m.heads[0].next = m.age + middleHeadRests
	extra(e).Put(witherChargeKey, left)
	e.SetInt(s.known.charge, left)
	m.empty = float32(left) / float32(witherCharge)
	if m.age%10 == 0 {
		s.env.Entities().Heal(e, witherGrows, "WITHER_SPAWN")
	}
	if left > 0 || !s.lives(l, e) {
		return
	}
	m.starts = m.age + 1 + s.rand.Uint64N(2) // it only thinks of that in every other tick
	m.heads[0].next = m.starts + middleHeadRests
	s.blast(l, blocks.Explosion{At: s.eyes(e), Power: witherPower, Spares: !s.rule(l, "minecraft:mob_griefing"), Source: e})
	if s.here(l, e) && !s.silent(e) {
		s.everywhere(l, e.Body.Pos, s.known.witherSpawns)
	}
}

func (s *Service) witherSays(l *land, e *entity.Entity, sound string) {
	if !s.silent(e) {
		s.play(l, e.Body.Pos, key.MC("entity.wither."+sound), 1, s.voice())
	}
}

// --- targets ------------------------------------------------------------------------------------------------------------

// isWitherPrey reports whether a wither attacks somebody.
func (s *Service) isWitherPrey(l *land, o *entity.Entity) bool {
	if !s.here(l, o) || o.Type == s.known.ghast || s.known.witherFriends.has(o.Type) {
		return false
	}
	switch x := o.Logic.(type) {
	case *entities.Player:
		return !x.Dead() && !x.Invulnerable && !x.Abilities.Invulnerable && x.Mode != entities.Spectator
	case *entities.Mob:
		return !x.Dead() && !x.Invulnerable
	}
	return false
}

// aimWither gives a head a target unless somebody objects. o is nil for none.
func (s *Service) aimWither(l *land, e *entity.Entity, m *witherMind, head int, o *entity.Entity, why entities.Aim) {
	h, lost, may := &m.heads[head], why == entities.Forgotten, true
	was := h.target
	if lost {
		var left *entity.Entity
		left, why = s.env.Entities().Loses(e, was, func(o *entity.Entity) bool { return s.isWitherPrey(l, o) })
		may = left != nil
	}
	if fine := s.ears.Targeting(e, &o, why); !s.here(l, e) {
		return
	} else if !fine && may {
		if lost {
			m.kept = was
		}
		return
	}
	if h.target = 0; s.isWitherPrey(l, o) {
		h.target = o.ID
	}
	if head == 0 && h.target != was {
		m.grudge = 0
	}
}

func witherAimAt(o *entity.Entity) entities.Aim {
	if _, ok := o.Logic.(*entities.Player); ok {
		return entities.AtPlayer
	}
	return entities.AtPrey
}

// witherSeeks chooses whom the wither flies to.
func (s *Service) witherSeeks(l *land, e *entity.Entity, m *witherMind) {
	h, reach := &m.heads[0], entities.LivingOf(e).Value(s.known.followRange)
	fair := func(o *entity.Entity) bool { return s.isWitherPrey(l, o) && apart(o.Body.Pos, e.Body.Pos) <= reach }
	o, lost := l.ents.ByID(h.target), false
	switch {
	case h.target == 0:
		h.next = m.age + middleHeadRests
	case !fair(o):
		lost = m.kept != h.target || !s.isWitherPrey(l, o)
	case m.grudge > 0:
		if m.grudge--; s.witherSees(l, e, o) {
			m.grudge = witherGrudge
		}
		lost = m.grudge == 0
	}
	if lost {
		s.aimWither(l, e, m, 0, nil, entities.Forgotten)
	}
	if !lost && m.age%witherLooks == 0 || !s.here(l, e) {
		return
	}
	foe := l.ents.ByID(m.foe)
	if m.foe = 0; fair(foe) && (foe.ID == h.target || !s.env.Entities().Allied(e, foe)) {
		if foe.ID != h.target {
			s.aimWither(l, e, m, 0, foe, entities.AtAttacker)
		}
		if h.target == foe.ID && m.grudge == 0 {
			m.grudge = witherGrudge
		}
	}
	if h.target != 0 || !s.here(l, e) {
		return
	}
	near := s.near(l, e.Body.Pos, reach, func(o *entity.Entity) bool { return s.witherNotices(l, e, o, reach) })
	if i := slices.IndexFunc(near, func(o *entity.Entity) bool { return s.witherSees(l, e, o) }); i >= 0 {
		s.aimWither(l, e, m, 0, near[i], witherAimAt(near[i]))
	}
}

// witherNotices reports whether somebody is prey, no mate, and close enough for a head that looks for a new target.
func (s *Service) witherNotices(l *land, e, o *entity.Entity, reach float64) bool {
	return s.isWitherPrey(l, o) && !s.env.Entities().Allied(e, o) && apart(o.Body.Pos, e.Body.Pos) <= max(reach*s.env.Entities().Shows(o, false), witherLeastSight)
}

// --- hits ---------------------------------------------------------------------------------------------------------------

// hitsWither says whether a hit counts, before anybody else is asked. It may change the hit.
func (s *Service) hitsWither(l *land, e *entity.Entity, h *entities.Hit) bool {
	k, by := &s.known, h.By
	if by == nil && h.Direct != nil {
		by = skullOwner(l, h.Direct) // nobody is to blame for the explosion of a skull
	}
	if by != nil && k.witherFriends.has(by.Type) {
		return false
	}
	if k.unstoppable.has(h.Type) {
		return true
	}
	if witherChargeLeft(e) > 0 || k.sparesWither.has(h.Type) {
		return false
	}
	return h.Direct == nil || !s.witherArmored(e) || !k.arrows.has(h.Direct.Type) && h.Direct.Type != k.iceBall
}

func (m *witherMind) anger() {
	if m.breaks == 0 { // otherwise steady hits would keep it from breaking anything
		m.breaks = witherBreaksAfter
	}
	m.heads[1].idle += witherAngers
	m.heads[2].idle += witherAngers
}

// witherHit is called when nobody objected to a hit.
func (s *Service) witherHit(l *land, e *entity.Entity, h *entities.Hit) {
	m := l.withers.mind(e)
	m.anger()
	if h.By != nil {
		m.foe = h.By.ID
	}
	x := entities.LivingOf(e)
	m.cries = m.cries || x.Pause() <= x.MostPause()/2 // a harder hit soon after another one is not heard
}

// witherBreaks breaks the blocks around a wither some time after a hit.
func (s *Service) witherBreaks(l *land, e *entity.Entity, m *witherMind) {
	if m.breaks == 0 {
		return
	}
	if m.breaks--; m.breaks > 0 || !s.rule(l, "minecraft:mob_griefing") {
		return
	}
	broke, foot := false, under(e)
	for i := range int32(3 * 4 * 3) {
		at := block.Add(foot, i%3-1, i/9, i/3%3-1)
		st, ok := l.Blocks.Get(at)
		if !ok || s.table.Any(st, registry.Air|registry.Liquid) || s.known.witherProof.has(s.table.Block(st)) {
			continue
		}
		if s.ears.Changing(e, at, block.Air) && s.here(l, e) && l.stateAt(at) == st {
			broke = s.env.Blocks().BreakAt(l.Level, at, true, e) || broke
		}
		if !s.here(l, e) {
			return
		}
	}
	if broke && (s.known.loud || !s.silent(e)) {
		s.happen(l, e.Body.Pos, s.known.witherBreaks, 0)
	}
}

// witherMends gives a wither health.
func (s *Service) witherMends(l *land, e *entity.Entity, m *witherMind) {
	if m.age%witherHeals == 0 {
		s.env.Entities().Heal(e, 1, entities.Peaceful)
	}
}

// --- the end ------------------------------------------------------------------------------------------------------------

// witherDies adds what a wither leaves, before anybody else is asked.
func (s *Service) witherDies(l *land, e *entity.Entity, d *entities.Death) {
	if !s.rule(l, "minecraft:mob_drops") {
		return
	}
	d.Drops = append(d.Drops, item.Stack{Item: s.known.star, Count: 1})
	if entities.LivingOf(e).ByPlayer(e) {
		d.Experience = witherPoints
	}
}

// --- bars ---------------------------------------------------------------------------------------------------------------

func (s *Service) showWithers(l *land) {
	for id, b := range l.witherBars {
		if l.ents.ByID(id) == nil {
			b.hide(s)
			delete(l.witherBars, id)
		}
	}
	for _, e := range l.withers.list {
		if s.here(l, e) {
			s.showWither(l, e)
		}
	}
}

func (s *Service) showWither(l *land, e *entity.Entity) {
	clear(s.seen)
	s.env.Watchers(e, func(id entity.ID) { s.seen[id] = true })
	l.witherBar(e).showTo(s, s.env.Entities().NameOf(e), 1-l.withers.mind(e).empty, func(p *entities.Player, _ bool) bool { return s.seen[p.ID] })
}

// watchers calls f with the players who are near enough to see an entity.
func (s *Service) watchers(e *entity.Entity, f func(entity.ID)) {
	ents, reach := s.env.Entities(), float64(s.data.Entities[e.Type].TrackRange*16)
	for _, p := range ents.Players() {
		if ents.Level(p.Entity) == ents.Level(e) && math.Hypot(p.Body.Pos.X-e.Body.Pos.X, p.Body.Pos.Z-e.Body.Pos.Z) <= reach {
			f(p.ID)
		}
	}
}

func (l *land) witherBar(e *entity.Entity) *bar {
	b := l.witherBars[e.ID]
	if b == nil {
		b = &bar{color: 5, flags: 1} // purple, and it darkens the sky
		l.witherBars[e.ID] = b
	}
	return b
}

// closeWithers takes the bars away.
func (s *Service) closeWithers(l *land) {
	for _, b := range l.witherBars {
		b.hide(s)
	}
}
