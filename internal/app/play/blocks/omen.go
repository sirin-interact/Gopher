package blocks

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	usualOmens key.Key = "minecraft:spawners/trial_chamber/items_to_drop_when_ominous"

	omenEvery  = 160 // ticks
	omenHangs  = 60  // ticks at least, and at most twice as long
	omenWarns  = 36  // ticks before it falls
	omenHeight = 2   // blocks above a head at least, and up to three more
	mostOmens  = 64  // in a level

	shoots = "shoot_projectile"
)

// omen is an item that hangs in the air until it falls.
type omen struct {
	id    entity.ID
	stack item.Stack
	falls int64
}

// hangOmen puts an item above somebody who takes part in an ominous trial.
func (l *level) hangOmen(p pos, s state, d *trial, c *contest) {
	stacks := l.rollAt(p, s, c.omens)
	var near []being
	for _, id := range slices.Concat(d.guests, d.mobs) {
		if e := l.Ents.ByUUID(id); e != nil && e.Removed == entity.Alive && apart(e.Body.Pos, block.Middle(p)) <= float64(d.reach*d.reach) {
			near = append(near, e)
		}
	}
	if len(stacks) == 0 || len(near) == 0 || len(l.omens) >= mostOmens {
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
	if e := l.b.env.Beings.Hang(l.Level, block.Middle(at), stack); e != nil {
		l.omens = append(l.omens, omen{e.ID, stack, l.world.Time + int64(omenHangs+l.b.rand.IntN(omenHangs))})
	}
}

func (b *Blocks) runOmens(*tick.Tick) {
	b.each(func(l *level) {
		l.omens = slices.DeleteFunc(l.omens, func(o omen) bool {
			e := l.Ents.ByID(o.id)
			if e == nil {
				return true
			}
			switch left := o.falls - l.world.Time; {
			case left > 0:
				if left == omenWarns {
					l.soundAt(e.Body.Pos, b.soundNamed("minecraft:block.trial_spawner.about_to_spawn_item"), 1, 1, 0)
				}
				return false
			default:
				at := e.Body.Pos
				b.env.Beings.Dismiss(e)
				l.comeDown(at, o.stack)
				l.soundAt(at, b.soundNamed("minecraft:block.trial_spawner.spawn_item"), 1, 1, 0)
			}
			return true
		})
	})
}

// comeDown shoots what can be shot to the ground and drops everything else.
func (l *level) comeDown(at geom.Vec3, s item.Stack) {
	p := block.At(at)
	if how := &l.b.data.Dispense[s.Item]; slices.Contains(how.Kinds, shoots) {
		if left, ok := l.b.env.Beings.Dispense(l.place(block.Next(p, geom.Up), block.Air), geom.Down, shoots, s, how); ok && empty(left) {
			return
		} else if ok {
			s = left
		}
	}
	l.b.env.Beings.Throw(l.Level, at, geom.Vec3{}, s)
}
