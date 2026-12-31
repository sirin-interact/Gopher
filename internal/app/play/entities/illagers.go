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

	illagerMagic = 0.25 // of the weapons in the hardest places

	raiderCaptains = 0.06
	raiderAlarm    = 8   // blocks around one of a patrol that sees somebody
	raiderCheer    = 100 // one of so many ticks with a cry, and with a jump
	raiderHop      = 50

	patrolNear    = 10.0 // blocks to a target or a goal
	patrolFar     = 500  // blocks to the next goal, at most
	patrolCompany = 16
	patrolStep    = 10.0
	patrolTurn    = 16.87 // degrees to the right of the straight way, so that they walk in a bow
	patrolStray   = 8
	patrolPause   = 200 // ticks without a way, and before the first step
	patrolLeads   = 0.595
	patrolFollows = 0.7
	patrolRaids   = 1
	patrolGrowl   = 50 // one of so many looks at a target that is too far away
)

// illagerKit is what the start finds out for all illagers.
type illagerKit struct {
	pierce  registry.ID
	victims []registry.ID // of a vindicator that rages
	banner  item.Stack    // of a captain
	plants  []uint8       // by block, what a ravager breaks
}

// illagers returns those who patrol and raid, and the vexes of evokers.
func illagers() batch {
	x := &illagerKit{}
	return batch{kinds: map[string]*species{
		"Witch": witchSpecies(), "Pillager": pillagerSpecies(x), "Vindicator": vindicatorSpecies(x), "Evoker": evokerSpecies(x), "Vex": vexSpecies(),
		"Ravager": ravagerSpecies(x), "Illusioner": illusionerSpecies(x),
	}, learns: x.learn, alters: illagersAlter}
}

func (x *illagerKit) learn(s *Entities) {
	x.victims = s.typesOf(func(_ registry.ID, k *registry.EntityType) bool {
		return k.Is("Mob") && k.Class != "Ghast" || k.Class == "Mannequin"
	})
	x.plants, x.banner = ravagerPlants(s), s.OminousBanner()
	x.pierce = s.data.ID(enchant.Registry, "minecraft:piercing")
	s.smith.learn(s)
}

type scare struct {
	class string
	reach float64
}

// villagerScares are the monsters besides zombies that villagers run from, and from how many blocks.
var villagerScares = [...]scare{{"Pillager", 15}, {"Evoker", 12}, {"Illusioner", 12}, {"Ravager", 12}, {"Vindicator", 10}, {"Zoglin", 10}, {"Vex", 8}}

func illagersAlter(_ *Entities, kinds map[string]*species) {
	villager := kinds["Villager"]
	at := slices.IndexFunc(villager.goals, func(g goal) bool { return g.rank > 1 })
	for _, w := range villagerScares {
		villager.goals = slices.Insert(villager.goals, at, farmRarely(10, shuns(1, w.class, w.reach, 0.5, 0.6)))
	}
}

// forge enchants some of the weapons that beings bring along, the more the harder a place is.
func forge(s *Entities, st item.Stack, harsh float32) item.Stack {
	if s.rand.Float32() >= illagerMagic*harsh {
		return st
	}
	return s.imbue(st, harsh)
}

// illagerSpecies is what those have in common who have crossed arms.
func illagerSpecies(voice string, sight float64, hunts, goals []goal) *species {
	k := monster(voice, hunts, nil)
	k.goals = append(goals, raiderPatrols(4), strolls(8, 0.6, 2*strollOdds), watches(9, sight), watches(10, 8), glances(10))
	k.nature = func() nature { return &Raider{} }
	return k.raids(raiderActs)
}

// raids adds what holds for everybody who takes part in raids.
func (k *species) raids(act func(*thought)) *species {
	k.act, k.stays, k.spares = act, raiderStays, raiderSpares
	at := slices.IndexFunc(k.goals, func(g goal) bool { return g.name == patrolGoal })
	k.goals = slices.Insert(k.goals, at, raiderRejoices(k.goals[at].rank))
	return k
}

// raiderRejoices keeps raiders who have won where their way ends.
func raiderRejoices(rank int8) goal {
	wins := func(t *thought) bool { return RaiderOf(t.e).Cheers && t.prey() == nil }
	return goal{name: "raider_celebration", rank: rank, uses: walks, begin: func(t *thought) bool { return wins(t) && !t.walking() }, stay: wins}
}

