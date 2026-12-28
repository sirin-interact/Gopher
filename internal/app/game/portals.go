package game

import (
	"cmp"
	"context"
	"errors"
	"math"
	"slices"
	"time"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	theNether key.Key = "minecraft:the_nether"

	coolThings   = 300 // ticks until something can use a portal again
	coolPlayers  = 10
	retryPortal  = 100 // ticks after nothing was found behind a portal
	forgetPortal = 40
	netherReach  = 16
	searchLimit  = 10 * time.Second
	arrivalYaw   = 90
	mostSunk     = 0.5
	strayed      = 8 // blocks from a portal from which on it does not take somebody away any more
)

// passage is what the game knows of an entity that is in a portal or has just left one.
type passage struct {
	last  uint64     // tick in which it was in the portal
	ticks int32      // in a row
	rests uint64     // tick until which no portal works for it
	away  bool       // somebody looks for the other side
	hold  *geom.Vec3 // where a player waits for the End meanwhile, because there may be lava below the portal
}

type portals struct {
	by map[entity.ID]*passage
	// known are the portals that somebody has come through, which may be in chunks that are not loaded now.
	known map[int16][]geom.BlockPos
	// searches are those in the files that are on the way, and who waits for each of them.
	searches map[search][]func(at geom.BlockPos, found bool)
}

// search is what somebody looks for in the files. A crowd in a portal needs only one.
type search struct {
	level    *tick.Level
	middle   geom.ChunkPos
	distance int32
}

// InPortal is told in every tick in which an entity touches a portal.
func (o others) InPortal(e *entity.Entity, at blocks.Place) {
	if e.Vehicle != 0 || len(e.Riders) > 0 || e.Removed != entity.Alive {
		return
	}
	g := o.Game
	if g.portals.by == nil {
		g.portals.by = map[entity.ID]*passage{}
	}
	x := g.portals.by[e.ID]
	if x == nil {
		x = &passage{}
		g.portals.by[e.ID] = x
	}
	if x.last == g.thisTick() || x.away {
		return
	}
	if x.last+1 != g.thisTick() {
		x.ticks = 0
	}
	x.last = g.thisTick()
	p, isPlayer := e.Logic.(*entities.Player)
	if x.rests > g.thisTick() {
		if x.rests = g.thisTick() + coolThings; isPlayer {
			x.rests = g.thisTick() + coolPlayers
		}
		return
	}
	nether := g.data.BlockOf(at.State).Class == "NetherPortalBlock"
	if x.ticks++; nether && isPlayer {
		wait := key.Key("minecraft:players_nether_portal_default_delay")
		if p.Abilities.Invulnerable {
			wait = "minecraft:players_nether_portal_creative_delay"
		}
		if x.ticks < max((rules{g}).Rule(at.Level, wait), 1) {
			return
		}
	}
	x.away = true
	id, from := e.ID, at
	// The world must not change while blocks are looked at.
	g.leaving = append(g.leaving, func() { g.enterPortal(id, from, nether) })
}

// turnPortals sends those on their way who have been in a portal for long enough, and lets the blocks around players feel them.
func (g *Game) turnPortals(*tick.Tick) {
	for _, p := range g.people {
		if p.alive() && !p.Spectator() && p.session != nil && !p.session.Gone() {
			g.holdUp(p)
			g.blocks.Inside(g.entities.Level(p.body.Entity), p.body.Entity)
		}
	}
	list := g.leaving
	g.leaving = nil
	for _, leave := range list {
		leave()
	}
	if g.now%forgetPortal == 0 {
		for id, x := range g.portals.by {
			if !x.away && x.last+forgetPortal < g.now && x.rests < g.now {
				delete(g.portals.by, id)
			}
		}
	}
}

// holdUp keeps somebody from falling through a portal while the End is loaded.
func (g *Game) holdUp(p *person) {
	x := g.portals.by[p.body.ID]
	if x == nil || !x.away || x.hold == nil || astray(p.body.Entity, block.At(*x.hold)) || p.body.Body.Pos.Y > x.hold.Y-mostSunk {
		return
	}
	g.entities.Move(p.body.Entity, entities.Place{Level: g.entities.Level(p.body.Entity), Pos: *x.hold, Rot: p.body.Body.Rot})
	p.session.Put()
}

