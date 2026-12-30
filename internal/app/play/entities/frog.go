package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	frogSight     = 10.0 // blocks from which it notices what it eats
	frogWater     = 4    // cost of a way through the water
	frogSoftLands = 5    // damage that a fall does less
	frogCarries   = "minecraft:is_pregnant"

	frogCruise    = 0.2
	frogCrawl     = 0.2  // most of its pace on land
	frogEager     = 1.25 // pace towards what it eats
	frogTongue    = 1.75 // blocks
	frogSwallows  = 6    // ticks from the first look of the tongue
	frogMouthful  = 10   // ticks until the tongue is back
	frogPatience  = 200  // ticks on the way to one victim
	frogLeaves    = 600  // ticks in which it does not try the same one again
	frogCroakLong = 60   // ticks
	frogCroakOdds = 300
	frogLayOdds   = 20
	frogFinds     = 8 // blocks to each side in which it looks for land or for water
)

// Frog is what only frogs have.
type Frog struct {
	Pregnant bool

	snack  entity.ID // what it wants to eat
	tongue int32     // ticks since its tongue is out
	hunted int32     // ticks since it has seen its victim
	missed entity.ID // whom it could not get
	leaves int32     // ticks in which it leaves that one alone
	croaks int32     // ticks
	frogLeap
	shoreStroke
}

func newFrog(x *shoreline) *species {
	k := animal("frog", 2, 1.25, 1, "minecraft:frog_food")
	k.goals = []goal{
		staysAfloat(0), panics(1, 2), breeds(2, 1), frogLays(2), tempted(3, 1.25), frogEats(3, x), heels(4, 1), frogLeaps(4, x), frogSeeksLand(4), frogCroaks(5), stroll(5, 1),
		watches(6, 6), glances(7),
	}
	k.costs[path.Water], k.costs[path.NearWater], k.costs[path.Trapdoor] = frogWater, 0, -1
	k.gills, k.act, k.nature = true, frogLives, func() nature { return &Frog{frogLeap: frogLeap{rests: frogFirst}} }
	k.hooks = hooks{
		roams: wades, cruise: frogCruise, spawns: onBlocks("minecraft:frogs_spawnable_on"), sound: frogSound, even: true,
		begets: frogBegets, bears: frogBears, wards: frogWards,
	}
	return k
}

func (x *Frog) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	brain, _ := c.Compound("Brain")
	memories, _ := brain.Compound("memories")
	_, x.Pregnant = memories.Get(frogCarries)
}

func (x *Frog) save(_ *Entities, c *nbt.Compound) {
	brain, _ := c.Compound("Brain")
	memories, _ := brain.Compound("memories")
	if _, known := memories.Get(frogCarries); known == x.Pregnant {
		return
	}
	if !x.Pregnant {
		memories.Delete(frogCarries)
		return
	}
	if brain == nil {
		brain = nbt.NewCompound()
		c.Put("Brain", brain)
	}
	if memories == nil {
		memories = nbt.NewCompound()
		brain.Put("memories", memories)
	}
	memories.Put(frogCarries, nbt.NewCompound().Put("value", nbt.NewCompound()))
}

func (*Frog) show(*Entities, *entity.Entity) {}

func frogSound(_ *Mob, sound string) (key.Key, float32, float32) {
	switch sound {
	case "swim", "splash":
		return key.Key("minecraft:entity.generic." + sound), 1, 1
	case "eat":
		return "minecraft:entity.frog.eat", frogLoud, 1
	}
	return key.Key("minecraft:entity.frog." + sound), 1, 1
}

func frogLives(t *thought) {
	x := t.m.Nature.(*Frog)
	if x.leaves > 0 {
		x.leaves--
	}
	x.flies(t)
	x.goes(t)
	shoreCrawls(t, frogCrawl)
}

