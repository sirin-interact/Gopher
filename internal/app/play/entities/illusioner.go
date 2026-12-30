package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	illusionerSide   = 16.0 // blocks in which it feels others behind walls
	illusionerUp     = 4.0
	illusionerHidden = 1200 // ticks
	illusionerBlind  = 400
	illusionerHard   = 2 // difficulty of a place from above which on it blinds
	illusionerReload = 20
)

var (
	illusionerMirrors = evokerSpell{code: 4, warms: 20, lasts: 20, rest: 340, sound: "minecraft:entity.illusioner.prepare_mirror", seeks: illusionerWantsMirror, works: illusionerHides}
	illusionerBlinds  = evokerSpell{code: 5, warms: 20, lasts: 20, rest: 180, sound: "minecraft:entity.illusioner.prepare_blindness", seeks: illusionerWantsNight, allows: illusionerMayBlind, works: illusionerBlindsOne}
)

func illusionerSpecies() *species {
	k := illagerSpecies("illusioner", 3, []goal{
		strikesBack(1, true), illusionerFinds(2, "Player", AtPlayer), illusionerFinds(3, "AbstractVillager", AtPrey), illusionerFinds(3, "IronGolem", AtPrey),
	}, []goal{
		staysAfloat(0), evokerCasts(1), shuns(3, "Creaking", 8, 1, 1.2), evokerBegins(4, &illusionerMirrors), evokerBegins(5, &illusionerBlinds), shoots(6, 0.5),
	})
	k.act, k.reload = evokerActs, [2]int32{illusionerReload, illusionerReload}
	k.nature = func() nature { return &Caster{} }
	k.born = func(s *Entities, e *entity.Entity, _ *Mob, b *birth) {
		raiderBorn(s, e, b)
	}
	return k
}

// illusionerFinds makes an illusioner hunt the closest one of a class, even through walls.
func illusionerFinds(rank int8, class string, why Aim) goal {
	return goal{name: "nearest_attackable", rank: rank, uses: aims, begin: func(t *thought) bool {
		kinds := t.w.s.classes[class]
		if !raiderSeeks(t) || t.m.mind.dice.below(huntOdds) != 0 || !t.w.room.has(kinds) {
			return false
		}
		var best *entity.Entity
		most := math.Inf(1)
		t.w.room.ents.Around(entity.Grow(t.b.Box(), illusionerSide, illusionerUp, illusionerSide), func(o *entity.Entity) bool {
			far := between(o.Body.Pos, t.b.Pos)
			if far >= most || !contains(kinds, o.Type) || t.fair(o) == nil {
				return true
			}
			if p, ok := o.Logic.(*Player); ok && math.Sqrt(far) > max(illusionerSide*t.visible(p), leastSight) {
				return true
			}
			best, most = o, far
			return true
		})
		if best == nil {
			return false
		}
		t.aim(best, why)
		return true
	}, stay: func(t *thought) bool {
		o, reach := t.prey(), t.sight()
		return o != nil && between(o.Body.Pos, t.b.Pos) <= reach*reach
	}, end: gives}
}

func illusionerWantsMirror(t *thought, x *Caster) entity.ID {
	if !t.holds(bow) || t.m.Effect(t.w.s.data.ID(effectTypes, "minecraft:invisibility")) > 0 {
		return 0
	}
	return evokerPrey(t, x)
}

func illusionerHides(s *Entities, e *entity.Entity, _ *Caster, _ *entity.Entity) {
	s.illusion(e, "minecraft:invisibility", illusionerHidden, e)
}

// illusionerWantsNight looks for a player whom an illusioner has not blinded last.
func illusionerWantsNight(t *thought, x *Caster) entity.ID {
	if o := t.prey(); o != nil && o.ID != x.blinded && isPlayer(o) {
		return o.ID
	}
	return 0
}

func illusionerMayBlind(s *Entities, e *entity.Entity) bool {
	return s.adversity(s.Level(e), blockAt(e.Body.Pos)) > illusionerHard
}

func illusionerBlindsOne(s *Entities, e *entity.Entity, x *Caster, o *entity.Entity) {
	x.blinded = o.ID
	s.illusion(o, "minecraft:blindness", illusionerBlind, e)
}

func (s *Entities) illusion(o *entity.Entity, effect key.Key, ticks int32, by *entity.Entity) {
	s.AddEffect(o, Effect{ID: s.data.ID(effectTypes, effect), Ticks: ticks, Flags: Visible | Icon}, illusionerDose, by)
}

const illusionerDose Dose = "ILLUSION"