// otherSide returns the dimension behind a portal, or nil.
func (g *Game) otherSide(l *tick.Level, nether bool) *land {
	to := overworld
	switch {
	case nether && l.Dim.Key != theNether:
		to = theNether
	case !nether && l.Dim.Key != theEnd:
		to = theEnd
	}
	for _, other := range g.lands {
		if other.dim.Key == to && other.level != nil {
			return other
		}
	}
	return nil
}

// enterPortal finds out where a portal leads.
func (g *Game) enterPortal(id entity.ID, at blocks.Place, nether bool) {
	x := g.portals.by[id]
	stay := func() {
		if x != nil {
			x.away, x.rests = false, g.thisTick()+retryPortal
		}
	}
	e, to := at.Level.Ents.ByID(id), g.otherSide(at.Level, nether)
	if e == nil || to == nil {
		stay()
		return
	}
	if !nether {
		g.throughEnd(e, at.Pos, to, stay)
		return
	}
	scale := cmp.Or(at.Level.Dim.Coord, 1) / cmp.Or(to.dim.Coord, 1)
	half := to.border.Size/2 - 16
	near := geom.Vec3{
		X: min(max(e.Body.Pos.X*scale, to.border.X-half), to.border.X+half), Y: e.Body.Pos.Y, Z: min(max(e.Body.Pos.Z*scale, to.border.Z-half), to.border.Z+half),
	}
	way := plugapi.Passage{To: entities.Place{Level: to.level, Pos: near, Rot: e.Body.Rot}, Create: true, Search: int32(g.opt.World(to.dim.Key).PortalSearch)}
	if to.dim.Key == theNether {
		way.Search = min(way.Search, netherReach)
	}
	if p, ok := e.Logic.(*entities.Player); ok && g.api != nil && !g.api.Porting(p, &way, entities.ThroughNether) {
		stay()
		return
	}
	_, alongX, _, _ := g.blocks.PortalAt(at.Level, at.Pos)
	g.seekPortal(way, func(found *geom.BlockPos, err error) {
		e := at.Level.Ents.ByID(id)
		if found == nil && err == nil { // somebody else may have built one meanwhile
			if near, ok := g.blocks.FindPortal(way.To.Level, block.At(way.To.Pos), way.Search); ok {
				found = &near
			}
		}
		if x.away = false; e == nil || astray(e, at.Pos) || err != nil || found == nil && !way.Create {
			if stay(); err != nil {
				g.log.Warnf("Nothing is behind the portal at %d %d %d: %v", at.Pos.X, at.Pos.Y, at.Pos.Z, err)
			}
			return
		}
		if found == nil {
			axis := block.AxisZ
			if alongX {
				axis = block.AxisX
			}
			made, ok := g.blocks.MakePortal(way.To.Level, block.At(way.To.Pos), axis)
			if !ok {
				stay()
				return
			}
			found = &made
		}
		g.comeOut(e, at.Pos, way.To.Level, *found, x)
	})
}

// astray reports whether somebody has been taken away from a portal while the other side was looked for.
func astray(e *entity.Entity, portal geom.BlockPos) bool {
	return math.Hypot(e.Body.Pos.X-float64(portal.X)-0.5, e.Body.Pos.Z-float64(portal.Z)-0.5) > strayed
}