// frogWards softens the falls of frogs.
func frogWards(s *Entities, _ *entity.Entity, _ *Mob, h *Hit) bool {
	if !s.hurtOf(h.Type).fall {
		return false
	}
	h.Amount -= frogSoftLands
	return h.Amount <= 0
}

// frogMakes lets something be heard that a frog does. The game asks no frog whether it is silent.
func (s *Entities) frogMakes(e *entity.Entity, sound string, source uint8, volume float32) {
	s.sound(s.Level(e), e.Body.Pos, key.Key("minecraft:entity.frog."+sound), source, volume, 1)
}

func frogStands(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	s.poses(e, e.Logic.(*Mob), s.known.standing)
}

// --- eating -------------------------------------------------------------------------------------------------------------

// frogFits reports whether a being is small enough to be eaten.
func (s *Entities) frogFits(o *entity.Entity) bool {
	size, known := o.Meta[s.known.size].(int32)
	return !known || size == smallSlime
}

func frogEats(rank int8, about *shoreline) goal {
	return goal{rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		x := t.m.Nature.(*Frog)
		if t.m.mind.dice.below(10) != 0 || !t.w.room.has(about.snacks) {
			return false
		}
		o := t.closestOf(about.snacks, frogSight, frogSight, func(o *entity.Entity, _ *Mob) bool {
			return (x.leaves <= 0 || o.ID != x.missed) && t.w.s.frogFits(o) && between(o.Body.Pos, t.b.Pos) <= frogSight*frogSight &&
				t.fair(o) != nil && t.sees(o)
		})
		if o == nil {
			return false
		}
		x.snack, x.tongue, x.hunted, t.m.mind.retry = o.ID, 0, 0, 0
		return true
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Frog)
		if x.tongue > 0 {
			return x.tongue < frogMouthful
		}
		if o, _ := t.mob(x.snack); o == nil || t.fair(o) == nil {
			return false
		}
		if x.hunted < frogPatience && t.m.mind.failed < mostFailed {
			return true
		}
		x.missed, x.leaves, t.m.mind.failed = x.snack, frogLeaves, 0
		return false
	}, run: func(t *thought) {
		x := t.m.Nature.(*Frog)
		o, _ := t.mob(x.snack)
		if o != nil {
			t.lookAtEntity(o, 30)
		}
		switch x.hunted++; {
		case x.tongue > 0:
			t.halt()
			if x.tongue++; x.tongue == frogSwallows {
				t.plan(deed{do: frogBites, other: x.snack})
			}
		case o == nil:
		case between(o.Body.Pos, t.b.Pos) <= frogTongue*frogTongue && t.sees(o):
			t.halt()
			x.tongue = 1
			t.plan(deed{do: frogAims, other: o.ID})
		default:
			t.chase(o, frogEager, 0)
		}
	}, end: func(t *thought) {
		t.m.Nature.(*Frog).tongue = 0
		t.halt()
		t.plan(deed{do: frogCloses})
	}}
}

func frogAims(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	s.mark(e, "Frog", "DATA_TONGUE_TARGET_ID", int32(d.other))
	s.poses(e, e.Logic.(*Mob), s.Types.Pose("using_tongue"))
	s.frogMakes(e, "tongue", s.sourceOf(e), frogLoud)
}

func frogCloses(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	s.mark(e, "Frog", "DATA_TONGUE_TARGET_ID", nil)
	frogStands(s, e, m, d)
}

// frogBites swallows a victim whole: it is gone at once.
func frogBites(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r := s.roomOf(e)
	o := r.ents.ByID(d.other)
	if !alive(o) || between(o.Body.Pos, e.Body.Pos) > (frogTongue+1)*(frogTongue+1) {
		return
	}
	s.frogMakes(e, "eat", s.sourceOf(e), frogLoud)
	src := Source{Type: s.Damage(mobAttack).Type, By: e}
	if !s.Hurt(o, src, s.hitsFor(e, m, o)) {
		x := m.Nature.(*Frog)
		x.missed, x.leaves = o.ID, frogLeaves
	}
	if l := LivingOf(o); l != nil && l.Dead() && s.in(r, o) {
		s.exit(o, entity.Killed)
	}
}

