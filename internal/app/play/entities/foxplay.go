package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	foxNods      = 70 // looks, at most, that it stands before it sleeps
	foxEars      = 12 // blocks
	foxEarsUp    = 6
	foxShadeWait = 100 // looks, and half as many at first
	foxShadeSide = 10  // blocks
	foxShadeUp   = 3
	foxShadePace = 1.25

	foxRestOdds  = 50
	foxRestLeast = 80 // ticks in which it looks at one side
	foxRestMore  = 20
	foxRestTurns = 2 // at least, and up to twice as many

	foxVisitOdds = 120
	foxVisitFrom = 64 // blocks to a village
	foxVisitStep = 10

	foxBerrySide = 16 // blocks
	foxBerryUp   = 4
	foxBerryWait = 100
	foxBerryPick = 20  // half ticks that it takes
	foxBerryTire = 200 // half ticks to get there
	foxBerryNear = 2.0 // blocks
	foxSniffOdds = 10

	foxFetchSide = 8 // blocks
	foxFetchWait = 20
	foxSpitDelay = 40

	foxHungry   = 601 // ticks until it eats what it has in its mouth
	foxChews    = 561
	foxChewOdds = 10

	foxScreams     = 16 // blocks to the closest player, at least
	foxScreamOdds  = 10 // one of so many calls
	foxScreamForce = 2
)

// foxLives is what a fox does in every tick.
func foxLives(t *thought) {
	x := foxOf(t.m)
	x.wary = max(x.wary-1, 0)
	if now, ok := t.e.Meta[x.finds.foxFlags].(int8); ok && uint8(now) != x.shown {
		t.plan(deed{do: foxAdopts})
	} else {
		if !t.odd() {
			x.bits = x.held // it may have been loaded in a pose that nothing keeps it in
		}
		if x.flags() != x.shown || x.bits&foxSits != 0 != x.seat.wants {
			t.plan(deed{do: foxShows})
		}
	}
	x.takesAim(t)
	x.eats(t)
	t.foxGathers()
	x.alone = t.w.room.darkness >= sunset && foxAway(t) > foxScreams*foxScreams
}

// foxAdopts takes over what somebody else has set in the flags of a fox since they were shown.
func foxAdopts(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := foxOf(m)
	now, _ := e.Meta[x.finds.foxFlags].(int8)
	if x.bits = uint8(now) &^ foxDefence; x.shown&^x.bits&(foxSleeps|foxSits) != 0 {
		x.wary = foxWary
	}
	x.held, x.seat = 0, seat{x.bits&foxSits != 0, x.bits&foxSits != 0}
	x.show(s, e)
}

func foxShows(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := foxOf(m)
	if x.seat.settles(s, e, x.bits&foxSits != 0); alive(e) {
		x.show(s, e)
	}
}

// --- sleep --------------------------------------------------------------------------------------------------------------

func foxIdles(t *thought) bool {
	m := t.m
	return t.prey() == nil && foxOf(m).wary == 0 && m.Love <= 0 && m.fluids.Water <= 0 && t.b.OnGround
}

func foxDrowsy(t *thought) bool {
	return t.w.room.Dim.SkyLight && t.w.room.darkness < sunset && foxIdles(t)
}

// foxNaps lets a fox sleep by day where it does not see the sky and nobody is around whom it minds.
func foxNaps(rank int8) goal {
	safe := func(t *thought) bool { return foxDrowsy(t) && !t.w.room.Open(blockAt(t.b.Pos)) }
	return goal{name: "fox_sleep", rank: rank, uses: walks | looks | jumps, begin: func(t *thought) bool {
		x := foxOf(t.m)
		if x.bits&foxSleeps != 0 {
			return safe(t)
		}
		if t.walking() {
			return false
		}
		if x.nods < 0 {
			x.nods = t.m.mind.dice.below(foxNods)
		}
		if x.nods > 0 {
			x.nods--
			return false
		}
		return safe(t) && !foxMinds(t)
	}, stay: func(t *thought) bool { return safe(t) && !foxMinds(t) }, run: func(t *thought) {
		t.halt()
		foxOf(t.m).poses(foxSleeps)
	}, end: func(t *thought) {
		x := foxOf(t.m)
		x.nods = -1
		x.poses(0)
	}}
}

