package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// PolarBear is what only polar bears have.
type PolarBear struct {
	Fury

	rears bool
	warns int32 // ticks until it warns again
}

const (
	bearFront   = 3.0  // blocks to its prey at which it rears
	bearCubSide = 20.0 // blocks around a cub in which others hear that it is hurt
	bearCallUp  = 10.0
	bearSide    = 8.0 // blocks around a bear in which a cub counts
	bearUp      = 4.0
	bearFar     = bearSide + 2
	bearStroke  = 0.98 // as players swim
)

// Estimates.
const (
	bearRuns    = 1.25
	bearWarns   = 40 // ticks between two warnings
	bearStrikes = 20 // ticks between two hits
	bearRises   = 10 // ticks before a hit
	bearAnger   = 600
)

func bearKind(f *farmFinds) *species {
	k := animal("polar_bear", 2, 1, 1.25, "")
	k.nature = func() nature { return &PolarBear{Fury: Fury{Until: calm}} }
	k.goals = []goal{
		staysAfloat(0), bearFights(1), panics(1, 2),
		heels(4, 1), followsParent(4, 1.25), stroll(5, 1), watches(6, 6), glances(7),
	}
	k.hunts = []goal{
		onlyWhen(farmGrown, strikesBack(1, false)), onlyWhen(farmGrown, bearGuardsCub(2)), onlyWhen(farmGrown, bearRemembers(3)),
		huntsAny(4, 10, &f.foxes, func(t *thought, _ *entity.Entity, _ *Mob) bool {
			return !t.m.Baby() || t.w.s.locks[t.e.Type] == entity.NoSlot
		}),
	}
	k.costs[path.Water], k.costs[path.NearWater] = 0, 0
	k.breeds, k.dreads, k.wounded = false, farmDread, bearCallsOthers
	k.act, k.moves, k.sound = bearMinds, bearSwims, bearSound
	k.born = func(s *Entities, e *entity.Entity, _ *Mob, b *birth) { s.farmFollows(e, b) }
	onIce, onGrass := onBlocks("minecraft:polar_bears_spawnable_on_alternate"), onBlocks("minecraft:animals_spawnable_on")
	k.spawns = func(w *worker, d dice, at geom.BlockPos) bool {
		if w.s.data.Tagged(biomes, "minecraft:polar_bears_spawn_on_alternate_blocks", w.room.Biome(at)) {
			return onIce(w, d, at)
		}
		return onGrass(w, d, at)
	}
	return k
}

func (x *PolarBear) load(s *Entities, _ *entity.Entity, c *nbt.Compound) { x.Fury.load(s, c) }
func (x *PolarBear) save(_ *Entities, c *nbt.Compound)                   { x.Fury.save(c) }
func (x *PolarBear) show(s *Entities, e *entity.Entity) {
	s.mark(e, "PolarBear", "DATA_STANDING_ID", x.rears)
}

// bearGuardsCub makes a bear hunt players who come close to a cub.
func bearGuardsCub(rank int8) goal {
	return farmRarely(20, goal{name: "polar_bear_attack_players", rank: rank, uses: aims, begin: func(t *thought) bool {
		if _, far := t.nearest(); far > 2*bearFar*bearFar || t.w.room.difficulty == peaceful {
			return false
		}
		if t.closest(bearSide, bearUp, func(o *entity.Entity, m *Mob) bool { return o.Type == t.e.Type && m.Baby() }) == nil {
			return false
		}
		box := entity.Grow(t.b.Box(), bearSide, bearUp, bearSide)
		for _, g := range t.w.humans(nearSight) {
			if p := t.w.room.players[g.who]; entity.Overlap(box, p.Body.Box()) && t.fair(p.Entity) != nil && t.sees(p.Entity) {
				t.aim(p.Entity, AtPlayer)
				return true
			}
		}
		return false
	}, stay: keeps, end: gives})
}

