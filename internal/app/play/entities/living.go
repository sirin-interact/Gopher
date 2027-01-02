package entities

import (
	"math"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Living is what everything with health has in common.
type Living struct {
	Attributes
	Health, Absorption float32
	Invulnerable       bool
	Jumping            bool    // a request to jump, independent of the keys the client reports
	HurtFrom           float32 // degrees from where a player looks to the side from which the last hit came
	jumpWait           uint8
	Air                int32
	Fire               int32   // ticks it still burns, below 0 while it cannot catch fire
	Fallen             float64 // distance since it last stood
	keepsFall          bool    // see KeepFall
	felt               float64 // what somebody has made of the fall that has just ended, below 0 for nothing
	DeadFor            int32
	ArrowCooldown      int32                 // ticks until an arrow falls off while one is stuck
	StingerCooldown    int32                 // likewise for a bee stinger
	Gear               [gearSlots]item.Stack // as others see it
	Lungs              int32                 // the most air it has, 0 for the usual
	Shock              int32                 // ticks after a hit in which others count less, 0 for the usual, -1 for none
	Aloof              bool                  // it pushes nobody and nobody pushes it
	excepted           map[entity.UUID]bool  // for whom the opposite is true
	Shrugs             func(*Hit)            // hears of hits that come too soon after another one to hurt, may be nil
	charms             *charms               // nil when no enchantment does anything by itself
	dressed            bool                  // what it puts on from now on can be heard
	tread              tread
	scaled             float32 // what its scale was when it got its box, 0 for a usual one
	fitted             uint32  // state of the attributes for which somebody has looked at that

	ailments []ailment       // by id
	listed   *entity.Entity  // its place in the list of those with effects
	strange  []*nbt.Compound // effects that this version does not have

	pause    int32 // ticks in which hits count less
	immune   int32 // age until which nothing hurts it
	lastHurt float32
	fluids   entity.Immersion
	attacker entity.ID
	struck   entity.ID // whom it has hurt last
	struckAt int32     // its age then
	byPlayer bool
	blamedAt int32
	hurtBy   entity.UUID // who hurt it last, also by accident
	hurtAt   int32
	acted    int32       // age from which on it has done nothing, as far as plugins can tell, for what is no mob
	hearsay  bool        // hurtBy is from a file, and the other one may come later
	slayer   entity.UUID // the last player who hurt it, or whose wolf did
	slainAt  int32
	clung    cling    // what it might fall from
	cushion  *cushion // after a push by a wind charge, or a hit with a mace
	dropped  drop     // the fall of a mob whose damage is on its way
	fight    *fight
	leaving  bool      // while the listener hears of its death
	life     int32     // grows whenever a player comes back to life
	hisses   uint64    // tick from which on flames on it are heard again when they go out
	scared   int32     // age until which it runs from what hurt it
	handles  *handling // what a plugin lets it use
	afoot    uint64    // from which on vessels take it along again after it has got off one, by the clock that stands still with the world
}

type being interface{ living() *Living }

func (l *Living) living() *Living { return l }

// SetJumping changes the current state at once. Mobs also take a request
// for the next turn of their own movement controls.
func SetJumping(e *entity.Entity, on bool) {
	if l := LivingOf(e); l != nil {
		l.Jumping = on
		if m, ok := e.Logic.(*Mob); ok && on && !m.Still {
			m.jumpNext = true
		}
	}
}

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
)

func (l *Living) Dead() bool { return l.Health <= 0 }

// Final says whether nobody can bring it back to life any more. While the listener hears of the death, it still can.
func (l *Living) Final() bool { return l.Dead() && !l.leaving }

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
	if l.Health != 1 || told(e, s.known.health) { // clients begin with 1
		e.SetFloat(s.known.health, l.Health)
	}
}

// told reports whether clients know something else than what they begin with.
func told(e *entity.Entity, slot entity.Slot) bool {
	return int(slot) < len(e.Meta) && e.Meta[slot] != nil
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
	if l == nil || !alive(e) || l.Dead() || l.Health >= float32(l.Value(s.known.maxHealth)) {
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
		if _, orb := e.Logic.(*Orb); orb {
			s.exit(e, entity.Killed)
		} else {
			s.breaks(e, nil)
		}
		return
	}
	s.Hurt(e, s.Damage(Killed), 3.4e38)
}

// breaks ends something without a life, which is heard.
func (s *Entities) breaks(e, by *entity.Entity) {
	if s.exit(e, entity.Killed); !alive(e) {
		s.broken(e, by)
	}
}

