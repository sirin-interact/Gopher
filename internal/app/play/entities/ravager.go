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
	ravagerAsks     = 20    // ticks from one look whether it can fight to the next
	ravagerRethinks = 20    // ticks after it has torn something down until it looks for its way again
	ravagerStep     = 100   // ticks after which it gives up a step of its way
	ravagerMuses    = 16    // it then goes after nobody for up to twice as many ticks
	ravagerOldStep  = 60    // the same up to 26.3, for each block, divided by the speed that it has now
	ravagerStuns    = 40
	ravagerRoars    = 20
	ravagerReach    = 4.0
	ravagerHurt     = 6
	ravagerStunOdds = 0.5
	ravagerPush     = 4.0 // blocks per tick for somebody one block away, and less the farther away
	ravagerLift     = 0.2
	ravagerHalts    = 0.6 // share of its speed that is left when it bites

	ravagerPushesOn = 4903 // version of the data of 26.2, the last one in which its bites push somebody behind a shield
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
	tore             bool          // whether it has just torn down what stopped it
	asked            uint64        // when it last looked whether it can fight
	again            uint64        // when it looks for its way again, or 0
	step             geom.BlockPos // of its way
	held             int32         // ticks since it began that step
	far              float64       // blocks that it was away from it then
}

func (x *Ravager) load(s *Entities, e *entity.Entity, c *nbt.Compound) {
	x.Raider.load(s, e, c)
	x.Bite, x.Stun, x.Roar = number(c, "AttackTick", 0), number(c, "StunTick", 0), number(c, "RoarTick", 0)
}

func (x *Ravager) save(s *Entities, c *nbt.Compound) {
	x.Raider.save(s, c)
	c.Put("AttackTick", x.Bite)
	c.Put("StunTick", x.Stun)
	c.Put("RoarTick", x.Roar)
}

func ravagerSpecies(x *illagerKit) *species {
	hunts := raiderHunts(3)
	hunts[0] = raiderStrikesBack(2, true)
	for i := range hunts {
		hunts[i] = onlyWhen(ravagerSees, hunts[i])
	}
	k := monster("ravager", hunts, nil)
	k.goals = []goal{staysAfloat(0), ravagerFights(4), raiderPatrols(4), stroll(5, 0.4), watches(6, 6), watches(10, 8), glances(10)}
	breaks := func(s *Entities, e *entity.Entity, m *Mob, _ *deed) { ravagerBreaks(s, e, m, x.plants) }
	k.raids(func(t *thought) { ravagerActs(t, breaks, x.plants) })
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

func ravagerActs(t *thought, breaks func(*Entities, *entity.Entity, *Mob, *deed), plants []uint8) {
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
		t.ravagerPushes(breaks, plants)
	}
	t.ravagerTires(x)
	if x.again != 0 && t.w.s.clock >= x.again && (t.walking() || t.mayLook()) { // it waits for its turn to look
		if x.again = 0; !t.walking() {
			t.walk(m.mind.goal, m.mind.pace, 0) // also when it has given up why it went there
		}
	}
}

// ravagerTires makes a ravager give up its way when a step of it takes too long, for instance on top of a hedge that its way leads through, or
// when something bars it.
func (t *thought) ravagerTires(x *Ravager) {
	m := &t.m.mind
	if m.slow = 0; !t.walking() {
		x.held = 0
		return
	}
	if next := m.way[m.at]; x.held == 0 || next != x.step {
		x.step, x.held, x.far = next, 0, math.Sqrt(between(middle(next), t.b.Pos))
	}
	if x.held++; x.Bite > 0 {
		x.held = 1
	} else if t.ravagerTired(x) || t.barred() {
		x.held, m.muses, m.want.on = 0, t.w.s.clock+4+2*uint64(m.dice.below(ravagerMuses)), false
		t.halt()
	}
}

// ravagerTired reports whether a step has taken too long. Nothing is divided by the speed, which is 0 during a bite.
func (t *thought) ravagerTired(x *Ravager) bool {
	if t.w.s.data.Version.Data > version263 {
		return x.held > ravagerStep
	}
	return float64(x.held)*t.m.Value(t.w.s.known.speed) > x.far*ravagerOldStep
}

// ravagerGets sets the speed, which is X.
func ravagerGets(s *Entities, _ *entity.Entity, m *Mob, d *deed) {
	m.SetBase(s.known.speed, d.at.X)
}

func ravagerCries(s *Entities, e *entity.Entity, _ *Mob, d *deed) { s.play(e, d.name, 1, 1, true) }

// --- biting -------------------------------------------------------------------------------------------------------------

// ravagerFights makes a ravager stop in the tick in which it bites. It looks only now and then whether there is somebody to go to.
func ravagerFights(rank int8) goal {
	g := fightsWith(rank, 1, ravagerSees, fighting{pause: ravagerPause, hit: strikes, ready: true})
	begins, fights := g.begin, g.run
	g.begin = func(t *thought) bool {
		x := t.m.Nature.(*Ravager)
		if x.asked != 0 && t.w.s.clock-x.asked < ravagerAsks {
			return false
		}
		x.asked = t.w.s.clock
		return begins(t)
	}
	g.run = func(t *thought) {
		m, o := &t.m.mind, t.prey()
		if o != nil && t.walking() && m.told.since < m.since && between(o.Body.Pos, m.goal) < 1 {
			m.pursuit.wait = max(m.pursuit.wait, 2) // it looks for no other way
		}
		rest := m.rest
		if fights(t); m.rest > rest {
			t.m.Nature.(*Ravager).Bite = ravagerBites
			t.b.Vel = overlay(t.b.Vel, ravagerHalts, 1, ravagerHalts)
		}
	}
	return g
}

