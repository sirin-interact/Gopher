package game

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Bits of the flags that all entities share.
const (
	bitSneaking  = 1
	bitSprinting = 3
	bitSwimming  = 4
	bitGliding   = 7
)

const (
	perBlock  = 100 // centimetres
	hoverStep = 25  // centimetres in one tick from which on somebody in the air flies
)

// travelled counts the way of a player by how it moved. before is where it was.
func (p *person) travelled(before *entity.Body) {
	b, now := p.body, &p.body.Body
	d := geom.Vec3{X: now.Pos.X - before.Pos.X, Y: now.Pos.Y - before.Pos.Y, Z: now.Pos.Z - before.Pos.Z}
	if before.OnGround && !now.OnGround && d.Y > 0 {
		p.went(jumps, 1)
	}
	if b.Vehicle != 0 {
		return
	}
	flags, water := p.game.sharedFlags, b.Fluids()
	flat := math.Hypot(d.X, d.Z)
	how, far := walks, flat
	switch {
	case b.Flag(flags, bitSwimming):
		how, far = swims, math.Hypot(flat, d.Y)
	case water.EyesWet:
		how, far = dives, math.Hypot(flat, d.Y)
	case water.Water > 0:
		how = wades
	case p.climbs():
		how, far = climbs, max(d.Y, 0)
	case now.OnGround && b.Flag(flags, bitSprinting):
		how = sprints
	case now.OnGround && b.Flag(flags, bitSneaking):
		how = crouches
	case now.OnGround:
	case b.Flag(flags, bitGliding):
		how, far = glides, math.Hypot(flat, d.Y)
	case flat*perBlock <= hoverStep:
		return
	default:
		how = flies
	}
	if n := uint64(math.Round(far * perBlock)); n > 0 {
		p.went(how, n)
	}
}

func (p *person) climbs() bool {
	s, ok := p.session.Level().Blocks.Get(block.At(p.body.Body.Pos))
	return ok && p.game.data.Tagged("minecraft:block", "minecraft:climbable", p.game.data.States[s].Block)
}

// countItems is about the stack of a dropped item without the part that stays behind.
func (g *Game) countItems(who *entity.Entity, dropped *entity.Entity, kind key.Key, less int32) {
	p, x := g.personOf(who), dropped.Logic.(*entities.Item)
	if n := x.Stack.Count - less; p != nil && !x.Stack.Empty() && n > 0 {
		p.count(kind, g.data.Items[x.Stack.Item].Key, uint64(n))
	}
}

func (f factions) Dropping(p *entities.Player, dropped *entity.Entity) bool {
	if !f.Listener.Dropping(p, dropped) {
		return false
	}
	if who := f.game.personOf(p.Entity); who != nil {
		who.count(custom, "minecraft:drop", 1)
	}
	f.game.countItems(p.Entity, dropped, "minecraft:dropped", 0)
	return true
}

func (f factions) Picking(e, dropped *entity.Entity, left int32) bool {
	if !f.Listener.Picking(e, dropped, left) {
		return false
	}
	f.game.countItems(e, dropped, "minecraft:picked_up", left)
	return true
}

func (f factions) Fishing(p *entities.Player, c *entities.Catch) bool {
	if !f.Listener.Fishing(p, c) {
		return false
	}
	if who := f.game.personOf(p.Entity); who != nil && c.State == entities.CaughtFish {
		if it := c.Got.Logic.(*entities.Item); f.game.data.Tagged("minecraft:item", "minecraft:fishes", it.Stack.Item) {
			who.count(custom, "minecraft:fish_caught", 1)
		}
	}
	return true
}
