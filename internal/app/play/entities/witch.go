package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	witchReload  = 60   // ticks between two potions
	witchReach   = 10.0 // blocks to a target from which on it comes no closer
	witchGulp    = 33   // ticks to empty a bottle
	witchBurnt   = 40   // ticks that it remembers a fire
	witchSlowed  = -0.25
	witchThirst  = 11.0 // blocks to a target from which on it hurries
	witchShare   = 0.15 // of the damage of magic
	witchSpark   = 0.00075
	witchCare    = 200  // ticks between two raiders that it heals
	witchDying   = 4    // health
	witchForce   = 0.75 // blocks per tick
	witchSpread  = 8
	witchLift    = 0.2
	witchAimsLow = 1.1  // blocks below the eyes of its target
	witchSoft    = 0.45 // force for somebody next to it, but not in old versions
	witchClose   = 2.25 // blocks that count as next to it
	witchOldAim  = 4671 // the last version of data in which it always throws hard

	witchDrinking key.Key = "minecraft:drinking"
	splashPotion  key.Key = "minecraft:splash_potion"

	lingeringPotion key.Key = "minecraft:lingering_potion"
)

// Witch is what only witches have.
type Witch struct {
	Raider

	drinks int32 // ticks until its bottle is empty, 0 without one
	singed int32 // age until which it remembers that fire hurt it last
	care   int32 // ticks until it heals the next raider
}

func (x *Witch) takesOver(s *Entities, was nature) {
	x.Raider.takesOver(s, was)
	if old, ok := was.(*Witch); ok {
		x.drinks, x.singed, x.care = old.drinks, old.singed, old.care
	}
}

func witchSpecies() *species {
	k := monster("witch", []goal{
		raiderStrikesBack(1, false), huntsPlayers(3, func(t *thought) bool { return t.m.Nature.(*Witch).care == 0 }),
	}, []goal{staysAfloat(1), witchMends(1), witchThrows(2), raiderPatrols(2), stroll(2, 1)})
	k.raids(witchActs)
	k.wounded, k.resists, k.spawns = witchWounded, witchResists, inTheDark
	k.nature = func() nature { return &Witch{} }
	k.born = func(s *Entities, e *entity.Entity, _ *Mob, b *birth) { raiderBorn(s, e, b) }
	return k
}

// witchResists lets nothing through of what a witch does to herself. It throws her all the same.
func witchResists(s *Entities, e *entity.Entity, src *Source) float32 {
	if src.By == e {
		return 0
	}
	if s.data.Tagged(damageTypes, "minecraft:witch_resistant_to", src.Type) {
		return witchShare
	}
	return 1
}

func witchWounded(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
	x := m.Nature.(*Witch)
	if x.singed = 0; s.hurtOf(h.Type).fire {
		x.singed = e.Age + witchBurnt
	}
}

// --- drinking -----------------------------------------------------------------------------------------------------------

func witchActs(t *thought) {
	raiderHops(t)
	x := t.m.Nature.(*Witch)
	x.care = max(x.care-1, 0)
	if x.drinks > 1 {
		x.drinks--
	} else if x.drinks == 1 {
		t.plan(deed{do: witchSwallows})
	} else if potion := t.witchWants(x); potion != "" {
		t.plan(deed{do: witchDrinks, name: potion})
	}
	if t.m.mind.dice.share() < witchSpark {
		t.plan(deed{do: witchSparkles})
	}
}

// witchWants returns the potion that would help a witch now, "" for none.
func (t *thought) witchWants(x *Witch) key.Key {
	m, k, dice := t.m, &t.w.s.known, &t.m.mind.dice
	switch {
	case m.fluids.EyesWet && dice.share() < 0.15 && m.Effect(k.gills) == 0:
		return "minecraft:water_breathing"
	case (m.Fire > 0 || t.e.Age < x.singed) && dice.share() < 0.15 && m.Effect(k.fireproof) == 0:
		return "minecraft:fire_resistance"
	case m.Health < float32(m.Value(k.maxHealth)) && dice.share() < 0.05:
		return "minecraft:healing"
	}
	if o := t.prey(); o != nil && between(o.Body.Pos, t.b.Pos) >= witchThirst*witchThirst && dice.share() < 0.5 && m.Effect(t.w.s.data.ID(effectTypes, "minecraft:speed")) == 0 {
		return "minecraft:swiftness"
	}
	return ""
}