// barred reports whether something has got to where the next step of a being leads.
func (t *thought) barred() bool {
	who, p := t.walker(), t.m.mind.way[t.m.mind.at]
	for i := range who.Width * who.Width * who.Height {
		kind := t.w.paths.Kind(geom.BlockPos{X: p.X + i%who.Width, Y: p.Y + i/(who.Width*who.Width), Z: p.Z + i/who.Width%who.Width})
		if kind == path.Blocked || kind == path.Fence {
			return true
		}
	}
	return false
}

func ravagerBlow(s *Entities, e *entity.Entity, m *Mob, victim *entity.Entity) float32 {
	if x := m.Nature.(*Ravager); x.Bite <= 0 {
		x.Bite = ravagerBites
	}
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
	stuns := s.rand.Float32() < ravagerStunOdds
	if stuns {
		x.Stun = ravagerStuns
		s.emit(e, "RAVAGER_STUNNED")
		s.play(e, "minecraft:entity.ravager.stunned", 1, 1, true)
	}
	s.ravagerThrowsBack(e, o, !stuns)
}

// ravagerThrowsBack throws somebody back whose shield has stopped a bite. Up to 26.2 the usual push of the bite comes after that, also when
// the ravager is stunned and throws nobody.
func (s *Entities) ravagerThrowsBack(e, o *entity.Entity, throws bool) {
	was, version := s.paceOf(o), s.data.Version.Data
	v, strength := was, hitPush
	if throws {
		v, strength = plus(v, ravagerThrow(e, o)), ravagerPush
	}
	if hit := hitPush * (1 - LivingOf(o).Value(s.known.steadiness)); hit > 0 && version <= ravagerPushesOn {
		x, z := o.Body.Pos.X-e.Body.Pos.X, o.Body.Pos.Z-e.Body.Pos.Z
		n := max(math.Hypot(x, z), leastApart)
		v.X, v.Z = v.X/2+x/n*hit, v.Z/2+z/n*hit
		if o.Body.OnGround {
			v.Y = min(hitPush, v.Y/2+hit)
		}
	}
	if v == was {
		return
	}
	push, ok := s.env.Listener.Shoving(o, e, ShovedByHit, strength, geom.Vec3{X: v.X - was.X, Y: v.Y - was.Y, Z: v.Z - was.Z})
	switch v = plus(was, push); {
	case !ok || !alive(o):
	case version <= version263:
		s.hurl(o, v)
	default:
		s.SetVelocity(o, v) // its client hears of it before it has slowed down
	}
}

// ravagerShakes is the moment of its roar in which it throws everybody around back. Players only feel the push of the hit.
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
		if !isPlayer(o) && s.in(r, o) && s.in(r, e) {
			s.Fling(o, e, ShovedByHit, ravagerPush, ravagerThrow(e, o))
		}
	}
	if alive(e) {
		s.emit(e, "RAVAGER_ROARED")
		s.noise(e, noise.Action)
	}
}

// ravagerThrow is the push that a ravager gives somebody, the stronger the closer it is, whatever it wears against that.
func ravagerThrow(e, o *entity.Entity) geom.Vec3 {
	x, z := o.Body.Pos.X-e.Body.Pos.X, o.Body.Pos.Z-e.Body.Pos.Z
	f := ravagerPush / max(x*x+z*z, 0.001)
	return geom.Vec3{X: x * f, Y: ravagerLift, Z: z * f}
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

const ravagerTouches = 0.2 // blocks from which on it breaks plants

// ravagerPushes makes a ravager jump over what stops it, unless it has torn that down, and break the plants that its next step gets to.
func (t *thought) ravagerPushes(breaks func(*Entities, *entity.Entity, *Mob, *deed), plants []uint8) {
	x := t.m.Nature.(*Ravager)
	if (t.m.ground.X || t.m.ground.Z) && !x.tore && t.b.OnGround {
		t.gait.jump = true
	}
	x.tore = false
	const step = 0.5 // more than it moves in a tick
	for p := range cellsIn(entity.Grow(t.b.Box(), ravagerTouches+step, step, ravagerTouches+step)).all() {
		if state, _ := t.w.room.Blocks.Get(p); plants[t.w.s.data.States[state].Block] != ravagerSpares {
			t.plan(deed{do: breaks})
			return
		}
	}
}

// ravagerBreaks breaks the plants that a ravager has got to: crops that it touches, and leaves that stop it.
func ravagerBreaks(s *Entities, e *entity.Entity, m *Mob, plants []uint8) {
	x, r := m.Nature.(*Ravager), s.roomOf(e)
	if !s.rule(r.Level, "minecraft:mob_griefing") {
		return
	}
	stopped := m.ground.X || m.ground.Z
	var list []geom.BlockPos
	for p := range cellsIn(entity.Grow(e.Body.Box(), ravagerTouches, 0, ravagerTouches)).all() {
		state, _ := r.Blocks.Get(p)
		if v := plants[s.data.States[state].Block]; v == ravagerCrops || v == ravagerLeaves && stopped {
			list = append(list, p)
		}
	}
	if len(list) == 0 {
		return
	}
	if x.tore = stopped; x.again == 0 && m.mind.at < len(m.mind.way) {
		x.again = s.clock + ravagerRethinks
	}
	for _, p := range list {
		if s.in(r, e) {
			s.ravagerTears(e, p)
		}
	}
}

// ravagerTears breaks a plant, which leaves what a player without a tool would get.
func (s *Entities) ravagerTears(e *entity.Entity, p geom.BlockPos) {
	r := s.roomOf(e)
	state, _ := r.Blocks.Get(p)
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