// foxMinds reports whether anybody but another fox is so close to a fox that it does not rest, seen or not.
func foxMinds(t *thought) (found bool) {
	x := foxOf(t.m)
	t.w.room.ents.Around(entity.Grow(t.b.Box(), foxEars, foxEarsUp, foxEars), func(o *entity.Entity) bool {
		l := LivingOf(o)
		if l == nil {
			return true
		}
		if reach := max(foxEars*t.shows(o, l), leastSight); between(o.Body.Pos, t.b.Pos) > reach*reach {
			return true
		}
		switch l := o.Logic.(type) {
		case *Player:
			found = !l.Dead() && l.Mode != Creative && l.Mode != Spectator && !x.trusts(o.UUID) && !o.Flag(t.w.s.known.flags, flagSneaking)
		case *Mob:
			found = o.Type != t.e.Type && !l.Dead() && !petTame(o)
		case *Stand:
			found = true
		}
		return !found
	})
	return found
}

// foxSeeksShade makes a fox by day run out of the sun now and then. It looks no closer than whether a place sees the sky, and the ground does not.
func foxSeeksShade(rank int8) goal {
	return goal{name: "fox_seek_shelter", rank: rank, uses: walks, begin: func(t *thought) bool {
		x, here := foxOf(t.m), blockAt(t.b.Pos)
		if x.sunned--; x.sunned > 0 || !t.mayLook() {
			return false
		}
		x.sunned = foxShadeWait
		if !foxDrowsy(t) || !t.w.room.Open(here) {
			return false
		}
		d := &t.m.mind.dice
		for range placeTries {
			p := geom.BlockPos{X: here.X + d.spread(foxShadeSide), Y: here.Y + d.spread(foxShadeUp), Z: here.Z + d.spread(foxShadeSide)}
			if !t.w.room.Open(p) {
				return t.leave(middle(p), foxShadePace)
			}
		}
		return false
	}, stay: walking, end: halts}
}

// foxRests makes a fox sit down for a while now and then.
func foxRests(rank int8) goal {
	return goal{name: "fox_perch_and_search", rank: rank, uses: walks | looks | jumps, begin: func(t *thought) bool {
		x, d := foxOf(t.m), &t.m.mind.dice
		if !foxIdles(t) || x.bits&foxSits == 0 && (d.below(foxRestOdds) != 0 || foxMinds(t)) {
			return false
		}
		x.rests, x.turns = 0, foxRestTurns+d.below(foxRestTurns+1)
		return true
	}, stay: func(t *thought) bool {
		x := foxOf(t.m)
		return (x.rests > 0 || x.turns > 0) && foxIdles(t)
	}, run: func(t *thought) {
		x, m := foxOf(t.m), &t.m.mind
		if x.rests -= 2; x.rests <= 0 && x.turns > 0 {
			sin, cos := math.Sincos(2 * math.Pi * m.dice.share())
			x.rests, x.turns, m.glance = foxRestLeast+m.dice.below(foxRestMore), x.turns-1, geom.Vec3{X: cos, Y: float64(t.m.eyes), Z: sin}
		}
		t.lookAt(plus(t.b.Pos, m.glance), mostHeadTurn)
		t.halt()
		x.poses(foxSits)
	}, end: func(t *thought) { foxOf(t.m).poses(0) }}
}

