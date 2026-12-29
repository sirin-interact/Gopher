package progress

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	placeEvery  = 20   // ticks between looks at where a player is
	touchMargin = 1e-5 // that a body has to be inside of a block

	effectTypes    = "minecraft:mob_effect"
	savedEntrance  = "entered_nether_pos"
	levitationName = "minecraft:levitation"

	tickTrigger  key.Key = "minecraft:tick"
	placeTrigger key.Key = "minecraft:location"
	enterTrigger key.Key = "minecraft:enter_block"
	liftTrigger  key.Key = "minecraft:levitation"
)

// watch is how a player was when somebody last looked.
type watch struct {
	level     *tick.Level // nil until somebody has looked, and after a death
	dimension key.Key
	at        geom.Vec3

	fall, lift, lava way // falling, levitating, and riding something through lava
	vehicle          entity.ID
	riders           []entity.ID // of the vehicle

	rev     uint64 // of the inventory
	carried [inventory.PlayerSize]item.Stack
	effects []effect // by id
	ailed   bool     // there was one
}

// way is something that goes on for a while, and where it began.
type way struct {
	goes  bool
	from  geom.Vec3
	since uint64
}

type effect struct {
	Effect
	works bool
}

func (w *way) follow(goes bool, at geom.Vec3, now uint64) {
	if goes && !w.goes {
		w.from, w.since = at, now
	}
	w.goes = goes
}

// forget makes the next look a first one. What a player carries stays the same.
func (w *watch) forget() {
	w.level, w.vehicle, w.riders = nil, 0, nil
	w.fall, w.lift, w.lava = way{}, way{}, way{}
}

// look finds out what nobody tells about: where a player is and what it carries.
func (s *Service) look(st *state, now uint64) {
	p, w := st.p, &st.watch
	l := s.env.Entities().Level(p.Entity)
	if l == nil || p.Dead() || p.Removed != entity.Alive {
		w.forget()
		return
	}
	if w.level != l {
		s.arrive(st, l)
	}
	if st.awaits(s.tree.steady.tick) {
		s.happened(st, tickTrigger, Happening{})
	}
	if (now+uint64(p.ID))%placeEvery == 0 {
		s.happened(st, placeTrigger, Happening{})
	}
	s.lookInside(st)
	s.lookAround(st, l)
	if w.fall.goes && p.Fallen <= 0 {
		s.happened(st, "minecraft:fall_from_height", Happening{Start: &w.fall.from})
	}
	if b := p.Blown; b != nil && !w.fall.goes && p.Fallen > 0 && b.At.Y <= p.Body.Pos.Y {
		s.happened(st, "minecraft:fall_after_explosion", Happening{Start: &b.At, Entity: b.By})
	}
	w.fall.follow(p.Fallen > 0, w.at, now) // it was still standing there a tick ago
	s.lookBelow(st, l, now)
	s.lookForEffects(st, now)
	w.at = p.Body.Pos
}

// Idles is Turn for a player to whom nothing happens. It reports false, and has changed nothing, when something may. Several
// goroutines may call it at once, each for its own players.
func (s *Service) Idles(p *entities.Player, now uint64) bool {
	st := s.players[p.ID]
	if st == nil || !st.joined || st.gains.paying || p.Dead() || p.Removed != entity.Alive || p.Vehicle != 0 {
		return false
	}
	w, g, r, l := &st.watch, &st.gains, &st.learned, s.env.Entities().Level(p.Entity)
	switch {
	case l == nil || w.level != l || w.vehicle != 0 || w.rev != st.screen.Inv.Rev() || w.fall.goes && p.Fallen <= 0 || p.Blown != nil && p.Fallen > 0:
	case len(st.pending)+len(g.unpaid)+len(g.asked)+len(r.used)+len(r.asking)+len(r.lost)+len(r.fresh) > 0 || r.again != nil || r.ghost != nil:
	case st.view.shown == nil || len(st.view.changes)+len(st.view.moved) > 0 || s.recipes.stale:
	case st.awaits(s.tree.steady.tick) || (now+uint64(p.ID))%placeEvery == 0 && st.awaits(s.tree.steady.place):
	case s.env.Effect != nil && (w.ailed || s.env.Ailing == nil || s.env.Ailing(p)) || s.entersAny(st, l):
	default:
		g.led, r.clicked, w.lava, w.lift.goes = false, false, way{}, false
		w.fall.follow(p.Fallen > 0, w.at, now)
		w.at = p.Body.Pos
		return true
	}
	return false
}

// arrive notices that a player is in another level than before.
func (s *Service) arrive(st *state, l *tick.Level) {
	p, w := st.p, &st.watch
	known, from, to, left := w.level != nil, w.dimension, s.dimension(l), w.at
	w.forget()
	w.level, w.dimension, w.at = l, to, p.Body.Pos
	if !known || from == to {
		return
	}
	var start *geom.Vec3
	if from == overworld && to == nether {
		p.Kept().Put(savedEntrance, nbt.NewList(nbt.Double, left.X, left.Y, left.Z))
	} else if to != nether {
		start = entrance(p.Kept())
		p.Kept().Delete(savedEntrance)
	}
	s.happened(st, "minecraft:changed_dimension", Happening{From: from, Name: to})
	if from == nether && to == overworld && start != nil {
		s.happened(st, "minecraft:nether_travel", Happening{Start: start})
	}
}

// entrance reads where a player has left the overworld for the nether, or returns nil.
func entrance(c *nbt.Compound) *geom.Vec3 {
	l, _ := c.List(savedEntrance)
	if l.Len() != 3 {
		return nil
	}
	x, okX := nbt.AsFloat64(l.Items[0])
	y, okY := nbt.AsFloat64(l.Items[1])
	z, okZ := nbt.AsFloat64(l.Items[2])
	if !okX || !okY || !okZ {
		return nil
	}
	return &geom.Vec3{X: x, Y: y, Z: z}
}