// broken makes the noise of something that is no more, which 26.3 alone puts down to who has broken it.
func (s *Entities) broken(e, by *entity.Entity) {
	if by == nil || s.data.Version.Data != version263 {
		by = e
	}
	s.noiseBy(e, noise.Die, by)
}

// Spark is what sets somebody on fire: a being, a block, or nothing that anybody could name.
type Spark struct {
	By    *entity.Entity
	Block *geom.BlockPos
}

// Ignite sets e on fire for at least the given time.
func (s *Entities) Ignite(e *entity.Entity, ticks int32) { s.IgniteBy(e, ticks, Spark{}) }

func (s *Entities) IgniteBy(e *entity.Entity, ticks int32, by Spark) {
	if LivingOf(e) != nil && !s.Types.Info(e.Type).FireImmune {
		s.inflame(e, ticks, by)
	}
}

// Scald is what lava in a block does to whoever gets into it.
func (s *Entities) Scald(e *entity.Entity, block geom.BlockPos) {
	s.IgniteBy(e, lavaFire, Spark{Block: &block})
	s.Hurt(e, s.Damage(inLava).touching(block), lavaDamage)
}

// inflame is Ignite for a burning arrow, which also lights vehicles and, for a moment, those that fire does not hurt.
func (s *Entities) inflame(e *entity.Entity, ticks int32, by Spark) {
	if l := LivingOf(e); l != nil {
		ticks = s.burnsFor(l, ticks)
	}
	if Fire(e) < ticks && s.env.Listener.Burning(e, &ticks, by) && alive(e) {
		SetFire(e, max(Fire(e), ticks))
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
	if by := s.roomOf(e).ents.ByID(l.attacker); alive(by) && by != e && !LivingOf(by).Dead() {
		return by
	}
	return nil
}

func (s *Entities) feet(e *entity.Entity, l *Living) entity.Stance {
	return entity.Stance{By: e, Fallen: l.Fallen, Sinks: e.Flag(s.known.flags, flagSneaking), Snow: s.Treads(e) || s.lightFooted(l.Gear[Feet]), Lava: skims(e)}
}

// lightFooted reports whether boots carry over powder snow.
func (s *Entities) lightFooted(boots item.Stack) bool {
	return boots.Count > 0 && s.data.Items[boots.Item].Key == "minecraft:leather_boots"
}

func (s *Entities) eye(e *entity.Entity) float32 {
	if m := bodyOf(e); m != nil {
		return m.eyes
	}
	if x, ok := e.Logic.(*Stand); ok {
		return x.eyes
	}
	_, eye := s.built(e, e.Body.Pose, false)
	return eye
}

// Eyes returns how high the eyes of a living being are above its feet.
func (s *Entities) Eyes(e *entity.Entity) float32 { return s.eye(e) }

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
	if !l.Dead() && r.set.VoidDamage > 0 && r.void(e.Body.Pos.Y) {
		if s.Hurt(e, s.Damage(belowWorld), r.set.VoidDamage); !s.in(r, e) {
			return
		}
	}
	if ghost || l.Dead() {
		l.Fire = min(l.Fire, 0)
		s.flame(e, false)
		return
	}
	if p, ok := e.Logic.(*Player); !(ok && p.sleeps) && s.stifled(r.space, &e.Body, eye) {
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
func (s *Entities) stifled(sp *entity.Space, b *entity.Body, eye float32) bool {
	width := b.Size.Width * eyeWidth
	at := b.Pos
	at.Y += float64(eye) - wallMargin/2
	box := entity.Size{Width: width}.At(at)
	box.Max.Y += wallMargin
	for p := range cellsIn(box).all() {
		state, ok := sp.Blocks.Get(p)
		if ok && s.chokes[state] && sp.Touches(box, p) {
			return true
		}
	}
	return false
}

// Stifled reports whether the eyes of a being are inside of a block that takes its breath away.
func (s *Entities) Stifled(sp *entity.Space, e *entity.Entity) bool {
	return s.stifled(sp, &e.Body, s.eye(e))
}

func (s *Entities) breathe(r *room, e *entity.Entity, l *Living, eye float32) {
	p, isPlayer := e.Logic.(*Player)
	bubbles := func() bool {
		head := e.Body.Pos
		head.Y += float64(eye)
		state, _ := r.Blocks.Get(blockAt(head))
		return s.data.BlockOf(state).Class == "BubbleColumnBlock"
	}
	switch {
	case !l.fluids.EyesWet || bubbles() || l.breathesWater(&s.known):
		s.setAir(e, l, min(l.Air+breath, l.MostAir()))
	case isPlayer && p.Abilities.Invulnerable, l.holdsBreath(&s.known):
	default:
		if spare := l.Value(s.known.oxygen); spare <= 0 || s.rand.Float64() < 1/(spare+1) {
			s.setAir(e, l, l.Air-1)
		}
		if l.Air <= drownsAt {
			s.setAir(e, l, 0)
			s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.drowning})
			s.Hurt(e, s.Damage(drowning), drownDamage)
		}
	}
	s.tellAir(e, l)
}

