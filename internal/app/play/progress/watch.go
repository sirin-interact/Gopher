package progress

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	placeEvery = 20   // ticks between looks at where a player is, counted from when it came
	rounding   = 1e-6 // of the steps of a player

	effectTypes    = "minecraft:mob_effect"
	savedEntrance  = "entered_nether_pos"
	levitationName = "minecraft:levitation"

	inventoryTrigger key.Key = "minecraft:inventory_changed"
	tickTrigger      key.Key = "minecraft:tick"
	placeTrigger     key.Key = "minecraft:location"
	enterTrigger     key.Key = "minecraft:enter_block"
	liftTrigger      key.Key = "minecraft:levitation"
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
	opened  bool             // a window, since the last look: all that the player carries counts as new in it
	effects []effect         // by id
	ails    []registry.ID    // those of them that there were
	givers  []*entity.Entity // one for each change of an effect since the last look, nil for nobody
	cleared bool             // all effects at once, since the last look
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

// news compares an effect with how it was. Clients hear again of one that goes on for long, and that counts, too.
func (is effect) news(was effect) (changed, again bool) {
	again = is.Ticks > 0 && is.Ticks < was.Ticks && is.Ticks%entities.RemindsEvery == 0
	longer := uint32(is.Ticks) > uint32(was.Ticks) // one that never ends is longer than any other
	is.Ticks = was.Ticks
	return longer || is != was, again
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
		w.givers, w.cleared = nil, false
		return
	}
	if w.level != l {
		s.arrive(st, l)
	}
	if st.awaits(s.tree.steady.tick) {
		s.happened(st, tickTrigger, Happening{})
	}
	if p.Age%placeEvery == 0 {
		s.happened(st, placeTrigger, Happening{})
	}
	if s.lookInside(st); p.Removed != entity.Alive || s.env.Entities().Level(p.Entity) != l { // a listener has sent it away
		return
	}
	s.lookAround(st, l)
	if w.fall.goes && p.Fallen <= 0 {
		s.happened(st, "minecraft:fall_from_height", Happening{Start: &w.fall.from})
	}
	if b := p.Blown; b != nil {
		switch falls := p.Fallen > 0; {
		case b.Amid:
			b.Amid = falls
		case falls && b.At.Y <= p.Body.Pos.Y:
			s.happened(st, "minecraft:fall_after_explosion", Happening{Start: &b.At, Entity: b.By})
			p.Blown = nil
		case falls:
			b.Fell = true
		case b.Fell && s.env.Items.Data.Version.Protocol >= entities.EveryBlast:
			p.Blown = nil // that fall is over
		}
	}
	w.fall.follow(p.Fallen > 0, p.Body.Pos, now) // the first tick of a fall does not count
	s.lookBelow(st, l, now)
	s.lookForEffects(st, now)
	w.at = p.Body.Pos
}

// Idles is Turn for a player to whom nothing happens. It reports false, and has changed nothing, when something may. Several
// goroutines may call it at once, each for its own players.
func (s *Service) Idles(p *entities.Player, now uint64) bool {
	st := s.players[p.ID]
	if st == nil || !st.joined || st.gains.paying || p.Vehicle != 0 {
		return false
	}
	w, g, r, l := &st.watch, &st.gains, &st.learned, s.env.Entities().Level(p.Entity)
	switch {
	case len(st.pending)+len(g.unpaid)+len(g.asked)+len(r.used)+len(r.asking)+len(r.lost)+len(r.fresh) > 0 || r.again != nil || r.ghost != nil:
	case st.view.shown == nil || len(st.view.changes)+len(st.view.moved) > 0 || s.recipes.stale:
	case p.Dead() || p.Removed != entity.Alive:
		if w.level != nil || w.givers != nil || w.cleared {
			return false
		}
		g.led, r.clicks = false, 0
		return true
	case l == nil || w.level != l || w.vehicle != 0 || w.rev != st.screen.Inv.Rev() || w.fall.goes && p.Fallen <= 0 || p.Blown != nil && (p.Fallen > 0 || p.Blown.Amid):
	case st.awaits(s.tree.steady.tick) || p.Age%placeEvery == 0 && s.mayBeHere(st):
	case s.entersAny(st, l) || !s.ailsOn(st):
	default:
		for _, id := range w.ails {
			w.effects[id].Effect, _ = s.env.Effect(p, id)
		}
		g.led, r.clicks, w.lava, w.lift.goes = false, 0, way{}, false
		w.fall.follow(p.Fallen > 0, p.Body.Pos, now)
		w.at = p.Body.Pos
		return true
	}
	return false
}

