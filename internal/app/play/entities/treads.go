package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// goes remembers where somebody is by now, and returns where it was and how far it went, or false when that is unknown.
func (t *tread) goes(to geom.Vec3, now uint64) (was geom.Vec3, flat float64, known bool) {
	was, known = t.last, t.seen+1 == now
	t.last, t.seen = to, now
	return was, math.Hypot(to.X-was.X, to.Z-was.Z), known
}

// stepped adds to the way and reports whether that makes another step.
func (t *tread) stepped(flat float64) bool {
	if t.steps += flat * stepLength; t.steps <= t.next {
		return false
	}
	t.next = math.Floor(t.steps) + 1
	return true
}

// rolls tells of a minecart that is on its way, and of a boat that swims.
func (s *Entities) rolls(r *room, e *entity.Entity, t *tread) {
	_, flat, known := t.goes(e.Body.Pos, s.clock)
	if !known || flat > leapLength || !t.stepped(flat) {
		return
	}
	switch x := e.Logic.(type) {
	case *Cart:
		if x.railed || e.Body.OnGround {
			s.treads(r, e, noise.Step)
		}
	case *Boat:
		if x.place == onWater {
			s.treads(r, e, noise.Swim)
		}
	}
}

// treads tells of a movement. Wool below somebody muffles that, and so does a carpet.
func (s *Entities) treads(r *room, e *entity.Entity, what noise.Event) {
	at := e.Body.Pos
	on, _ := r.Blocks.Get(blockAt(at))
	if !s.data.Tagged("minecraft:block", "minecraft:dampens_vibrations", s.data.States[on].Block) {
		on, _ = r.Blocks.Get(trodden(at))
	}
	s.feeling.Noise(r.Level, what, at, e, on)
}

// comesDown is the noise of a landing: since 26.2 one bounces on slime and beds, unless one sneaks.
func (s *Entities) comesDown(r *room, e *entity.Entity) noise.Event {
	on, _ := r.Blocks.Get(trodden(e.Body.Pos))
	switch s.data.BlockOf(on).Class {
	case "SlimeBlock", "BedBlock":
		if !e.Flag(s.known.flags, flagSneaking) && s.data.ID(gameEvents, "minecraft:bounce") != registry.None {
			return noise.Bounce
		}
	}
	return noise.HitGround
}

// trodden is the block that somebody stands on.
func trodden(at geom.Vec3) geom.BlockPos {
	return blockAt(geom.Vec3{X: at.X, Y: at.Y - soleDepth, Z: at.Z})
}
