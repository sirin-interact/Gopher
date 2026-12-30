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
	shoulderRests          = 20 // ticks after landing in which nothing makes a parrot leave
	shoulderPause  key.Key = "gopher:shoulder"
)

// shoulders are the names of both in the player files and among the metadata.
var shoulders = [...]struct{ saved, field string }{
	{"ShoulderEntityLeft", "DATA_SHOULDER_PARROT_LEFT"}, {"ShoulderEntityRight", "DATA_SHOULDER_PARROT_RIGHT"},
}

// tickShoulders lets parrots fly off the shoulders of players, and stingers fall out of them.
func (s *Entities) tickShoulders(*tick.Tick) {
	stingers, slots := s.Types.Slot("LivingEntity", beeStuck), [len(shoulders)]entity.Slot{}
	for i, x := range shoulders {
		slots[i] = s.Types.Slot("Player", x.field)
	}
	turn := append(s.turn[:0], s.players...)
	for _, p := range turn {
		if !alive(p.Entity) {
			continue
		}
		beeHeals(p, stingers)
		for i, x := range shoulders {
			c, _ := p.data.Compound(x.saved)
			if c.Len() > 0 && (p.Dead() || p.Cooldown(shoulderPause) == 0) && s.shoulderShakes(s.roomOf(p.Entity), p) {
				if s.shoulderFrees(p, c) {
					p.data.Delete(x.saved)
					c = nil
				} else {
					p.shoulderWaits()
				}
			}
			look := int32(-1)
			if name, _ := c.String("id"); canonical(name) == "minecraft:parrot" {
				look = number(c, parrotLook, 0)
			}
			p.SetInt(slots[i], look)
		}
	}
	clear(turn)
	s.turn = turn[:0]
}

// shoulderBears reports whether a parrot may land on a player. Workers ask it, too.
func (s *Entities) shoulderBears(r *room, p *Player) bool {
	return !p.Dead() && !p.sleeps && p.Mode != Spectator && !p.Abilities.Flying && p.fluids.Water <= 0 && !s.shoulderSnows(r, p)
}

func (s *Entities) shoulderShakes(r *room, p *Player) bool {
	if !s.shoulderBears(r, p) || p.Flag(s.known.flags, flagGliding) || p.Fallen > shoulderFall {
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

// shoulderFrees lets what sits on a shoulder into the world. It is false when somebody objects, or sends the player away.
func (s *Entities) shoulderFrees(p *Player, c *nbt.Compound) bool {
	r, at := s.roomOf(p.Entity), p.Body.Pos
	at.Y += shoulderHeight
	e := s.skyReturns(r.Level, at, c)
	if e == nil || !s.welcome(e, r.Level, FromShoulder) || !s.in(r, p.Entity) {
		return false
	}
	s.enter(e, r.Level)
	return true
}
