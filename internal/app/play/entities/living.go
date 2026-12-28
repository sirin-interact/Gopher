package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Living is what everything with health has in common.
type Living struct {
	Attributes
	Health, Absorption float32
	Invulnerable       bool
	Air                int32
	Fire               int32   // ticks it still burns, below 0 while it cannot catch fire
	Fallen             float64 // distance since it last stood
	DeadFor            int32
	Gear               [gearSlots]item.Stack // as others see it
	Lungs              int32                 // the most air it has, 0 for the usual
	Shock              int32                 // ticks after a hit in which others count less, 0 for the usual, -1 for none
	Aloof              bool                  // it pushes nobody and nobody pushes it

	pause    int32 // ticks in which hits count less
	lastHurt float32
	fluids   entity.Immersion
	attacker entity.ID
	byPlayer bool
	blamedAt int32
	fellFrom float64 // deepest fall that hurt since the last pause
	lastPain int32
	hissed   int32 // when a flame on it went out last
}

type being interface{ living() *Living }

func (l *Living) living() *Living { return l }

// LivingOf returns the living part of an entity, or nil when it has none.
func LivingOf(e *entity.Entity) *Living {
	if e != nil {
		if b, ok := e.Logic.(being); ok {
			return b.living()
		}
	}
	return nil
}

const (
	fullAir     = 300
	breath      = 4 // air that comes back per tick
	drownsAt    = -20
	drownDamage = 2
	painMemory  = 300
	voidDepth   = 64
	voidDamage  = 4
	lavaDamage  = 4
	lavaFire    = 15 * 20
	flameFire   = 8 * 20
	burnEvery   = 20
	deathLasts  = 20
	hissEvery   = 20
	soundReach  = 16
	wallMargin  = 1e-6
	eyeWidth    = float32(0.8)
	highDrop    = 5 // blocks from which on a deadly fall is told as one
)

func (l *Living) Dead() bool { return l.Health <= 0 }

func newLiving(d *registry.Data, kind registry.ID) Living {
	return Living{Attributes: Attributes{data: d, kind: &d.Entities[kind]}, Air: fullAir}
}

// SetHealth does not kill. Whoever takes the last health has to call Kill or Hurt.
func (s *Entities) SetHealth(e *entity.Entity, v float32) {
	l := LivingOf(e)
	most := float32(l.Value(s.known.maxHealth))
	if math.IsNaN(float64(v)) {
		v = most
	}
	l.Health = min(max(v, 0), most)
	e.SetFloat(s.known.health, l.Health)
}

func (s *Entities) SetAbsorption(e *entity.Entity, v float32) {
	l := LivingOf(e)
	if math.IsNaN(float64(v)) {
		v = 0
	}
	l.Absorption = min(max(v, 0), float32(l.Value(s.known.maxAbsorption)))
	if _, ok := e.Logic.(*Player); ok {
		e.SetFloat(s.known.absorption, l.Absorption)
	}
}

// Heal gives health back to a being that is not dead.
func (s *Entities) Heal(e *entity.Entity, amount float32, why Heal) {
	l := LivingOf(e)
	if l == nil || l.Dead() || l.Health >= float32(l.Value(s.known.maxHealth)) {
		return
	}
	if s.env.Listener.Healing(e, &amount, why) && alive(e) && !l.Dead() {
		s.SetHealth(e, l.Health+amount)
	}
}

// Kill ends a being whatever protects it.
func (s *Entities) Kill(e *entity.Entity) {
	if !alive(e) {
		return
	}
	if LivingOf(e) == nil {
		s.exit(e, entity.Killed)
		return
	}
	s.Hurt(e, s.Damage(Killed), 3.4e38)
}

// Ignite sets e on fire for at least the given time.
func (s *Entities) Ignite(e *entity.Entity, ticks int32) {
	l := LivingOf(e)
	if l == nil || l.Fire >= ticks || s.Types.Info(e.Type).FireImmune {
		return
	}
	if s.env.Listener.Burning(e, &ticks) && alive(e) {
		l.Fire = max(l.Fire, ticks)
	}
}