// foxVisits takes a fox by night a few steps closer to a village, or around in it.
func foxVisits(rank int8, pace float64) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		d, here := &t.m.mind.dice, t.b.Pos
		if t.w.room.darkness < sunset || !foxIdles(t) || d.below(foxVisitOdds) != 0 || !t.mayLook() {
			return false
		}
		home, ok := t.w.room.closestClaim(here, foxVisitFrom)
		if !ok {
			return false
		}
		aside := math.Pi / 3
		if d.below(2) == 0 {
			aside = math.Pi // it takes its time
		}
		sin, cos := math.Sincos(math.Atan2(home.Z-here.Z, home.X-here.X) + (2*d.share()-1)*aside)
		p := t.w.paths.Ground(blockAt(plus(here, geom.Vec3{X: cos * foxVisitStep, Z: sin * foxVisitStep})), foxVisitStep)
		return t.w.paths.Stands(p) && t.leave(middle(p), pace)
	}, stay: walking, end: halts}
}

// closestClaim returns the closest place within reach that a villager has claimed.
func (r *room) closestClaim(at geom.Vec3, reach float64) (home geom.Vec3, found bool) {
	around, least := reach+claimReach, reach*reach
	r.ents.InBox(entity.Grow(geom.AABB{Min: at, Max: at}, around, around, around), func(o *entity.Entity) bool {
		for _, claim := range ClaimsOf(o) {
			if p := middle(claim.Pos); claim.Dim == r.Dim.Key && between(p, at) < least {
				home, least, found = p, between(p, at), true
			}
		}
		return true
	})
	return home, found
}

// --- berries ------------------------------------------------------------------------------------------------------------

// foxBerries returns the states of the plants that foxes pick.
func (s *Entities) foxBerries() []registry.State {
	list := s.statesOf(func(b *registry.Block, _ registry.ID) bool {
		return b.Class == "SweetBerryBushBlock" || b.Class == "CaveVinesBlock" || b.Class == "CaveVinesPlantBlock"
	})
	ripe := list[:0]
	for _, v := range list {
		b := s.data.BlockOf(v)
		age, _ := b.Value(v, "age")
		if full, vine := b.Value(v, "berries"); full == "true" || !vine && age >= "2" {
			ripe = append(ripe, v)
		}
	}
	return ripe
}

// foxForages takes a fox to berries, which it picks after a while.
func foxForages(rank int8) goal {
	return goal{name: "fox_eat_berries", rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		x := foxOf(t.m)
		if (t.e.Age+int32(t.e.ID))%foxBerryWait != 0 || !foxIdles(t) || !t.w.s.rule(t.w.room.Level, "minecraft:mob_griefing") {
			return false
		}
		at, ok := t.seek(foxBerrySide, foxBerryUp, x.finds.berries)
		if !ok || !t.mayLook() {
			return false
		}
		x.spot, x.picks, x.rests = at, 0, foxBerryTire
		if petNear(middle(at), t.b.Pos, foxBerryNear) {
			return true
		}
		return t.leave(middle(at), foxRun)
	}, stay: func(t *thought) bool {
		x := foxOf(t.m)
		state, _ := t.w.room.Blocks.Get(x.spot)
		return x.rests > 0 && isOne(x.finds.berries, state) && t.prey() == nil && (t.walking() || petNear(middle(x.spot), t.b.Pos, foxBerryNear))
	}, run: func(t *thought) {
		x, at := foxOf(t.m), middle(foxOf(t.m).spot)
		x.rests--
		t.lookAt(at, headTurn)
		if !petNear(at, t.b.Pos, foxBerryNear) {
			return
		}
		t.halt()
		if x.picks++; x.picks == 1 || t.m.mind.dice.below(foxSniffOdds) == 0 {
			t.plan(deed{do: foxSniffs})
		}
		if x.picks >= foxBerryPick {
			x.picks = 0
			t.plan(deed{do: foxHarvests, at: at})
		}
	}, end: halts}
}

func foxSniffs(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.play(e, "minecraft:entity.fox.sniff", 1, 1, true)
}