// lookInside compares what a player carries with the last time.
func (s *Service) lookInside(st *state) {
	w, inv := &st.watch, st.screen.Inv
	if w.rev == inv.Rev() {
		return
	}
	w.rev = inv.Rev()
	var changed [inventory.PlayerSize]bool
	before := w.carried
	for i, was := range before {
		if now := inv.Get(i); !item.Equal(was, now) {
			if _, shown := st.screen.SlotOf(i); shown {
				w.carried[i], changed[i] = now, true
			} else {
				w.rev = 0 // look again until the window shows the place
			}
		}
	}
	for i, x := range w.carried {
		if changed[i] && s.carries(st, i, before[i], x) {
			s.happened(st, "minecraft:inventory_changed", Happening{Item: x, Items: w.carried[:]})
		}
	}
}

// carries tells the listener about a change and returns whether it counts. An earlier one may have closed the window.
func (s *Service) carries(st *state, place int, was, now item.Stack) bool {
	slot, shown := st.screen.SlotOf(place)
	return !shown || s.env.Listener.Carrying(st.p, slot, was, now)
}

// lookAround tells of the blocks that a player is in.
func (s *Service) lookAround(st *state, l *tick.Level) {
	s.entered(st, l, func(at geom.BlockPos, state registry.State) bool {
		s.inside(st, at, state)
		return true
	})
}

// entersAny reports whether lookAround has anything to tell.
func (s *Service) entersAny(st *state, l *tick.Level) (any bool) {
	s.entered(st, l, func(geom.BlockPos, registry.State) bool {
		any = true
		return false
	})
	return any
}

// entered yields the blocks that a player is in and that some of its criteria may be about.
func (s *Service) entered(st *state, l *tick.Level, yield func(geom.BlockPos, registry.State) bool) {
	p := st.p
	if p.Mode == entities.Spectator || !st.awaits(s.tree.steady.enter) {
		return
	}
	box := entity.Grow(p.Body.Box(), -touchMargin, -touchMargin, -touchMargin)
	from, to := command.BlockAt(box.Min), command.BlockAt(box.Max)
	for y := from.Y; y <= to.Y; y++ {
		for z := from.Z; z <= to.Z; z++ {
			for x := from.X; x <= to.X; x++ {
				at := geom.BlockPos{X: x, Y: y, Z: z}
				if state, ok := l.Blocks.Get(at); ok && s.env.Items.Data.States[state].Flags&registry.Air == 0 && s.mayEnter(st, state) && !yield(at, state) {
					return
				}
			}
		}
	}
}

// mayEnter saves describing blocks that nothing asks for, because players stand in grass and water all the time.
func (s *Service) mayEnter(st *state, state registry.State) bool {
	block := s.env.Items.Data.States[state].Block
	return slices.ContainsFunc(s.tree.steady.enter.any, func(at int32) bool {
		c := s.tree.criteria[at]
		return st.wants(c, at) && (c.test.blocks == nil || slices.Contains(c.test.blocks, block))
	})
}

func (s *Service) inside(st *state, at geom.BlockPos, state registry.State) {
	s.happened(st, enterTrigger, Happening{At: &at, State: &state})
}

// lookBelow follows what a player rides.
func (s *Service) lookBelow(st *state, l *tick.Level, now uint64) {
	p, w := st.p, &st.watch
	var v *entity.Entity
	if p.Vehicle != 0 {
		v = l.Ents.ByID(p.Vehicle)
	}
	if v == nil {
		w.vehicle, w.riders, w.lava = 0, w.riders[:0], way{}
		return
	}
	// It also counts when somebody else gets on.
	more := v.ID != w.vehicle || slices.ContainsFunc(v.Riders, func(id entity.ID) bool { return !slices.Contains(w.riders, id) })
	w.vehicle, w.riders = v.ID, append(w.riders[:0], v.Riders...)
	if more {
		s.happened(st, "minecraft:started_riding", Happening{Entity: v})
	}
	body := entities.LivingOf(v)
	w.lava.follow(body != nil && body.Fluids().Lava > 0, p.Body.Pos, now)
	if w.lava.goes {
		s.happened(st, "minecraft:ride_entity_in_lava", Happening{Entity: v, Start: &w.lava.from})
	}
}

func (s *Service) lookForEffects(st *state, now uint64) {
	p, w, kinds := st.p, &st.watch, s.env.Items.Data.Reg[effectTypes]
	if s.env.Effect == nil || kinds == nil {
		return
	}
	if !w.ailed && s.env.Ailing != nil && !s.env.Ailing(p) {
		w.lift.goes = false
		return
	}
	if w.ailed = false; w.effects == nil {
		w.effects = make([]effect, len(kinds.Keys))
	}
	changed, floats := false, false
	for i, was := range w.effects {
		var is effect
		if e, ok := s.env.Effect(p, registry.ID(i)); ok {
			is, w.ailed = effect{e, true}, true
			floats = floats || kinds.Keys[i] == levitationName
		}
		w.effects[i] = is
		longer := uint32(is.Ticks) > uint32(was.Ticks) // one that never ends is longer than any other
		is.Ticks = was.Ticks
		changed = changed || longer || is != was
	}
	if changed {
		s.happened(st, "minecraft:effects_changed", Happening{})
	}
	if w.lift.follow(floats, p.Body.Pos, now); floats && st.awaits(s.tree.steady.lift) {
		n := float64(now - w.lift.since)
		s.happened(st, liftTrigger, Happening{Start: &w.lift.from, Number: &n})
	}
}
