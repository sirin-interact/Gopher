package game

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/blocks/bind"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/progress"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	coolThings   = 300 // ticks until something can use a portal again
	coolVehicles = 10
	coolPlayers  = 10
	coolShots    = 2
	retryPortal  = 100 // ticks after nothing was found behind a portal
	forgetPortal = 40
	leftPortal   = 2 // ticks without a touch after which a player has gone out again
	netherScale  = 8
	searchLimit  = time.Minute
	searchers    = 16 // chunks that are looked at together
	arrivalYaw   = 90
)

// passage is what the game knows of an entity that is in a portal or has just left one.
type passage struct {
	last  uint64 // tick in which it was in the portal
	ticks int32  // in a row
	rests uint64 // tick until which no portal works for it
	came  int32  // its age in the first tick on this side, which may be long after it has come, when the land does not run yet
	away  bool   // somebody looks for the other side
	since uint64 // the tick in which that began

	homeward bool // out of the End to where a player lives, which is no portal for plugins
	credits  bool // it has just seen them
}

type portals struct {
	by map[entity.ID]*passage
	// known are the portals that somebody has come through, which may be in chunks that are not loaded now.
	known map[int16][]geom.BlockPos
	// searches are those in files, which many things in one portal share. They stay for a while when they were in vain.
	searches map[searchKey]*search
	// opening are the gateways whose other end somebody looks for, with those who wait for it.
	opening map[gate][]func(error)
}

type searchKey struct {
	level    int16
	at       geom.ChunkPos
	distance int32
}

type search struct {
	waiting []func(at geom.BlockPos, ok bool, err error)
	over    bool
	until   uint64 // tick until which nobody has to look again
	err     error
}

// InPortal is told in every tick in which an entity touches a portal.
func (o others) InPortal(e *entity.Entity, at blocks.Place) {
	g := o.Game
	if e.Vehicle != 0 || e.Removed != entity.Alive || g.encounters.Stays(e) {
		return
	}
	if g.portals.by == nil {
		g.portals.by = map[entity.ID]*passage{}
	}
	x := g.portals.by[e.ID]
	if x == nil {
		x = &passage{}
		g.portals.by[e.ID] = x
	}
	if x.last == g.thisTick() {
		return
	}
	if x.away {
		x.last = g.thisTick()
		return
	}
	if x.last+1 != g.thisTick() {
		x.ticks = 0
	}
	x.last = g.thisTick()
	p, isPlayer := e.Logic.(*entities.Player)
	clicks := clicksPortals(e)
	if (x.rests > g.thisTick() || x.came > 0 && e.Age == x.came) && !clicks {
		x.rests = g.thisTick() + coolingOf(e)
		return
	}
	if !clicks && g.blocks.GatewayRests(at.Level, at.Pos) {
		return
	}
	nether := g.data.BlockOf(at.State).Class == "NetherPortalBlock"
	if x.ticks++; nether && isPlayer && !clicks {
		wait := key.Key("minecraft:players_nether_portal_default_delay")
		if p.Abilities.Invulnerable {
			wait = "minecraft:players_nether_portal_creative_delay"
		}
		if x.ticks < max((rules{g}).Rule(at.Level, wait), 1) {
			return
		}
	}
	x.away, x.since = true, g.thisTick()
	id, from := e.ID, at
	// The world must not change while blocks are looked at.
	g.leaving = append(g.leaving, func() { g.enterPortal(id, from, nether) })
}

// clicksPortals reports whether somebody travels by a click. That needs no waiting, and it does not matter where they are afterwards.
func clicksPortals(e *entity.Entity) bool {
	p, ok := e.Logic.(*entities.Player)
	return ok && p.Mode == entities.Spectator
}

// coolingOf is how many ticks no portal works for somebody who has just come out of one.
func coolingOf(e *entity.Entity) uint64 {
	switch e.Logic.(type) {
	case *entities.Player:
		return coolPlayers
	case *entities.Cart, *entities.Boat:
		return coolVehicles
	case *entities.Projectile:
		return coolShots
	}
	return coolThings
}

// doorways is the system that lets the blocks around players feel them, and then sends those on their way who have been in a portal
// for long enough.
type doorways struct{ *Game }

func (doorways) Name() string { return "portals" }

func (g doorways) Items(*tick.Tick) int { return g.shareOut() }