// foxHarvests picks berries. One goes into the mouth when that is empty, the others fall down.
func foxHarvests(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r, at := s.roomOf(e), blockAt(d.at)
	state, _ := r.Blocks.Get(at)
	if !isOne(foxOf(m).finds.berries, state) || !s.rule(r.Level, "minecraft:mob_griefing") {
		return
	}
	b := s.data.BlockOf(state)
	berry, sound, count := s.one("minecraft:glow_berries"), key.Key("minecraft:block.cave_vines.pick_berries"), int32(1)
	left, _ := b.With(state, "berries", "false")
	if b.Class == "SweetBerryBushBlock" {
		berry, sound, count = s.one("minecraft:sweet_berries"), "minecraft:block.sweet_berry_bush.pick_berries", 1+s.rand.Int32N(2)
		if age, _ := b.Value(state, "age"); age == "3" {
			count++
		}
		left, _ = b.With(state, "age", "1")
	}
	if !s.change(e, at, left) || !s.still(r, e, m) || berry.Count <= 0 {
		return
	}
	s.sound(r.Level, middle(at), sound, sourceBlocks, 1, 0.8+s.rand.Float32()*0.4)
	s.noise(e, noise.BlockChange)
	if m.Gear[MainHand].Count <= 0 {
		s.foxHolds(e, m, berry)
		count--
	}
	if count > 0 {
		s.Pop(r.Level, at, berry.WithCount(count))
	}
}

// --- the mouth ----------------------------------------------------------------------------------------------------------

// foxFood reports whether an item is food. Workers ask it, too, so it only knows the plain item.
func (s *Entities) foxFood(st item.Stack) bool {
	return st.Count > 0 && s.parts[st.Item] != nil && s.parts[st.Item][foodPart] != nil
}

// foxWants reports whether a fox would rather have something in its mouth than what is there.
func (s *Entities) foxWants(m *Mob, st item.Stack) bool {
	mouth := m.Gear[MainHand]
	return st.Count > 0 && (mouth.Count <= 0 || s.foxFood(st) && !s.foxFood(mouth))
}

// foxFetches takes a fox to things on the ground that it wants.
func foxFetches(rank int8) goal {
	fits := func(t *thought, o *entity.Entity) bool {
		if !alive(o) {
			return false
		}
		it, ok := o.Logic.(*Item)
		return ok && it.forMobs(o) && t.w.s.foxWants(t.m, it.Stack)
	}
	return goal{name: "fox_search_for_items", rank: rank, uses: walks, begin: func(t *thought) bool {
		if (t.e.Age+int32(t.e.ID))%foxFetchWait != 0 || !foxIdles(t) {
			return false
		}
		var best *entity.Entity
		most := math.Inf(1)
		t.w.room.ents.Around(entity.Grow(t.b.Box(), foxFetchSide, foxFetchSide/2, foxFetchSide), func(o *entity.Entity) bool {
			if d := between(o.Body.Pos, t.b.Pos); d < most && fits(t, o) {
				best, most = o, d
			}
			return true
		})
		if best == nil || !t.w.s.rule(t.w.room.Level, "minecraft:mob_griefing") || !t.mayLook() {
			return false
		}
		foxOf(t.m).prize = best.ID
		return t.leave(best.Body.Pos, foxRun)
	}, stay: func(t *thought) bool {
		return t.walking() && t.prey() == nil && fits(t, t.w.room.ents.ByID(foxOf(t.m).prize))
	}, end: halts}
}

// foxGathers picks up something that a fox touches and wants.
func (t *thought) foxGathers() {
	if (t.e.Age+int32(t.e.ID))%lookForItems != 0 || t.m.Dead() {
		return
	}
	t.w.room.ents.Around(entity.Grow(t.b.Box(), itemReach, 0, itemReach), func(o *entity.Entity) bool {
		it, ok := o.Logic.(*Item)
		if !ok || !it.forMobs(o) || !t.w.s.foxWants(t.m, it.Stack) {
			return true
		}
		t.plan(deed{do: foxTakes, other: o.ID})
		return false
	})
}

