package encounters

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// witherMind is what a wither knows until the server stops.
type witherMind struct {
	heads  [3]witherHead // the middle, the left and the right one
	breaks int32         // ticks until it breaks the blocks around it, 0 when nothing has hurt it
	foe    entity.ID     // who hurt it since it looked for somebody the last time
	grudge int32         // ticks until it gives up a target that has hurt it and that it does not see, 0 for other targets
	goal   geom.Vec3     // of its stroll
	until  uint64        // age at which it gives up its stroll, 0 when it stays where it is
	went   float64       // steps since the last one that was heard
	quiet  int32         // ticks since it has said something, from below 0 on
	age    uint64        // ticks since it was loaded
	empty  float32       // share of its bar, which changes only while it does something by itself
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
	(*Service).witherStifles, (*Service).witherSeeks, (*Service).witherFlies, (*Service).witherShoots, (*Service).witherBreaks, (*Service).witherMends,
}

func (s *Service) runWither(l *land, e *entity.Entity, m *witherMind) {
	x, ok := e.Logic.(*entities.Mob)
	if !ok {
		return
	}
	left := witherChargeLeft(e)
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
	if m.quiet++; s.rand.Int32N(1000) < m.quiet {
		m.quiet = -witherRests
		s.witherSays(l, e, "ambient")
	}
	ents := s.env.Entities()
	if damage, ok := ents.Void(l.Level, e.Body.Pos.Y); ok {
		ents.Hurt(e, ents.Damage("minecraft:out_of_world"), damage)
	}
	if x.Still {
		return
	}
	if left > 0 {
		s.chargeWither(l, e, m, left)
		return
	}
	for _, step := range witherSteps {
		if step(s, l, e, m); !s.lives(l, e) {
			return
		}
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

func (s *Service) chargeWither(l *land, e *entity.Entity, m *witherMind, left int32) {
	left--
	extra(e).Put(witherChargeKey, left)
	e.SetInt(s.known.charge, left)
	m.empty = float32(left) / float32(witherCharge)
	if m.age%10 == 0 {
		s.env.Entities().Heal(e, witherGrows, "WITHER_SPAWN")
	}
	if left > 0 || !s.lives(l, e) {
		return
	}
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

// witherStifles hurts a wither inside of a block, which makes it break its way out.
func (s *Service) witherStifles(l *land, e *entity.Entity, _ *witherMind) {
	if s.table.Any(l.stateAt(block.At(s.eyes(e))), registry.Suffocates) {
		ents := s.env.Entities()
		ents.Hurt(e, ents.Damage("minecraft:in_wall"), 1)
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
	if !s.ears.Targeting(e, &o, why) && why != entities.Forgotten || !s.here(l, e) {
		return
	}
	h, was := &m.heads[head], m.heads[head].target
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
		lost = true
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
	if m.foe = 0; fair(foe) {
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

// witherNotices reports whether somebody is prey and close enough for a head that looks for a new target.
func (s *Service) witherNotices(l *land, e, o *entity.Entity, reach float64) bool {
	return s.isWitherPrey(l, o) && apart(o.Body.Pos, e.Body.Pos) <= max(reach*s.env.Entities().Shows(o, false), witherLeastSight)
}

// --- flight -------------------------------------------------------------------------------------------------------------

const (
	witherAbove  = 5 // blocks above its target
	witherClose  = 3 // blocks to the side of it
	witherForce  = 0.3
	witherSlows  = 0.6 // share of its speed that it loses in a tick when it goes somewhere
	witherFloats = 0.6 // share of its speed up or down that it keeps
	witherSlides = 0.6 // the same to the side on the ground
	witherWeight = 0.08
	witherFast   = 0.22 // blocks per tick from which on it looks where it flies
	witherBows   = 30   // degrees, the most that its middle head looks up or down

	witherStays   = 120   // ticks until it goes somewhere without a target, on average
	witherWanders = 160   // ticks that it does so at most
	witherSpots   = 20    // places that it looks at for that
	witherDrift   = 0.012 // witherForce on a stroll
	witherLeaps   = 0.36  // the same from the ground
	witherThere   = 0.45  // blocks to the side of a place from which on it is there

	witherPaces = 0.6  // steps for each block
	witherTread = 0.15 // volume of a step
)

// witherArmored reports whether arrows cannot hurt a wither any more.
func (s *Service) witherArmored(e *entity.Entity) bool {
	return entities.LivingOf(e).Health <= s.mostHealth(e)/2
}

// witherFlies moves a wither above its target. Without one it strolls or sinks.
func (s *Service) witherFlies(l *land, e *entity.Entity, m *witherMind) {
	if e.Vehicle != 0 {
		return
	}
	b := e.Body
	v, o, slides, weight := &b.Vel, l.ents.ByID(m.heads[0].target), 0.91, witherWeight
	if b.OnGround {
		slides *= witherSlides
	}
	v.Y *= witherFloats
	if o != nil {
		to := o.Body.Pos
		m.until = 0
		if b.Pos.Y < to.Y || b.Pos.Y < to.Y+witherAbove && !s.witherArmored(e) {
			v.Y = max(v.Y, 0)
			v.Y += witherForce - witherSlows*v.Y
		}
		x, z := to.X-b.Pos.X, to.Z-b.Pos.Z
		if far := math.Hypot(x, z); far > witherClose {
			v.X += x/far*witherForce - witherSlows*v.X
			v.Z += z/far*witherForce - witherSlows*v.Z
		}
	} else if s.witherStrolls(l, e, m) {
		way, force := minus(m.goal, b.Pos), witherDrift
		if b.OnGround {
			force = witherLeaps
		}
		b.Rot.Yaw, weight = yawOf(way), 0
		sin, cos := math.Sincos(float64(b.Rot.Yaw) * math.Pi / 180)
		*v = plus(*v, geom.Vec3{X: -sin * force, Y: math.Copysign(force, way.Y), Z: cos * force})
	}
	if _, ok := l.space.Move(&b, &entity.Traits{Gravity: weight, Step: 0.6, Living: true}); !ok {
		return
	}
	v.X, v.Y, v.Z = v.X*slides, (v.Y-weight)*0.98, v.Z*slides
	s.turnWither(&b, e, o)
	was := e.Body.Pos
	if !s.move(l, e, b) {
		return
	}
	m.went += math.Hypot(e.Body.Pos.X-was.X, e.Body.Pos.Z-was.Z) * witherPaces // somebody may have kept it where it was
	if e.Body.OnGround && m.went > 1 {
		m.went -= math.Floor(m.went)
		s.witherTreads(l, e)
	}
}

// witherStrolls reports whether a wither is on its way to some place. Now and then it chooses one, most often ahead of it.
func (s *Service) witherStrolls(l *land, e *entity.Entity, m *witherMind) bool {
	b := &e.Body
	if way := minus(m.goal, b.Pos); m.age < m.until && (max(math.Abs(way.X), math.Abs(way.Z)) >= witherThere || math.Abs(way.Y) >= 1) {
		return true
	}
	if m.until = 0; s.rand.IntN(witherStays) != 0 {
		return false
	}
	for range witherSpots {
		yaw := float64(b.Rot.Yaw) - 90 + s.rand.Float64()*180
		if s.rand.IntN(4) == 0 {
			yaw += 180
		}
		sin, cos := math.Sincos(yaw * math.Pi / 180)
		far := 2 + s.rand.Float64()*7
		at := block.At(plus(b.Pos, geom.Vec3{X: -sin * far, Y: float64(s.rand.IntN(11)) - 7, Z: cos * far}))
		goal := geom.Vec3{X: float64(at.X) + 0.5, Y: float64(at.Y), Z: float64(at.Z) + 0.5}
		up := geom.Vec3{Y: s.eyes(e).Y - b.Pos.Y}
		if s.air(l, block.Add(at, 0, -1, 0)) && l.space.Free(b.Size.At(goal), entity.Stance{}) && l.space.Clear(b.Pos, goal) && l.space.Clear(s.eyes(e), plus(goal, up)) {
			m.goal, m.until = goal, m.age+witherWanders
			return true
		}
	}
	return false
}

// witherTreads lets the ground below a wither be heard.
func (s *Service) witherTreads(l *land, e *entity.Entity) {
	st := l.stateAt(block.At(minus(e.Body.Pos, geom.Vec3{Y: 0.2})))
	i := int(s.data.States[st].Sound)
	if i >= len(s.data.Sounds) || s.silent(e) {
		return
	}
	if own := s.data.Sounds[i]; own.Step != registry.None {
		s.play(l, e.Body.Pos, s.data.Reg["minecraft:sound_event"].Key(own.Step), own.Volume*witherTread, own.Pitch)
	}
}

// turnWither lets the body look where it flies, and the middle head at a target, which may be nil.
func (s *Service) turnWither(b *entity.Body, e, o *entity.Entity) {
	if o == nil {
		b.HeadYaw, b.Rot.Pitch = b.Rot.Yaw, 0
		return
	}
	way := minus(s.eyes(o), s.eyes(e))
	b.HeadYaw, b.Rot.Pitch = yawOf(way), float32(-math.Atan2(way.Y, math.Hypot(way.X, way.Z))*180/math.Pi)
	b.Rot.Pitch = min(max(b.Rot.Pitch, -witherBows), witherBows)
	if math.Hypot(b.Vel.X, b.Vel.Z) > witherFast {
		b.Rot.Yaw = yawOf(b.Vel)
	}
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
	s.witherSays(l, e, "hurt")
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
		if !ok || s.table.Any(st, registry.Air|registry.Liquid) || s.known.witherProof.has(s.table.Block(st)) || !s.ears.Changing(e, at, block.Air) {
			continue
		}
		if l.stateAt(at) == st {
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
	var who []entity.ID
	s.env.Watchers(e, func(id entity.ID) { who = append(who, id) })
	l.witherBar(e).showTo(s, s.env.Entities().NameOf(e), 1-l.withers.mind(e).empty, func(p *entities.Player, _ bool) bool { return slices.Contains(who, p.ID) })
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