func (g doorways) Ahead(_ *tick.Tick, _, item int) {
	g.each(item, func(p *person) bool {
		return !p.mayEnter() || !g.blocks.Stirs(g.entities.Level(p.body.Entity), p.body.Body.Box())
	})
}

func (p *person) mayEnter() bool {
	return p.alive() && !p.Spectator() && p.session != nil && !p.session.Gone()
}

func (g doorways) Run(*tick.Tick) {
	for i, p := range g.turn {
		if !g.quiet[i] && p.mayEnter() {
			g.blocks.Inside(g.entities.Level(p.body.Entity), p.body.Entity)
		}
	}
	g.blocks.EndTick()
	list := g.leaving
	g.leaving = nil
	for _, leave := range list {
		leave()
	}
	g.comfort()
	if g.now%forgetPortal == 0 {
		maps.DeleteFunc(g.portals.searches, func(_ searchKey, s *search) bool { return s.over && s.until <= g.now })
		for id, x := range g.portals.by {
			if !x.away && x.last+forgetPortal < g.now && x.rests+coolThings < g.now {
				delete(g.portals.by, id)
			}
		}
	}
}

// otherSide returns the dimension behind a portal, or nil.
func (g *Game) otherSide(l *tick.Level, nether bool) *land {
	to, from := overworld, g.land(l).kind
	switch {
	case nether && from != theNether:
		to = theNether
	case !nether && from != theEnd:
		to = theEnd
	case !nether:
		return g.spawnLand()
	}
	for other := range g.all() {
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
	if x != nil {
		x.homeward, x.credits = false, false
	}
	e := at.Level.Ents.ByID(id)
	if e != nil {
		if p, ok := e.Logic.(*entities.Player); ok && !clicksPortals(e) {
			g.progress.Happened(p, "minecraft:enter_block", progress.Happening{At: &at.Pos, State: &at.State})
		}
	}
	if e != nil && g.data.BlockOf(at.State).Class == "EndGatewayBlock" {
		g.throughGateway(e, at, stay)
		return
	}
	to := g.otherSide(at.Level, nether)
	if nether && e != nil && g.api != nil {
		var there *tick.Level
		if to != nil {
			there = to.level
		}
		next, ok := g.api.Readying(e, bind.NetherPortal, there)
		if !ok || next == nil || e.Removed != entity.Alive {
			stay()
			return
		}
		if next != there {
			to = g.land(next)
		}
	}
	if e == nil || to == nil || nether && to.dim.Key == theNether && !(rules{g}).on(at.Level, "minecraft:allow_entering_nether_using_portals") {
		if e != nil {
			leadsNowhere(e)
		}
		stay()
		return
	}
	if !nether {
		home := func() {
			if e := at.Level.Ents.ByID(id); e != nil {
				g.throughEnd(e, to, stay)
			}
		}
		if clicksPortals(e) || !g.rolls(e, at.Level, func() { x.credits = true; home() }) {
			home()
		}
		return
	}
	_, isPlayer := e.Logic.(*entities.Player)
	scale := cmp.Or(at.Level.Dim.Coord, 1) / cmp.Or(to.dim.Coord, 1)
	const inside = 16 // blocks between a portal and the border
	west, north, east, south := to.edges()
	near := geom.Vec3{
		X: min(max(e.Body.Pos.X*scale, west+inside), east-inside), Y: e.Body.Pos.Y, Z: min(max(e.Body.Pos.Z*scale, north+inside), south-inside),
	}
	way := plugapi.Passage{To: entities.Place{Level: to.level, Pos: near, Rot: e.Body.Rot}, Create: !clicksPortals(e), Search: int32(to.settings.PortalSearch),
		Reach: g.blocks.PortalReach(to.level)}
	if to.dim.Key == theNether && !to.settings.PortalFar {
		way.Search /= netherScale
	}
	if !g.admits(e, &way, entities.ThroughNether) || e.Removed != entity.Alive {
		stay()
		return
	}
	_, alongX, _, _ := g.blocks.PortalAt(at.Level, at.Pos)
	entered := e.Body.Pos
	var found *geom.BlockPos
	g.within(g.limits.passage, func(done func(error)) {
		g.seekPortal(way, func(at *geom.BlockPos, err error) { found = at; done(err) })
	}, func(err error) {
		e := at.Level.Ents.ByID(id)
		if x.away = false; e == nil || err != nil || found == nil && !way.Create {
			if stay(); isNews(err) {
				g.log.Warnf("Nothing is behind the portal at %d %d %d: %v", at.Pos.X, at.Pos.Y, at.Pos.Z, err)
			}
			if e != nil && err == nil {
				leadsNowhere(e)
			}
			if e != nil && x.last+leftPortal >= g.thisTick() {
				g.refuse(e, err)
			}
			return
		}
		if isPlayer && !clicksPortals(e) && x.last+leftPortal < g.thisTick() {
			return // the land took so long that the player has left
		}
		if found == nil {
			axis := block.AxisZ
			if alongX {
				axis = block.AxisX
			}
			made, ok := g.blocks.MakePortal(way.To.Level, block.At(way.To.Pos), axis, way.Reach, e)
			if !ok {
				stay()
				return
			}
			if found = &made; at.Level.Ents.ByID(id) != e {
				return // a plugin that has heard of the portal has sent it away
			}
		}
		if isPlayer {
			entered = e.Body.Pos // others have moved on while somebody looked for the other side
		}
		g.comeOut(e, at.Pos, entered, way.To.Level, *found, x)
	})
}

// admits asks plugins before a portal takes somebody, or something, away.
func (g *Game) admits(e *entity.Entity, way *plugapi.Passage, cause string) bool {
	if g.api == nil {
		return true
	}
	if p, ok := e.Logic.(*entities.Player); ok {
		return g.api.Porting(p, way, cause)
	}
	return g.api.Sending(e, way, cause)
}

// isNews reports whether nobody has told the operator yet why chunks are missing.
func isNews(err error) bool { return err != nil && !errors.As(err, new(port.Unavailable)) }

// seekPortal looks for the closest portal around a place and calls done when its chunk is loaded, or those where one can be built.
func (g *Game) seekPortal(way plugapi.Passage, done func(*geom.BlockPos, error)) {
	l, near := way.To.Level, block.At(way.To.Pos)
	arrive := func(at geom.BlockPos, found *geom.BlockPos) {
		g.withChunks(l, at.Chunk(), 1, func(err error) {
			if found != nil && err == nil {
				if _, _, _, ok := g.blocks.PortalAt(l, *found); !ok {
					// It is known or in a file, but no longer in the world. The next search does not find it again.
					g.forget(l, *found)
					g.seekPortal(way, done)
					return
				}
			}
			if found == nil && err == nil { // somebody else may have built one meanwhile
				if now, ok := g.blocks.FindPortal(l, near, way.Search); ok {
					found = &now
				}
			}
			done(found, err)
		})
	}
	if at, ok := g.blocks.FindPortal(l, near, way.Search); ok {
		arrive(at, &at)
		return
	}
	var best *geom.BlockPos
	for _, at := range g.portals.known[l.Index] {
		if max(abs(at.X-near.X), abs(at.Z-near.Z)) <= way.Search && (best == nil || apart(at, near) < apart(*best, near)) && l.Blocks.Column(at.Chunk()) == nil {
			best = &at
		}
	}
	if best != nil {
		arrive(*best, best)
		return
	}
	g.search(l, near, way.Search, func(at geom.BlockPos, ok bool, err error) {
		if err != nil {
			done(nil, err)
		} else if ok {
			arrive(at, &at)
		} else {
			arrive(near, nil)
		}
	})
}

// search calls done with the closest portal in chunks that are not loaded.
func (g *Game) search(l *tick.Level, near geom.BlockPos, distance int32, done func(at geom.BlockPos, ok bool, err error)) {
	key := searchKey{l.Index, near.Chunk(), distance}
	s := g.portals.searches[key]
	switch {
	case s != nil && !s.over:
		s.waiting = append(s.waiting, done)
		return
	case s != nil && s.until > g.now:
		done(geom.BlockPos{}, false, s.err)
		return
	}
	s = &search{waiting: []func(geom.BlockPos, bool, error){done}}
	if g.portals.searches == nil {
		g.portals.searches = map[searchKey]*search{}
	}
	g.portals.searches[key] = s
	go func() {
		at, ok, err := g.searchFiles(l, near, distance)
		g.opt.Engine.Post(func() {
			if s.over, s.err = true, err; !ok {
				s.until = g.now + 2*retryPortal
			}
			for _, done := range s.waiting {
				done(at, ok, err)
			}
			s.waiting = nil
		})
	}()
}

func abs(v int32) int32 { return max(v, -v) }

func apart(a, b geom.BlockPos) int64 {
	x, y, z := int64(a.X-b.X), int64(a.Y-b.Y), int64(a.Z-b.Z)
	return x*x + y*y + z*z
}

// searchFiles looks for portals in chunks that are not loaded, the closest first. It runs on a goroutine of its own.
func (g *Game) searchFiles(l *tick.Level, near geom.BlockPos, distance int32) (best geom.BlockPos, found bool, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), searchLimit)
	defer cancel()
	var mu sync.Mutex
	look := func(p geom.ChunkPos) {
		c, err := g.chunks.Peek(ctx, l, p, false)
		if err != nil {
			return
		}
		defer c.Release()
		if c.Status != world.Full {
			return
		}
		g.blocks.PortalsIn(l, c, func(at geom.BlockPos) {
			mu.Lock()
			defer mu.Unlock()
			if max(abs(at.X-near.X), abs(at.Z-near.Z)) <= distance && (!found || closer(at, best, near)) {
				best, found = at, true
			}
		})
	}
	middle, room := near.Chunk(), make(chan struct{}, searchers)
	for ring := int32(0); (ring-1)<<4 < distance; ring++ {
		if gap := int64(ring-1)<<4 + 1; found && ring > 0 && gap*gap > apart(best, near) {
			break
		}
		var jobs sync.WaitGroup
		for x := -ring; x <= ring; x++ {
			step := max(2*ring, 1)
			if abs(x) == ring {
				step = 1
			}
			for z := -ring; z <= ring; z += step {
				room <- struct{}{}
				jobs.Go(func() {
					defer func() { <-room }()
					look(geom.ChunkPos{X: middle.X + x, Z: middle.Z + z})
				})
			}
		}
		if jobs.Wait(); ctx.Err() != nil {
			return best, false, errors.New("the search for a portal took too long")
		}
	}
	return best, found, nil
}