func (l *Living) blame(e, by *entity.Entity) {
	if by == nil || by == e || LivingOf(by) == nil {
		return
	}
	_, player := by.Logic.(*Player)
	if l.byPlayer && !player && e.Age-l.blamedAt <= blameTicks {
		return
	}
	l.attacker, l.byPlayer, l.blamedAt = by.ID, player, e.Age
}

// culprit returns who gets the credit when nobody is directly to blame.
func (s *Entities) culprit(e *entity.Entity, l *Living) *entity.Entity {
	if l.attacker == 0 || e.Age-l.blamedAt > blameTicks {
		return nil
	}
	if by := s.roomOf(e).ents.ByID(l.attacker); alive(by) && by != e {
		return by
	}
	return nil
}

// remember keeps what the message about a death needs to know.
func (l *Living) remember(e *entity.Entity, h *hurt) {
	if e.Age-l.lastPain > painMemory {
		l.fellFrom = 0
	}
	l.lastPain = e.Age
	if h.fall {
		l.fellFrom = max(l.fellFrom, l.Fallen)
	}
}

func (s *Entities) feet(e *entity.Entity, l *Living) entity.Stance {
	return entity.Stance{Fallen: l.Fallen, Sinks: e.Flag(s.known.flags, flagSneaking), Snow: s.lightFooted(l.Gear[Feet])}
}

// lightFooted reports whether boots carry over powder snow.
func (s *Entities) lightFooted(boots item.Stack) bool {
	return boots.Count > 0 && s.data.Items[boots.Item].Key == "minecraft:leather_boots"
}

func (s *Entities) eye(e *entity.Entity) float32 {
	_, eye := s.Types.Size(e.Type, e.Body.Pose, false)
	return eye
}

// in reports whether a being is still in a level, which a listener may have changed.
func (s *Entities) in(r *room, e *entity.Entity) bool { return alive(e) && s.roomOf(e) == r }

// endure is the part of a tick that every being goes through: what the place it is in does to it.
func (s *Entities) endure(r *room, e *entity.Entity, l *Living, ghost bool) {
	if l.pause > 0 {
		l.pause--
	}
	eye := s.eye(e)
	l.fluids = r.space.Immerse(&e.Body, eye)
	if l.fluids.Water > 0 {
		l.Fallen = 0
	}
	if !l.Dead() && e.Body.Pos.Y < float64(r.Dim.MinY-voidDepth) {
		if s.Hurt(e, s.Damage(belowWorld), voidDamage); !s.in(r, e) {
			return
		}
	}
	if ghost || l.Dead() {
		l.Fire = min(l.Fire, 0)
		e.SetFlag(s.known.flags, flagBurning, false)
		return
	}
	if s.stifled(r, e, eye) {
		s.Hurt(e, s.Damage(inWall), 1)
	}
	if s.in(r, e) {
		s.breathe(r, e, l, eye)
	}
	if s.in(r, e) {
		s.burn(e, l)
	}
	if s.in(r, e) {
		s.touch(r, e, l)
	}
}

// stifled reports whether the eyes are inside of a solid block.
func (s *Entities) stifled(r *room, e *entity.Entity, eye float32) bool {
	width := e.Body.Size.Width * eyeWidth
	at := e.Body.Pos
	at.Y += float64(eye) - wallMargin/2
	box := entity.Size{Width: width}.At(at)
	box.Max.Y += wallMargin
	for p := range cellsIn(box).all() {
		state, ok := r.Blocks.Get(p)
		if ok && s.data.States[state].Flags&registry.Suffocates != 0 && r.space.Touches(box, p) {
			return true
		}
	}
	return false
}

func (s *Entities) breathe(r *room, e *entity.Entity, l *Living, eye float32) {
	p, isPlayer := e.Logic.(*Player)
	head := e.Body.Pos
	head.Y += float64(eye)
	state, _ := r.Blocks.Get(blockAt(head))
	switch {
	case !l.fluids.EyesWet || s.data.BlockOf(state).Class == "BubbleColumnBlock":
		l.Air = min(l.Air+breath, l.MostAir())
	case isPlayer && p.Abilities.Invulnerable:
	default:
		if spare := l.Value(s.known.oxygen); spare <= 0 || s.rand.Float64() < 1/(spare+1) {
			l.Air--
		}
		if l.Air <= drownsAt {
			l.Air = 0
			s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.drowning})
			s.Hurt(e, s.Damage(drowning), drownDamage)
		}
	}
	e.SetInt(s.known.air, l.Air)
}

