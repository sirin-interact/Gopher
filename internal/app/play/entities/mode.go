package entities

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Mode is a game mode, numbered as on the wire and on disk.
type Mode int8

const (
	NoMode Mode = iota - 1
	Survival
	Creative
	Adventure
	Spectator
)

func (m Mode) Valid() bool { return m >= Survival && m <= Spectator }

// FlightFall has the order of TriState in the plugin API.
type FlightFall uint8

const (
	FlightFallUnset FlightFall = iota // none, like in the game
	FlightFallHarmless
	FlightFallHurts
)

// ModeCause says why a game mode changes.
type ModeCause uint8

const (
	ModeUnexplained ModeCause = iota
	ModeByCommand
	ModeByKeys    // with which operators switch their own
	ModeByDefault // which the owner forces on everybody
	ModeByDeath   // in a hardcore world
)

// Abilities are what a player may do beyond the rules of nature.
type Abilities struct {
	Invulnerable, Flying, MayFly bool
	Instabuild                   bool // breaks blocks at once and never runs out of items
	MayBuild                     bool
	FlySpeed, WalkSpeed          float32
}

const (
	flySpeed  = float32(0.05)
	walkSpeed = float32(0.1)
)

func (a *Abilities) follow(m Mode) {
	a.Instabuild = m == Creative
	a.MayFly = m == Creative || m == Spectator
	a.Invulnerable = a.MayFly
	a.Flying = m == Spectator || m == Creative && a.Flying
	a.MayBuild = m == Survival || m == Creative
}

// Message returns the abilities as the own client wants them.
func (a *Abilities) Message() *out.Abilities {
	m := &out.Abilities{Fly: a.FlySpeed, Walk: a.WalkSpeed}
	for bit, on := range [...]bool{a.Invulnerable, a.Flying, a.MayFly, a.Instabuild} {
		if on {
			m.Flags |= 1 << bit
		}
	}
	return m
}

const eventNewMode = 3 // code of out.Event

// SetMode changes the game mode. It returns false when the player has it already or a plugin refuses.
func (s *Entities) SetMode(p *Player, m Mode) bool { return s.SetModeFor(p, m, ModeUnexplained) }

// SetModeFor is SetMode for a reason, which listeners find in ModeWhy. Only the player itself is told.
func (s *Entities) SetModeFor(p *Player, m Mode, why ModeCause) bool {
	was, ok := s.become(p, m, why)
	if !ok {
		return false
	}
	p.Previous = was
	if m == Spectator {
		s.Dismount(p.Entity)
	}
	p.send(&out.Event{Code: eventNewMode, Value: float32(m)})
	p.send(p.Abilities.Message())
	return true
}

// ForceMode gives somebody who is about to join the mode that the owner wants, unless a plugin refuses. Nobody is told, and the mode
// before stays the one that was saved.
func (s *Entities) ForceMode(p *Player, m Mode) bool {
	_, ok := s.become(p, m, ModeByDefault)
	return ok
}

// become changes the mode and what follows from it, and returns the one before.
func (s *Entities) become(p *Player, m Mode, why ModeCause) (was Mode, ok bool) {
	p.ModeNote = text.Text{}
	if !m.Valid() || p.Mode == m || !s.asks(p, m, why) {
		return p.Mode, false
	}
	was, p.Mode = p.Mode, m
	p.Abilities.follow(m)
	p.reach(s)
	p.SetFlag(s.known.flags, flagInvisible, m == Spectator)
	return was, true
}

func (s *Entities) asks(p *Player, m Mode, why ModeCause) bool {
	was := p.ModeWhy
	p.ModeWhy = why
	defer func() { p.ModeWhy = was }()
	return s.env.Listener.ModeChanging(p, m)
}

