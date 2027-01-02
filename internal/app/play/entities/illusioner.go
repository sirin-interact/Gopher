package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	illusionerHidden = 1200 // ticks
	illusionerBlind  = 400
	illusionerHard   = 2 // difficulty of a place from above which on it blinds
	illusionerReload = 20
)

var (
	illusionerMirrors = evokerSpell{name: "illusioner_mirror_spell", code: 4, warms: 18, lasts: 20, rest: 340, sound: "minecraft:entity.illusioner.prepare_mirror", seeks: illusionerWantsMirror, works: illusionerHides}
	illusionerBlinds  = evokerSpell{name: "illusioner_blindness_spell", code: 5, warms: 18, lasts: 20, rest: 180, sound: "minecraft:entity.illusioner.prepare_blindness", seeks: illusionerWantsNight, allows: illusionerMayBlind, works: illusionerBlindsOne}
)

func illusionerSpecies(x *illagerKit) *species {
	k := illagerSpecies("illusioner", 3, evokerHunts(), []goal{
		staysAfloat(0), evokerCasts(1), x.fetchesBanner(1, bannerWalk), shuns(3, "Creaking", 8, 1, 1.2), evokerBegins(4, &illusionerMirrors), evokerBegins(5, &illusionerBlinds), shoots(6, 0.5),
	})
	k.act, k.reload = x.takesBanners(evokerActs), [2]int32{illusionerReload, illusionerReload}
	k.nature = func() nature { return &Caster{} }
	k.born = func(s *Entities, e *entity.Entity, _ *Mob, b *birth) {
		raiderBorn(s, e, b, Hatched, Dispensed, FromCage, FromTrial, Summoned)
	}
	return k
}

func illusionerWantsMirror(t *thought, x *Caster) entity.ID {
	if t.m.Effect(t.w.s.data.ID(effectTypes, "minecraft:invisibility")) > 0 {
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
