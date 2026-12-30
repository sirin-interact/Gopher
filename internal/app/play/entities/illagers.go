package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	illagerFriends key.Key = "minecraft:illager_friends"

	illagerMagic     = 0.25 // of the weapons in the hardest places
	illagerMagicFrom = 5    // levels, and up to so many more
	illagerMagicMore = 17

	raiderCaptains = 0.06
	raiderAlarm    = 8   // blocks around a captain that sees somebody
	raiderHelpers  = 16  // that it brings, at most
	raiderCheer    = 100 // one of so many ticks with a cry, and with a jump
	raiderHop      = 50

	patrolNear    = 10.0 // blocks to a target or a goal
	patrolFar     = 500  // blocks to the next goal, at most
	patrolCompany = 16
	patrolLags    = 8   // blocks to the closest other one from which on a captain waits
	patrolGathers = 100 // ticks that the others may appear later
	patrolStep    = 10.0
	patrolStray   = 8
	patrolPause   = 200 // ticks without a way
	patrolLeads   = 0.7
	patrolFollows = 0.595
	patrolRaids   = 1
	patrolGrowl   = 50 // one of so many looks at a target that is too far away
)

// illagerKit is what the start finds out for all illagers.
type illagerKit struct {
	spells  *enchant.Table // nil when items have none
	usual   []registry.ID
	pierce  registry.ID
	victims []registry.ID // of a vindicator that rages
	plants  []uint8       // by block, what a ravager breaks
}

// illagers returns those who patrol and raid, and the vexes of evokers.
func illagers() batch {
	x := &illagerKit{}
	return batch{kinds: map[string]*species{
		"Witch": witchSpecies(), "Pillager": pillagerSpecies(x), "Vindicator": vindicatorSpecies(x), "Evoker": evokerSpecies(), "Vex": vexSpecies(),
		"Ravager": ravagerSpecies(x), "Illusioner": illusionerSpecies(),
	}, learns: x.learn, alters: illagersAlter}
}

func (x *illagerKit) learn(s *Entities) {
	x.victims = s.typesOf(func(_ registry.ID, k *registry.EntityType) bool { return k.Is("Mob") && k.Class != "Ghast" })
	x.plants = ravagerPlants(s)
	if items, ok := s.env.Items.(*item.Catalog); ok {
		var err error
		if x.spells, err = enchant.Load(items); err != nil {
			s.warn(err)
		}
		x.usual = s.data.TagsOf(enchant.Registry)["minecraft:on_mob_spawn_equipment"]
		x.pierce = s.data.ID(enchant.Registry, "minecraft:piercing")
	}
}

// villagerScares are the monsters besides zombies that villagers run from, and from how many blocks.
var villagerScares = [...]struct {
	class string
	reach float64
}{{"Pillager", 15}, {"Evoker", 12}, {"Illusioner", 12}, {"Ravager", 12}, {"Vindicator", 10}, {"Zoglin", 10}, {"Vex", 8}}

func illagersAlter(_ *Entities, kinds map[string]*species) {
	villager := kinds["Villager"]
	at := slices.IndexFunc(villager.goals, func(g goal) bool { return g.rank > 1 })
	for _, w := range villagerScares {
		villager.goals = slices.Insert(villager.goals, at, farmRarely(10, shuns(1, w.class, w.reach, 0.5, 0.6)))
	}
}

// forge enchants some of the weapons that illagers bring along, the more the harder a place is.
func (x *illagerKit) forge(s *Entities, st item.Stack, harsh float32) item.Stack {
	if x.spells == nil || s.rand.Float32() >= illagerMagic*harsh {
		return st
	}
	levels := illagerMagicFrom + s.rand.Int32N(int32(illagerMagicMore*harsh)+1)
	return x.spells.Enchant(st, x.spells.Select(s.rand, st, levels, x.usual))
}

// illagerSpecies is what those have in common who have crossed arms.
func illagerSpecies(voice string, sight float64, hunts, goals []goal) *species {
	k := monster(voice, hunts, nil)
	k.goals = append(goals, raiderPatrols(4), onlyWhen(raiderIdles, stroll(8, 0.6)), watches(9, sight), watches(10, 8), glances(10))
	k.nature = func() nature { return &Raider{} }
	return k.raids(raiderActs)
}

// raids adds what holds for everybody who takes part in raids.
func (k *species) raids(act func(*thought)) *species {
	k.act, k.stays, k.spares = act, raiderStays, raiderSpares
	return k
}

