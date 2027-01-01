package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Armadillo is what only armadillos have.
type Armadillo struct {
	State armadilloState
	Shut  bool  // what others know of its state; only a deed changes it
	Scute int32 // ticks until it sheds the next one, 0 before the first look

	left  int32 // ticks of the state
	peek  int32 // ticks until it looks out
	alarm int32 // ticks until it feels safe
}

type armadilloState uint8

const (
	armadilloIdle armadilloState = iota
	armadilloRolling
	armadilloScared
	armadilloUnrolling
)

var armadilloStates = [...]string{"idle", "rolling", "scared", "unrolling"}

const (
	armadilloSide  = 7.0 // blocks around it in which it is afraid
	armadilloUp    = 2.0
	armadilloSafe  = 50   // ticks without a threat until it unrolls
	armadilloWary  = 100  // ticks after a blow in which whoever has dealt it is a threat
	armadilloSheds = 6000 // ticks until a scute, and at most as many again
	armadilloBrush = 16   // points that a brush wears off

	armadilloRolls     = 11 // ticks to roll up
	armadilloUnrolls   = 30
	armadilloPeeks     = 150 // ticks from when it rolls up to its first peek and between two of them, and up to so many more
	armadilloPeeksMore = 301
	armadilloWatches   = 5 // ticks between two looks of one that is rolled up

	armadilloWalks = 0.46 // share of its pauses that end with a walk
	armadilloNeck  = 32   // degrees that it turns its head aside
)

func armadilloKind(f *farmFinds) *species {
	k := animal("armadillo", 2, 1.25, 1.25, "minecraft:armadillo_food")
	k.nature = func() nature { return &Armadillo{} }
	k.brained(armadilloWalks, true, temptedNear, 0)
	k.goals, k.firm = append(slices.Insert(k.goals, 0, armadilloStaysRolled(0)), gazes(7, gaze{player: 0.5, aside: 0.4, most: armadilloNeck})), armadilloNeck
	k.dreads = farmDread
	k.act = func(t *thought) { t.armadilloMinds(f.undead) }
	k.uses, k.wards, k.wounded, k.sound, k.shrill = armadilloBrushed, armadilloWards, armadilloWounded, armadilloSound, true
	k.mild = func(m *Mob) bool { return m.Nature.(*Armadillo).Shut }
	k.spawns, k.born = onBlocks("minecraft:armadillo_spawnable_on"), armadilloBorn
	return k
}

func armadilloBorn(s *Entities, e *entity.Entity, m *Mob, b *birth) {
	s.farmGroup(e, b, 1, farmBabies)
	m.Nature.(*Armadillo).Scute = armadilloSheds + s.rand.Int32N(armadilloSheds)
}

// rolled reports whether its shell protects it.
func (x *Armadillo) rolled() bool { return x.State != armadilloIdle }

func (x *Armadillo) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	name, _ := c.String("state")
	x.State = armadilloState(max(slices.Index(armadilloStates[:], name), 0))
	x.Scute = number(c, "scute_time", 0)
	if x.left, x.Shut = armadilloTime(x.State), x.rolled(); x.Shut {
		x.alarm = armadilloSafe
	}
}

func (x *Armadillo) save(_ *Entities, c *nbt.Compound) {
	c.Put("state", armadilloStates[x.State])
	note(c, "scute_time", x.Scute, x.Scute == 0)
}

func (x *Armadillo) rereads(_ *Entities, fresh nature) {
	f := fresh.(*Armadillo)
	if x.Scute = f.Scute; x.State != f.State {
		x.State, x.Shut, x.left, x.alarm = f.State, f.Shut, f.left, f.alarm
	}
}

func (x *Armadillo) show(s *Entities, e *entity.Entity) {
	s.mark(e, "Armadillo", "ARMADILLO_STATE", uint8(x.State))
}

// armadilloTime returns how many ticks a state lasts.
func armadilloTime(state armadilloState) int32 {
	return [...]int32{armadilloRolling: armadilloRolls, armadilloScared: armadilloSafe, armadilloUnrolling: armadilloUnrolls}[state]
}

// armadilloStaysRolled keeps one that is rolled up from everything else.
func armadilloStaysRolled(rank int8) goal {
	rolled := func(t *thought) bool { return t.m.Nature.(*Armadillo).rolled() }
	return goal{rank: rank, uses: walks | looks | jumps, begin: rolled, stay: rolled, run: halts}
}