func (s *Entities) burn(e *entity.Entity, l *Living) {
	if l.Fire > 0 {
		if s.Types.Info(e.Type).FireImmune {
			l.Fire = 0
		} else {
			if l.Fire%burnEvery == 0 && l.fluids.Lava <= 0 {
				s.Hurt(e, s.Damage(onFire), 1)
			}
			l.Fire--
		}
	}
	e.SetFlag(s.known.flags, flagBurning, l.Fire > 0)
}

// die is called once, right after the health ran out.
func (s *Entities) die(e *entity.Entity, l *Living, src Source) {
	d, level, at, mouth := Death{Source: src}, s.Level(e), e.Body.Pos, s.mouth(e)
	p, isPlayer := e.Logic.(*Player)
	if isPlayer {
		s.lastWill(p, &d)
	}
	if !s.env.Listener.Dying(e, &d) {
		if alive(e) && l.Dead() {
			s.SetHealth(e, float32(l.Value(s.known.maxHealth)))
		}
		return
	}
	if !alive(e) {
		return
	}
	if isPlayer {
		s.bury(p, &d, Spot{level.Dim.Key, blockAt(at)})
	}
	// The listener may have brought it back to life, but what it leaves behind it has lost.
	if l.Dead() {
		s.cryOut(e)
		l.Fire = min(l.Fire, 0)
		e.SetFlag(s.known.flags, flagBurning, false)
		s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.death})
		s.setPose(e, s.known.dying)
	}
	for _, st := range d.Drops {
		s.DropItem(level, mouth, s.scattered(), st, throwDelay)
	}
	s.Award(level, at, d.Experience)
}

// rot removes a dead body after a while.
func (s *Entities) rot(e *entity.Entity, l *Living) {
	if l.DeadFor++; l.DeadFor == deathLasts {
		s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.poof})
		s.exit(e, entity.Killed)
	}
}

// show sends a message to everybody who sees e and to e itself.
func (s *Entities) show(e *entity.Entity, m out.Message) {
	s.env.Audience.Watchers(e, m)
	if p, ok := e.Logic.(*Player); ok {
		p.send(m)
	}
}

func (s *Entities) voice() float32 { return (s.rand.Float32()-s.rand.Float32())*0.2 + 1 }

func (s *Entities) cry(e *entity.Entity, damage registry.ID) {
	if _, ok := e.Logic.(*Player); ok {
		name := key.Key("minecraft:entity.player.hurt")
		if more := s.hurtOf(damage).sound; more != "" {
			name = more
		}
		s.play(e, name, 1, s.voice(), false)
	}
}

func (s *Entities) cryOut(e *entity.Entity) {
	if _, ok := e.Logic.(*Player); ok {
		s.play(e, "minecraft:entity.player.death", 1, s.voice(), false)
	}
}

// Sound sources, which players can turn down one by one.
const (
	sourcePlayers uint8 = 7
	sourceAmbient uint8 = 8
)

// play lets everybody around hear a sound of e. The client of a player makes some sounds itself, so that it only gets
// the others, which are for all.
func (s *Entities) play(e *entity.Entity, name key.Key, volume, pitch float32, all bool) {
	if quiet, _ := e.Meta[s.known.silent].(bool); quiet {
		return
	}
	source, except := sourceAmbient, e
	if _, ok := e.Logic.(*Player); ok {
		source = sourcePlayers
	}
	if all {
		except = nil
	}
	s.env.Audience.Near(s.Level(e), e.Body.Pos, soundReach*float64(max(volume, 1)), except, &out.Sound{
		ID: s.data.ID(sounds, name), Name: name, Range: -1, Source: source, At: e.Body.Pos, Entity: -1,
		Volume: volume, Pitch: pitch, Seed: s.rand.Int64(),
	})
}
