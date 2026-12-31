package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	pullShare = 0.1  // of the way to its player that what hangs on a bobber, or a catch, gets as speed
	catchLift = 0.08 // speed upwards of a catch for the root of a block to its player
)

// What reeling in wears off a rod.
const (
	fishWear   = 1
	groundWear = 2
	itemWear   = 3
	beingWear  = 5
)

// reel takes in a bobber with all that hangs on it. Everybody is asked about everything before anything happens.
func (s *Entities) reel(p *Player, e *entity.Entity, h *Bobber, off bool) bool {
	r, slot, wear := s.roomOf(e), p.slot(off), int32(0)
	c := Catch{State: ReelIn, Hook: e, Got: r.ents.ByID(h.on), Rod: p.Inventory.Get(slot), Off: off}
	var haul []item.Stack
	switch {
	case c.Got != nil:
		c.State, wear = CaughtEntity, beingWear
		if _, ok := c.Got.Logic.(*Item); ok {
			wear = itemWear
		}
	case h.phase == biting:
		haul = s.roll(e, "minecraft:gameplay/fishing", Occasion{Tool: c.Rod, Luck: h.luck + s.luckOf(p)})
	case e.Body.OnGround:
		c.State = InGround
	}
	list := []Catch{c}
	if len(haul) > 0 {
		list, wear = list[:0], fishWear
	}
	if e.Body.OnGround {
		wear = groundWear
	}
	for _, st := range haul {
		c.State, c.XP = CaughtFish, 1+s.rand.Int32N(6)
		c.Got = s.newItem(e.Body.Pos, flung(e.Body.Pos, p.Body.Pos), st, 0)
		c.Got.Dim = e.Dim
		list = append(list, c)
	}
	for i := range list {
		if !s.env.Listener.Fishing(p, &list[i]) {
			return false
		}
	}
	if !s.in(r, e) || !s.in(r, p.Entity) || p.Dead() {
		return true
	}
	if c.State == CaughtEntity && s.in(r, c.Got) {
		s.pullIn(p, e, c.Got)
	}
	s.exit(e, entity.Discarded)
	s.sound(r.Level, p.Body.Pos, "minecraft:entity.fishing_bobber.retrieve", sourceNeutral, 1, 0.4/(s.rand.Float32()*0.4+0.8))
	s.noise(p.Entity, noise.UseFinish)
	purse := plus(p.Body.Pos, geom.Vec3{Y: 0.5, Z: 0.5})
	for _, c := range list {
		if c.State != CaughtFish || !s.in(r, p.Entity) {
			break
		}
		if r.set.MergeOrbs > 0 || c.XP > mostInOrb {
			s.Award(r.Level, purse, min(c.XP, math.MaxInt32-mostInOrb)) // Award adds up to one full orb to it
		} else if c.XP > 0 {
			s.enter(s.newOrb(purse, c.XP), r.Level)
		}
		// merge is there when a listener took it to another level.
		if it := c.Got.Logic.(*Item); alive(c.Got) && it.merge == nil {
			s.release(c.Got, r.Level, it.Stack)
		}
	}
	s.blunt(p, slot, c.Rod, wear) // last, because a listener may take the player away
	return true
}

func (s *Entities) luckOf(p *Player) float32 { return s.Luck(p.Entity) }

// Luck is what loot tables count for a player.
func (s *Entities) Luck(e *entity.Entity) float32 {
	p, ok := e.Logic.(*Player)
	if !ok {
		return 0
	}
	if id := s.data.ID("minecraft:attribute", "minecraft:luck"); id != registry.None {
		return float32(p.Value(id))
	}
	return 0
}

// flung is the speed with which a catch flies to the feet of a player.
func flung(from, to geom.Vec3) geom.Vec3 {
	v := overlay(geom.Vec3{X: to.X - from.X, Y: to.Y - from.Y, Z: to.Z - from.Z}, pullShare, pullShare, pullShare)
	v.Y += catchLift * math.Sqrt(math.Sqrt(between(from, to)))
	return v
}

// pullIn moves what hangs on a bobber to its player. The client of a hooked player does that itself when it hears of the event.
func (s *Entities) pullIn(p *Player, e, o *entity.Entity) {
	if code, err := s.data.EntityEvent("FISHING_ROD_REEL_IN"); err == nil {
		s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: code})
	}
	if o.Vehicle == 0 && o.Logic != nil && o.Body.Hold == nil && !isPlayer(o) && s.Types.Info(o.Type).Class != "Shulker" {
		to, at := p.Body.Pos, e.Body.Pos
		s.SetVelocity(o, plus(o.Body.Vel, overlay(geom.Vec3{X: to.X - at.X, Y: to.Y - at.Y, Z: to.Z - at.Z}, pullShare, pullShare, pullShare)))
	}
}
