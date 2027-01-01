package game

import (
	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// camera is through whose eyes a spectator looks.
type camera struct {
	of    entity.ID // 0 for its own
	who   entity.UUID
	in    *tick.Level // where that one was then
	told  bool        // the client knows
	place geom.Vec3   // where the spectator was put the last time
}

// watched returns the entity a player looks through, or nil.
func (g *Game) watched(p *person) *entity.Entity {
	if p.camera.of == 0 {
		return nil
	}
	return p.session.Level().Ents.ByID(p.camera.of)
}

// watch lets a spectator look through the eyes of an entity, or its own for nil. It reports false when nothing changed.
func (g *Game) watch(p *person, e *entity.Entity) bool {
	if e == p.body.Entity {
		e = nil
	}
	was := g.watched(p)
	if e == was && (e != nil || p.camera.of == 0) || e != nil && (!p.Spectator() || e.Removed != entity.Alive) {
		return false
	}
	if g.api != nil {
		var ok bool
		if e, ok = g.api.Watching(p.body, was, e); !ok || p.session.Gone() || e != nil && (!p.Spectator() || e.Removed != entity.Alive) {
			return false
		}
	}
	if e == nil {
		g.lookAway(p)
		return true
	}
	to := session.Place{Level: g.entities.Level(e), Pos: e.Body.Pos, Rot: e.Body.Rot}
	p.camera = camera{of: e.ID, who: e.UUID, in: to.Level, place: e.Body.Pos}
	if !p.session.Teleport(to, bySpectating) {
		p.camera = camera{}
		return false
	}
	p.camera = camera{of: e.ID, who: e.UUID, in: to.Level, place: p.body.Body.Pos}
	return true
}

func (g *Game) lookAway(p *person) {
	told := p.camera.told
	p.camera = camera{}
	if told {
		p.Send(&out.Camera{ID: int32(p.body.ID)})
	}
}

// turnCamera keeps a spectator where the entity is that it looks through.
func (g *Game) turnCamera(p *person) {
	c := &p.camera
	if c.of == 0 {
		return
	}
	e := g.watched(p)
	switch {
	case e == nil && p.Spectator() && p.session.Level() == c.in && p.body.Body.Pos == c.place:
		g.comeAlong(p)
	case e == nil || !(population{g}).Alive(e) || !p.Spectator() || p.body.Body.Pos != c.place: // or somebody has moved the spectator
		g.lookAway(p)
	default:
		if e.Body.Pos != c.place || e.Body.Rot != p.body.Body.Rot {
			g.entities.Move(p.body.Entity, entities.Place{Level: p.session.Level(), Pos: e.Body.Pos, Rot: e.Body.Rot})
			c.place = p.body.Body.Pos
		}
		if !c.told && p.session.Viewer().Sees(e) {
			c.told = true
			p.Send(&out.Camera{ID: int32(e.ID)})
		}
	}
}

// comeAlong ends the look through an entity that is gone. When it is in another world now, the spectator gets there, too.
func (g *Game) comeAlong(p *person) {
	who := p.camera.who
	g.lookAway(p)
	for l := range g.all() {
		if l.level == nil {
			continue
		}
		if e := l.level.Ents.ByUUID(who); e != nil && (population{g}).Alive(e) {
			p.session.Teleport(session.Place{Level: l.level, Pos: e.Body.Pos, Rot: e.Body.Rot}, bySpectating)
			return
		}
	}
}

// spectate is a click of a spectator.
func (g *Game) spectate(p *person, m in.Spectate) {
	if !p.Spectator() || m.Entity == 0 && !m.Named {
		return
	}
	e := p.session.Level().Ents.ByID(entity.ID(m.Entity))
	if e != nil && !p.session.Viewer().Ignores(e.UUID) && g.entities.Reaches(p.body, e) {
		g.watch(p, e)
	}
}

// cameras are what commands and plugins do with spectators.
type cameras struct{ *Game }

func (c cameras) Spectate(p cmds.Player, e *entity.Entity) bool { return c.watch(personIn(p), e) }

func (g *Game) spectatedBy(p *entities.Player) *entity.Entity {
	if who := g.byBody[p.ID]; who != nil && who.session != nil {
		return g.watched(who)
	}
	return nil
}

func (g *Game) letSpectate(p *entities.Player, e *entity.Entity) bool {
	who := g.byBody[p.ID]
	return who != nil && who.session != nil && g.watch(who, e)
}