// tellAir lets clients know how much air is left, once that is not what they begin with.
func (s *Entities) tellAir(e *entity.Entity, l *Living) {
	if l.Air != fullAir || told(e, s.known.air) {
		e.SetInt(s.known.air, l.Air)
	}
}

// breathesWater reports whether an effect gives a being air under water, and holdsBreath whether one keeps what it has.
func (l *Living) breathesWater(k *known) bool {
	return len(l.ailments) > 0 && (l.Effect(k.gills) > 0 || l.Effect(k.conduit) > 0)
}

func (l *Living) holdsBreath(k *known) bool { return len(l.ailments) > 0 && l.Effect(k.nautilus) > 0 }

// flame shows whether an entity burns. Those that are alight look as if they always did.
func (s *Entities) flame(e *entity.Entity, burns bool) {
	e.SetFlag(s.known.flags, flagBurning, burns || e.Alight)
}

// SetAlight lets an entity look as if it was on fire. Nothing hurts it.
func (s *Entities) SetAlight(e *entity.Entity, on bool) {
	e.Alight = on
	s.flame(e, on)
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
	s.flame(e, l.Fire > 0)
}

// die is called once, right after the health ran out.
func (s *Entities) die(e *entity.Entity, l *Living, src Source) {
	if l.leaving {
		return // it is already dying
	}
	p, isPlayer := e.Logic.(*Player)
	if !isPlayer {
		s.perish(e, l, nil, src)
		return
	}
	p.dying = true
	s.perish(e, l, p, src)
	p.dying = false
	list := p.afterwards
	p.afterwards = nil
	for _, f := range list {
		f()
	}
}

// perish is the death of somebody. p is nil for what is no player.
func (s *Entities) perish(e *entity.Entity, l *Living, p *Player, src Source) {
	if p != nil && s.env.Parting != nil {
		s.env.Parting(p)
	}
	if !alive(e) || s.leaves(e) {
		return // whoever was asked about a totem or a statistic took it away
	}
	d, level, at, mouth := Death{Source: src}, s.Level(e), e.Body.Pos, s.mouth(e)
	if p != nil {
		s.lastWill(p, &d)
	}
	m, isMob := e.Logic.(*Mob)
	if isMob {
		s.leave(e, m, src, &d)
	}
	d.Cry, d.Health = s.lastCry(e), l.Value(s.known.maxHealth)
	d.Cry.Plays = d.Cry.Plays && !(isMob && src.late)
	worn := l.Gear
	l.leaving = true
	dies := s.env.Listener.Dying(e, &d)
	if now := bodyOf(e); now != nil {
		m, l = now, &now.Living // a plugin may have rewritten it
	}
	l.leaving = false
	if !dies {
		if alive(e) && l.Dead() {
			s.SetHealth(e, float32(min(d.Health, l.Value(s.known.maxHealth))))
		}
		return
	}
	if !alive(e) {
		if p == nil && e.Removed == entity.Discarded { // plugins do that who want no corpses, but the loot
			s.unpacks(e)
			s.bequeath(e, &d, level, at, mouth)
		}
		return
	}
	if p != nil {
		s.bury(p, &d, Spot{level.Dim.Key, blockAt(at)})
	} else if s.env.Mourn != nil {
		name, _ := e.Meta[s.known.customName].(*text.Text)
		s.env.Mourn(e, name != nil, func() text.Text { return s.deathMessage(e, l, src) })
	}
	// The listener may have brought it back to life, but what it leaves behind it has lost.
	if l.Dead() {
		s.folkParts(e, true)
		if l.Fire = min(l.Fire, 0); !isMob { // the body of a mob is seen burning on
			s.flame(e, false)
		}
		if isMob {
			leavesBed(s, e, m, nil)
		}
		if d.Unseen {
			s.cryOut(e, d.Cry)
		} else {
			s.Fall(e, d.Cry)
		}
	}
	if isMob && alive(e) {
		if x, ok := m.Nature.(interface {
			mourn(*Entities, *entity.Entity)
		}); ok {
			x.mourn(s, e)
		}
	}
	if p != nil && l.Dead() {
		s.farewell(e, l)
	}
	s.unpacks(e)
	if l = LivingOf(e); d.shed != [gearSlots]bool{} && alive(e) { // before anybody hears of the drops
		s.dress(e, l, func(slot uint8) item.Stack {
			if st := l.Gear[slot]; !d.shed[slot] || !item.Equal(st, worn[slot]) { // a plugin may have given it something else
				return st
			}
			return item.Stack{}
		})
	}
	if s.in(s.rooms[level.Index], e) {
		s.noise(e, noise.Die)
	}
	s.bequeath(e, &d, level, at, mouth)
}