// seekPortal looks for the closest portal around a place and calls done when its chunk is loaded, or those where one can be built.
func (g *Game) seekPortal(way plugapi.Passage, done func(*geom.BlockPos, error)) {
	l, near := way.To.Level, block.At(way.To.Pos)
	arrive := func(at geom.BlockPos) {
		g.withChunks(l, at.Chunk(), 1, func(err error) {
			if _, _, _, ok := g.blocks.PortalAt(l, at); err == nil && !ok {
				// It is known or in a file, but no longer in the world. The next search does not find it again.
				g.forget(l, at)
				g.seekPortal(way, done)
				return
			}
			done(&at, err)
		})
	}
	if at, ok := g.blocks.FindPortal(l, near, way.Search); ok {
		arrive(at)
		return
	}
	var best *geom.BlockPos
	for _, at := range g.portals.known[l.Index] {
		if max(abs(at.X-near.X), abs(at.Z-near.Z)) <= way.Search && (best == nil || apart(at, near) < apart(*best, near)) && l.Blocks.Column(at.Chunk()) == nil {
			best = &at
		}
	}
	if best != nil {
		arrive(*best)
		return
	}
	what := search{l, near.Chunk(), way.Search}
	waiting, begun := g.portals.searches[what]
	if g.portals.searches == nil {
		g.portals.searches = map[search][]func(geom.BlockPos, bool){}
	}
	g.portals.searches[what] = append(waiting, func(at geom.BlockPos, found bool) {
		if found {
			arrive(at)
		} else {
			g.withChunks(l, near.Chunk(), 1, func(err error) { done(nil, err) })
		}
	})
	if begun {
		return
	}
	go func() {
		at, ok := g.searchFiles(l, near, way.Search)
		g.opt.Engine.Post(func() {
			waiting := g.portals.searches[what]
			delete(g.portals.searches, what)
			for _, tell := range waiting {
				tell(at, ok)
			}
		})
	}()
}

func abs(v int32) int32 { return max(v, -v) }

func apart(a, b geom.BlockPos) int64 {
	x, y, z := int64(a.X-b.X), int64(a.Y-b.Y), int64(a.Z-b.Z)
	return x*x + y*y + z*z
}

// searchFiles looks for portals in chunks that are not loaded. It runs on a goroutine of its own.
func (g *Game) searchFiles(l *tick.Level, near geom.BlockPos, distance int32) (best geom.BlockPos, found bool) {
	ctx, cancel := context.WithTimeout(context.Background(), searchLimit)
	defer cancel()
	from, to := geom.BlockPos{X: near.X - distance, Z: near.Z - distance}.Chunk(), geom.BlockPos{X: near.X + distance, Z: near.Z + distance}.Chunk()
	for z := from.Z; z <= to.Z; z++ {
		for x := from.X; x <= to.X; x++ {
			c, err := g.chunks.Peek(ctx, l, geom.ChunkPos{X: x, Z: z}, false)
			if err != nil {
				if ctx.Err() != nil {
					return best, found
				}
				continue
			}
			if c.Status == world.Full {
				g.blocks.PortalsIn(l, c, func(at geom.BlockPos) {
					if max(abs(at.X-near.X), abs(at.Z-near.Z)) <= distance && (!found || apart(at, near) < apart(best, near)) {
						best, found = at, true
					}
				})
			}
			c.Release()
		}
	}
	return best, found
}

// withChunks calls done on the tick goroutine once the chunks around a place are loaded, or one of them cannot be.
func (g *Game) withChunks(l *tick.Level, middle geom.ChunkPos, radius int32, done func(error)) {
	side := 2*radius + 1
	left, failure := side*side, error(nil)
	for z := -radius; z <= radius; z++ {
		for x := -radius; x <= radius; x++ {
			g.chunks.Request(l, geom.ChunkPos{X: middle.X + x, Z: middle.Z + z}, true, func(err error) {
				failure = errors.Join(failure, err)
				if left--; left == 0 {
					done(failure)
				}
			})
		}
	}
}

