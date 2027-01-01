package entities

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func skies() batch {
	lore := &beeLore{}
	return batch{
		kinds: map[string]*species{
			"Allay": allayKind(), "Bat": batKind(), "Bee": beeKind(lore), "HappyGhast": happyKind(),
			"Parrot": parrotKind(), "Phantom": phantomKind(),
		},
		learns: func(s *Entities) {
			lore.learn(s)
			s.mimics.learn(s)
		},
	}
}

// skyOpen reports whether a place is loaded and has nothing but air.
func (t *thought) skyOpen(p geom.BlockPos) bool {
	state, ok := t.w.room.Blocks.Get(p)
	return ok && t.w.s.data.States[state].Flags&registry.Air != 0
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