// --- children -----------------------------------------------------------------------------------------------------------

// frogBegets lets one of two frogs carry spawn. There is no child yet.
func frogBegets(s *Entities, a, b *entity.Entity) registry.ID {
	if s.rand.IntN(2) == 0 {
		a = b
	}
	a.Logic.(*Mob).Nature.(*Frog).Pregnant = true
	return registry.None
}

// frogBears gives a frog out of an egg the look of its biome. There are no small ones.
func frogBears(s *Entities, child, a, _ *entity.Entity) {
	s.SetGrowth(child, 0)
	r, at := s.roomOf(a), blockAt(a.Body.Pos)
	s.pickBreed(child.Type, r.Biome(at), r.Level, at, child.Extra)
}

// frogSpot reports whether spawn can float in a block: there is air above water, with more water beside that.
func frogSpot(w *worker, at geom.BlockPos) bool {
	state, _ := w.room.Blocks.Get(at)
	below := beside(at, geom.Down)
	under, _ := w.room.Blocks.Get(below)
	if w.s.data.States[state].Flags&registry.Air == 0 || !w.wet(below) || !w.s.data.Fluids[w.s.data.States[under].Fluid].Source {
		return false
	}
	for side := geom.North; side <= geom.East; side++ {
		if w.wet(beside(below, side)) {
			return true
		}
	}
	return false
}

func frogLays(rank int8) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.m.Nature.(*Frog)
		if !x.Pregnant || t.m.mind.dice.below(frogLayOdds) != 0 {
			return false
		}
		at, ok := shoreFind(t, frogFinds, -2, 2, frogSpot)
		x.spot, x.waits, t.m.mind.retry = at, 0, 0
		return ok
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Frog)
		return x.Pregnant && x.waits < frogPatience && frogSpot(t.w, x.spot)
	}, run: func(t *thought) {
		x := t.m.Nature.(*Frog)
		x.waits += 2
		if between(t.b.Pos, middle(x.spot)) > frogTongue*frogTongue {
			shoreTravels(t, middle(beside(x.spot, geom.Down)))
			return
		}
		t.halt()
		t.plan(deed{do: frogSpawns})
	}, end: halts}
}

func frogSpawns(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Frog)
	spawn := s.plainState("minecraft:frogspawn")
	if !x.Pregnant || spawn == 0 {
		return
	}
	if !s.change(e, x.spot, spawn) {
		x.waits = frogPatience
		return
	}
	x.Pregnant = false
	s.frogMakes(e, "lay_spawn", sourceBlocks, 1)
}

// --- in and out of the water --------------------------------------------------------------------------------------------

func frogSeeksLand(rank int8) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		if t.m.fluids.Water <= 0 || t.m.Nature.(*Frog).Pregnant || t.m.mind.dice.below(shorePatience) != 0 || !t.mayLook() {
			return false
		}
		at, ok := shoreFind(t, frogFinds, -1, 3, shoreDry)
		return ok && t.leave(middle(at), 1)
	}, stay: walking, end: halts}
}

func frogCroaks(rank int8) goal {
	return goal{rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		if t.m.mind.dice.below(frogCroakOdds) != 0 || t.m.fluids.Water > 0 || !t.b.OnGround {
			return false
		}
		t.m.Nature.(*Frog).croaks = frogCroakLong
		t.halt()
		t.plan(deed{do: frogSings})
		return true
	}, stay: func(t *thought) bool { return t.m.Nature.(*Frog).croaks > 0 }, run: func(t *thought) {
		t.m.Nature.(*Frog).croaks -= 2
	}, end: func(t *thought) { t.plan(deed{do: frogStands}) }}
}

func frogSings(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	s.poses(e, e.Logic.(*Mob), s.Types.Pose("croaking"))
	s.call(e, "ambient")
}
