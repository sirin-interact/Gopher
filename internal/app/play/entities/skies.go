package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func skies() batch {
	lore, boxes := &beeLore{}, new([]registry.State)
	return batch{
		kinds: map[string]*species{
			"Allay": allayKind(boxes), "Bat": batKind(), "Bee": beeKind(lore), "HappyGhast": happyKind(),
			"Parrot": parrotKind(), "Phantom": phantomKind(),
		},
		learns: func(s *Entities) {
			lore.learn(s)
			*boxes = allayBoxes(s)
		},
		alters: func(s *Entities, kinds map[string]*species) { kinds["Parrot"].act = parrotActs(s) },
	}
}

// skyOpen reports whether a place is loaded and has nothing but air.
func (t *thought) skyOpen(p geom.BlockPos) bool {
	state, ok := t.w.room.Blocks.Get(p)
	return ok && t.w.s.data.States[state].Flags&registry.Air != 0
}

// skyHeads turns the speed of a being that float moves towards a place.
func (t *thought) skyHeads(to geom.Vec3, pace, eager float64) {
	b := t.b
	way := geom.Vec3{X: to.X - b.Pos.X, Y: to.Y - b.Pos.Y, Z: to.Z - b.Pos.Z}
	far := math.Sqrt(between(to, b.Pos))
	if far < boxMargin {
		return
	}
	pace = min(pace, far) / far
	v := geom.Vec3{X: b.Vel.X + (way.X*pace-b.Vel.X)*eager, Y: b.Vel.Y + (way.Y*pace-b.Vel.Y)*eager, Z: b.Vel.Z + (way.Z*pace-b.Vel.Z)*eager}
	b.Rot.Yaw = turned(geom.Rot{Yaw: yawTo(v)}).Yaw
	b.Vel = overlay(v, 1/glideKeeps, 1/glideKeeps, 1/glideKeeps)
}

func skySpot(c *nbt.Compound, name string) (at geom.BlockPos, ok bool) {
	v, _ := c.Get(name)
	x, ok := v.([]int32)
	if !ok || len(x) != 3 {
		return at, false
	}
	return geom.BlockPos{X: x[0], Y: x[1], Z: x[2]}, true
}

// skyNote saves a place, or that there is none.
func skyNote(c *nbt.Compound, name string, at geom.BlockPos, known bool) {
	if known {
		c.Put(name, []int32{at.X, at.Y, at.Z})
	} else if _, was := skySpot(c, name); was {
		c.Delete(name)
	}
}

// skyLow brings a place in the air down to at most so many blocks above what is below it.
func (t *thought) skyLow(to geom.Vec3, most int32) geom.Vec3 {
	at := blockAt(to)
	if low := t.w.paths.Ground(at, 2*deepest); at.Y-low.Y > most {
		at.Y = low.Y + 1 + t.m.mind.dice.below(most)
		return middle(at)
	}
	return to
}

// skyReturns loads a being that was out of the world for a while. It gets another id when its own one is taken.
func (s *Entities) skyReturns(l *tick.Level, at geom.Vec3, c *nbt.Compound) *entity.Entity {
	c = c.Clone().Put("Pos", doubles(at))
	c.Delete("Motion")
	if id, ok := loadUUID(c); ok && l.Ents.ByUUID(id) != nil {
		c.Delete("UUID")
	}
	e, err := s.Load(c)
	if err != nil {
		return nil
	}
	return e
}
