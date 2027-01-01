package game

import (
	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
)

// haven is the world that a plugin has chosen for those who come back from the dead and have no bed.
type haven struct {
	land *land          // nil for the first world
	near *chunks.Ticket // the chunks around its spawn, so that nobody waits for them. Nil while nobody knows where a new world begins
}

func (r realm) Haven() *tick.Level {
	if l := r.haven.land; l != nil {
		return l.level
	}
	return r.main().level
}

// SetHaven lasts until the server stops or the world is closed.
func (r realm) SetHaven(l *tick.Level) {
	r.leaveHaven()
	if place := r.land(l); place != r.main() && !place.closed {
		r.haven.land = place
		r.holdHaven()
	}
}

// holdHaven has to be called whenever the spawn of a world is another one.
func (g *Game) holdHaven() {
	l := g.haven.land
	if l == nil || l.own != nil && !l.own.Begun {
		return
	}
	at, _ := g.spawnIn(l)
	if g.haven.near == nil {
		g.haven.near = g.chunks.Ticket(l.level, at.Chunk(), spawnView, -1)
		return
	}
	g.haven.near.Move(at.Chunk())
}

func (g *Game) leaveHaven() {
	if g.haven.near != nil {
		g.haven.near.Release()
	}
	g.haven = haven{}
}

// reachHaven calls done once the land is there, or when that takes too long.
func (g *Game) reachHaven(done func(error)) {
	l := g.haven.land
	if l == nil {
		done(nil)
		return
	}
	g.within(g.limits.home, func(done func(error)) {
		ask := func() {
			at, _ := g.spawnIn(l)
			g.chunks.Request(l.level, at.Chunk(), true, done)
		}
		if l.search == nil {
			ask()
			return
		}
		known := l.search.Over()
		go func() {
			<-known
			g.opt.Engine.Post(ask)
		}()
	}, func(error) { done(nil) })
}

// comeback is a place at the spawn of the haven, or of the first world while the land of the haven is missing.
func (g *Game) comeback() entities.Place {
	if l := g.haven.land; l != nil && l.search == nil {
		if at, _ := g.spawnIn(l); l.level.Blocks.Column(at.Chunk()) != nil {
			return g.startIn(l)
		}
	}
	return g.start()
}

// start is a place at the spawn of the first world.
func (g *Game) start() entities.Place { return g.startIn(g.main()) }

func (g *Game) startIn(l *land) entities.Place {
	at, look := g.spawnIn(l)
	return entities.Place{Level: l.level, Pos: g.entities.FindSpawn(l.level, at), Rot: look}
}
