package blocks

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	usualOmens key.Key = "minecraft:spawners/trial_chamber/items_to_drop_when_ominous"

	omenEvery  = 160 // ticks
	omenHangs  = 60  // ticks at least, and at most twice as long
	omenWarns  = 36  // ticks before it falls
	omenHeight = 2   // blocks above a head at least, and up to three more
	mostOmens  = 64  // that trials have hung in a level

	savedOmen = "spawn_item_after_ticks"
)

// Omen is the logic of an item that hangs in the air until it falls.
type Omen struct {
	After int64 // ticks

	waited int64 // since it appeared or was loaded
	trial  bool  // an ominous trial has hung it
}

// Save writes the logic into the saved form of its entity.
func (o *Omen) Save(into *nbt.Compound) { into.Put(savedOmen, o.After) }

// hangOmen puts an item above somebody who takes part in an ominous trial.
func (l *level) hangOmen(p pos, s state, d *trial, c *contest) {
	stacks := l.rollAt(p, s, c.omens)
	var near []being
	for _, id := range slices.Concat(d.guests, d.mobs) {
		if e := l.Ents.ByUUID(id); e != nil && e.Removed == entity.Alive && e.Body.Pos.Minus(block.Middle(p)).Squared() <= float64(d.reach*d.reach) {
			near = append(near, e)
		}
	}
	if len(stacks) == 0 || len(near) == 0 || l.hanging() >= mostOmens {
		return
	}
	below := near[l.b.rand.IntN(len(near))]
	at := block.At(below.Body.Pos)
	at.Y += int32(below.Body.Size.Height)
	for range omenHeight + l.b.rand.IntN(4) {
		if up := block.Next(at, geom.Up); l.b.table.Any(l.get(up), registry.Solid) {
			break
		}
		at.Y++
	}
	stack := stacks[l.b.rand.IntN(len(stacks))]
	if e := l.b.env.Beings.Hang(l.Level, block.Middle(at), stack, int64(omenHangs+l.b.rand.IntN(omenHangs))); e != nil {
		l.b.Track(l.Level, e)
		if o, ok := e.Logic.(*Omen); ok {
			o.trial = true
		}
	}
}

func (l *level) hanging() (n int) {
	for _, e := range l.bodies {
		if o, ok := e.Logic.(*Omen); ok && o.trial && e.Removed == entity.Alive {
			n++
		}
	}
	return n
}

func (l *level) runOmen(e being, o *Omen) {
	o.waited++
	if o.waited < o.After {
		if o.After-o.waited == omenWarns {
			l.soundFrom(neutralSounds, block.Middle(block.At(e.Body.Pos)), l.b.soundNamed("minecraft:block.trial_spawner.about_to_spawn_item"), 1, 1, 0)
		}
		return
	}
	if l.b.env.Beings.LetGo(e, l.b.dispenses) {
		l.happen(block.At(e.Body.Pos), "PARTICLES_TRIAL_SPAWNER_SPAWN_ITEM", 1, 0) // clients make the sound of it
	}
	l.b.env.Beings.Dismiss(e)
}