// SetFlying takes over what a client says about flying. It returns false when the player may not, and the client is told.
func (s *Entities) SetFlying(p *Player, on bool) bool {
	if on == p.Abilities.Flying {
		return true
	}
	if on && !p.Abilities.MayFly || !s.env.Listener.Toggling(p, Fly, on) {
		p.send(p.Abilities.Message())
		return false
	}
	p.Abilities.Flying = on
	return true
}

var (
	farBlocks   = out.Modifier{Key: "minecraft:creative_mode_block_range", Amount: 0.5, Op: addValue}
	farEntities = out.Modifier{Key: "minecraft:creative_mode_entity_range", Amount: 2, Op: addValue}
	sprinting   = out.Modifier{Key: "minecraft:sprinting", Amount: float64(float32(0.3)), Op: addTotal}
)

// reach follows the game mode with the distances at which a player can touch things.
func (p *Player) reach(s *Entities) {
	if p.Mode == Creative {
		p.Modify(s.known.blockReach, farBlocks, true)
		p.Modify(s.known.entityReach, farEntities, true)
	} else {
		p.Unmodify(s.known.blockReach, farBlocks.Key)
		p.Unmodify(s.known.entityReach, farEntities.Key)
	}
}

func (s *Entities) toggle(p *Player, flag uint8, what Stance, on bool) bool {
	if p.Flag(s.known.flags, flag) == on || !s.env.Listener.Toggling(p, what, on) {
		return false
	}
	p.SetFlag(s.known.flags, flag, on)
	return true
}

// SetInput lets a plugin veto a change of stance without losing the key
// transition. Both input and sneak listeners see the previous keys.
func (s *Entities) SetInput(p *Player, keys uint8) {
	if (keys^p.Keys)&WantsOff != 0 {
		down := keys&WantsOff != 0
		if s.env.Listener.Toggling(p, Sneak, down) {
			p.SetFlag(s.known.flags, flagSneaking, down)
		}
	}
	p.Keys = keys
}

func (s *Entities) SetSneaking(p *Player, on bool) { s.toggle(p, flagSneaking, Sneak, on) }

func (s *Entities) SetSprinting(p *Player, on bool) {
	if s.toggle(p, flagSprinting, Sprint, on) {
		s.Sprint(p, on)
	}
}

// Sprint is SetSprinting without asking anybody.
func (s *Entities) Sprint(p *Player, on bool) {
	p.SetFlag(s.known.flags, flagSprinting, on)
	if on {
		p.Modify(s.known.speed, sprinting, true)
	} else {
		p.Unmodify(s.known.speed, sprinting.Key)
	}
}

// SetLook takes over which parts of its skin a player shows, one bit each, and its main hand.
func (s *Entities) SetLook(p *Player, skin uint8, leftHanded bool) {
	hand := uint8(1)
	if leftHanded {
		hand = 0
	}
	p.Entity.Set(s.known.skin, int8(skin))
	p.Entity.Set(s.known.mainHand, hand)
}

// SetGliding starts or ends the flight with wings. It returns false when the player cannot, and the client is told.
func (s *Entities) SetGliding(p *Player, on bool) bool {
	if p.Flag(s.known.flags, flagGliding) == on {
		return true
	}
	if on && (p.fluids.Water > 0 || !s.canGlide(p)) || !s.toggle(p, flagGliding, Glide, on) {
		if on {
			p.Replace(s.known.flags, p.Meta[s.known.flags])
		}
		return false
	}
	return true
}

// stand lets a player swim or not, and gives it its own pose.
func (s *Entities) stand(r *room, p *Player) {
	e := p.Entity
	sprints := e.Flag(s.known.flags, flagSprinting)
	wet := p.fluids.EyesWet
	if e.Flag(s.known.flags, flagSwimming) {
		wet = p.fluids.Water > 0
	}
	if swims := sprints && wet && s.swims && !p.Abilities.Flying && e.Vehicle == 0; swims != e.Flag(s.known.flags, flagSwimming) && s.env.Listener.Swimming(e, swims) {
		e.SetFlag(s.known.flags, flagSwimming, swims)
	}
	s.takesPose(r, p)
}