func raiderHunts(rank int8) []goal {
	return []goal{raiderStrikesBack(1, true), huntsPlayers(rank, nil), hunts(rank+1, "AbstractVillager", nil), hunts(rank+1, "IronGolem", nil)}
}

// raiderStrikesBack is strikesBack for raiders and vexes, who forgive every raider.
func raiderStrikesBack(rank int8, calls bool) goal {
	return onlyWhen(func(t *thought) bool {
		by := t.w.room.ents.ByID(t.m.attacker)
		return by != nil && RaiderOf(by) == nil
	}, strikesBack(rank, calls))
}

// marches reports whether a raider belongs to a patrol.
func (x *Raider) marches() bool { return x.Patrols && !x.Active }

// patrolling reports whether a being belongs to a patrol, which only goes away when it is far from everybody.
func patrolling(e *entity.Entity) bool {
	x := RaiderOf(e)
	return x != nil && x.marches()
}

func raiderMarches(t *thought) bool { return RaiderOf(t.e).marches() }

func raiderFights(t *thought) bool { return RaiderOf(t.e).Active }

// raiderStays keeps those who have been in a raid until they are loaded again.
func raiderStays(m *Mob) bool { return m.Nature.(interface{ raider() *Raider }).raider().held }

// raiderSpares keeps raiders from hunting illagers and the children of villagers.
func raiderSpares(t *thought, o *entity.Entity) bool {
	return illagerPities(t, o) || t.w.s.illagerFriend(t.w.room, t.e, o)
}

func illagerPities(t *thought, o *entity.Entity) bool {
	m, ok := o.Logic.(*Mob)
	return ok && m.Baby() && t.w.s.Types.Info(o.Type).Is("AbstractVillager")
}

// illagerFriend reports whether o is in the team of e, or an illager while neither has a team. A vex is a friend of evokers like its owner.
func (s *Entities) illagerFriend(r *room, e, o *entity.Entity) bool {
	own := s.team(e)
	for range 8 { // owners of owners, at most
		if (own != "" || s.data.Tagged(entityTypes, illagerFriends, o.Type)) && s.team(o) == own {
			return true
		}
		m, ok := o.Logic.(*Mob)
		if !ok || s.Types.Info(e.Type).Class != "Evoker" {
			return false
		}
		x, ok := m.Nature.(*Vex)
		if !ok {
			return false
		}
		if o = r.ents.ByUUID(x.Owner); o == nil {
			return false
		}
	}
	return false
}

// --- what they do besides their goals -----------------------------------------------------------------------------------

