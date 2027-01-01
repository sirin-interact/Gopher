package game

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	savedPearls = "ender_pearls" // in the file of a player

	// Chunks around a pearl that are loaded, and those in which everything runs. In those next to them only blocks do.
	pearlReach = 2
	pearlRuns  = 0
)

// pearl is an ender pearl in the air. It keeps the land around it loaded as long as its player is here, and goes and comes with that one.
type pearl struct {
	body   *entity.Entity // nil until its chunk is there
	saved  *nbt.Compound  // until then
	level  *tick.Level    // nil while that is closed
	ticket *chunks.Ticket
}

func (x *pearl) hold(g *Game, l *tick.Level, at geom.ChunkPos) {
	if x.ticket != nil && x.level != l {
		x.letGo()
	}
	if x.level = l; x.ticket == nil {
		x.ticket = g.chunks.Ticket(l, at, pearlReach, pearlRuns)
	}
	x.ticket.Move(at)
}

func (x *pearl) letGo() {
	if x.ticket != nil {
		x.ticket.Release()
		x.ticket = nil
	}
}

// readPearls takes the pearls out of the file of a player.
func readPearls(file *nbt.Compound) (list []*pearl) {
	all, _ := file.List(savedPearls)
	for i := range all.Len() {
		if c, ok := nbt.Unwrap(all.Items[i]).(*nbt.Compound); ok {
			list = append(list, &pearl{saved: c})
		}
	}
	file.Delete(savedPearls)
	return list
}

// writePearls puts them into it. With take they also leave the world.
func (g *Game) writePearls(p *person, file *nbt.Compound, take bool) {
	g.catchPearls(p)
	list := nbt.NewList(nbt.CompoundKind)
	for _, x := range p.pearls {
		switch {
		case x.body == nil:
			list.Append(x.saved)
		case x.body.Removed == entity.Alive:
			list.Append(g.entities.SavePearl(x.body))
			if take {
				g.entities.Drop(x.body, entity.Unloaded)
			}
		}
		if take {
			x.letGo()
		}
	}
	if take {
		p.pearls = nil
	}
	if file.Delete(savedPearls); list.Len() > 0 {
		file.Put(savedPearls, list)
	}
}

func (g *Game) catchPearls(p *person) {
	for _, e := range g.entities.TakeThrown(p.body) {
		p.pearls = append(p.pearls, &pearl{body: e, level: g.entities.Level(e)})
	}
}

func (g *Game) turnPearls(*tick.Tick) {
	for _, p := range g.people {
		if g.catchPearls(p); len(p.pearls) == 0 {
			continue
		}
		at := g.entities.Level(p.body.Entity)
		if p.body.Dead() && at != nil && g.entities.PearlsVanish(at) {
			for _, x := range p.pearls {
				g.entities.Drop(x.body, entity.Discarded)
				x.letGo()
			}
			p.pearls = nil
			continue
		}
		for _, x := range slices.Clone(p.pearls) {
			if !g.keepPearl(p, x) {
				x.letGo()
				p.pearls = slices.DeleteFunc(p.pearls, func(o *pearl) bool { return o == x })
			}
		}
	}
}

// keepPearl returns false for one that has landed or cannot come back.
func (g *Game) keepPearl(p *person, x *pearl) bool {
	level, chunk := x.level, entity.ChunkAt
	switch {
	case !p.here: // a plugin that has heard of another one has sent the player away, who has them all in its file
		return false
	case x.body == nil:
		to := g.entities.PearlLevel(x.saved)
		if level = to.Level; level == nil || g.land(level).closed {
			return true // its world may be opened again
		}
		x.hold(g, level, chunk(to.Pos))
		if level.Blocks.Column(chunk(to.Pos)) == nil {
			return true
		}
		e, err := g.entities.RestorePearl(p.body, x.saved, level)
		if err != nil {
			g.log.Warnf("An ender pearl of %s is lost: %v", p.body.Name, err)
			return false
		}
		if !p.here { // the file has this one, too
			g.entities.Drop(e, entity.Unloaded)
			return false
		}
		x.body, x.saved = e, nil
	case x.body.Removed != entity.Alive:
		return false
	default:
		level = g.entities.Level(x.body)
	}
	if level == nil || g.land(level).closed {
		return false
	}
	x.hold(g, level, chunk(x.body.Body.Pos))
	return true
}
