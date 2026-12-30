package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	ravagerRuns     = 0.35 // speed with a target
	ravagerWalks    = 0.3
	ravagerEases    = 0.1   // share of the way to its new speed in a tick
	ravagerRounds   = 0.002 // a smaller change of the speed is none
	ravagerBites    = 10    // ticks
	ravagerPause    = 29    // ticks from one bite to the next
	ravagerStuns    = 40
	ravagerRoars    = 20
	ravagerReach    = 4.0
	ravagerHurt     = 6
	ravagerStunOdds = 0.5
	ravagerPush     = 0.9 // blocks per tick, which carries a usual being about five blocks
)

// What a ravager breaks.
const (
	ravagerSpares uint8 = iota
	ravagerLeaves       // when it runs into them
	ravagerCrops        // when it touches them
)

// Ravager is what only ravagers have: the ticks that are left of what it does.
type Ravager struct {
	Raider
	Bite, Stun, Roar int32
}

func (x *Ravager) load(s *Entities, e *entity.Entity, c *nbt.Compound) {
	x.Raider.load(s, e, c)
	x.Bite, x.Stun, x.Roar = number(c, "AttackTick", 0), number(c, "StunTick", 0), number(c, "RoarTick", 0)
}

func (x *Ravager) save(s *Entities, c *nbt.Compound) {
	x.Raider.save(s, c)
	note(c, "AttackTick", x.Bite, x.Bite == 0)
	note(c, "StunTick", x.Stun, x.Stun == 0)
	note(c, "RoarTick", x.Roar, x.Roar == 0)
}

func ravagerSpecies(x *illagerKit) *species {
	hunts := raiderHunts(3)
	hunts[0] = raiderStrikesBack(2, true)
	for i := range hunts {
		hunts[i] = onlyWhen(ravagerSees, hunts[i])
	}
	k := monster("ravager", hunts, nil)
	k.goals = []goal{staysAfloat(0), fightsWith(4, 1, ravagerSees, fighting{pause: ravagerPause, hit: strikes}), raiderPatrols(4), stroll(5, 0.4), watches(6, 6), watches(10, 8), glances(10)}
	k.raids(func(t *thought) { ravagerActs(t, x.plants) })
	k.nature = func() nature { return &Ravager{} }
	k.costs[path.Leaves] = 0
	k.worth, k.blow = 20, ravagerBlow
	k.born = func(s *Entities, e *entity.Entity, _ *Mob, b *birth) { raiderBorn(s, e, b) }
	return k
}

func ravagerSees(t *thought) bool {
	x := t.m.Nature.(*Ravager)
	return x.Stun <= 0 && x.Roar <= 0
}

func ravagerActs(t *thought, plants []uint8) {
	raiderHops(t)
	x, m := t.m.Nature.(*Ravager), t.m
	still := x.Bite > 0 || !ravagerSees(t)
	speed := 0.0
	if was, want := m.Base(t.w.s.known.speed), ravagerWalks; !still {
		if t.prey() != nil {
			want = ravagerRuns
		}
		if speed = was + (want-was)*ravagerEases; math.Abs(want-was) < ravagerRounds {
			speed = want
		}
	}
	if speed != m.Base(t.w.s.known.speed) {
		t.plan(deed{do: ravagerGets, at: geom.Vec3{X: speed}})
	}
	switch {
	case x.Stun > 0:
		if x.Stun--; x.Stun == 0 {
			x.Roar = ravagerRoars
			t.plan(deed{do: ravagerCries, name: "minecraft:entity.ravager.roar"})
		}
	case x.Roar > 0:
		if x.Roar--; x.Roar == ravagerRoars/2 {
			t.plan(deed{do: ravagerShakes})
		}
	}
	x.Bite = max(x.Bite-1, 0)
	if m.fluids.EyesWet {
		for _, id := range t.e.Riders {
			t.plan(deed{do: dropsRider, other: id})
		}
	}
	if !still && !m.rest.now {
		t.ravagerBreaks(plants)
	}
}

// ravagerGets sets the speed, which is X.
func ravagerGets(s *Entities, _ *entity.Entity, m *Mob, d *deed) {
	m.SetBase(s.known.speed, d.at.X)
}

func ravagerCries(s *Entities, e *entity.Entity, _ *Mob, d *deed) { s.play(e, d.name, 1, 1, true) }

// --- biting -------------------------------------------------------------------------------------------------------------

func ravagerBlow(s *Entities, e *entity.Entity, m *Mob, victim *entity.Entity) float32 {
	m.Nature.(*Ravager).Bite = ravagerBites
	s.emit(e, "START_ATTACKING")
	s.play(e, "minecraft:entity.ravager.attack", 1, 1, true)
	if p, ok := victim.Logic.(*Player); ok && p.Blocking() {
		m.deeds = append(m.deeds, deed{do: ravagerMeetsShield, other: victim.ID, n: p.Health + p.Absorption})
	}
	return float32(m.Value(s.known.attackDamage))
}