func raiderActs(t *thought) {
	x, m := RaiderOf(t.e), &t.m.mind
	switch t.m.Nature.(type) {
	case *Raider, *Vindicator: // pillagers and vindicators, the others keep to themselves whom they hunt
		if o := t.prey(); x.marches() && (m.target != x.told || o != nil && x.bold != o.ID && t.raiderNear(o)) {
			t.plan(deed{do: raiderAlerts})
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

func (t *thought) raiderNear(o *entity.Entity) bool {
	return between(o.Body.Pos, t.b.Pos) <= patrolNear*patrolNear
}

// raiderAlerts makes the raiders around one of a patrol hunt its new target. Once it is close to it, they do not wait either.
func raiderAlerts(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	r, own := s.roomOf(e), RaiderOf(e)
	o := r.ents.ByID(m.mind.target)
	if own.told = m.mind.target; o == nil || !alive(o) {
		own.bold = 0
		return
	}
	if between(o.Body.Pos, e.Body.Pos) <= patrolNear*patrolNear {
		own.bold = o.ID
	}
	if p, ok := o.Logic.(*Player); ok && (p.Abilities.Invulnerable || p.Mode == Spectator) || LivingOf(o) == nil || LivingOf(o).Dead() {
		return
	}
	var others []*entity.Entity
	r.ents.InBox(entity.Grow(e.Body.Box(), raiderAlarm, raiderAlarm, raiderAlarm), func(x *entity.Entity) bool {
		if m, ok := x.Logic.(*Mob); ok && x != e && x != o && RaiderOf(x) != nil && !m.Dead() {
			others = append(others, x)
		}
		return true
	})
	for _, x := range others {
		if !s.in(r, x) || !s.in(r, o) || TargetOf(x) != o.ID && !s.SetTarget(x, o, ForOthers) {
			continue
		}
		if mate := RaiderOf(x); own.bold == o.ID && mate.bold != o.ID {
			mate.bold, mate.told = o.ID, 0 // it tells those around it, too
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

// raiderHoldsGround makes a member of a patrol wait until its target is close to it or to one beside it, or a player hits it.
func raiderHoldsGround(rank int8) goal {
	waits := func(t *thought) bool {
		o := t.prey()
		return o != nil && raiderMarches(t) && RaiderOf(t.e).bold != o.ID && !t.m.ByPlayer(t.e) && !t.raiderNear(o)
	}
	return goal{name: "illager_hold_ground_attack", rank: rank, uses: walks | looks, begin: waits, stay: waits, run: func(t *thought) {
		t.halt()
		t.lookAtEntity(t.prey(), 30)
		if t.m.mind.dice.below(patrolGrowl) == 0 {
			t.plan(deed{do: speaks})
		}
	}}
}

const patrolGoal = "raider_long_distance_patrol"

// raiderPatrols leads a raider step by step to where its patrol or raid goes.
func raiderPatrols(rank int8) goal {
	return goal{name: patrolGoal, rank: rank, uses: walks, begin: func(t *thought) bool {
		x, m := RaiderOf(t.e), &t.m.mind
		if !x.Active && (!x.Patrols || len(t.e.Riders) > 0) || t.e.Vehicle != 0 && !(x.Active && t.mount != nil) || t.prey() != nil {
			return false
		}
		if !x.Active && t.closest(patrolCompany, patrolCompany, raiderComrade) == nil {
			t.plan(deed{do: raiderGivesUp})
			return false
		}
		if !x.Active && t.e.Age < patrolPause {
			return false
		}
		if m.calm > 0 {
			m.calm -= 2
			return false
		}
		there := x.Goal != nil && math.Hypot(float64(x.Goal.X)+0.5-t.b.Pos.X, float64(x.Goal.Z)+0.5-t.b.Pos.Z) < patrolNear
		if !x.Active && x.Leads && (there || x.Goal == nil) {
			t.plan(deed{do: raiderChoosesGoal})
			return false
		}
		if x.Goal == nil || x.Active && there || !t.mayLook() {
			return false
		}
		pace, to := patrolFollows, geom.Vec3{}
		if x.Active {
			pace, to = patrolRaids, t.towardsGoal(*x.Goal)
		} else {
			to = t.marchesTo(*x.Goal)
			if x.Leads {
				pace = patrolLeads
				t.plan(deed{do: raiderGuides, at: to})
			}
		}
		if t.leave(to, pace) {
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

// marchesTo returns the ground a whole step from a being, also if the place is closer than that.
func (t *thought) marchesTo(goal geom.BlockPos) geom.Vec3 {
	d := geom.Vec3{X: float64(goal.X) + 0.5 - t.b.Pos.X, Z: float64(goal.Z) + 0.5 - t.b.Pos.Z}
	if n := math.Hypot(d.X, d.Z); n > 0 {
		sin, cos := math.Sincos(patrolTurn * math.Pi / 180)
		d.X, d.Z = (d.X*cos-d.Z*sin)/n*patrolStep, (d.Z*cos+d.X*sin)/n*patrolStep
	}
	return middle(t.w.paths.Ground(blockAt(plus(t.b.Pos, d)), patrolStep))
}

func raiderComrade(o *entity.Entity, _ *Mob) bool {
	x := RaiderOf(o)
	return x != nil && !x.Active
}

// raiderGivesUp ends the patrol of somebody who is alone.
func raiderGivesUp(_ *Entities, e *entity.Entity, _ *Mob, _ *deed) { RaiderOf(e).Patrols = false }

// raiderChoosesGoal gives a captain another place to go to.
func raiderChoosesGoal(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	at := blockAt(e.Body.Pos)
	RaiderOf(e).Goal = &geom.BlockPos{X: at.X + s.rand.Int32N(2*patrolFar) - patrolFar, Y: at.Y, Z: at.Z + s.rand.Int32N(2*patrolFar) - patrolFar}
}

// raiderGuides tells everybody around a captain where its next step leads.
func raiderGuides(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	r, step := s.roomOf(e), blockAt(d.at)
	r.ents.InBox(entity.Grow(e.Body.Box(), patrolCompany, patrolCompany, patrolCompany), func(o *entity.Entity) bool {
		if m, ok := o.Logic.(*Mob); ok && o != e && !m.Dead() && raiderComrade(o, m) && !RaiderOf(o).Leads {
			RaiderOf(o).Patrols, RaiderOf(o).Goal = true, &step
		}
		return true
	})
}