// foxTakes picks up one thing. A fox spits out what it had in its mouth.
func foxTakes(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	it, ok := o.Logic.(*Item)
	if !ok || !s.foxWants(m, it.Stack) {
		return
	}
	got := s.grab(e, m, o, it, 1)
	if got.Count <= 0 {
		return
	}
	was := m.Gear[MainHand]
	if s.foxHolds(e, m, got); was.Count > 0 {
		s.play(e, "minecraft:entity.fox.spit", 1, 1, true)
		s.shedAfter(e, s.Level(e), s.mouth(e), s.scattered(), was, foxSpitDelay)
	}
}

// foxHolds puts something into the mouth of a fox. What was there is gone.
func (s *Entities) foxHolds(e *entity.Entity, m *Mob, st item.Stack) {
	foxOf(m).chewed = 0
	if st.Count > 0 {
		SetDropChance(e, MainHand, alwaysDropped)
		m.Stays = true
	}
	s.rearm(e, m, MainHand, st)
	s.noise(e, noise.Action)
}

// eats counts how long a fox has had food in its mouth. After a while it chews, and then it eats.
func (x *Fox) eats(t *thought) {
	if !t.w.s.foxFood(t.m.Gear[MainHand]) {
		x.chewed = 0
		return
	}
	if x.chewed < foxHungry {
		x.chewed++
	}
	switch {
	case x.chewed < foxChews || x.bits&foxSleeps != 0 || !t.b.OnGround || t.prey() != nil:
	case x.chewed >= foxHungry:
		x.chewed = 0
		t.plan(deed{do: foxEats})
	case t.m.mind.dice.below(foxChewOdds) == 0:
		t.plan(deed{do: foxMunches})
	}
}

func foxMunches(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	s.munches(e, m)
	s.emit(e, "FOX_EAT")
}

// foxEats lets the food in the mouth work. A bowl stays there.
func foxEats(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	st := m.Gear[MainHand]
	if m.Dead() || !s.foxFood(st) {
		return
	}
	s.munches(e, m)
	left := shrunk(st)
	if left.Count <= 0 {
		left = s.petScraps(st)
	}
	s.foxHolds(e, m, left)
	stew, _ := s.part(st, stewPart).(*nbt.List)
	for c := range compounds(stew) {
		s.AddEffect(e, Effect{ID: s.data.ID(effectTypes, canonical(first(c.String("id")))), Ticks: number(c, "duration", 160), Flags: Visible | Icon}, ByFood, nil)
	}
	for c := range compounds(first(s.compoundPart(st, consumablePart).List("on_consume_effects"))) {
		if !alive(e) || m.Dead() {
			return
		}
		if kind, _ := c.String("type"); canonical(kind) == "minecraft:teleport_randomly" {
			s.foxVanishes(e, decimal(c, "diameter", 16))
			continue
		}
		s.workOf(e, nbt.NewList(nbt.CompoundKind, c), ByFood)
	}
}

// foxVanishes takes a fox that has eaten a chorus fruit less than a block above the ground somewhere around it.
func (s *Entities) foxVanishes(e *entity.Entity, diameter float64) {
	r, from := s.roomOf(e), e.Body.Pos
	for range scatterTries {
		at := geom.Vec3{X: from.X + (s.rand.Float64()-0.5)*diameter, Y: from.Y + (s.rand.Float64()-0.5)*diameter, Z: from.Z + (s.rand.Float64()-0.5)*diameter}
		spot, ok := s.landing(r, r.space, e.Body.Size, at)
		if spot.Y += at.Y - math.Floor(at.Y); !ok || !r.space.Free(e.Body.Size.At(spot), entity.Stance{}) {
			continue
		}
		if s.Dismount(e); !s.in(r, e) {
			return
		}
		if o := s.Teleport(e, Place{Level: r.Level, Pos: spot, Rot: e.Body.Rot}, "CONSUMABLE_EFFECT"); o != nil {
			s.jumped(o, r.Level, blockAt(from), "PARTICLES_CONSUME_EFFECT_TELEPORT")
			s.play(o, "minecraft:entity.fox.teleport", 1, 1, true)
		}
		return
	}
}