// armadilloMinds rolls an armadillo up and lets it look out again. It also counts the time to its next scute.
func (t *thought) armadilloMinds(undead []registry.ID) {
	x, d := t.m.Nature.(*Armadillo), &t.m.mind.dice
	if !t.m.Baby() {
		if x.Scute <= 0 {
			x.Scute = armadilloSheds + d.below(armadilloSheds)
		} else if x.Scute--; x.Scute <= 0 {
			x.Scute = armadilloSheds + d.below(armadilloSheds)
			t.plan(deed{do: armadilloDrops})
		}
	}
	shut := x.rolled()
	every := int32(brainLooks)
	if shut && x.State != armadilloUnrolling {
		every = armadilloWatches
	}
	looks := (t.e.Age+int32(t.e.ID))%every == 0
	if x.alarm = max(x.alarm-1, 0); looks && t.armadilloThreat(undead) {
		x.alarm = armadilloSafe
	}
	t.brainFrightened()
	if shut && t.armadilloOpens(looks) {
		x.turns(t, armadilloIdle)
		return
	}
	if shut {
		t.halt()
		t.m.mind.want = steering{}
		x.left--
		x.peek--
	}
	switch x.State {
	case armadilloIdle:
		if x.alarm > 0 && !t.armadilloOpens(true) && t.b.OnGround && t.e.Vehicle == 0 {
			t.halt()
			t.m.mind.want = steering{}
			x.peek = t.armadilloPeek()
			x.turns(t, armadilloRolling)
		}
	case armadilloRolling:
		if x.left <= 0 {
			x.turns(t, armadilloScared)
		}
	case armadilloScared:
		if x.alarm <= 0 {
			x.turns(t, armadilloUnrolling)
		} else if x.peek <= 0 {
			x.peek = t.armadilloPeek()
			t.plan(deed{do: armadilloLooksOut})
		}
	case armadilloUnrolling:
		if x.alarm > 0 {
			x.peek = t.armadilloPeek()
			x.turns(t, armadilloScared)
		} else if x.left <= 0 {
			x.turns(t, armadilloIdle)
		}
	}
}

func (t *thought) armadilloPeek() int32 {
	return armadilloPeeks + t.m.mind.dice.below(armadilloPeeksMore)
}

// turns begins a state.
func (x *Armadillo) turns(t *thought, to armadilloState) {
	was := x.State
	x.State, x.left = to, armadilloTime(to)
	t.plan(deed{do: armadilloTurns, n: float32(to), at: geom.Vec3{X: float64(was)}})
}

// armadilloOpens reports whether something makes one unroll at once and keeps it from rolling up.
func (t *thought) armadilloOpens(looks bool) bool {
	im := &t.m.fluids
	return t.w.room.leads[t.e.ID] != nil || looks && (im.Water > 0 || im.Lava > 0) || t.m.mind.brain.fears > 0
}

// armadilloThreat reports whether somebody close by scares an armadillo.
func (t *thought) armadilloThreat(undead []registry.ID) bool {
	box, k := entity.Grow(t.b.Box(), armadilloSide, armadilloUp, armadilloSide), &t.w.s.known
	enemy := entity.ID(0)
	if since := t.e.Age - t.m.blamedAt; t.m.attacker != 0 && since >= 0 && since <= armadilloWary {
		enemy = t.m.attacker
	}
	for _, g := range t.w.humans(nearSight) {
		p := t.w.room.players[g.who]
		if !entity.Overlap(box, p.Body.Box()) {
			continue
		}
		if p.ID == enemy || p.Flag(k.flags, flagSprinting) || p.Vehicle != 0 {
			return true
		}
	}
	if enemy == 0 && !t.w.room.has(undead) {
		return false
	}
	return t.closest(armadilloSide, armadilloUp, func(o *entity.Entity, _ *Mob) bool { return o.ID == enemy || contains(undead, o.Type) }) != nil
}