// bequeath leaves the loot and the experience of somebody who has died.
func (s *Entities) bequeath(e *entity.Entity, d *Death, level *tick.Level, at, mouth geom.Vec3) {
	_, isPlayer := e.Logic.(*Player)
	for _, st := range d.Drops {
		if isPlayer {
			s.DropItem(level, mouth, s.scattered(), st, throwDelay)
		} else {
			s.DropItem(level, at, s.hopping(), st, pickedAfter)
		}
	}
	if worth := max(d.Experience, d.worth); s.feeling != nil && s.feeling.Dies(level, at, worth) {
		d.Experience = 0
		if by := level.Ents.ByID(LivingOf(e).Attacker()); by != nil && worth > 0 {
			s.env.Feats.Tell(by, feat.Feat{Kind: "minecraft:kill_mob_near_sculk_catalyst", Entity: e})
		}
	}
	s.Award(level, at, d.Experience)
}

// rot removes a dead body after a while.
func (s *Entities) rot(e *entity.Entity, l *Living) {
	if l.DeadFor++; l.DeadFor >= deathLasts {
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
	silent := s.rules(damageTypes, "minecraft:no_hurt_sound", damage)
	if !silent {
		s.call(e, "hurt")
	}
	if m, ok := e.Logic.(*Mob); ok && m.kind != nil {
		if m.mind.quiet = -m.kind.calls; m.kind.cries != nil {
			m.kind.cries(s, e, m)
		}
	}
	if _, ok := e.Logic.(*Player); ok && !silent {
		name := key.Key("minecraft:entity.player.hurt")
		if more := s.hurtOf(damage).sound; more != "" {
			name = more
		}
		s.play(e, name, 1, s.voice(), false)
	}
}

// lastCry is the sound that a being makes when it dies.
func (s *Entities) lastCry(e *entity.Entity) Cry {
	c := Cry{Source: s.sourceOf(e), Volume: 1, Pitch: 1}
	if quiet, _ := e.Meta[s.known.silent].(bool); !quiet {
		if _, ok := e.Logic.(*Player); ok {
			c.Name, c.Pitch = "minecraft:entity.player.death", s.voice()
		} else {
			c.Name, c.Volume, c.Pitch = s.voiceOf(e, "death")
			if usual := "minecraft:entity." + s.Types.Info(e.Type).Key[len("minecraft:"):] + ".death"; c.Name == "" && s.data.ID(sounds, usual) != registry.None {
				c.Name, c.Volume, c.Pitch = usual, 1, s.voice()
			}
		}
		c.Plays = c.Name != ""
	}
	return c
}

// Fall lets everybody see and hear how a being dies.
func (s *Entities) Fall(e *entity.Entity, c Cry) {
	s.cryOut(e, c)
	s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.death})
	if !isPlayer(e) { // whose clients let it fall over by themselves
		s.setPose(e, s.known.dying)
	}
}

func (s *Entities) cryOut(e *entity.Entity, c Cry) {
	if !c.Plays || c.Name == "" {
		return
	}
	except := e
	if !isPlayer(e) {
		except = nil
	}
	s.soundExcept(s.Level(e), e.Body.Pos, c.Name, c.Source, c.Volume, c.Pitch, except)
}

// Sound sources, which players can turn down one by one.
const (
	sourceHostile uint8 = 5
	sourceNeutral uint8 = 6
	sourcePlayers uint8 = 7
	sourceAmbient uint8 = 8
)

// play lets everybody around hear a sound of e. The client of a player makes some sounds itself, so that it only gets
// the others, which are for all.
func (s *Entities) play(e *entity.Entity, name key.Key, volume, pitch float32, all bool) {
	except := e
	if all {
		except = nil
	}
	s.playExcept(e, name, volume, pitch, except)
}

