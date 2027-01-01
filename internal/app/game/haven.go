package game

import (
	"cmp"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// havenName is where level.dat names the haven, also on Paper.
const havenName = "paperSpawnDimension"

// haven is the world that a plugin has chosen for those who come back from the dead and have no bed.
type haven struct {
	land *land          // nil for the dimension with the spawn of the level
	near *chunks.Ticket // the chunks around its spawn, so that nobody waits for them. Nil while nobody knows where a new world begins
}

func (r realm) Haven() *tick.Level {
	return cmp.Or(r.haven.land, r.spawnLand()).level
}

// SetHaven lasts until a plugin chooses another world. While the world is closed or not open yet, the first one takes its place.
func (r realm) SetHaven(l *tick.Level) {
	place := r.land(l)
	if r.levels.info.Raw == nil {
		r.levels.info.Raw = nbt.NewCompound()
	}
	r.levels.info.Raw.Put(havenName, string(place.dim.Key))
	r.recallHaven(place)
}

// recallHaven has to be called for a world that is open now. It may be the one that a plugin has chosen before.
func (g *Game) recallHaven(l *land) {
	if name, _ := g.levels.info.Raw.String(havenName); name != string(l.dim.Key) {
		return
	}
	g.leaveHaven()
	if l != g.main() && l.level != nil && !l.closed {
		g.haven.land = l
		g.holdHaven()
	}
}

// holdHaven has to be called whenever the spawn of a world is another one.
func (g *Game) holdHaven() {
	l := g.haven.land
	if l == nil || l.own != nil && !l.own.Begun {
		return
	}
	if g.seekSpawn(l); l.search != nil {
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

// comeback is a place at the spawn of the haven, or of the level while the land of the haven is missing.
func (g *Game) comeback() entities.Place {
	if l := g.haven.land; l != nil && l.search == nil {
		if at, _ := g.spawnIn(l); l.level.Blocks.Column(at.Chunk()) != nil {
			return g.startIn(l)
		}
	}
	return g.start()
}

// debut is where new players begin: since 26.1 in the haven, too.
func (g *Game) debut() entities.Place {
	if g.data.Version.Protocol >= protocol26_1 {
		return g.comeback()
	}
	return g.start()
}

// start is a place at the spawn of the level.
func (g *Game) start() entities.Place { return g.startIn(g.spawnLand()) }

// startIn is somewhere around the spawn of a world, or exactly there while adventure is the mode of new players.
func (g *Game) startIn(l *land) entities.Place {
	at, look := g.spawnIn(l)
	find := g.entities.FindSpawn
	if entities.Mode(g.opt.Mode) == entities.Adventure {
		find = g.entities.SpawnAt
	}
	return entities.Place{Level: l.level, Pos: find(l.level, at), Rot: look}
}

// roofAt is where things end that come to the spawn of the level: on top of everything there, leaves aside.
func (g *Game) roofAt() entities.Place {
	l := g.spawnLand()
	at, look := g.spawnIn(l)
	to := entities.Place{Level: l.level, Pos: at.Foot(), Rot: look}
	if c := l.level.Blocks.Column(at.Chunk()); c != nil {
		to.Pos.Y = float64(c.Height(world.MotionBlockingNoLeaves, at.X, at.Z))
	}
	return to
}
