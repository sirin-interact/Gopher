package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Fury is anger that ends by itself. Natures of those that get angry embed it.
type Fury struct {
	Until int64 // age of the world, -1 while calm
	At    entity.UUID
}

const calm int64 = -1

// rages makes a being angry at somebody for some ticks.
func (x *Fury) rages(now int64, ticks int32, o *entity.Entity) {
	x.Until, x.At = now+int64(ticks), o.UUID
}

func (x *Fury) calmsDown() { *x = Fury{Until: calm} }

// raging reports whether a being is angry at a time.
func (x *Fury) raging(now int64) bool { return x.Until > now }

// load ends the anger where nobody counts the age of the world, because that of a being starts again.
func (x *Fury) load(s *Entities, c *nbt.Compound) {
	x.Until = calm
	if v, ok := c.Int64("anger_end_time"); ok && s.env.Clock != nil {
		x.Until = v
	}
	v, _ := c.Get("angry_at")
	x.At, _ = uuidOf(v)
}

func (x *Fury) save(c *nbt.Compound) {
	note(c, "anger_end_time", x.Until, x.Until == calm)
	if x.At != (entity.UUID{}) {
		c.Put("angry_at", uuidInts(x.At))
	} else {
		c.Delete("angry_at")
	}
}