func (s *Entities) playExcept(e *entity.Entity, name key.Key, volume, pitch float32, except *entity.Entity) {
	if quiet, _ := e.Meta[s.known.silent].(bool); !quiet {
		s.soundExcept(s.Level(e), e.Body.Pos, name, s.sourceOf(e), volume, pitch, except)
	}
}

// Pocket lets everybody around hear that somebody was given an item without picking it up.
func (s *Entities) Pocket(e *entity.Entity) {
	s.play(e, "minecraft:entity.item.pickup", 0.2, (s.rand.Float32()-s.rand.Float32())*1.4+2, true)
}

func (s *Entities) sourceOf(e *entity.Entity) uint8 {
	switch l := e.Logic.(type) {
	case *Player:
		return sourcePlayers
	case *Mob:
		bunny, _ := l.Nature.(*Rabbit)
		if s.Types.Info(e.Type).Is("Monster") || l.kind != nil && l.kind.prowls || bunny != nil && bunny.killer {
			return sourceHostile
		}
	case *Projectile:
		if l.flight.warlike {
			return sourceHostile
		}
	case thing:
		return sourceAmbient
	}
	return sourceNeutral
}

// sound lets everybody around a place hear something.
func (s *Entities) sound(l *tick.Level, at geom.Vec3, name key.Key, source uint8, volume, pitch float32) {
	s.soundExcept(l, at, name, source, volume, pitch, nil)
}

func (s *Entities) soundExcept(l *tick.Level, at geom.Vec3, name key.Key, source uint8, volume, pitch float32, except *entity.Entity) {
	s.tone(l, at, loot.Tone{Name: name}, source, volume, pitch, except)
}

// tone is soundExcept for a sound that may have a range of its own.
func (s *Entities) tone(l *tick.Level, at geom.Vec3, x loot.Tone, source uint8, volume, pitch float32, except *entity.Entity) {
	m, reach := s.toneOf(x, source, volume, pitch)
	m.At, m.Entity = at, -1
	s.env.Audience.Near(l, at, reach, except, m)
}

// toneOf returns a sound without its place, and how far it is heard.
func (s *Entities) toneOf(x loot.Tone, source uint8, volume, pitch float32) (m *out.Sound, reach float64) {
	m = &out.Sound{ID: s.data.ID(sounds, x.Name), Name: x.Name, Range: -1, Source: source, Volume: volume, Pitch: pitch, Seed: s.rand.Int64()}
	if x.Range > 0 {
		m.ID, m.Range = registry.None, x.Range
		return m, float64(x.Range)
	}
	return m, soundReach * float64(max(volume, 1))
}

// call lets a mob make one of its sounds.
func (s *Entities) call(e *entity.Entity, sound string) {
	if name, volume, pitch := s.voiceOf(e, sound); name != "" {
		s.play(e, name, volume, pitch, true)
	}
}

// voiceOf returns one of the sounds of a mob, or no name.
func (s *Entities) voiceOf(e *entity.Entity, sound string) (name key.Key, volume, pitch float32) {
	m := bodyOf(e)
	if m == nil || m.kind == nil || m.kind.voice == "" {
		return "", 0, 0
	}
	if x := shopOf(m); x != nil && x.customer != 0 && sound == "ambient" {
		sound = "trade"
	}
	if pitch = s.voice(); m.Baby() {
		pitch += 0.5
		if _, ok := m.Nature.(*deadVillager); ok {
			pitch += 0.5
		}
	}
	if m.kind.sound != nil {
		name, volume, lift := m.kind.sound(m, sound)
		return name, volume, pitch * lift
	}
	if x, ok := m.Nature.(*Slime); ok {
		return x.voice(sound), 0.4 * float32(x.Size), pitch
	}
	name = key.Key("minecraft:entity." + m.kind.voice + "." + sound)
	if kind, ok := e.Extra.String("sound_variant"); ok {
		_, kind, _ = strings.Cut(string(key.Full(kind)), ":")
		if own := key.Key("minecraft:entity." + m.kind.voice + "_" + kind + "." + sound); s.data.ID(sounds, own) != registry.None {
			name = own
		}
	}
	if own := key.Key("minecraft:entity.baby_" + m.kind.voice + "." + sound); m.Baby() && s.data.ID(sounds, own) != registry.None {
		name = own
	}
	return name, m.kind.loud, pitch
}
