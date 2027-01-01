package blocks

import (
	"math"
	"math/rand/v2"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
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
	omenWide   = 30  // blocks of a region where spawners share what falls
	omenHigh   = 20
	mostOmens  = 64 // that trials have hung in a level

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

// omenAt returns something of what falls near a spawner. There is a choice of few things, which is always the same in a region of a world.
func (l *level) omenAt(p pos, s state, table key.Key) item.Stack {
	region := func(v, size int32) uint64 { return uint64(uint32(math.Floor(float64(v) / float64(size)))) }
	fixed := rand.New(rand.NewPCG(uint64(l.b.env.Beings.WorldSeed(l.Level))^region(p.Y, omenHigh)<<32, region(p.X, omenWide)<<32|region(p.Z, omenWide)))
	stacks := l.rollSeeded(p, s, table, fixed.Int64()|1)
	all := int32(0)
	for _, x := range stacks {
		all += x.Count
	}
	if all <= 0 {
		return item.Stack{}
	}
	n := l.b.rand.Int32N(all)
	for _, x := range stacks { // of a pile falls one, but more often
		if n -= x.Count; n < 0 {
			return x.WithCount(1)
		}
	}
	return item.Stack{}
}

// hangOmen puts an item above somebody who takes part in an ominous trial, while a player is near enough.
func (l *level) hangOmen(p pos, s state, d *trial, c *contest) {
	var near []being
	players := 0
	for i, id := range slices.Concat(d.guests, d.mobs) {
		if e := l.Ents.ByUUID(id); e != nil && e.Removed == entity.Alive && e.Body.Pos.Minus(block.Middle(p)).Squared() <= float64(d.reach*d.reach) {
			if near = append(near, e); i < len(d.guests) {
				players++
			}
		}
	}
	if players == 0 || l.hanging() >= mostOmens {
		return
	}
	stack := l.omenAt(p, s, c.omens)
	if empty(stack) {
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
