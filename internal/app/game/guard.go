package game

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// mayTouch reports whether a player may use and change a block: nobody beyond the border, and only operators near the spawn.
func (g *Game) mayTouch(p *entities.Player, at geom.BlockPos) bool {
	l := g.entities.Level(p.Entity)
	return l != nil && g.land(l).holds(at) && !g.protects(l, p, at)
}

// protects is for the spawn of the first world. Without operators nobody could change anything there, so it stays open then.
func (g *Game) protects(l *tick.Level, p *entities.Player, at geom.BlockPos) bool {
	radius := int64(g.opt.SpawnProtection)
	if radius <= 0 || g.land(l) != g.main() {
		return false
	}
	spawn := g.levels.info.Spawn
	if max(distance(at.X, spawn.X), distance(at.Z, spawn.Z)) > radius {
		return false
	}
	ops := g.opt.Lists.Ops
	if ops == nil || len(ops.All()) == 0 {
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
	l := g.entities.Level(p.body.Entity)
	if l == nil {
		return
	}
	place, at := g.land(l), p.body.Body.Pos
	west, north, east, south := place.edges()
	left := min(at.X-west, east-at.X, at.Z-north, south-at.Z) + place.border.Buffer
	if left < 0 && place.border.Damage > 0 {
		g.entities.Hurt(p.body.Entity, g.entities.Damage("minecraft:outside_border"), float32(max(1, math.Floor(-left*place.border.Damage))))
	}
}

// farthest is how many blocks from the middle the world can end at most.
func (w *World) farthest() float64 {
	if w.Radius <= 0 {
		return borderLimit
	}
	return math.Min(float64(w.Radius), borderLimit)
}

// farthestView is how many chunks beyond the end of the world somebody can see who stands there.
const farthestView = 33

// ends is how many chunks from the middle the land ends that anybody can come to see.
func (l *land) ends() int32 {
	if l.settings.Radius <= 0 {
		return 0
	}
	return int32(l.settings.farthest())>>4 + farthestView
}

// untouchable corrects a client that has used a block it may not touch. It reports false for all others.
func (g *Game) untouchable(p *person, m *in.UseOn) bool {
	if m.Face > geom.East || !g.blocks.Reaches(p.hand, m.Pos) || g.mayTouch(p.body, m.Pos) || g.opensSign(p, m.Pos) {
		return false
	}
	g.showBlock(p, m.Pos)
	g.showBlock(p, block.Next(m.Pos, m.Face))
	p.screen.Resend()
	return true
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