func (s *Entities) witchBrew(bottle, potion key.Key) item.Stack {
	return s.with(s.one(bottle), "minecraft:potion_contents", nbt.NewCompound().Put("potion", string(potion)))
}

func witchDrinks(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	potion := s.witchBrew("minecraft:potion", d.name)
	if !s.env.Listener.Potioning(e, nil, Uncorks, &potion) || !alive(e) || m.Dead() {
		return
	}
	s.witchUncorks(e, m, potion)
}

// witchUncorks makes a witch drink something from now on.
func (s *Entities) witchUncorks(e *entity.Entity, m *Mob, potion item.Stack) {
	m.Nature.(*Witch).drinks = witchGulp
	s.rearm(e, m, MainHand, potion)
	s.mark(e, "Witch", "DATA_USING_ITEM", true)
	m.Modify(s.known.speed, out.Modifier{Key: witchDrinking, Amount: witchSlowed, Op: addValue}, true)
	s.play(e, "minecraft:entity.witch.drink", 1, s.voice(), true)
	s.noise(e, noise.Action)
}

// witchSobers ends that.
func (s *Entities) witchSobers(e *entity.Entity, m *Mob) {
	m.Nature.(*Witch).drinks = 0
	s.mark(e, "Witch", "DATA_USING_ITEM", false)
	m.Unmodify(s.known.speed, witchDrinking)
}

func witchSwallows(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	s.witchSobers(e, m)
	if st := m.Gear[MainHand]; s.isItem(st, "minecraft:potion") {
		s.rearm(e, m, MainHand, item.Stack{})
		if s.env.Listener.Potioning(e, nil, Drinks, &st) && s.isItem(st, "minecraft:potion") {
			list, _ := s.potionIn(st, 1)
			s.drink(e, list, ByDrink)
		}
	}
}

func witchSparkles(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.emit(e, "WITCH_HAT_MAGIC") }

// --- throwing -----------------------------------------------------------------------------------------------------------

// witchThrows makes a witch go near its target and throw potions at it.
func witchThrows(rank int8) goal {
	hunts := func(t *thought) bool { return t.prey() != nil }
	return goal{name: "ranged_attack", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		if !hunts(t) {
			return false
		}
		t.m.mind.rest = witchReload
		return true
	}, stay: hunts, run: func(t *thought) {
		if o := t.prey(); o != nil && t.witchAims(o) {
			t.plan(deed{do: witchHurls, other: o.ID})
		}
	}, end: halts}
}

// witchAims is pelts for witches. A potion that would fly while she drinks is lost.
func (t *thought) witchAims(o *entity.Entity) bool {
	return t.pelts(o, witchReach, 1, witchReload) && t.m.Nature.(*Witch).drinks == 0
}

// pelts brings a being so close to somebody, and stops it when it has seen him for so many ticks. It returns true when it throws the next thing, which
// it does from as far as it sees.
func (t *thought) pelts(o *entity.Entity, near float64, sure, pause int32) bool {
	m, sees := &t.m.mind, t.sees(o)
	if m.sighted++; !sees {
		m.sighted = 0
	}
	if m.sighted >= sure && between(o.Body.Pos, t.b.Pos) <= near*near {
		t.halt()
		t.face(o)
	} else {
		t.chase(o, 1, 0)
	}
	t.lookAtEntity(o, 30)
	if m.rest--; m.rest > 0 || !sees {
		return false
	}
	m.rest = pause
	return true
}