// mayBeHere reports whether the place of a player can meet a criterion, also when only the tick goroutine could tell.
func (s *Service) mayBeHere(st *state) bool {
	g := s.tree.steady.place
	if !st.awaits(g) {
		return false
	}
	var x *occasion
	for _, at := range g.any {
		c := s.tree.criteria[at]
		if !st.wants(c, at) {
			continue
		}
		if !c.test.looks {
			return true
		}
		if x == nil {
			x = s.occasion(st, &Happening{})
		}
		if c.test.meets(x) {
			return true
		}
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
	opened := w.opened
	w.opened = false
	var changed [inventory.PlayerSize]bool
	before := w.carried
	for i, was := range before {
		if now := inv.Get(i); !item.Equal(was, now) {
			if _, shown := st.screen.SlotOf(i); shown {
				w.carried[i], changed[i] = now, true
			} else if i > inventory.Offhand {
				w.carried[i] = now // no window shows it, so it only counts when something else changes
			} else {
				w.rev = 0 // look again until the window shows the place
			}
		}
	}
	cleared := false // slots that become empty together, such as by a command, are one change
	results := make(map[*criterion]bool)
	for i, x := range w.carried {
		if !changed[i] && (!opened || x.Empty()) {
			continue
		}
		if !s.here(st) {
			return
		}
		// An earlier listener may have changed the window.
		slot, shown := st.screen.SlotOf(i)
		if changed[i] && shown && !s.env.Listener.Carrying(st.p, slot, before[i], x) {
			continue
		}
		if opened && shown && !x.Empty() || changed[i] && (!x.Empty() || !cleared) {
			s.inventoryChanged(st, x, results)
			cleared = cleared || x.Empty()
		}
	}
}

// inventoryChanged shares only the tests of the whole inventory across a batch.
// Each change still counts in order. A listener may change the player between slots.
func (s *Service) inventoryChanged(st *state, stack item.Stack, results map[*criterion]bool) {
	g := s.tree.triggers[inventoryTrigger]
	if !st.awaits(g) {
		return
	}
	var full *occasion
	lists := [3][]int32{g.any, g.byName[""], nil}
	if !stack.Empty() {
		lists[2] = g.byItem[stack.Item]
	}
	for _, list := range lists {
		for _, at := range list {
			c := s.tree.criteria[at]
			if !st.wants(c, at) {
				continue
			}
			var fits bool
			switch inv := c.test.inventory; {
			case inv == nil:
				if full == nil {
					full = s.occasion(st, &Happening{Item: stack, Items: st.watch.carried[:]})
				}
				fits = c.test.meets(full)
			case inv.one:
				fits = inv.fits(stack, st.watch.carried[:])
			default:
				var known bool
				if fits, known = results[c]; !known {
					fits = inv.fits(stack, st.watch.carried[:])
					results[c] = fits
				}
			}
			if fits {
				st.meet(at)
			}
		}
	}
}

// lookAround tells of the blocks that a player is in, or has walked through since the last look.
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

// entered yields the blocks on the way of a player since the last look that some of its criteria may be about.
func (s *Service) entered(st *state, l *tick.Level, yield func(geom.BlockPos, registry.State) bool) {
	p := st.p
	if p.Mode == entities.Spectator || !st.awaits(s.tree.steady.enter) {
		return
	}
	from, to, pace := st.watch.at, p.Body.Pos, p.Pace()
	if max(math.Abs(to.X-from.X-pace.X), math.Abs(to.Y-from.Y-pace.Y), math.Abs(to.Z-from.Z-pace.Z)) > rounding {
		from = to // it was moved, and has not walked
	}
	for at := range entities.Crossed(p.Body.Size, from, to) {
		if state, ok := l.Blocks.Get(at); ok && s.env.Items.Data.States[state].Flags&registry.Air == 0 && s.mayEnter(st, state) && !yield(at, state) {
			return
		}
	}
}

// mayEnter saves describing blocks that nothing asks for, because players stand in grass and water all the time.
func (s *Service) mayEnter(st *state, state registry.State) bool {
	block := s.env.Items.Data.States[state].Block
	g := s.tree.steady.enter
	wanted := func(at int32) bool { return st.wants(s.tree.criteria[at], at) }
	return slices.ContainsFunc(g.any, wanted) || slices.ContainsFunc(g.byBlock[block], wanted)
}

func (s *Service) inside(st *state, at geom.BlockPos, state registry.State) {
	g := s.tree.steady.enter
	if !st.awaits(g) {
		return
	}
	var full *occasion
	s.tree.blocks(g.any, g.byBlock[s.env.Items.Data.States[state].Block], nil, func(i int32) {
		c := s.tree.criteria[i]
		if !st.wants(c, i) {
			return
		}
		if fits := c.test.enter; fits != nil {
			if fits(state) {
				st.meet(i)
			}
			return
		}
		if full == nil {
			p, v := at, state
			full = s.occasion(st, &Happening{At: &p, State: &v})
		}
		if c.test.meets(full) {
			st.meet(i)
		}
	})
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
	before := w.lava.goes
	if w.lava.follow(body != nil && body.Fluids().Lava > 0, p.Body.Pos, now); before && w.lava.goes {
		s.happened(st, "minecraft:ride_entity_in_lava", Happening{Entity: v, Start: &w.lava.from})
	}
}

// ailsOn reports whether lookForEffects has nothing to tell, because a player has no effects or the same as before.
func (s *Service) ailsOn(st *state) bool {
	w, kinds := &st.watch, s.env.Items.Data.Reg[effectTypes]
	if s.env.Effect == nil {
		return true
	}
	if len(w.givers) > 0 || s.env.Ailing == nil || s.env.Ailing(st.p) != len(w.ails) {
		return false
	}
	return !slices.ContainsFunc(w.ails, func(id registry.ID) bool {
		is := effect{works: true}
		var ok bool
		is.Effect, ok = s.env.Effect(st.p, id)
		changed, again := is.news(w.effects[id])
		return !ok || changed || again || kinds.Keys[id] == levitationName
	})
}

func (s *Service) lookForEffects(st *state, now uint64) {
	p, w, kinds := st.p, &st.watch, s.env.Items.Data.Reg[effectTypes]
	givers := w.givers
	if w.givers, w.cleared = nil, false; s.env.Effect == nil || kinds == nil {
		return
	}
	if len(w.ails)+len(givers) == 0 && s.env.Ailing != nil && s.env.Ailing(p) == 0 {
		w.lift.goes = false
		return
	}
	if w.ails = w.ails[:0]; w.effects == nil {
		w.effects = make([]effect, len(kinds.Keys))
	}
	changed, floats := false, false
	for i, was := range w.effects {
		var is effect
		if e, ok := s.env.Effect(p, registry.ID(i)); ok {
			is, w.ails = effect{e, true}, append(w.ails, registry.ID(i))
			floats = floats || kinds.Keys[i] == levitationName
		}
		w.effects[i] = is
		other, again := is.news(was)
		if changed = changed || other; again {
			givers = append(givers, nil)
		}
	}
	if changed && len(givers) == 0 {
		givers = append(givers, nil)
	}
	for _, by := range givers {
		s.happened(st, "minecraft:effects_changed", Happening{Entity: by})
	}
	if w.lift.follow(floats, p.Body.Pos, now); floats && st.awaits(s.tree.steady.lift) {
		n := float64(now - w.lift.since)
		s.happened(st, liftTrigger, Happening{Start: &w.lift.from, Number: &n})
	}
}
