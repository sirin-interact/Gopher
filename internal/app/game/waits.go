package game

import (
	"context"
	"errors"
	"time"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	firstWord = 20 // ticks until somebody who waits for land is told so
	nextWord  = 40 // before the last one has faded
)

// limits are how long somebody waits for land that has to be read, made or upgraded.
type limits struct {
	arrival time.Duration // after which players join without it, although plugins may hold up everybody then
	home    time.Duration // after which the dead come back at the spawn of the world
	passage time.Duration // behind a portal; the first land after a while also has to wait for the start of Minecraft's own code
	command time.Duration // while everything stands still
}

var usualLimits = limits{arrival: 40 * time.Second, home: 40 * time.Second, passage: 2 * time.Minute, command: 8 * time.Second}

var (
	noLand   = text.Plain("The land behind this portal cannot be made at the moment.")
	lateLand = text.Plain("The land behind this portal is not ready yet. Please try again in a moment.")
)

// within calls done with what start passes on, or with chunks.ErrLate when that takes too long.
func (g *Game) within(limit time.Duration, start func(done func(error)), done func(error)) {
	over := false
	var clock *time.Timer
	end := func(err error) {
		if !over {
			over = true
			clock.Stop()
			done(err)
		}
	}
	clock = time.AfterFunc(limit, func() { g.opt.Engine.Post(func() { end(chunks.ErrLate) }) })
	start(end)
}

// open loads the chunk where an entity is about to appear. Nobody moves or saves what is outside of the loaded chunks.
func (g *Game) open(l *tick.Level, at geom.Vec3) error {
	ctx, cancel := context.WithTimeout(context.Background(), g.limits.command)
	defer cancel()
	_, err := g.chunks.Load(ctx, l, entity.ChunkAt(at), true)
	return err
}

// fetch loads chunks for a command that goes on later. They stay until release is called.
func (g *Game) fetch(l *tick.Level, at []geom.ChunkPos, done func(error)) (release func()) {
	tickets := make([]*chunks.Ticket, len(at))
	g.within(g.limits.passage, func(done func(error)) {
		var errs []error
		open := len(at) + 1
		one := func(err error) {
			errs = append(errs, err)
			if open--; open == 0 {
				done(errors.Join(errs...))
			}
		}
		for i, p := range at {
			tickets[i] = g.chunks.Ticket(l, p, 0, -1)
			g.chunks.Request(l, p, true, one)
		}
		g.opt.Engine.Post(func() { one(nil) }) // nobody is ready for an answer at once
	}, done)
	return func() {
		for _, t := range tickets {
			t.Release()
		}
	}
}

// Approach is reachHome for somebody who is about to join.
func (g bodies) Approach(at session.Place, done func()) {
	g.within(g.limits.arrival, func(done func(error)) { g.chunks.Request(at.Level, entity.ChunkAt(at.Pos), true, done) }, func(error) { done() })
}

// reachHome calls done once the land around the home of a player is there or cannot be had. A bed or an anchor without land is forgotten.
func (g *Game) reachHome(p *entities.Player, done func(error)) {
	home := p.Home
	if home != nil {
		for l := range g.all() {
			if l.dim.Key == home.Dim && l.level != nil {
				g.within(g.limits.home, func(done func(error)) { g.chunks.Request(l.level, home.Pos.Chunk(), home.Forced, done) }, func(err error) {
					if errors.Is(err, chunks.ErrAbsent) && p.Home == home {
						g.entities.SetHome(p, nil, entities.HomeIsGone)
					}
					done(err)
				})
				return
			}
		}
	}
	done(nil)
}

// raise is respawn for a plugin, which goes on with somebody who is back. So it waits for the land.
func (g *Game) raise(p *entities.Player) {
	l, at := g.haven.land, geom.ChunkPos{}
	if home := p.Home; home != nil {
		l = nil
		for x := range g.all() {
			if x.dim.Key == home.Dim {
				l, at = x, home.Pos.Chunk()
			}
		}
	} else if l != nil {
		spawn, _ := g.spawnIn(l)
		at = spawn.Chunk()
	}
	if l != nil && l.level != nil && l.search == nil {
		ctx, cancel := context.WithTimeout(context.Background(), g.limits.command)
		_, _ = g.chunks.Load(ctx, l.level, at, p.Home == nil || p.Home.Forced)
		cancel()
	}
	if who := g.personOf(p.Entity); who != nil && who.session != nil {
		g.respawn(who)
	}
}

// comfort tells those who wait for land that it is on its way.
func (g *Game) comfort() {
	if len(g.returning) == 0 && len(g.portals.by) == 0 {
		return // as in most ticks
	}
	for _, p := range g.people {
		since, waits := g.returning[p.body.ID]
		if x := g.portals.by[p.body.ID]; !waits && x != nil && x.away && (p.session.Held() || x.last+leftPortal >= g.thisTick()) {
			since, waits = x.since, true
		}
		if passed := g.thisTick() - since; waits && passed >= firstWord && (passed-firstWord)%nextWord == 0 {
			p.body.Tell(translated("multiplayer.downloadingTerrain"), true)
		}
	}
}

// refuse tells somebody why a portal leads nowhere.
func (g *Game) refuse(e *entity.Entity, err error) {
	p, ok := e.Logic.(*entities.Player)
	switch {
	case !ok || err == nil:
	case errors.Is(err, chunks.ErrLate):
		p.Tell(lateLand, true)
	default:
		p.Tell(noLand, true)
	}
}

// leadsNowhere tells spectators, who travel by a click, that there is no other side.
func leadsNowhere(e *entity.Entity) {
	if clicksPortals(e) {
		e.Logic.(*entities.Player).Tell(refusal("spectator.cannot_teleport", nil), true)
	}
}

const sentBack = "UNKNOWN" // the API has no word for it

// putBack lets go of somebody who has waited in a portal, on firm ground because there may be lava below it.
func (g *Game) putBack(p *person, portal geom.BlockPos) {
	l := p.session.Level()
	for far := range int32(3) {
		for _, way := range [...]geom.BlockPos{{X: far}, {X: -far}, {Z: far}, {Z: -far}} {
			from := geom.BlockPos{X: portal.X + way.X, Y: portal.Y, Z: portal.Z + way.Z}
			at, _, ok := g.entities.BesideAnchor(l.Index, from)
			if spot := from.Foot(); ok && (at.X != spot.X || at.Z != spot.Z) { // else there is nothing beside it
				p.session.Teleport(session.Place{Level: l, Pos: at, Rot: p.body.Body.Rot}, sentBack)
				return
			}
		}
	}
	p.session.Put()
}
