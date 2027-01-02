package progress

import (
	"maps"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	creditLasts = 100 // ticks after a hit in which a death is still the doing of the player
	sweepEvery  = 200
	cartsCount  = 777 // first protocol in which who gets into a minecart has done something with it
)

// heard is who was hurt by a player lately.
type heard struct {
	now, swept uint64
	hits       map[entity.ID]hit // by victim, of players and their wolves
	freed      entity.ID         // from the lead of a player, who has not used its item for that
}

type hit struct {
	by entity.UUID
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

func (s *Service) isInteraction(e *entity.Entity) bool {
	return s.env.Items.Data.Entities[e.Type].Key == "minecraft:interaction"
}

// Touching notices a click on an interaction, of which nothing else comes.
func (b beings) Touching(p *entities.Player, e *entity.Entity, t entities.Touch) bool {
	if !b.Listener.Touching(p, e, t) {
		return false
	}
	if e.Removed == entity.Alive && b.s.isInteraction(e) {
		slot := p.Held
		if t.Off {
			slot = inventory.Offhand
		}
		b.s.Happened(p, "minecraft:player_interacted_with_entity", Happening{Item: p.Inventory.Get(slot), Entity: e})
	}
	return true
}

// Attacking notices a hit on an interaction. It counts as one point of damage by nobody, whatever the weapon.
func (b beings) Attacking(p *entities.Player, e *entity.Entity, can bool) bool {
	if !b.Listener.Attacking(p, e, can) {
		return false
	}
	if e.Removed == entity.Alive && b.s.isInteraction(e) {
		src := b.s.env.Entities().Damage("minecraft:generic")
		b.s.Happened(p, "minecraft:player_hurt_entity", Happening{Source: &src, Dealt: 1, Taken: 1, Entity: e})
	}
	return true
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
	s := b.s
	by, st := s.of(src.By), s.of(e)
	if who, ok := entities.Backer(src.By); ok {
		if s.heard.hits == nil {
			s.heard.hits = map[entity.ID]hit{}
		}
		s.heard.hits[e.ID] = hit{who, s.heard.now}
	}
	if by == nil && st == nil {
		return true
	}
	h.Done = func(x entities.Harm) {
		about := Happening{Source: &src, Dealt: x.Dealt, Taken: x.Taken, Blocked: x.Blocked}
		if by != nil {
			about.Entity = e
			s.Happened(by.p, "minecraft:player_hurt_entity", about)
		}
		if st != nil {
			about.Entity = src.By
			s.Happened(st.p, "minecraft:entity_hurt_player", about)
		}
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
	if killer == nil && hurt && s.heard.now-last.at <= creditLasts && last.by != e.UUID {
		if p := s.env.Entities().PlayerByUUID(last.by); p != nil {
			killer = s.of(p.Entity)
		}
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

func (b beings) Resting(p *entities.Player, bed geom.BlockPos, how entities.BedResult, light bool) entities.BedResult {
	how = b.Listener.Resting(p, bed, how, light)
	if how == entities.Sleeps && !b.s.strewn(p, bed) {
		b.s.Happened(p, "minecraft:slept_in_bed", Happening{})
	}
	return how
}

// strewn reports whether a bed is one of straw, which does not count.
func (s *Service) strewn(p *entities.Player, bed geom.BlockPos) bool {
	l := s.env.Entities().Level(p.Entity)
	if l == nil {
		return false
	}
	state, _ := l.Blocks.Get(bed)
	return s.env.Items.Data.BlockOf(state).Class == "StrawBedBlock"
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
func (b beings) Respawning(p *entities.Player, to *entities.Place, lost bool) {
	b.Listener.Respawning(p, to, lost)
	if st := b.s.of(p.Entity); st != nil {
		st.watch.forget()
	}
}

func (b beings) Fishing(p *entities.Player, c *entities.Catch) bool {
	if !b.Listener.Fishing(p, c) {
		return false
	}
	h := Happening{Entity: c.Got, Items: []item.Stack{c.Rod}}
	switch {
	case c.Got == nil:
		return true
	case c.State == entities.CaughtFish:
		h.Entity = c.Hook
	case c.State != entities.CaughtEntity:
		return true
	}
	if it, ok := c.Got.Logic.(*entities.Item); ok {
		h.Item = it.Stack
	}
	b.s.Happened(p, "minecraft:fishing_rod_hooked", h)
	return true
}

func (b beings) Reviving(e *entity.Entity, hand uint8) bool {
	st, slot := b.s.of(e), inventory.Offhand
	var totem item.Stack
	if st != nil {
		if hand == entities.MainHand {
			slot = st.p.Held
		}
		totem = st.p.Inventory.Get(slot)
	}
	if !b.Listener.Reviving(e, hand) {
		return false
	}
	if st != nil && hand != entities.NoTotem {
		b.s.Happened(st.p, "minecraft:used_totem", Happening{Item: totem})
	}
	return true
}

// Afflicting keeps every change of an effect until the next look, with who has given it. All that end together are one change.
func (b beings) Afflicting(e *entity.Entity, was, now entities.Effect, x entities.Affliction, replace bool) (replaces, ok bool) {
	replaces, ok = b.Listener.Afflicting(e, was, now, x, replace)
	if st := b.s.of(e); st != nil && ok && (was.Ticks == 0 || now.Ticks == 0 || replaces) {
		if w := &st.watch; !x.Clear || !w.cleared {
			w.givers, w.cleared = append(w.givers, x.By), w.cleared || x.Clear
		}
	}
	return replaces, ok
}

const (
	assembled   = "BUILD_" // how the reasons of golems begin
	golemPride  = 5        // blocks from which players count as its makers
	crafterView = 8
)

func (b beings) Spawning(e *entity.Entity, l *tick.Level, why entities.Reason) bool {
	if !b.Listener.Spawning(e, l, why) {
		return false
	}
	if strings.HasPrefix(string(why), assembled) {
		b.s.near(l, entity.Grow(e.Body.Box(), golemPride, golemPride, golemPride), "minecraft:summoned_entity", Happening{Entity: e})
	}
	return true
}

func (b beings) Untying(e *entity.Entity, p *entities.Player, why entities.Untying, off bool, drops *bool) bool {
	ok := b.Listener.Untying(e, p, why, off, drops)
	if ok && why == entities.ByHand {
		b.s.heard.freed = e.ID
	}
	return ok
}

// Touched is told when a player has done something with an entity, and with what.
func (s *Service) Touched(p *entities.Player, e *entity.Entity, with item.Stack) {
	if s.heard.freed == e.ID {
		with = item.Stack{}
	}
	s.heard.freed = 0
	if d := s.env.Items.Data; d.Entities[e.Type].Key == "minecraft:minecart" && d.Version.Protocol < cartsCount {
		return
	}
	s.Happened(p, "minecraft:player_interacted_with_entity", Happening{Item: with, Entity: e})
}

// Feat notices what blocks tell about themselves.
func (s *Service) Feat(at blocks.Place, what blocks.Feat, by *entity.Entity, name key.Key, n int, of []item.Stack) {
	number, around := float64(n), block.Placed(geom.AABB{Max: geom.Vec3{X: 1, Y: 1, Z: 1}}, at.Pos)
	switch what {
	case blocks.TargetHit:
		if x, ok := by.Logic.(*entities.Projectile); ok {
			if st := s.of(s.thrower(by, x.Owner)); st != nil {
				s.Happened(st.p, "minecraft:target_hit", Happening{Entity: by, At: &at.Pos, State: &at.State, Number: &number})
			}
		}
	case blocks.LootFound:
		if st := s.of(by); st != nil {
			s.Happened(st.p, "minecraft:player_generates_container_loot", Happening{Name: name})
		}
	case blocks.CrafterThrew:
		s.near(at.Level, entity.Grow(around, crafterView, crafterView, crafterView), "minecraft:crafter_recipe_crafted", Happening{Name: name, Items: of})
	case blocks.BeaconLit:
		around.Max = around.Min // from its lower corner, and the pyramid
		around.Min.Y -= 4
		s.near(at.Level, entity.Grow(around, 10, 5, 10), "minecraft:construct_beacon", Happening{Number: &number})
	}
}

// near is Happened for every player in an area.
func (s *Service) near(l *tick.Level, area geom.AABB, trigger key.Key, h Happening) {
	if s.tree.triggers[trigger] == nil {
		return
	}
	l.Ents.InBox(area, func(e *entity.Entity) bool {
		if st := s.of(e); st != nil {
			s.Happened(st.p, trigger, h)
		}
		return true
	})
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

func (g ground) Placing(p blocks.Player, at blocks.Place, old registry.State, more []blocks.Change, against geom.BlockPos, off bool) bool {
	with := p.Held(off)
	if !g.Listener.Placing(p, at, old, more, against, off) {
		return false
	}
	st := g.s.of(p.Body())
	if now, _ := at.Level.Blocks.Get(at.Pos); st != nil && now == at.State { // otherwise somebody has put something else there
		g.s.Happened(st.p, "minecraft:placed_block", Happening{Item: with, At: &at.Pos, State: &at.State})
	}
	return true
}