// bearRemembers makes a bear go on hunting whoever it was angry at when it was saved.
func bearRemembers(rank int8) goal {
	return goal{name: "polar_bear_hurt_by", rank: rank, uses: aims, begin: func(t *thought) bool {
		x := t.m.Nature.(*PolarBear)
		if x.Until == calm || !x.raging(t.w.s.now(t.w.room.Level, t.e)) {
			return false
		}
		o := t.w.room.ents.ByUUID(x.At)
		if o == nil {
			return false
		}
		if l := LivingOf(o); l == nil || l.Dead() {
			x.calmsDown()
			return false
		}
		if reach := t.sight(); t.fair(o) == nil || between(o.Body.Pos, t.b.Pos) > reach*reach || !t.sees(o) {
			return false
		}
		t.aim(o, AtAttacker)
		return true
	}, stay: keeps, end: gives}
}

// bearFights is fights for those that rear before they hit.
func bearFights(rank int8) goal {
	return goal{name: "polar_bear_melee_attack", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		t.m.mind.retry, t.m.mind.rest = 0, bearStrikes
		return t.prey() != nil
	}, stay: func(t *thought) bool { return t.prey() != nil }, run: func(t *thought) {
		m, o, x := &t.m.mind, t.prey(), t.m.Nature.(*PolarBear)
		if o == nil {
			return
		}
		t.lookAtEntity(o, 30)
		if !t.odd() {
			t.chase(o, bearRuns, 0)
		}
		if between(o.Body.Pos, t.b.Pos) > bearFront*bearFront {
			m.rest = min(m.rest+1, bearStrikes)
			t.bearRears(x, false)
			return
		}
		m.rest = max(m.rest-1, 0)
		t.bearRears(x, m.rest <= bearRises)
		if m.rest == 0 && t.reaches(o) && t.sees(o) {
			m.rest = bearStrikes
			t.bearRears(x, false)
			t.plan(deed{do: strikes, other: o.ID})
		}
	}, end: func(t *thought) {
		t.halt()
		t.bearRears(t.m.Nature.(*PolarBear), false)
	}}
}

func (t *thought) bearRears(x *PolarBear, up bool) {
	if x.rears == up {
		return
	}
	d := deed{do: bearStands}
	if x.rears = up; up && x.warns <= 0 {
		x.warns, d.name = bearWarns, "warning"
	}
	t.plan(d)
}

func bearStands(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	if m.Nature.show(s, e); d.name != "" {
		s.call(e, string(d.name))
	}
}

func bearMinds(t *thought) {
	x := t.m.Nature.(*PolarBear)
	x.warns = max(x.warns-1, 0)
	if x.Until != calm && !x.raging(t.w.s.now(t.w.room.Level, t.e)) {
		x.calmsDown()
	}
}

// bearSwims lets bears swim as fast as players.
func bearSwims(t *thought, g gait) bool {
	if t.m.fluids.Water > 0 && g.pace > 0 {
		g.ahead = bearStroke
	}
	return t.stride(g, &t.drift)
}

// bearCallsOthers makes the bears around defend each other when a cub is close, and cubs run from whatever hurts them. One that
// dies at once calls nobody.
func bearCallsOthers(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
	if m.Dead() {
		return
	}
	grown := func(o *Mob) bool { return !o.Baby() }
	if m.Baby() {
		if s.data.Tagged(damageTypes, usualDread, h.Type) {
			m.scared = e.Age + fright
		}
		s.farmAlarm(e, h, bearCubSide, bearCallUp, grown)
		return
	}
	if !s.farmBlames(e, h) {
		return
	}
	m.Nature.(*PolarBear).rages(s.now(s.Level(e), e), bearAnger, h.By)
	if s.roomOf(e).farmHas(e, bearSide, bearUp, true) {
		s.farmAlarm(e, h, bearCallUp, bearCallUp, grown)
	}
}

func bearSound(m *Mob, sound string) (name key.Key, volume, pitch float32) {
	if sound == "ambient" && m.Baby() {
		sound = "ambient_baby"
	}
	return key.Key("minecraft:entity.polar_bear." + sound), 1, 1
}