// takesPose gives a player its own pose. Others still see for a tick what a plugin has lent it, so that one who lends it in every tick shows
// nothing else.
func (s *Entities) takesPose(r *room, p *Player) {
	e, slot := p.Entity, s.known.pose
	if e.Posed {
		return
	}
	shown, lending := e.Meta[slot], p.lending
	if pose, ok := s.stance(r.space, p); ok {
		s.setPose(e, pose)
	}
	switch p.lending = p.lent && e.Meta[slot] != shown; {
	case p.lending:
		e.Set(slot, shown)
	case lending:
		e.Set(slot, e.Body.Pose)
	}
	p.lent = false
}

// stance picks the pose a player wants and that fits where it is. It reports false when none does.
func (s *Entities) stance(sp *entity.Space, p *Player) (pose uint8, ok bool) {
	k, e := &s.known, p.Entity
	if p.sleeps && e.Vehicle == 0 {
		return k.sleeping, true
	}
	pose = k.standing
	switch {
	case e.Vehicle != 0:
	case e.Flag(k.flags, flagSwimming):
		pose = k.swimming
	case e.Flag(k.living, spinsFlag):
		pose = k.spinning
	case e.Flag(k.flags, flagGliding):
		pose = k.gliding
	case e.Flag(k.flags, flagSneaking) && !p.Abilities.Flying:
		pose = k.crouching
	}
	// Swimming takes the least room, so that it fits wherever another pose does.
	if chooses := p.Mode != Spectator && e.Vehicle == 0; !chooses || !s.fits(sp, p, pose) {
		if e.Vehicle == 0 && !s.fits(sp, p, k.swimming) {
			return 0, false
		}
		if chooses {
			if pose = k.crouching; !s.fits(sp, p, pose) {
				pose = k.swimming
			}
		}
	}
	return pose, true
}

func (s *Entities) fits(sp *entity.Space, p *Player, pose uint8) bool {
	size, _ := s.built(p.Entity, pose, false)
	box := entity.Grow(size.At(p.Body.Pos), -boxMargin, -boxMargin, -boxMargin)
	return sp.Free(box, s.feet(p.Entity, &p.Living))
}

// Pose puts anything into a pose for a plugin. A fixed one stays until the next call. Otherwise a player takes on its own again in its next
// tick, and a mob as soon as it changes it by itself.
func (s *Entities) Pose(e *entity.Entity, pose uint8, fixed bool) {
	e.Posed = false
	s.setPose(e, pose)
	e.Posed = fixed // also when a listener has asked for something else
	switch x := e.Logic.(type) {
	case *Player:
		if x.lent = !fixed; x.lending {
			x.lending = false
			e.Set(s.known.pose, e.Body.Pose)
		}
		if r := s.roomOf(e); e.Vehicle != 0 && r != nil { // or its eyes would be in the ground in its next turn
			if v := r.ents.ByID(e.Vehicle); v != nil {
				s.sit(r, v)
			}
		}
	case *Mannequin:
		x.pose = pose
	}
}

// Unpose ends a fixed pose. A player takes on its own at once.
func (s *Entities) Unpose(e *entity.Entity) {
	e.Posed = false
	if p, ok := e.Logic.(*Player); ok && alive(e) {
		p.lent = false
		s.takesPose(s.roomOf(e), p)
	}
}

func (s *Entities) setPose(e *entity.Entity, pose uint8) {
	if e.Body.Pose == pose || e.Posed {
		return
	}
	was := e.Removed
	if s.env.Listener.Posed(e, pose); e.Removed != was { // it is gone, or another one in another level
		return
	}
	edit(e, func(b *entity.Body) { b.Pose = pose })
	e.Set(s.known.pose, pose)
	if l := LivingOf(e); l != nil && s.misfits(e, l) {
		s.refit(e)
		return
	}
	s.reshape(e)
}
