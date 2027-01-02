package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// FromShoulder is the reason of a parrot that leaves a shoulder.
const FromShoulder Reason = "SHOULDER_ENTITY"

const (
	shoulderFall = 0.75 // blocks

	shoulderHeight         = 0.7
	shoulderCalls          = 200  // one of so many ticks a parrot is heard there
	shoulderErrs           = 1000 // one of so many of its calls is that of a monster that is not there
	shoulderRests          = 20   // ticks after landing in which nothing makes a parrot leave
	shoulderPause  key.Key = "gopher:shoulder"
)

// shoulders are the names of both in the player files and among the metadata.
var shoulders = [...]struct{ saved, field string }{
	{"ShoulderEntityLeft", "DATA_SHOULDER_PARROT_LEFT"}, {"ShoulderEntityRight", "DATA_SHOULDER_PARROT_RIGHT"},
}

// perches is the system that lets parrots fly off the shoulders of players, and stingers fall out of them. The workers find out who has
// neither.
type perches struct{ s *Entities }

func (perches) Name() string { return "shoulders" }

func (x perches) Items(*tick.Tick) int {
	for i, side := range shoulders {
		x.s.perched[i] = x.s.Types.Slot("Player", side.field)
	}
	return x.s.shareTurns()
}

func (x perches) Ahead(_ *tick.Tick, _, item int) {
	s := x.s
	for i, to := s.turnsOf(item); i < to; i++ {
		s.quiet[i] = s.bare(s.turn[i])
	}
}

func (x perches) Run(*tick.Tick) {
	s, asked := x.s, false
	for i, p := range s.turn {
		if s.quiet[i] && !asked || !alive(p.Entity) {
			continue
		}
		asked = s.tickShoulders(p) || asked // whoever was asked may have put something on other shoulders
	}
	clear(s.turn)
}

// bare reports whether there is nothing on the shoulders of a player, or known to be there, and no stinger in it. It runs on the workers.
func (s *Entities) bare(p *Player) bool {
	if beeStingers(p.Entity, s.known.stingers) > 0 {
		return false
	}
	for i, x := range shoulders {
		if c, _ := p.data.Compound(x.saved); c.Len() > 0 {
			return false
		}
		if at := int(s.perched[i]); at < len(p.Meta) && p.Meta[at] != any(int32(-1)) {
			return false
		}
	}
	return true
}

// tickShoulders reports whether plugins may have heard of something.
func (s *Entities) tickShoulders(p *Player) (asked bool) {
	beeHeals(p, s.known.stingers)
	for i, x := range shoulders {
		c, _ := p.data.Compound(x.saved)
		if c.Len() > 0 && (p.Dead() || p.Cooldown(shoulderPause) == 0) && s.shoulderShakes(s.roomOf(p.Entity), p) {
			if asked = true; s.shoulderFrees(p, x.saved) != nil {
				c = nil
			} else {
				p.shoulderWaits()
			}
		}
		look := int32(-1)
		if name, _ := c.String("id"); key.Full(name) == "minecraft:parrot" {
			look = number(c, parrotLook, 0)
		}
		if p.SetInt(s.perched[i], look); look >= 0 && s.rand.Int32N(shoulderCalls) == 0 {
			if quiet, _ := c.Bool("Silent"); !quiet {
				s.shoulderSings(p)
			}
		}
	}
	return asked
}

// shoulderSings lets a player and those around it hear a parrot that sits on it. Half of the calls are those of monsters close by.
func (s *Entities) shoulderSings(p *Player) {
	name, volume, r, mimics := key.Key("minecraft:entity.parrot.ambient"), float32(1), s.roomOf(p.Entity), &s.mimics
	if r.difficulty != peaceful && len(mimics.all) > 0 {
		if near := mimics.around(s, r, p.Body.Box(), s.rand.Int32N); near != "" && s.rand.Int32N(2) == 0 {
			name, volume = near, parrotMocks
		} else if s.rand.Int32N(shoulderErrs) == 0 {
			name = mimics.all[s.rand.IntN(len(mimics.all))]
		}
	}
	s.play(p.Entity, name, volume, s.voice(), true)
}