func raiderHunts(rank int8) []goal {
	return []goal{strikesBack(1, true), huntsPlayers(rank, nil), hunts(rank+1, "AbstractVillager", nil), hunts(rank+1, "IronGolem", nil)}
}

// marches reports whether a raider belongs to a patrol.
func (x *Raider) marches() bool { return x.Patrols && !x.Active }

// patrolling reports whether a being belongs to a patrol, which only goes away when it is far from everybody.
func patrolling(e *entity.Entity) bool {
	x := RaiderOf(e)
	return x != nil && x.marches()
}

func raiderMarches(t *thought) bool { return RaiderOf(t.e).marches() }

func raiderSeeks(t *thought) bool { return !raiderMarches(t) }

// raiderIdles reports whether a raider may stroll. A captain waits for its patrol where it is.
func raiderIdles(t *thought) bool { return !raiderMarches(t) || !RaiderOf(t.e).Leads }

func raiderStays(m *Mob) bool { return m.Nature.(interface{ raider() *Raider }).raider().Active }

// raiderSpares keeps raiders from hunting each other and the children of villagers.
func raiderSpares(t *thought, o *entity.Entity) bool {
	return RaiderOf(o) != nil || illagerPities(t, o) || t.w.s.illagerFriend(t.w.room, t.e, o)
}

func illagerPities(t *thought, o *entity.Entity) bool {
	m, ok := o.Logic.(*Mob)
	return ok && m.Baby() && t.w.s.Types.Info(o.Type).Is("AbstractVillager")
}

// illagerFriend reports whether o is an illager, or for an evoker a vex that belongs to one.
func (s *Entities) illagerFriend(r *room, e, o *entity.Entity) bool {
	const most = 8 // owners of owners
	if o == e || s.data.Tagged(entityTypes, illagerFriends, o.Type) {
		return true
	}
	if s.Types.Info(e.Type).Class != "Evoker" {
		return false
	}
	for range most {
		m, ok := o.Logic.(*Mob)
		if !ok {
			return false
		}
		x, ok := m.Nature.(*Vex)
		if !ok {
			return false
		}
		if o = r.ents.ByUUID(x.Owner); o == nil {
			return false
		}
		if s.data.Tagged(entityTypes, illagerFriends, o.Type) {
			return true
		}
	}
	return false
}

// --- what they do besides their goals -----------------------------------------------------------------------------------

func raiderActs(t *thought) {
	x, m := RaiderOf(t.e), &t.m.mind
	if x.Leads {
		for _, d := range t.m.deeds {
			if why := Aim(d.name); why == AtPlayer || why == AtPrey || why == AtAttacker {
				t.plan(deed{do: raiderAlerts, other: d.other})
				break
			}
		}
	}
	if x.Cheers && m.dice.below(raiderCheer) == 0 {
		t.plan(deed{do: raiderCheers})
	}
}

// raiderHops is raiderActs for those that jump for joy.
func raiderHops(t *thought) {
	raiderActs(t)
	if RaiderOf(t.e).Cheers && t.b.OnGround && t.m.mind.dice.below(raiderHop) == 0 {
		t.gait.jump = true
	}
}

func raiderCheers(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if s.data.ID(sounds, key.Key("minecraft:entity."+m.kind.voice+".celebrate")) != registry.None {
		s.call(e, "celebrate")
	}
}

// raiderAlerts makes the raiders around a captain hunt its target, unless they hunt already.
func raiderAlerts(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	r := s.roomOf(e)
	o := r.ents.ByID(d.other)
	if o == nil || !alive(o) {
		return
	}
	if p, ok := o.Logic.(*Player); ok && (p.Abilities.Invulnerable || p.Mode == Spectator) || LivingOf(o) == nil || LivingOf(o).Dead() {
		return
	}
	var others []*entity.Entity
	r.ents.InBox(entity.Grow(e.Body.Box(), raiderAlarm, raiderAlarm, raiderAlarm), func(x *entity.Entity) bool {
		if m, ok := x.Logic.(*Mob); ok && x != e && x != o && RaiderOf(x) != nil && m.mind.target == 0 && !m.Dead() {
			others = append(others, x)
		}
		return len(others) < raiderHelpers
	})
	for _, x := range others {
		if s.in(r, x) && s.in(r, o) {
			s.SetTarget(x, o, ForOthers)
		}
	}
}

// raiderBorn lets raids take a new illager or ravager. Some of them lead.
func raiderBorn(s *Entities, e *entity.Entity, b *birth, leaders ...Reason) {
	x := RaiderOf(e)
	x.Joins = true
	if slices.Contains(leaders, b.why) && s.rand.Float64() < raiderCaptains {
		x.Leads = true
		s.crown(e)
	}
}