// ravagerMeetsShield comes after a bite and finds out whether a shield has stopped it. n is the health before.
func ravagerMeetsShield(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o, x := s.roomOf(e).ents.ByID(d.other), m.Nature.(*Ravager)
	if l := LivingOf(o); !alive(o) || l == nil || l.Health+l.Absorption != d.n || l.pause <= 0 || l.lastHurt != 0 {
		return
	}
	if s.rand.Float32() >= ravagerStunOdds {
		s.ravagerShoves(e, o)
		return
	}
	x.Stun = ravagerStuns
	s.emit(e, "RAVAGER_STUNNED")
	s.play(e, "minecraft:entity.ravager.stunned", 1, 1, true)
}

// ravagerShakes is the moment of its roar in which it throws everybody around back.
func ravagerShakes(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	r := s.roomOf(e)
	var near []*entity.Entity
	r.ents.InBox(entity.Grow(e.Body.Box(), ravagerReach, ravagerReach, ravagerReach), func(o *entity.Entity) bool {
		if LivingOf(o) != nil && hittable(o) && s.Types.Info(o.Type).Class != "Ravager" {
			near = append(near, o)
		}
		return true
	})
	for _, o := range near {
		if !s.Types.Info(o.Type).Is("AbstractIllager") && s.in(r, o) && s.in(r, e) {
			s.Hurt(o, Source{Type: s.Damage(mobAttack).Type, By: e}, ravagerHurt)
		}
		if s.in(r, o) && s.in(r, e) {
			s.ravagerShoves(e, o)
		}
	}
	if alive(e) {
		s.emit(e, "RAVAGER_ROARED")
		s.noise(e, noise.Action)
	}
}

func (s *Entities) ravagerShoves(e, o *entity.Entity) {
	if l := LivingOf(o); l != nil {
		s.Knock(o, l, e, ShovedByHit, ravagerPush, e.Body.Pos.X-o.Body.Pos.X, e.Body.Pos.Z-o.Body.Pos.Z)
	}
}

// --- breaking -----------------------------------------------------------------------------------------------------------

// ravagerPlants returns for every block what a ravager does to it.
func ravagerPlants(s *Entities) []uint8 {
	list := make([]uint8, len(s.data.Blocks))
	for i := range s.data.Blocks {
		if s.data.Tagged(blocks, "minecraft:leaves", registry.ID(i)) {
			list[i] = ravagerLeaves
		}
	}
	for _, crop := range [...]key.Key{"wheat", "beetroots", "carrots", "potatoes", "pitcher_crop", "torchflower_crop"} {
		if id := s.data.ID(blocks, "minecraft:"+crop); id != registry.None {
			list[id] = ravagerCrops
		}
	}
	return list
}

// ravagerBreaks finds the plants in the way of a ravager. Where there are none it jumps over what stops it.
func (t *thought) ravagerBreaks(plants []uint8) {
	const margin = 0.2
	stopped, found := t.m.ground.X || t.m.ground.Z, false
	for p := range cellsIn(entity.Grow(t.b.Box(), margin, 0, margin)).all() {
		state, _ := t.w.room.Blocks.Get(p)
		if v := plants[t.w.s.data.States[state].Block]; v == ravagerCrops || v == ravagerLeaves && stopped {
			if !t.w.s.rule(t.w.room.Level, "minecraft:mob_griefing") {
				break
			}
			t.plan(deed{do: ravagerTears, at: middle(p), n: float32(state)})
			found = true
		}
	}
	if stopped && !found && t.b.OnGround {
		t.gait.jump = true
	}
}

// ravagerTears breaks a plant, which leaves what a player without a tool would get. n is its state.
func ravagerTears(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	r, p := s.roomOf(e), blockAt(d.at)
	state, _ := r.Blocks.Get(p)
	if float32(state) != d.n {
		return
	}
	var drops []item.Stack
	if s.env.Loot != nil && s.rule(r.Level, "minecraft:block_drops") {
		var err error
		x := s.context(e, Occasion{})
		x.State, x.At = &state, p
		if drops, err = s.env.Loot.Roll(nil, s.data.BlockOf(state).Loot, x); err != nil {
			s.warn(err)
		}
	}
	left := registry.State(0)
	if s.data.Fluids[s.data.States[state].Fluid].Amount > 0 {
		left = s.data.Blocks[s.data.ID(blocks, "minecraft:water")].Default
	}
	if !s.change(e, p, left) {
		return
	}
	s.happen(r.Level, p, "PARTICLES_AND_SOUND_DESTROY_BLOCK", int32(state))
	for _, st := range drops {
		s.DropItem(r.Level, middle(p), s.hopping(), st, pickedAfter)
	}
}