// witchMends makes a witch heal those who fight in its raid.
func witchMends(rank int8) goal {
	needs := func(t *thought, o *entity.Entity, m *Mob) bool {
		is, x := t.w.s.Types.Info(o.Type), RaiderOf(o)
		return x != nil && x.Raid == RaiderOf(t.e).Raid && (is.Is("AbstractIllager") || is.Class == "Ravager") && m.Health < float32(m.Value(t.w.s.known.maxHealth))
	}
	patient := func(t *thought) *entity.Entity {
		if o, m := t.mob(t.m.mind.mate); o != nil && needs(t, o, m) {
			return o
		}
		return nil
	}
	return goal{name: "raider_nearest_healable_raider", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		x, m := t.m.Nature.(*Witch), &t.m.mind
		if !x.Active || x.care > 0 || m.target != 0 && m.target == t.m.attacker || m.dice.below(huntOdds) != 0 {
			return false
		}
		o := t.closest(t.sight(), 4, func(o *entity.Entity, m *Mob) bool { return needs(t, o, m) && t.sees(o) })
		if o == nil {
			return false
		}
		m.mate, m.rest = o.ID, witchReload
		return true
	}, stay: func(t *thought) bool { return t.m.Nature.(*Witch).care == 0 && patient(t) != nil }, run: func(t *thought) {
		if o := patient(t); o != nil && t.m.Nature.(*Witch).care == 0 && t.witchAims(o) {
			t.m.Nature.(*Witch).care = witchCare
			t.plan(deed{do: witchHurls, other: o.ID, n: 1})
		}
	}, end: halts}
}

// witchHurls throws the potion that fits somebody. n is 1 for one that helps.
func witchHurls(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if l := LivingOf(o); !alive(o) || l == nil || l.Dead() {
		return
	}
	potion := key.Key("minecraft:regeneration")
	if d.n == 0 {
		potion = s.witchBane(o, math.Sqrt(between(o.Body.Pos, e.Body.Pos)))
	} else if LivingOf(o).Health <= witchDying {
		potion = "minecraft:healing"
	}
	bottle, kind := s.witchBrew(splashPotion, potion), s.Types.ID(splashPotion)
	if !s.env.Listener.Potioning(e, o, Hurls, &bottle) || bottle.Count <= 0 || !alive(e) || !alive(o) {
		return
	}
	if s.isItem(bottle, lingeringPotion) {
		kind = s.Types.ID(lingeringPotion)
	}
	at := e.Body.Pos
	at.Y += float64(m.eyes) - mouthGap
	way, force := s.witchAim(e, o, at), float32(witchForce)
	if s.data.Version.Data > witchOldAim && math.Hypot(way.X, way.Z) < witchClose {
		force = witchSoft
	}
	s.Shoot(s.Level(e), Shot{Kind: kind, By: e, Item: bottle, At: at, Way: way, Force: force, Spread: witchSpread})
	if alive(e) {
		s.play(e, "minecraft:entity.witch.throw", 1, s.voice(), true)
	}
}

// witchBane returns the potion against somebody that is some blocks away.
func (s *Entities) witchBane(o *entity.Entity, far float64) key.Key {
	l := LivingOf(o)
	has := func(effect key.Key) bool { return l.Effect(s.data.ID(effectTypes, effect)) > 0 }
	switch {
	case far >= 8 && !has("minecraft:slowness"):
		return "minecraft:slowness"
	case l.Health >= 8 && !has("minecraft:poison"):
		return "minecraft:poison"
	case far < 3 && !has("minecraft:weakness") && s.rand.Float32() < 0.25:
		return "minecraft:weakness"
	}
	return "minecraft:harming"
}

// witchAim returns the direction of a throw, which is a bit too high for somebody next to the witch.
func (s *Entities) witchAim(e, o *entity.Entity, from geom.Vec3) geom.Vec3 {
	moves := o.Body.Vel
	if p, ok := o.Logic.(*Player); ok {
		moves = p.went
	}
	to := geom.Vec3{X: o.Body.Pos.X + moves.X, Y: o.Body.Pos.Y, Z: o.Body.Pos.Z + moves.Z}
	way := geom.Vec3{X: to.X - from.X, Y: to.Y + float64(s.eye(o)) - witchAimsLow - e.Body.Pos.Y, Z: to.Z - from.Z}
	way.Y += math.Hypot(way.X, way.Z) * witchLift
	return way
}