// --- patrols ------------------------------------------------------------------------------------------------------------

// raiderHoldsGround makes a member of a patrol wait until its target is close or hits it.
func raiderHoldsGround(rank int8) goal {
	waits := func(t *thought) bool {
		o := t.prey()
		return o != nil && raiderMarches(t) && t.m.attacker != o.ID && between(o.Body.Pos, t.b.Pos) > patrolNear*patrolNear
	}
	return goal{name: "illager_hold_ground_attack", rank: rank, uses: walks | looks, begin: waits, stay: waits, run: func(t *thought) {
		t.halt()
		t.lookAtEntity(t.prey(), 30)
		if t.m.mind.dice.below(patrolGrowl) == 0 {
			t.plan(deed{do: speaks})
		}
	}}
}

// raiderPatrols leads a raider step by step to where its patrol or raid goes.
func raiderPatrols(rank int8) goal {
	return goal{name: "raider_long_distance_patrol", rank: rank, uses: walks, begin: func(t *thought) bool {
		x, m := RaiderOf(t.e), &t.m.mind
		if !x.Active && (!x.Patrols || len(t.e.Riders) > 0) || t.e.Vehicle != 0 || t.prey() != nil {
			return false
		}
		if m.calm > 0 {
			m.calm -= 2
			return false
		}
		there := x.Goal != nil && math.Hypot(float64(x.Goal.X)+0.5-t.b.Pos.X, float64(x.Goal.Z)+0.5-t.b.Pos.Z) < patrolNear
		waits := x.Goal == nil || there
		if waits && m.dice.below(huntOdds) != 0 || !t.mayLook() {
			return false
		}
		if !x.Active && t.closest(patrolCompany, patrolCompany, raiderComrade) == nil {
			if t.e.Age >= patrolGathers {
				t.plan(deed{do: raiderGivesUp})
			}
			return false
		}
		if x.marches() && x.Leads {
			t.plan(deed{do: raiderGuides, n: float32(switched(there))})
		}
		if waits || x.marches() && x.Leads && t.closest(patrolLags, patrolLags, raiderComrade) == nil {
			return false
		}
		pace := patrolFollows
		if x.Active {
			pace = patrolRaids
		} else if x.Leads {
			pace = patrolLeads
		}
		if t.leave(t.towardsGoal(*x.Goal), pace) {
			return true
		}
		if !t.looked {
			return false // it is in the air
		}
		m.calm = patrolPause
		to, ok := t.place(patrolStray, patrolStray, nil)
		return ok && t.leave(to, pace)
	}, stay: func(t *thought) bool { return t.walking() && t.prey() == nil }, end: halts}
}

// towardsGoal returns the ground a few blocks closer to a place.
func (t *thought) towardsGoal(goal geom.BlockPos) geom.Vec3 {
	d := geom.Vec3{X: float64(goal.X) + 0.5 - t.b.Pos.X, Z: float64(goal.Z) + 0.5 - t.b.Pos.Z}
	if n := math.Hypot(d.X, d.Z); n > patrolStep {
		d.X, d.Z = d.X/n*patrolStep, d.Z/n*patrolStep
	}
	return middle(t.w.paths.Ground(blockAt(plus(t.b.Pos, d)), patrolStep))
}

func raiderComrade(o *entity.Entity, _ *Mob) bool {
	x := RaiderOf(o)
	return x != nil && !x.Active
}

// raiderGivesUp ends the patrol of somebody who is alone.
func raiderGivesUp(_ *Entities, e *entity.Entity, _ *Mob, _ *deed) { RaiderOf(e).Patrols = false }

// raiderGuides tells everybody around a captain where to go. It chooses another goal once they are there.
func raiderGuides(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	x, r := RaiderOf(e), s.roomOf(e)
	if x.Goal == nil || d.n > 0 {
		at := blockAt(e.Body.Pos)
		x.Goal = &geom.BlockPos{X: at.X + s.rand.Int32N(2*patrolFar) - patrolFar, Y: at.Y, Z: at.Z + s.rand.Int32N(2*patrolFar) - patrolFar}
	}
	r.ents.InBox(entity.Grow(e.Body.Box(), patrolCompany, patrolCompany, patrolCompany), func(o *entity.Entity) bool {
		if m, ok := o.Logic.(*Mob); ok && o != e && !m.Dead() && raiderComrade(o, m) && !RaiderOf(o).Leads {
			RaiderOf(o).Patrols, RaiderOf(o).Goal = true, x.Goal
		}
		return true
	})
}
