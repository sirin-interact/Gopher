package game

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Gateways lead from the middle of the End to its outer islands. One that nobody has used yet does not know where to.

const (
	outerRing    = 1024 // blocks from the middle where the search for an island begins
	ringSteps    = 16   // chunks that it goes back, and out again
	islandHeight = 75
	islandLeast  = 30 // no ground below this counts
	exitAbove    = 10 // blocks above the ground, for the gateway on the other side
	exitAround   = 16 // blocks in which that is the highest place
	eventCredits = 4  // code of out.Event

	savedExit    = "exit_portal"
	savedCredits = "seenCredits"
)

type gate struct {
	level int16
	at    geom.BlockPos
}

// openGateway finds an island for a gateway, or makes one, and puts a gateway there that leads back. Those who come meanwhile wait together.
func (g *Game) openGateway(l *tick.Level, at geom.BlockPos, done func(error)) {
	k := gate{l.Index, at}
	if g.portals.opening == nil {
		g.portals.opening = map[gate][]func(error){}
	}
	waiting, begun := g.portals.opening[k]
	g.portals.opening[k] = append(waiting, done)
	if begun {
		return
	}
	end := func(err error) {
		list := g.portals.opening[k]
		delete(g.portals.opening, k)
		for _, f := range list {
			f(err)
		}
	}
	way := geom.Vec3{X: float64(at.X), Z: float64(at.Z)}
	if far := math.Hypot(way.X, way.Z); far > 0 {
		way = geom.Vec3{X: way.X / far, Z: way.Z / far}
	} else {
		way = geom.Vec3{X: 1}
	}
	spot := func(far float64) geom.BlockPos { return block.At(geom.Vec3{X: way.X * far, Z: way.Z * far}) }
	g.within(g.limits.passage, func(done func(error)) {
		g.seekIsland(l, spot, outerRing, ringSteps, true, func(far float64, err error) {
			if err != nil {
				done(err)
				return
			}
			g.withChunks(l, spot(far).Chunk(), 2, func(err error) {
				if err == nil {
					g.linkGateway(l, at, spot(far))
				}
				done(err)
			})
		})
	}, end)
}

// seekIsland goes back to the middle as long as there is land, and then out again until there is some.
func (g *Game) seekIsland(l *tick.Level, spot func(float64) geom.BlockPos, far float64, left int, back bool, done func(float64, error)) {
	at := spot(far).Chunk()
	g.withChunks(l, at, 0, func(err error) {
		if err != nil {
			done(far, err)
			return
		}
		bare := true
		if c := l.Blocks.Column(at); c != nil {
			for i := range int32(256) {
				bare = bare && c.Height(world.WorldSurface, at.X<<4+i&15, at.Z<<4+i>>4) <= l.Dim.MinY
			}
		}
		switch {
		case back && !bare && left > 0:
			g.seekIsland(l, spot, far-16, left-1, true, done)
		case back:
			g.seekIsland(l, spot, far, ringSteps, false, done)
		case bare && left > 0:
			g.seekIsland(l, spot, far+16, left-1, false, done)
		default:
			done(far, nil)
		}
	})
}

// linkGateway chooses the place in a chunk whose surroundings are loaded, and joins the gateways there and here.
func (g *Game) linkGateway(l *tick.Level, at, near geom.BlockPos) {
	stone, _ := g.blocks.Table().Find("minecraft:end_stone")
	ground, ok := g.islandIn(l, near.Chunk(), stone)
	if !ok {
		ground = geom.BlockPos{X: near.X, Y: islandHeight, Z: near.Z}
		g.raiseIsland(l, ground, stone)
	}
	exit := tallestAround(g.data, l, ground, exitAround, true)
	exit.Y = min(exit.Y+exitAbove, l.Dim.MinY+l.Dim.Height()-3)
	gateway, _ := g.blocks.Table().Find("minecraft:end_gateway")
	bedrock, _ := g.blocks.Table().Find("minecraft:bedrock")
	for dx := int32(-1); dx <= 1; dx++ {
		for dy := int32(-2); dy <= 2; dy++ {
			for dz := int32(-1); dz <= 1; dz++ {
				state := block.Air
				switch center := dx == 0 && dz == 0; {
				case center && dy == 0:
					state = gateway
				case dy == 0:
				case dy*dy == 4 && center, dy*dy != 4 && (dx == 0 || dz == 0):
					state = bedrock
				}
				g.blocks.Set(l, geom.BlockPos{X: exit.X + dx, Y: exit.Y + dy, Z: exit.Z + dz}, state, true)
			}
		}
	}
	g.setExit(l, exit, at)
	g.setExit(l, at, exit)
}

func (g *Game) setExit(l *tick.Level, at, exit geom.BlockPos) {
	saved := g.blocks.Saved(l, at)
	if saved == nil {
		saved = nbt.NewCompound()
	}
	g.blocks.SetEntityData(l, at, saved.Put(savedExit, []int32{exit.X, exit.Y, exit.Z}))
}