func closer(a, b, near geom.BlockPos) bool {
	return cmp.Or(cmp.Compare(apart(a, near), apart(b, near)), cmp.Compare(a.Y, b.Y), cmp.Compare(a.X, b.X), cmp.Compare(a.Z, b.Z)) < 0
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

// across finds the place on the other side of a portal for something that is this far from one of its edges: with the same share of the room
// that its size leaves. It is at the share of others when it is too large for the first portal.
func across(at, size, from, to, others float64) float64 {
	share := others
	if room := from - size; room > 0 {
		share = min(max(at/room, 0), 1)
	}
	return share * (to - size)
}

// middling reports whether something comes out in the middle between both faces of a portal, however it went in.
func middling(e *entity.Entity) bool {
	switch e.Logic.(type) {
	case *entities.Boat, *entities.Cart:
		return true
	}
	return entities.LivingOf(e) != nil
}

// comeOut puts an entity into the portal on the other side, at the same place as in the one it has entered.
func (g *Game) comeOut(e *entity.Entity, in geom.BlockPos, entered geom.Vec3, l *tick.Level, found geom.BlockPos, x *passage) {
	from := g.entities.Level(e)
	corner, alongX, width, ok := g.blocks.PortalAt(l, found)
	if !ok {
		x.rests = g.thisTick() + retryPortal
		return
	}
	was, wasAlongX, wasWidth, _ := g.blocks.PortalAt(from, in)
	side, deep := entered.Z-float64(was.Z), entered.X-float64(was.X)
	if wasAlongX {
		side, deep = deep, side
	}
	if wasWidth == 0 || middling(e) {
		deep = 0.5
	}
	wide, high := float64(e.Body.Size.Width), float64(e.Body.Size.Height)
	side = wide/2 + across(side-wide/2, wide, float64(wasWidth), float64(width), 0.5)
	up := across(entered.Y-float64(was.Y), high, float64(g.blocks.PortalHeight(from, was)), float64(g.blocks.PortalHeight(l, corner)), 0)
	at, rot := geom.Vec3{X: float64(corner.X) + deep, Y: float64(corner.Y) + up, Z: float64(corner.Z) + side}, e.Body.Rot
	if alongX {
		at.X, at.Z = float64(corner.X)+side, float64(corner.Z)+deep
	}
	if alongX != wasAlongX && wasWidth > 0 {
		rot.Yaw += 90
	}
	if g.portals.known == nil {
		g.portals.known = map[int16][]geom.BlockPos{}
	}
	if wasWidth > 0 { // else it is gone already
		g.remember(from, was)
	}
	g.remember(l, corner)
	g.chunks.Passed(l, found.Chunk())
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

// turned is a speed after its entity has been turned by these angles.
func turned(v geom.Vec3, yaw, pitch float32) geom.Vec3 {
	sin, cos := math.Sincos(float64(pitch) * math.Pi / 180)
	v.Y, v.Z = v.Y*cos-v.Z*sin, v.Z*cos+v.Y*sin
	sin, cos = math.Sincos(float64(yaw) * math.Pi / 180)
	v.X, v.Z = v.X*cos-v.Z*sin, v.Z*cos+v.X*sin
	return v
}

// passOn puts an entity on the other side. Who leaves the End comes back like somebody who was dead, as plugins for Paper know it.
func (g *Game) passOn(e *entity.Entity, to entities.Place, cause string, x *passage) *entity.Entity {
	who := g.personOf(e)
	if !x.homeward || who == nil || who.session == nil {
		return g.entities.Teleport(e, to, cause)
	}
	if !x.credits {
		return g.entities.Teleport(e, to, sentBack)
	}
	if who.session.Respawn(session.Place{Level: to.Level, Pos: to.Pos, Rot: to.Rot}, session.KeepAttributes|session.KeepMetadata); who.session.Gone() {
		return nil
	}
	return e
}

// comesHome asks plugins where a player who leaves the End gets to.
func (g *Game) comesHome(p *entities.Player, to *entities.Place, credits bool) bool {
	_, _, lost := g.home(p)
	if g.api != nil && !g.api.ComesHome(p, to, lost, credits) || p.Removed != entity.Alive {
		return false
	}
	if who := g.personOf(p.Entity); lost && who != nil {
		who.Send(&out.Event{Code: eventNoReturn})
		if credits {
			g.entities.SetHome(p, nil, entities.HomeIsGone)
		}
	}
	return p.Removed == entity.Alive
}

// arrive lets an entity appear on the other side, with everybody who rides it. Everything but a player is a new entity there.
func (g *Game) arrive(e *entity.Entity, to entities.Place, cause string, x *passage) {
	id, party, was := e.ID, g.entities.Party(e), *e
	delete(g.portals.by, id)
	from, speed := e.Body, e.Body.Vel
	home := g.entities.Level(e)
	now := g.passOn(e, to, cause, x)
	if now == nil {
		if x.rests = g.thisTick() + retryPortal; e.Removed == entity.Alive {
			g.portals.by[id] = x
		}
		return
	}
	if g.personOf(now) == nil && to.Rot != from.Rot {
		g.entities.SetVelocity(now, turned(now.Body.Vel, to.Rot.Yaw-from.Rot.Yaw, to.Rot.Pitch-from.Rot.Pitch))
	}
	if g.personOf(now) == nil && g.api != nil {
		there := to
		g.api.Exiting(now, event.Loc{W: int32(home.Index), X: from.Pos.X, Y: from.Pos.Y, Z: from.Pos.Z, Yaw: from.Rot.Yaw, Pitch: from.Rot.Pitch}, speed, &there)
		if there != to && now.Removed == entity.Alive {
			now, to = g.entities.Move(now, there), there
		}
		if now.Removed != entity.Alive {
			return
		}
	}
	g.arrived(now, to.Level, x)
	there, before := map[entity.ID]*entity.Entity{id: now}, map[entity.ID]*entity.Entity{id: &was}
	for _, r := range party {
		on := there[r.On]
		if on == nil || on.Removed != entity.Alive || r.Entity.Removed != entity.Alive || r.Entity.Vehicle == on.ID {
			continue
		}
		delete(g.portals.by, r.Entity.ID)
		left := *r.Entity
		before[left.ID] = &left
		seat := g.entities.Along(r.Entity, before[r.On], on)
		// A plugin may keep a rider back, but not send it elsewhere than its mount.
		way := plugapi.Passage{To: seat}
		if cause != entities.ThroughGateway && !isPlayer(r.Entity) && !g.admits(r.Entity, &way, cause) {
			continue
		}
		came := g.entities.Teleport(r.Entity, seat, cause)
		if came == nil {
			continue
		}
		there[r.Entity.ID] = came
		if g.arrived(came, to.Level, &passage{}); !isPlayer(came) {
			delete(g.portals.by, came.ID) // only what carried it has to wait
		}
		g.entities.Board(came, on)
	}
}

// leak lets somebody out of a portal who does not go back at once.
func (g *Game) leak(l *tick.Level, kind registry.ID, at geom.Vec3) bool {
	e := g.entities.Spawn(l, kind, at, blocks.ByPortal)
	if e == nil {
		return false
	}
	if g.portals.by == nil {
		g.portals.by = map[entity.ID]*passage{}
	}
	g.arrived(e, l, &passage{})
	return true
}

// arrived keeps something that has just come out of a portal from going back at once.
func (g *Game) arrived(now *entity.Entity, l *tick.Level, x *passage) {
	*x = passage{rests: g.thisTick() + coolingOf(now)}
	if p := g.personOf(now); p != nil {
		if event, ok := g.data.LevelEvents["SOUND_PORTAL_TRAVEL"]; ok {
			p.Send(&out.WorldEvent{Code: event})
		}
	} else {
		x.came = now.Age + 1
		g.blocks.Track(l, now)
	}
	g.portals.by[now.ID] = x
}

// leadsHome reports whether the portal of the End between two dimensions is the way out, which may end in the End as well.
func (g *Game) leadsHome(from, to *tick.Level) bool {
	return to.Dim.Key != theEnd || g.land(from).kind == theEnd
}

// throughEnd leads to the platform in the End, and from there back home.
func (g *Game) throughEnd(e *entity.Entity, to *land, stay func()) {
	from := g.entities.Level(e)
	middle, back := block.At(geom.Vec3{X: 100, Y: 49}), g.leadsHome(from, to.level)
	if back {
		middle, _ = g.spawnIn(to)
	}
	g.follow(e, to.level, middle, entities.ThroughEnd, stay, func(e *entity.Entity) entities.Place {
		if !back {
			if _, falls := e.Logic.(*blocks.Falling); falls && g.opt.DoublingPortals {
				g.leaveTwin(e, from)
			}
			if g.data.Version.Protocol < protocol26_4 || !clicksPortals(e) {
				middle = g.blocks.EndPlatform(to.level, e)
			}
			at := middle.Foot()
			if !isPlayer(e) {
				at.Y++ // others come a block higher and fall onto the platform
			}
			return entities.Place{Level: to.level, Pos: at, Rot: geom.Rot{Yaw: arrivalYaw, Pitch: e.Body.Rot.Pitch}}
		}
		p, player := e.Logic.(*entities.Player)
		if !player {
			home := g.roofAt()
			home.Rot = geom.Rot{Yaw: e.Body.Rot.Yaw + home.Rot.Yaw, Pitch: min(max(e.Body.Rot.Pitch+home.Rot.Pitch, -90), 90)}
			return home
		}
		if home, ok, _ := g.home(p); ok {
			return home
		}
		return g.start()
	})
}

// leaveTwin lets a falling block also fall on where it was, which is how the game doubles sand and gravel.
func (g *Game) leaveTwin(e *entity.Entity, l *tick.Level) {
	saved := g.entities.Save(e)
	saved.Delete("UUID")
	twin, err := g.entities.Load(saved)
	if err == nil {
		err = g.entities.Enter(twin, l)
	}
	if err != nil {
		g.log.Warnf("A falling block is not doubled: %v", err)
		return
	}
	g.blocks.Track(l, twin)
	g.portals.by[twin.ID] = &passage{last: g.thisTick(), rests: g.thisTick() + coolingOf(twin)}
}

const gatewayReach = 5 // blocks around the exit of a gateway in which it looks for ground

// throughGateway leads to the exit that a gateway knows. Those in the land of the End know the way back to its middle.
func (g *Game) throughGateway(e *entity.Entity, at blocks.Place, stay func()) {
	saved := g.blocks.Saved(at.Level, at.Pos)
	v, _ := saved.Get("exit_portal")
	exit, _ := v.([]int32)
	if len(exit) != 3 {
		if at.Level.Dim.Key != theEnd {
			leadsNowhere(e)
			stay()
			return
		}
		g.throughNewGateway(e, at, stay)
		return
	}
	middle := geom.BlockPos{X: exit[0], Y: exit[1], Z: exit[2]}
	if by := g.entities.PearlOf(e); by != nil && !g.entities.Carried(e) {
		// Nothing moves over there while nobody is near, so the pearl has arrived already.
		g.entities.Dismiss(e)
		e = by
		x := &passage{away: true, since: g.thisTick()}
		g.portals.by[e.ID] = x
		stay = func() { x.away, x.rests = false, g.thisTick()+retryPortal }
	}
	g.follow(e, at.Level, middle, entities.ThroughGateway, stay, func(e *entity.Entity) entities.Place {
		if exact, _ := saved.Bool("ExactTeleport"); !exact {
			middle = tallestAround(g.data, at.Level, geom.BlockPos{X: middle.X, Y: middle.Y + 2, Z: middle.Z}, gatewayReach, true)
			middle.Y++
		}
		if g.entities.Carried(e) {
			g.entities.SetVelocity(e, geom.Vec3{Y: -1})
		}
		return entities.Place{Level: at.Level, Pos: middle.Foot(), Rot: e.Body.Rot}
	})
}

// follow sends an entity on when the chunks on the other side are there. A player waits for them inside of the portal.
func (g *Game) follow(e *entity.Entity, to *tick.Level, middle geom.BlockPos, cause string, stay func(), place func(*entity.Entity) entities.Place) {
	id, from, x := e.ID, g.entities.Level(e), g.portals.by[e.ID]
	who := g.personOf(e)
	paused := !e.Still && !isPlayer(e)
	if paused {
		e.Still = true // or a pearl flies on
	}
	played := who != nil && who.session != nil
	portal := block.At(e.Body.Pos)
	if played {
		who.session.Hold() // there may be lava below the portal
	}
	var goes func(err error, sent *entities.Place)
	goes = func(err error, sent *entities.Place) {
		e := from.Ents.ByID(id)
		if e != nil && paused {
			e.Still = false
		}
		if x.away = false; played {
			if !who.session.Held() {
				return // somebody has sent the player elsewhere
			}
			defer func() {
				if !x.away && who.session.Held() {
					who.session.Put()
				}
			}()
		}
		if e == nil || err != nil {
			if stay(); isNews(err) {
				g.log.Warnf("Nothing is behind the end portal: %v", err)
			}
			if e != nil {
				g.refuse(e, err)
			}
			if played {
				g.putBack(who, portal)
			}
			return
		}
		if sent != nil {
			g.chunks.Passed(sent.Level, entity.ChunkAt(sent.Pos))
			g.arrive(e, *sent, cause, x)
			return
		}
		way := plugapi.Passage{To: place(e)}
		if from.Ents.ByID(id) != e { // a plugin that has heard of the platform has sent it away
			return
		}
		usual := way.To
		p, _ := e.Logic.(*entities.Player)
		if x.homeward = p != nil && cause == entities.ThroughEnd && g.leadsHome(from, to); x.homeward {
			if !g.comesHome(p, &way.To, x.credits) {
				stay()
				return
			}
			if played && !who.session.Held() { // a plugin has sent it elsewhere meanwhile, where portals work
				delete(g.portals.by, id)
				return
			}
		} else if cause == entities.ThroughEnd && (!g.admits(e, &way, cause) || e.Removed != entity.Alive || math.IsNaN(way.To.Pos.X)) {
			stay()
			return
		}
		there := entity.ChunkAt(way.To.Pos)
		if !played && way.To == usual || way.To.Level.Blocks.Column(there) != nil {
			g.chunks.Passed(way.To.Level, there)
			g.arrive(e, way.To, cause, x)
			return
		}
		if x.away = true; paused { // a plugin sends somebody to land that is not there yet
			e.Still = true
		}
		g.within(g.limits.passage, func(done func(error)) { g.withChunks(way.To.Level, there, 1, done) }, func(err error) { goes(err, &way.To) })
	}
	g.within(g.limits.passage, func(done func(error)) {
		g.withChunks(to, middle.Chunk(), 1, func(err error) {
			if err == nil && played && cause == entities.ThroughEnd && g.leadsHome(from, to) {
				g.reachHome(who.body, func(error) { done(nil) }) // else the spawn is good enough
				return
			}
			done(err)
		})
	}, func(err error) { goes(err, nil) })
}
