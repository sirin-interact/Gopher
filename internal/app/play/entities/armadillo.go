package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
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

	left int32 // ticks of the state, or until it feels safe
	peek int32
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
	armadilloSafe  = 60   // ticks without a threat until it unrolls
	armadilloSheds = 6000 // ticks until a scute, and at most as many again
	armadilloBrush = 16   // points that a brush wears off
	armadilloLook  = 4    // ticks between two looks around
)

// Estimates.
const (
	armadilloRolls   = 10 // ticks to roll up
	armadilloUnrolls = 30
	armadilloPeeks   = 100 // ticks between two peeks, and at most as many again
)

func armadilloKind(f *farmFinds) *species {
	k := animal("armadillo", 2, 1.25, 1.25, "minecraft:armadillo_food")
	k.nature = func() nature { return &Armadillo{} }
	k.goals = slices.Insert(k.goals, 0, armadilloStaysRolled(0))
	k.dreads = farmDread
	k.act = func(t *thought) { t.armadilloMinds(f.undead) }
	k.uses, k.wards, k.sound, k.shrill = armadilloBrushed, armadilloWards, armadilloSound, true
	k.mild = func(m *Mob) bool { return m.Nature.(*Armadillo).Shut }
	k.spawns, k.born = onBlocks("minecraft:armadillo_spawnable_on"), func(s *Entities, e *entity.Entity, _ *Mob, b *birth) { s.farmLitter(e, b) }
	return k
}

// rolled reports whether its shell protects it.
func (x *Armadillo) rolled() bool { return x.State != armadilloIdle }

func (x *Armadillo) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	name, _ := c.String("state")
	x.State = armadilloState(max(slices.Index(armadilloStates[:], name), 0))
	x.Scute = number(c, "scute_time", 0)
	x.left, x.Shut = armadilloTime(x.State), x.rolled()
}

func (x *Armadillo) save(_ *Entities, c *nbt.Compound) {
	note(c, "state", armadilloStates[x.State], !x.rolled())
	note(c, "scute_time", x.Scute, x.Scute == 0)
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
	if x.rolled() && t.armadilloOpens() {
		x.turns(t, armadilloIdle)
		return
	}
	if x.rolled() {
		t.halt()
		t.m.mind.want = steering{}
	}
	looks := (t.e.Age+int32(t.e.ID))%armadilloLook == 0
	switch x.State {
	case armadilloIdle:
		if looks && t.armadilloMay() && t.armadilloThreat(undead) {
			t.halt()
			t.m.mind.want = steering{}
			x.turns(t, armadilloRolling)
		}
	case armadilloRolling:
		if x.left--; x.left <= 0 {
			x.peek = armadilloPeeks + d.below(armadilloPeeks)
			x.turns(t, armadilloScared)
		}
	case armadilloScared:
		if x.left--; looks && t.armadilloThreat(undead) {
			x.left = armadilloSafe
		}
		if x.left <= 0 {
			x.turns(t, armadilloUnrolling)
		} else if x.peek--; x.peek <= 0 {
			x.peek = armadilloPeeks + d.below(armadilloPeeks)
			t.plan(deed{do: armadilloLooksOut})
		}
	case armadilloUnrolling:
		if x.left--; looks && t.armadilloThreat(undead) {
			x.turns(t, armadilloRolling)
		} else if x.left <= 0 {
			x.turns(t, armadilloIdle)
		}
	}
}

// turns begins a state.
func (x *Armadillo) turns(t *thought, to armadilloState) {
	x.State, x.left = to, armadilloTime(to)
	t.plan(deed{do: armadilloTurns, n: float32(to)})
}

// armadilloMay reports whether nothing keeps one from rolling up.
func (t *thought) armadilloMay() bool {
	im := &t.m.fluids
	return t.b.OnGround && im.Water <= 0 && im.Lava <= 0 && t.m.Fire <= 0 && t.e.Age >= t.m.scared && t.e.Vehicle == 0 && t.w.room.leads[t.e.ID] == nil
}

// armadilloOpens reports whether something makes one unroll at once.
func (t *thought) armadilloOpens() bool {
	return t.w.room.leads[t.e.ID] != nil || t.m.fluids.Water > 0 || t.m.fluids.Lava > 0 || t.m.Fire > 0 || t.frost() > 0 || t.m.Effect(t.w.s.known.poison) > 0 ||
		t.farmStandsOn() == hot
}

// armadilloThreat reports whether somebody close by scares an armadillo.
func (t *thought) armadilloThreat(undead []registry.ID) bool {
	box, k := entity.Grow(t.b.Box(), armadilloSide, armadilloUp, armadilloSide), &t.w.s.known
	enemy := entity.ID(0)
	if t.m.attacker != 0 && t.e.Age-t.m.blamedAt <= blameTicks {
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
		s.play(e, "minecraft:entity.armadillo.land", 1, 1, true)
	case armadilloUnrolling:
		s.play(e, "minecraft:entity.armadillo.unroll_start", 1, 1, true)
		s.noise(e, noise.Action)
	}
}

// armadilloLooksOut shows a peek, whose sound the clients make.
func armadilloLooksOut(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.emit(e, "ARMADILLO_PEEK") }

func armadilloDrops(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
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