// shoulderBears reports whether a parrot may land on a player. Workers ask it, too.
func (s *Entities) shoulderBears(r *room, p *Player) bool {
	return !p.Dead() && !p.sleeps && p.Mode != Spectator && !p.Abilities.Flying && p.fluids.Water <= 0 && !s.shoulderSnows(r, p) && !(r.set.FastParrots && p.Flag(s.known.flags, flagSneaking))
}

func (s *Entities) shoulderShakes(r *room, p *Player) bool {
	if r.set.FastParrots {
		if p.Dead() || p.sleeps || p.Mode == Spectator || p.Flag(s.known.flags, flagSneaking) {
			return true
		}
	} else if !s.shoulderBears(r, p) || p.Flag(s.known.flags, flagGliding) || p.Fallen > shoulderFall {
		return true
	}
	hit := p.MostPause() > 0 && p.pause >= p.MostPause()-1
	return hit || !p.Abilities.Invulnerable && (p.fluids.Lava > 0 || p.Fire > 0)
}

func (s *Entities) shoulderSnows(r *room, p *Player) bool {
	state, _ := r.Blocks.Get(blockAt(p.Body.Pos))
	return s.data.BlockOf(state).Class == "PowderSnowBlock"
}

// shoulderTakes puts a parrot on a free shoulder of its owner.
func shoulderTakes(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	p, ok := s.playerOf(s.roomOf(e).ents.ByID(d.other))
	if !ok || len(e.Riders) > 0 || !s.shoulderBears(s.roomOf(e), p) {
		return
	}
	for _, x := range shoulders {
		if c, _ := p.Kept().Compound(x.saved); c.Len() > 0 {
			continue
		}
		p.data.Put(x.saved, s.Save(e))
		p.shoulderWaits()
		s.exitAs(e, entity.Discarded, Taken)
		return
	}
}

// shoulderWaits keeps the parrots where they are for a moment.
func (p *Player) shoulderWaits() {
	p.pauses = slices.DeleteFunc(p.pauses, func(x pause) bool { return x.group == shoulderPause })
	p.pauses = append(p.pauses, pause{shoulderPause, p.Age + shoulderRests})
}

// Perched returns the saved form of what sits on the left (0) or right (1) shoulder, nil for nothing.
func (p *Player) Perched(side int) *nbt.Compound {
	c, _ := p.Kept().Compound(shoulders[side].saved)
	return c
}

// Perch puts something on a shoulder, or takes away what is there when its saved form is empty.
func (p *Player) Perch(side int, c *nbt.Compound) {
	if c.Len() == 0 {
		p.Kept().Delete(shoulders[side].saved)
		return
	}
	p.Kept().Put(shoulders[side].saved, c)
	p.shoulderWaits()
}

// FreeShoulder lets what sits on a shoulder into the world. It returns nil when nothing is there or somebody objects.
func (s *Entities) FreeShoulder(p *Player, side int) *entity.Entity {
	if !alive(p.Entity) || p.Perched(side).Len() == 0 {
		return nil
	}
	return s.shoulderFrees(p, shoulders[side].saved)
}

// shoulderFrees lets what sits on a shoulder into the world. It returns nil when somebody objects, or sends the player away.
func (s *Entities) shoulderFrees(p *Player, shoulder string) *entity.Entity {
	c, _ := p.data.Compound(shoulder)
	r, at := s.roomOf(p.Entity), p.Body.Pos
	at.Y += shoulderHeight
	e := s.skyReturns(r.Level, at, c)
	if e == nil || !s.welcome(e, r.Level, FromShoulder) || !s.in(r, p.Entity) {
		return nil
	}
	p.data.Delete(shoulder) // before anybody hears of it, who may send the player away
	s.enter(e, r.Level)
	return e
}
