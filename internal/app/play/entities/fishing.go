package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
)

// Catch is what happens on the line of a fishing rod. A listener may change the experience.
type Catch struct {
	State FishState
	Hook  *entity.Entity // the bobber, in no level yet while it is cast
	Got   *entity.Entity // what hangs on it or the new item, which is in no level yet; nil for nothing
	XP    int32          // for a new item
	Rod   item.Stack     // empty when no hand is at work
	Off   bool
}

// FishState says what happens, in the order of the plugin API.
type FishState uint8

const (
	Casting FishState = iota
	CaughtFish
	CaughtEntity
	InGround
	FailedAttempt
	ReelIn
	Bite
	Lured
)

// line is what a player knows about its fishing rod.
type line struct {
	hook entity.ID // of its bobber, which may be gone
	tick int32     // its age at the last use of a rod
	uses int8      // in that tick
}

// Cast returns the bobber on the line of a player, or nil.
func (s *Entities) Cast(p *Player) *entity.Entity {
	if l := s.Level(p.Entity); l != nil && p.line.hook != 0 {
		return l.Ents.ByID(p.line.hook)
	}
	return nil
}

const (
	fishingRod key.Key = "minecraft:fishing_rod"

	castForce  = 0.6 // blocks per tick, whatever the direction
	castBoost  = 0.5 // of the direction, so steep casts are faster
	castSpread = 0.0103365
	castSteep  = 5   // blocks up or down for one ahead
	castGap    = 0.3 // blocks in front of the eyes
	lineLength = 32
	mostUses   = 2       // of a rod in one tick: one for the bobber that is out, one for a new one
	mostSaved  = 1 << 20 // ticks
)

// fish casts the rod of a player, or takes in what it has cast before.
func (s *Entities) fish(p *Player, off bool) bool {
	if p.line.tick != p.Age {
		p.line.tick, p.line.uses = p.Age, 0
	}
	if p.line.uses >= mostUses {
		return false
	}
	p.line.uses++
	if e := s.roomOf(p.Entity).ents.ByID(p.line.hook); e != nil {
		if h, ok := e.Logic.(*Bobber); ok && s.holdsRod(p, e) {
			return s.reel(p, e, h, off)
		}
		s.exit(e, entity.Discarded)
	}
	return s.cast(p, off)
}

func (s *Entities) cast(p *Player, off bool) bool {
	r, rod := s.roomOf(p.Entity), p.Inventory.Get(p.slot(off))
	e := s.Types.New(s.NewID(), s.newUUID(), s.Types.ID("minecraft:fishing_bobber"))
	x := &loot.Context{Rand: s.rand, Tool: rod}
	saved := s.env.Spells.Change(loot.FishingTime, "", rod, 0, x) * perSecond
	h := &Bobber{owner: p.ID, luck: max(s.env.Spells.Change(loot.FishingLuck, "", rod, 0, x), 0), lure: int32(min(max(saved, 0), mostSaved))}
	e.Logic = h
	SetFleeting(e, true)
	e.Extra.Put("Owner", uuidInts(p.UUID))

	eyes, ahead := p.Body.Pos, geom.Rot{Yaw: p.Body.Rot.Yaw}.Direction()
	eyes.Y += float64(s.eye(p.Entity))
	b := &e.Body
	if b.Pos = plus(eyes, overlay(ahead, castGap, 0, castGap)); r.space.Blocked(b.Box()) {
		b.Pos = eyes
	}
	ahead.Y = min(max(-math.Tan(float64(p.Body.Rot.Pitch)*math.Pi/180), -castSteep), castSteep)
	force := func() float64 {
		return castForce/math.Sqrt(ahead.Squared()) + castBoost + (s.rand.Float64()-s.rand.Float64())*castSpread
	}
	b.Vel = overlay(ahead, force(), force(), force())
	b.Rot, b.HeadYaw = p.Body.Rot, p.Body.Rot.Yaw
	e.Dim, e.Next = p.Dim, e.Body
	if !s.env.Listener.Fishing(p, &Catch{State: Casting, Hook: e, Rod: rod, Off: off}) || !s.env.Listener.Launching(e, p.Entity) ||
		!alive(e) || h.work != nil || !s.in(r, p.Entity) || p.Dead() {
		return false // work is there when a listener took it to another level
	}
	s.enter(e, r.Level)
	p.line.hook = e.ID
	s.sound(r.Level, p.Body.Pos, "minecraft:entity.fishing_bobber.throw", sourceNeutral, 0.5, 0.4/(s.rand.Float32()*0.4+0.8))
	if s.feeling != nil && s.feeling.Listens(r.Level) {
		s.feeling.Noise(r.Level, noise.Shoot, e.Body.Pos, p.Entity, 0)
	}
	return true
}

// holdsRod reports whether a player still has a bobber on its line.
func (s *Entities) holdsRod(p *Player, e *entity.Entity) bool {
	how := s.Angling(e)
	return p.line.hook == e.ID && !p.Dead() && p.Mode != Spectator && how.reaches(p.Body.Pos, e.Body.Pos) &&
		(s.isItem(p.equipment(MainHand), fishingRod) || s.isItem(p.equipment(OffHand), fishingRod))
}