func armadilloTurns(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x := m.Nature.(*Armadillo)
	x.Shut = x.rolled()
	x.show(s, e)
	switch armadilloState(d.n) {
	case armadilloIdle:
		s.call(e, "unroll_finish")
	case armadilloRolling:
		m.Love = 0
		s.call(e, "roll")
		s.noise(e, noise.Action)
	case armadilloScared:
		if armadilloState(d.at.X) != armadilloUnrolling {
			s.play(e, "minecraft:entity.armadillo.land", 1, 1, true)
		}
	case armadilloUnrolling:
		s.play(e, "minecraft:entity.armadillo.unroll_start", 1, 1, true)
		s.noise(e, noise.Action)
	}
}

// armadilloLooksOut shows a peek, whose sound the clients make.
func armadilloLooksOut(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.emit(e, "ARMADILLO_PEEK") }

func armadilloDrops(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	if !s.rule(s.Level(e), "minecraft:mob_drops") {
		return
	}
	s.call(e, "scute_drop")
	for _, st := range s.roll(e, "minecraft:gameplay/armadillo_shed", Occasion{}) {
		s.shed(e, s.Level(e), e.Body.Pos, s.hopping(), st)
	}
}

func armadilloWards(s *Entities, _ *entity.Entity, m *Mob, h *Hit) bool {
	if m.Nature.(*Armadillo).rolled() {
		h.Amount = max((h.Amount-1)/2, 0)
	}
	return false
}

// armadilloWounded opens one that something has burned or the like, and rolls up one that somebody has hit.
func armadilloWounded(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
	x := m.Nature.(*Armadillo)
	switch {
	case m.Dead():
	case s.data.Tagged(damageTypes, farmDread, h.Type):
		if x.rolled() {
			s.armadilloBecomes(e, m, x, armadilloIdle)
		}
	case LivingOf(h.By) == nil || h.By == e || m.Still || m.Dull: // which could not open again
	case x.rolled() || s.armadilloBalks(e, m):
		x.alarm = armadilloSafe + 1 // it thinks in this tick, too
	default:
		s.armadilloShuts(e, m, x)
	}
}

// armadilloBecomes begins a state on the tick goroutine.
func (s *Entities) armadilloBecomes(e *entity.Entity, m *Mob, x *Armadillo, to armadilloState) {
	was := x.State
	x.State, x.left = to, armadilloTime(to)
	armadilloTurns(s, e, m, &deed{n: float32(to), at: geom.Vec3{X: float64(was)}})
}

// armadilloBalks reports whether something keeps an armadillo from rolling up.
func (s *Entities) armadilloBalks(e *entity.Entity, m *Mob) bool {
	return m.mind.brain.fears > 0 || m.fluids.Water > 0 || m.fluids.Lava > 0 || e.Vehicle != 0 || s.roomOf(e).leads[e.ID] != nil
}

func (s *Entities) armadilloShuts(e *entity.Entity, m *Mob, x *Armadillo) {
	edit(e, func(b *entity.Body) { b.Vel = geom.Vec3{} })
	x.peek = armadilloPeeks + s.rand.Int32N(armadilloPeeksMore)
	x.alarm = armadilloSafe + 1 // it thinks in this tick, too
	s.armadilloBecomes(e, m, x, armadilloRolling)
	x.left++
}

// armadilloBrushed lets a player brush a scute off.
func armadilloBrushed(s *Entities, c *click) (done, swings bool) {
	if c.m.Nature.(*Armadillo).rolled() && c.m.kind.eats(c.st) {
		return true, false
	}
	if !s.isItem(c.st, "minecraft:brush") || !s.armadilloGives(c.e, c.m, c.st) {
		return false, false
	}
	s.blunt(c.p, c.slot, c.st, armadilloBrush)
	return true, true
}

// armadilloGives brushes a scute off a grown one.
func (s *Entities) armadilloGives(e *entity.Entity, m *Mob, brush item.Stack) bool {
	if m.Baby() || m.Dead() {
		return false
	}
	s.play(e, "minecraft:entity.armadillo.brush", 1, 1, true)
	for _, st := range s.roll(e, "minecraft:brush/armadillo", Occasion{Tool: brush}) {
		s.shed(e, s.Level(e), e.Body.Pos, s.hopping(), st)
	}
	return true
}

func armadilloSound(m *Mob, sound string) (name key.Key, volume, pitch float32) {
	if m.Nature.(*Armadillo).rolled() {
		switch sound {
		case "ambient":
			return "", 0, 0
		case "hurt":
			sound = "hurt_reduced"
		}
	}
	return key.Key("minecraft:entity.armadillo." + sound), 1, 1
}
