package encounters

import (
	"math"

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
	way    geom.Vec3     // where it goes without a target
	turns  uint64        // when it chooses another way
}

type witherHead struct {
	target entity.ID // 0 for nobody
	next   uint64    // tick of its next turn
	idle   int32     // turns without a shot, more when somebody hurts it
}

const (
	witherChargeKey       = "Invul"
	witherCharge    int32 = 220 // ticks before a new wither begins

	witherPower = 7  // of the explosion after that
	witherGrows = 10 // health for every 10 ticks before it

	witherLooks       = 10 // ticks until it looks for somebody else
	witherHeals       = 20 // ticks for a point of health
	witherTalks       = 80 // ticks between its sounds, on average
	witherBreaksAfter = 20 // ticks after a hit
	witherAngers      = 3  // turns that a side head waits less for its blue skull after a hit

	witherPoints  = 50 // experience for a player
	witherStarAge = -6000

	witherBarGain, witherBarKeep = 76, 80 // blocks
)

func (s *Service) runWithers(l *land) {
	for _, e := range l.withers.list {
		if s.here(l, e) {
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
	if x.Dead() {
		return
	}
	ents := s.env.Entities()
	if damage, ok := ents.Void(l.Level, e.Body.Pos.Y); ok {
		ents.Hurt(e, ents.Damage("minecraft:out_of_world"), damage)
	}
	if ents.ClearEffects(e, entities.ByUnknown); x.Still {
		return
	}
	if left > 0 {
		s.chargeWither(l, e, left)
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
}

// witherChargeLeft returns the ticks that a new wither still charges.
func witherChargeLeft(e *entity.Entity) int32 {
	left, _ := e.Extra.Int32(witherChargeKey)
	return max(left, 0)
}

func (s *Service) chargeWither(l *land, e *entity.Entity, left int32) {
	left--
	extra(e).Put(witherChargeKey, left)
	e.SetInt(s.known.charge, left)
	if left%10 == 0 {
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
	if m.heads[head].target = 0; s.isWitherPrey(l, o) {
		m.heads[head].target = o.ID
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
	if h.target != 0 && !fair(l.ents.ByID(h.target)) {
		s.aimWither(l, e, m, 0, nil, entities.Forgotten)
		return
	}
	if s.now%witherLooks != 0 {
		return
	}
	foe := l.ents.ByID(m.foe)
	if m.foe = 0; fair(foe) && foe.ID != h.target {
		s.aimWither(l, e, m, 0, foe, entities.AtAttacker)
	}
	if h.target != 0 || !s.here(l, e) {
		return
	}
	if near := s.near(l, e.Body.Pos, reach, func(o *entity.Entity) bool { return s.isWitherPrey(l, o) }); len(near) > 0 {
		s.aimWither(l, e, m, 0, near[0], witherAimAt(near[0]))
	}
}

// --- flight -------------------------------------------------------------------------------------------------------------

const (
	witherAbove  = 5 // blocks above its target
	witherClose  = 3 // blocks to the side of it
	witherForce  = 0.3
	witherDrift  = 0.05 // the same without a target
	witherSlows  = 0.6  // share of its speed that it loses in a tick when it goes somewhere
	witherFloats = 0.6  // share of its speed up or down that it keeps
	witherWeight = 0.08
	witherFast   = 0.22 // blocks per tick from which on it looks where it flies
	witherTurns  = 30   // degrees per tick
)

// witherArmored reports whether arrows cannot hurt a wither any more.
func (s *Service) witherArmored(e *entity.Entity) bool {
	return entities.LivingOf(e).Health <= s.mostHealth(e)/2
}

// witherFlies moves a wither above its target. Without one it sinks and strolls.
func (s *Service) witherFlies(l *land, e *entity.Entity, m *witherMind) {
	if e.Vehicle != 0 {
		return
	}
	b := e.Body
	v, o := &b.Vel, l.ents.ByID(m.heads[0].target)
	v.Y *= witherFloats
	way, force := s.witherStrolls(m), witherDrift
	if o != nil {
		to := o.Body.Pos
		if b.Pos.Y < to.Y || b.Pos.Y < to.Y+witherAbove && !s.witherArmored(e) {
			v.Y = max(v.Y, 0)
			v.Y += witherForce - witherSlows*v.Y
		}
		way, force = geom.Vec3{X: to.X - b.Pos.X, Z: to.Z - b.Pos.Z}, witherForce
		if length(way) <= witherClose {
			way = geom.Vec3{}
		}
	}
	if far := length(way); far > 0 {
		v.X += way.X/far*force - witherSlows*v.X
		v.Z += way.Z/far*force - witherSlows*v.Z
	}
	if _, ok := l.space.Move(&b, &entity.Traits{Gravity: witherWeight, Step: 0.6, Living: true}); !ok {
		return
	}
	v.X, v.Y, v.Z = v.X*0.91, (v.Y-witherWeight)*0.98, v.Z*0.91
	turnWither(&b, o)
	s.move(l, e, b)
}

// witherStrolls returns which way a wither goes that has no target. Half of the time it stays where it is.
func (s *Service) witherStrolls(m *witherMind) geom.Vec3 {
	if s.now >= m.turns {
		m.turns = s.now + 60 + s.rand.Uint64N(60)
		if m.way = (geom.Vec3{}); s.rand.IntN(2) == 0 {
			sin, cos := math.Sincos(s.rand.Float64() * 2 * math.Pi)
			m.way = geom.Vec3{X: sin, Z: cos}
		}
	}
	return m.way
}

// turnWither lets the body look where it flies, and the middle head at a target, which may be nil.
func turnWither(b *entity.Body, o *entity.Entity) {
	yaw, least := b.Rot.Yaw, 0.01
	if o != nil {
		way := minus(o.Body.Pos, b.Pos)
		yaw, least = yawOf(way), witherFast
		b.HeadYaw, b.Rot.Pitch = yaw, float32(-math.Atan2(way.Y, math.Hypot(way.X, way.Z))*180/math.Pi)
	}
	if math.Hypot(b.Vel.X, b.Vel.Z) > least {
		yaw = yawOf(b.Vel)
	}
	if b.Rot.Yaw = turned(b.Rot.Yaw, yaw, witherTurns); o == nil {
		b.HeadYaw, b.Rot.Pitch = b.Rot.Yaw, 0
	}
}

// --- hits ---------------------------------------------------------------------------------------------------------------

// hitsWither says whether a hit counts, before anybody else is asked. It may change the hit.
func (s *Service) hitsWither(l *land, e *entity.Entity, h *entities.Hit) bool {
	k, by := &s.known, h.By
	if k.unstoppable.has(h.Type) {
		return true
	}
	if witherChargeLeft(e) > 0 || k.sparesWither.has(h.Type) {
		return false
	}
	if h.Direct != nil {
		if s.witherArmored(e) && (k.arrows.has(h.Direct.Type) || h.Direct.Type == k.iceBall) {
			return false
		}
		if by == nil {
			by = skullOwner(l, h.Direct) // nobody is to blame for the explosion of a skull
		}
	}
	return by == nil || !k.witherFriends.has(by.Type)
}

// witherHit is called when nobody objected to a hit.
func (s *Service) witherHit(l *land, e *entity.Entity, h *entities.Hit) {
	m := l.withers.mind(e)
	if m.breaks == 0 { // otherwise steady hits would keep it from breaking anything
		m.breaks = witherBreaksAfter
	}
	m.heads[1].idle += witherAngers
	m.heads[2].idle += witherAngers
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
	if broke && !s.silent(e) {
		s.happen(l, e.Body.Pos, s.known.witherBreaks, 0)
	}
}

// witherMends gives a wither a voice and health.
func (s *Service) witherMends(l *land, e *entity.Entity, _ *witherMind) {
	if s.rand.IntN(witherTalks) == 0 {
		s.witherSays(l, e, "ambient")
	}
	if s.now%witherHeals == 0 {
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
	ents := s.env.Entities()
	for _, e := range l.withers.list {
		if !s.here(l, e) {
			continue
		}
		value := entities.LivingOf(e).Health / s.mostHealth(e)
		if left := witherChargeLeft(e); left > 0 {
			value = 1 - float32(left)/float32(witherCharge)
		}
		l.witherBar(e).show(s, l, e.Body.Pos, witherBarGain, witherBarKeep, ents.NameOf(e), value)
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
