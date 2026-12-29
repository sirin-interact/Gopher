package progress

import (
	"maps"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	creditLasts = 100 // ticks after a hit in which a death is still the doing of the player
	sweepEvery  = 200
)

// heard is who was hurt by a player lately.
type heard struct {
	now, swept uint64
	hits       map[entity.ID]hit // by victim
}

type hit struct {
	by entity.ID
	at uint64
}

// listen takes over the time, and forgets hits that nobody asks for any more.
func (h *heard) listen(now uint64) {
	if h.now = now; now >= h.swept+sweepEvery {
		h.swept = now
		maps.DeleteFunc(h.hits, func(_ entity.ID, x hit) bool { return now-x.at > creditLasts })
	}
}

// Beings returns a listener that asks next first and notices what it allows.
func (s *Service) Beings(next entities.Listener) entities.Listener {
	if next == nil {
		next = entities.Quiet{}
	}
	return beings{next, s}
}

type beings struct {
	entities.Listener
	s *Service
}

// isStand reports whether something is an armor stand. It has health, but whoever breaks one has hurt nobody.
func isStand(e *entity.Entity) bool {
	_, ok := e.Logic.(*entities.Stand)
	return ok
}

func (b beings) Hurting(e *entity.Entity, h *entities.Hit) bool {
	src := h.Source
	if !b.Listener.Hurting(e, h) {
		return false
	}
	l := entities.LivingOf(e)
	if l == nil || l.Dead() || e.Removed != entity.Alive || isStand(e) {
		return true
	}
	// Protection counts later, so nobody knows the amounts yet.
	s, about := b.s, Happening{Source: &src, Dealt: h.Amount, Unsure: true}
	if by := s.of(src.By); by != nil {
		if src.By != e {
			if s.heard.hits == nil {
				s.heard.hits = map[entity.ID]hit{}
			}
			s.heard.hits[e.ID] = hit{src.By.ID, s.heard.now}
		}
		about.Entity = e
		s.Happened(by.p, "minecraft:player_hurt_entity", about)
	}
	if st := s.of(e); st != nil {
		about.Entity = src.By
		s.Happened(st.p, "minecraft:entity_hurt_player", about)
	}
	return true
}

func (b beings) Dying(e *entity.Entity, d *entities.Death) bool {
	src := d.Source
	if !b.Listener.Dying(e, d) {
		return false
	}
	if isStand(e) {
		return true
	}
	s, about := b.s, Happening{Source: &src}
	last, hurt := s.heard.hits[e.ID]
	delete(s.heard.hits, e.ID)
	var killer *state
	if src.By != e {
		killer = s.of(src.By)
	}
	if killer == nil && hurt && s.heard.now-last.at <= creditLasts {
		killer = s.players[last.by]
	}
	if st := s.of(e); st != nil && src.By != e && entities.LivingOf(src.By) != nil {
		about.Entity = src.By
		s.Happened(st.p, "minecraft:entity_killed_player", about)
	}
	if killer != nil {
		about.Entity = e
		s.Happened(killer.p, "minecraft:player_killed_entity", about)
	}
	return true
}

func (b beings) Picking(e, dropped *entity.Entity, left int32) bool {
	if !b.Listener.Picking(e, dropped, left) {
		return false
	}
	it, ok := dropped.Logic.(*entities.Item)
	if !ok || it.Stack.Empty() || e.Removed != entity.Alive || dropped.Removed != entity.Alive {
		return true
	}
	s := b.s
	by := s.thrower(e, it.Thrower)
	if by == nil || by == e {
		return true
	}
	if st := s.of(e); st != nil {
		s.Happened(st.p, "minecraft:thrown_item_picked_up_by_player", Happening{Item: it.Stack, Entity: by})
	} else if st := s.of(by); st != nil {
		s.Happened(st.p, "minecraft:thrown_item_picked_up_by_entity", Happening{Item: it.Stack, Entity: e})
	}
	return true
}

func (b beings) Fishing(p *entities.Player, c *entities.Catch) bool {
	if !b.Listener.Fishing(p, c) {
		return false
	}
	if c.State != entities.CaughtFish && c.State != entities.CaughtEntity {
		return true
	}
	about := Happening{Entity: c.Got, Items: []item.Stack{c.Rod}}
	if it, ok := c.Got.Logic.(*entities.Item); ok {
		about.Item = it.Stack
	}
	if c.State == entities.CaughtFish {
		about.Entity = c.Hook
	}
	b.s.Happened(p, "minecraft:fishing_rod_hooked", about)
	return true
}

func (b beings) Consuming(p *entities.Player, st *item.Stack, off bool, left **item.Stack) bool {
	if !b.Listener.Consuming(p, st, off, left) {
		return false
	}
	b.s.Happened(p, "minecraft:consume_item", Happening{Item: *st})
	return true
}

func (b beings) Bending(by, arrow *entity.Entity, x *entities.BowShot) bool {
	if !b.Listener.Bending(by, arrow, x) {
		return false
	}
	if st := b.s.of(by); st != nil && x.Bow.Item == b.s.env.Items.Item("minecraft:crossbow") {
		b.s.Happened(st.p, "minecraft:shot_crossbow", Happening{Item: x.Bow})
	}
	return true
}

func (b beings) Resting(p *entities.Player, bed geom.BlockPos, how entities.BedResult) entities.BedResult {
	how = b.Listener.Resting(p, bed, how)
	if how == entities.Sleeps {
		b.s.Happened(p, "minecraft:slept_in_bed", Happening{})
	}
	return how
}

func (b beings) Breeding(child, mother, father, by *entity.Entity, meal item.Stack, points *int32) bool {
	if !b.Listener.Breeding(child, mother, father, by, meal, points) {
		return false
	}
	if st := b.s.of(by); st != nil && mother.Removed == entity.Alive && father.Removed == entity.Alive {
		b.s.Happened(st.p, "minecraft:bred_animals", Happening{Entity: mother, Partner: father, Child: child})
	}
	return true
}

// Respawning is no way from one dimension to another.
func (b beings) Respawning(p *entities.Player, to *entities.Place) {
	b.Listener.Respawning(p, to)
	if st := b.s.of(p.Entity); st != nil {
		st.watch.forget()
	}
}

// thrower finds who threw what e picks up, also a player who is in another level by now.
func (s *Service) thrower(e *entity.Entity, id entity.UUID) *entity.Entity {
	if id == (entity.UUID{}) {
		return nil
	}
	if l := s.env.Entities().Level(e); l != nil {
		if by := l.Ents.ByUUID(id); by != nil {
			return by
		}
	}
	for _, st := range s.players {
		if st.p.UUID == id {
			return st.p.Entity
		}
	}
	return nil
}

// Ground is Beings for what happens to blocks.
func (s *Service) Ground(next blocks.Listener) blocks.Listener {
	if next == nil {
		next = blocks.Quiet{}
	}
	return ground{next, s}
}

type ground struct {
	blocks.Listener
	s *Service
}

func (g ground) Placing(p blocks.Player, at blocks.Place, old registry.State, against geom.BlockPos, off bool) bool {
	with := p.Held(off)
	if !g.Listener.Placing(p, at, old, against, off) {
		return false
	}
	st := g.s.of(p.Body())
	if now, _ := at.Level.Blocks.Get(at.Pos); st != nil && now == at.State { // otherwise somebody has put something else there
		g.s.Happened(st.p, "minecraft:placed_block", Happening{Item: with, At: &at.Pos, State: &at.State})
	}
	return true
}