// islandIn returns the ground in a chunk that is closest to the middle of the world and has room above it.
func (g *Game) islandIn(l *tick.Level, p geom.ChunkPos, stone registry.State) (best geom.BlockPos, found bool) {
	c := l.Blocks.Column(p)
	if c == nil {
		return best, false
	}
	free := func(at geom.BlockPos) bool {
		s, ok := l.Blocks.Get(at)
		return ok && g.data.States[s].Flags&registry.Solid == 0
	}
	far := func(at geom.BlockPos) float64 {
		x, y, z := float64(at.X)+0.5, float64(at.Y)+0.5, float64(at.Z)+0.5
		return x*x + y*y + z*z
	}
	for i := range int32(256) {
		x, z := p.X<<4+i&15, p.Z<<4+i>>4
		for y := c.Height(world.WorldSurface, x, z) - 1; y >= islandLeast; y-- {
			at := geom.BlockPos{X: x, Y: y, Z: z}
			if s, _ := l.Blocks.Get(at); s != stone || found && far(at) >= far(best) || !free(block.Next(at, geom.Up)) || !free(geom.BlockPos{X: x, Y: y + 2, Z: z}) {
				continue
			}
			best, found = at, true
		}
	}
	return best, found
}

// raiseIsland makes a small island that gets narrower towards its bottom.
func (g *Game) raiseIsland(l *tick.Level, top geom.BlockPos, stone registry.State) {
	y := top.Y
	for wide := float64(4 + g.rand.IntN(3)); wide > 0.5; wide -= float64(g.rand.IntN(2)) + 0.5 {
		side := int32(math.Ceil(wide))
		for dx := -side; dx <= side; dx++ {
			for dz := -side; dz <= side; dz++ {
				if float64(dx*dx+dz*dz) <= (wide+1)*(wide+1) {
					g.blocks.Set(l, geom.BlockPos{X: top.X + dx, Y: y, Z: top.Z + dz}, stone, true)
				}
			}
		}
		y--
	}
}

// tallestAround returns the highest full block near a place, or the place itself.
func tallestAround(d *registry.Data, l *tick.Level, at geom.BlockPos, reach int32, bedrock bool) geom.BlockPos {
	best, found := at, false
	for x := at.X - reach; x <= at.X+reach; x++ {
		for z := at.Z - reach; z <= at.Z+reach; z++ {
			c := l.Blocks.Column(geom.BlockPos{X: x, Z: z}.Chunk())
			if c == nil {
				continue
			}
			for y := c.Height(world.WorldSurface, x, z) - 1; y >= l.Dim.MinY && (!found || y > best.Y); y-- {
				s, _ := l.Blocks.Get(geom.BlockPos{X: x, Y: y, Z: z})
				if d.States[s].Flags&registry.Solid != 0 && (bedrock || d.BlockOf(s).Key != "minecraft:bedrock") {
					best, found = geom.BlockPos{X: x, Y: y, Z: z}, true
					break
				}
			}
		}
	}
	return best
}

// throughNewGateway opens a gateway and sends on who still waits in it.
func (g *Game) throughNewGateway(e *entity.Entity, at blocks.Place, stay func()) {
	id, x := e.ID, g.portals.by[e.ID]
	paused := !e.Still && !isPlayer(e)
	e.Still = e.Still || paused
	g.openGateway(at.Level, at.Pos, func(err error) {
		if x.away = false; isNews(err) {
			g.log.Warnf("The gateway at %d %d %d leads nowhere: %v", at.Pos.X, at.Pos.Y, at.Pos.Z, err)
		}
		e := at.Level.Ents.ByID(id)
		if e == nil {
			return
		}
		if paused {
			e.Still = false
		}
		if err != nil || isPlayer(e) && x.last+leftPortal < g.thisTick() {
			if stay(); err != nil {
				g.refuse(e, err)
			}
			return
		}
		x.away = true
		g.throughGateway(e, at, stay)
	})
}

func isPlayer(e *entity.Entity) bool {
	_, ok := e.Logic.(*entities.Player)
	return ok
}

// rolls shows the credits to somebody who leaves the End for the first time. The way home begins when the client has seen them.
func (g *Game) rolls(e *entity.Entity, from *tick.Level, then func()) bool {
	who := g.personOf(e)
	if from.Dim.Key != theEnd || who == nil || who.session == nil || g.land(from).settings.NoCredits {
		return false
	}
	if seen, _ := who.body.Kept().Bool(savedCredits); seen {
		return false
	}
	who.body.Kept().PutBool(savedCredits, true)
	who.body.Away, who.watched = true, then
	who.session.Hold()
	who.Send(&out.Event{Code: eventCredits, Value: 1})
	return true
}

// rolled goes on with the way home of somebody who has seen the credits.
func (g *Game) rolled(p *person) bool {
	then := p.watched
	if then == nil {
		return false
	}
	p.watched, p.body.Away = nil, false
	if p.body.Dead() || !p.session.Held() { // somebody has sent it elsewhere
		delete(g.portals.by, p.body.ID)
		return !p.body.Dead()
	}
	then()
	return true
}
