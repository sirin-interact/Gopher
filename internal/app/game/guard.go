package game

import (
	"fmt"
	"math"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// mayTouch reports whether a player may use and change a block: nobody beyond the border, and only operators near the spawn.
func (g *Game) mayTouch(p *entities.Player, at geom.BlockPos) bool {
	l := g.entities.Level(p.Entity)
	return l != nil && g.land(l).holds(at) && !g.protects(l, p, at)
}

// protects is for the spawn of the level. Without operators nobody could change anything there, so it stays open then.
func (g *Game) protects(l *tick.Level, p *entities.Player, at geom.BlockPos) bool {
	radius := int64(g.opt.SpawnProtection)
	if radius <= 0 || g.land(l) != g.spawnLand() {
		return false
	}
	spawn, _ := g.spawnIn(g.land(l))
	if max(distance(at.X, spawn.X), distance(at.Z, spawn.Z)) > radius {
		return false
	}
	ops := g.opt.Lists.Ops
	if ops == nil || ops.Empty() {
		return false
	}
	s := g.sessions.Of(p.ID)
	return s == nil || !s.Operator()
}

func distance(a, b int32) int64 {
	d := int64(a) - int64(b)
	return max(d, -d)
}

// edges returns where the border is now. It never goes beyond the size of the world that the settings allow.
func (l *land) edges() (west, north, east, south float64) {
	b, most := &l.border, l.settings.farthest()
	keep := func(v float64) float64 { return min(max(v, -most), most) }
	half := b.Size / 2
	return keep(b.X - half), keep(b.Z - half), keep(b.X + half), keep(b.Z + half)
}

func (l *land) holds(at geom.BlockPos) bool { return l.within(float64(at.X), float64(at.Z)) }

func (l *land) within(x, z float64) bool {
	west, north, east, south := l.edges()
	return x >= west && x < east && z >= north && z < south
}

// leaves reports whether a step goes through the border. Those who are outside already may go where they want.
func (l *land) leaves(from, to geom.Vec3) bool {
	return !l.within(to.X, to.Z) && l.within(from.X, from.Z)
}

// burnBeyond hurts a player who is outside of the border and farther away from it than the settings of the border forgive.
func (g *Game) burnBeyond(p *person) {
	if damage := g.burns(p); damage > 0 {
		g.entities.Hurt(p.body.Entity, g.entities.Damage("minecraft:outside_border"), damage)
	}
}

// burns returns the damage that somebody takes from the border now.
func (g *Game) burns(p *person) float32 {
	l := g.entities.Level(p.body.Entity)
	if l == nil {
		return 0
	}
	place, at := g.land(l), p.body.Body.Pos
	west, north, east, south := place.edges()
	left := min(at.X-west, east-at.X, at.Z-north, south-at.Z) + place.border.Buffer
	if left < 0 && place.border.Damage > 0 {
		return float32(max(1, math.Floor(-left*place.border.Damage)))
	}
	return 0
}

// farthest is how many blocks from the middle the world can end at most.
func (w *World) farthest() float64 {
	if w.Radius <= 0 {
		return borderLimit
	}
	return math.Min(float64(w.Radius), borderLimit)
}

// untouchable corrects a client that has used a block it may not touch. It reports false for all others.
func (g *Game) untouchable(p *person, m *in.UseOn) bool {
	if m.Face > geom.East || !g.blocks.Reaches(p.hand, m.Pos) || g.mayTouch(p.body, m.Pos) || g.opensSign(p, m.Pos) {
		return false
	}
	g.saysNo(p, m.Pos, true)
	g.showBlock(p, m.Pos)
	g.showBlock(p, block.Next(m.Pos, m.Face))
	p.screen.Resend()
	return true
}

// undiggable tells somebody who begins to dig near the spawn why nothing comes of it. It reports false when there is nothing to tell.
func (g *Game) undiggable(p *person, at geom.BlockPos) bool {
	return g.blocks.Reaches(p.hand, at) && g.saysNo(p, at, false)
}

// saysNo tells a player why it may not click a block or dig it. It reports false when the player may, or when the game has no words for it, as up to 1.21.11.
func (g *Game) saysNo(p *person, at geom.BlockPos, clicks bool) bool {
	l := g.entities.Level(p.body.Entity)
	switch {
	case l == nil || g.data.Version.Protocol < protocol26_1:
		return false
	case g.protects(l, p.body, at):
		p.body.Tell(refusal("build.spawn_protection", nbt.NewList(nbt.String, fmt.Sprintf("%d, %d, %d", at.X, at.Y, at.Z))), true)
	case clicks && !g.land(l).holds(at): // the game calls that too high
		p.body.Tell(refusal("build.tooHigh", nbt.NewList(nbt.Int, l.Dim.MinY+l.Dim.Height()-1)), true)
	default:
		return false
	}
	return true
}

func refusal(word string, with *nbt.List) text.Text {
	c := nbt.NewCompound().Put("translate", word).Put("color", "red")
	if with != nil {
		c.Put("with", with)
	}
	return text.Text{Value: c}
}

// opensSign is an exception that the settings can make for signs near the spawn.
func (g *Game) opensSign(p *person, at geom.BlockPos) bool {
	l := g.entities.Level(p.body.Entity)
	return g.land(l).settings.OpenSigns && g.land(l).holds(at) && g.blocks.IsSign(l, at)
}

// spares reports whether a player must leave alone what hangs on the blocks near the spawn.
func (g *Game) spares(p *person, e *entity.Entity) bool {
	return g.data.Entities[e.Type].Is("BlockAttachedEntity") && !g.mayTouch(p.body, block.At(e.Body.Pos))
}