// comeOut puts an entity into the portal on the other side, at the same place as in the one it has entered.
func (g *Game) comeOut(e *entity.Entity, in geom.BlockPos, l *tick.Level, found geom.BlockPos, x *passage) {
	from := g.entities.Level(e)
	corner, alongX, width, ok := g.blocks.PortalAt(l, found)
	if !ok {
		return
	}
	was, wasAlongX, wasWidth, whole := g.blocks.PortalAt(from, in)
	across := e.Body.Pos.Z - float64(was.Z)
	if wasAlongX {
		across = e.Body.Pos.X - float64(was.X)
	}
	room := float64(e.Body.Size.Width) / 2
	place := float64(width) / 2
	if free, wide := float64(wasWidth)-2*room, float64(width)-2*room; free > 0 && wide > 0 {
		place = room + min(max((across-room)/free, 0), 1)*wide
	}
	at, rot := geom.Vec3{X: float64(corner.X) + 0.5, Y: float64(corner.Y), Z: float64(corner.Z) + place}, e.Body.Rot
	if alongX {
		at.X, at.Z = float64(corner.X)+place, float64(corner.Z)+0.5
	}
	if alongX != wasAlongX {
		rot.Yaw += 90
	}
	if g.portals.known == nil {
		g.portals.known = map[int16][]geom.BlockPos{}
	}
	if whole {
		g.remember(from, was)
	}
	g.remember(l, corner)
	g.arrive(e, entities.Place{Level: l, Pos: at, Rot: rot}, entities.ThroughNether, x)
}

const mostKnown = 1024 // portals of a dimension

func (g *Game) remember(l *tick.Level, at geom.BlockPos) {
	list := g.portals.known[l.Index]
	if slices.Contains(list, at) {
		return
	}
	if len(list) >= mostKnown {
		list = slices.Delete(list, 0, 1)
	}
	g.portals.known[l.Index] = append(list, at)
}

func (g *Game) forget(l *tick.Level, at geom.BlockPos) {
	if list := g.portals.known[l.Index]; slices.Contains(list, at) {
		g.portals.known[l.Index] = slices.DeleteFunc(list, func(p geom.BlockPos) bool { return p == at })
	}
}

// arrive lets an entity appear on the other side. Everything but a player is a new entity there.
func (g *Game) arrive(e *entity.Entity, to entities.Place, cause string, x *passage) {
	id := e.ID
	delete(g.portals.by, id)
	now := g.entities.Teleport(e, to, cause)
	if now == nil {
		x.rests = g.thisTick() + retryPortal
		g.portals.by[id] = x
		return
	}
	*x = passage{rests: g.thisTick() + coolThings}
	if p := g.personOf(now); p != nil {
		x.rests = g.thisTick() + coolPlayers
		if event, ok := g.data.LevelEvents["SOUND_PORTAL_TRAVEL"]; ok {
			p.Send(&out.WorldEvent{Code: event})
		}
	} else {
		g.blocks.Track(to.Level, now)
	}
	g.portals.by[now.ID] = x
}

// throughEnd leads to the platform in the End, and from there back home.
func (g *Game) throughEnd(e *entity.Entity, in geom.BlockPos, to *land, stay func()) {
	id, from, x := e.ID, g.entities.Level(e), g.portals.by[e.ID]
	place := entities.Place{Level: to.level, Rot: geom.Rot{Yaw: arrivalYaw}}
	middle := block.At(geom.Vec3{X: 100, Y: 49})
	p, isPlayer := e.Logic.(*entities.Player)
	if to.dim.Key != theEnd {
		middle = g.levels.info.Spawn
	} else if isPlayer {
		hold := e.Body.Pos
		x.hold = &hold
	}
	g.withChunks(to.level, middle.Chunk(), 1, func(err error) {
		e := from.Ents.ByID(id)
		if x.away, x.hold = false, nil; e == nil || astray(e, in) || err != nil {
			if stay(); err != nil {
				g.log.Warnf("Nothing is behind the end portal: %v", err)
			}
			return
		}
		if to.dim.Key == theEnd {
			at := g.blocks.EndPlatform(to.level)
			place.Pos = geom.Vec3{X: float64(at.X) + 0.5, Y: float64(at.Y), Z: float64(at.Z) + 0.5}
		} else if place = g.start(); isPlayer {
			if home, ok := g.home(p, false); ok {
				place = home
			}
		}
		if isPlayer && g.api != nil {
			way := plugapi.Passage{To: place}
			if !g.api.Porting(p, &way, entities.ThroughEnd) || e.Removed != entity.Alive || math.IsNaN(way.To.Pos.X) {
				stay()
				return
			}
			place = way.To
		}
		g.arrive(e, place, entities.ThroughEnd, x)
	})
}
