package entities

import (
	"github.com/sirin-interact/gopher/internal/app/out"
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

	frogCruise    = 0.02
	frogNeck      = 65   // degrees that it turns its head aside
	frogCrawl     = 0.1  // share of its speed that it has on land
	frogDawdles   = 0.75 // pace in the water
	frogLeaves    = 1.5  // pace towards land
	frogEager     = 2    // pace towards what it eats
	frogTongue    = 1.75 // blocks
	frogSwallows  = 7    // ticks from the first look of the tongue
	frogMouthful  = 8    // ticks until the tongue is back
	frogPatience  = 200  // ticks on the way to one victim
	frogTries     = 4    // ways in a row that do not get there
	frogForgives  = 600  // ticks in which it does not try the same one again
	frogCroakLong = 60   // ticks
	frogWalks     = 4    // one of so many times it goes somewhere on land instead of croaking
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
	walks  bool      // on land it goes somewhere next
	frogLeap
	shoreEyes
	shoreStroke
}

func newFrog(x *shoreline) *species {
	k := animal("frog", 2, 1.25, 1, "minecraft:frog_food")
	k.goals = []goal{
		staysAfloat(0), brainFears(1, 2), brainBreeds(2, 1, 2), frogLays(2), brainTempted(3, 1.25, temptedNear), frogEats(3), frogLeaps(4, x), frogCroaks(5), shoreRoams(6, frogRoams),
		gazes(7, gaze{player: 1, brief: true, aside: 0.5, most: frogNeck, rooted: true}),
	}
	k.hunts = []goal{shoreNotices(1, func(m *Mob) *shoreEyes { return &m.Nature.(*Frog).shoreEyes }, x.frogFinds, frogWants)}
	k.costs[path.Water], k.costs[path.NearWater], k.costs[path.Trapdoor] = frogWater, 0, -1
	k.firm, k.gills, k.act, k.nature = frogNeck, true, frogLives, func() nature { return &Frog{frogLeap: frogLeap{rests: frogFirst}} }
	k.hooks = hooks{
		roams: wades, cruise: frogCruise, strict: true, nudges: true, turns: shoreTurn, legs: shoreLegs(frogCrawl), moves: frogMoves, spawns: onBlocks("minecraft:frogs_spawnable_on"), sound: frogSound, even: true,
		either: true, lays: frogConceives, bears: frogBears, soft: frogSoftLands,
	}
	return k
}

func (x *Frog) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Pregnant = memories(c).Has(frogCarries)
}

func (x *Frog) save(_ *Entities, c *nbt.Compound) {
	switch known := memories(c).Has(frogCarries); {
	case known == x.Pregnant:
	case known:
		memories(c).Delete(frogCarries)
	default:
		farmRemembers(c, frogCarries, nbt.NewCompound().Put("value", nbt.NewCompound()))
	}
}

func (x *Frog) rereads(_ *Entities, fresh nature) { x.Pregnant = fresh.(*Frog).Pregnant }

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
}

// frogMoves lets it swim. Unlike those that always look where they swim it turns its nose from where it looks.
func frogMoves(t *thought, g gait) bool {
	if !t.free() {
		return t.stride(g, &t.drift)
	}
	looks := t.b.Rot.Pitch
	g.pace *= min(g.pace, 1)
	ok := t.shoreSwims(g, shoreLift)
	t.b.Rot.Pitch = looks
	return ok
}

// frogMakes lets something be heard that a frog does, from wherever it is then. The game asks no frog whether it is silent.
func (s *Entities) frogMakes(e *entity.Entity, sound string, source uint8, volume float32) {
	name := key.Key("minecraft:entity.frog." + sound)
	s.env.Audience.Near(s.Level(e), e.Body.Pos, soundReach*float64(max(volume, 1)), nil, &out.Sound{
		ID: s.data.ID(sounds, name), Name: name, Range: -1, Source: source, At: e.Body.Pos, Entity: int32(e.ID), Volume: volume, Pitch: 1, Seed: s.rand.Int64(),
	})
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

// frogFinds returns the closest one that a frog sees and can eat.
func (about *shoreline) frogFinds(t *thought) *entity.Entity {
	x := t.m.Nature.(*Frog)
	return t.closestOf(about.snacks, frogSight, frogSight, func(o *entity.Entity, _ *Mob) bool {
		return (x.leaves <= 0 || o.ID != x.missed) && t.w.s.frogFits(o) && between(o.Body.Pos, t.b.Pos) <= frogSight*frogSight && t.chooses(o) != nil && t.sees(o)
	})
}

func frogWants(t *thought) bool {
	x := t.m.Nature.(*Frog)
	return keeps(t) && (x.leaves <= 0 || t.m.mind.target != x.missed)
}

// frogEats lets a frog go to its prey when it has finished its croak, and swallow it. It does not stop for that.
func frogEats(rank int8) goal {
	return goal{rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		x := t.m.Nature.(*Frog)
		o, _ := t.mob(t.m.mind.target) // plugins may set others
		if t.fair(o) == nil || x.croaks > 0 {
			return false
		}
		x.snack, x.tongue, x.hunted = o.ID, 0, 0
		t.plan(deed{do: frogSpies, other: o.ID})
		return true
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Frog)
		if t.m.mind.target != x.snack { // somebody objects, or has taken it away
			return false
		}
		if x.tongue > 0 {
			return x.tongue <= frogMouthful
		}
		if o, _ := t.mob(x.snack); o == nil || t.fair(o) == nil {
			return false
		}
		if x.hunted < frogPatience && t.m.mind.failed < frogTries {
			return true
		}
		x.missed, x.leaves, t.m.mind.failed = x.snack, frogForgives, 0
		return false
	}, run: func(t *thought) {
		x := t.m.Nature.(*Frog)
		o, _ := t.mob(x.snack)
		if x.hunted++; x.tongue > 0 {
			switch x.tongue++; x.tongue {
			case frogSwallows + 1:
				t.plan(deed{do: frogBites, other: x.snack})
			case frogMouthful + 1:
				t.plan(deed{do: frogCloses})
			}
		}
		if o == nil {
			return
		}
		t.lookAtEntity(o, 30)
		if x.tongue == 0 && between(o.Body.Pos, t.b.Pos) <= frogTongue*frogTongue && t.sees(o) {
			x.tongue = 1
			t.plan(deed{do: frogAims, other: o.ID})
		}
		t.chase(o, frogEager, 0)
	}, end: func(t *thought) {
		x := t.m.Nature.(*Frog)
		if x.tongue <= frogMouthful {
			t.plan(deed{do: frogCloses})
		}
		if t.m.mind.target != x.snack {
			t.halt()
		}
	}}
}

// frogSpies shows on whom a frog has its eye.
func frogSpies(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	s.mark(e, "Frog", "DATA_TONGUE_TARGET_ID", int32(d.other))
}

func frogAims(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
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
		x.missed, x.leaves = o.ID, frogForgives
	}
	if l := LivingOf(o); l != nil && l.Dead() && s.in(r, o) {
		s.exit(o, entity.Killed)
	}
}

// --- children -----------------------------------------------------------------------------------------------------------

// frogBegets lets one of two frogs carry spawn. There is no child yet.
func frogConceives(_ *Entities, mother *entity.Entity) {
	mother.Logic.(*Mob).Nature.(*Frog).Pregnant = true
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

// frogRoams picks what a frog does next: in the water it swims around, to a player or towards land, and on land it walks somewhere.
func frogRoams(t *thought) bool {
	if x := t.m.Nature.(*Frog); t.m.fluids.Water <= 0 {
		goes := x.walks
		x.walks = false
		return goes && t.shoreGoes(1, shoreSide, shoreUp)
	}
	switch t.m.mind.dice.below(6) {
	case 0, 1:
		if t.m.Nature.(*Frog).Pregnant {
			break
		}
		if at, ok := shoreFind(t, frogFinds, -frogFinds, frogFinds, shoreDry); ok && t.walk(middle(at), frogLeaves, 1) {
			return true
		}
	case 2:
		if t.shoreMeets(1) {
			return true
		}
	}
	return t.shoreGoes(frogDawdles, shoreSide, shoreUp)
}

func frogCroaks(rank int8) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.m.Nature.(*Frog)
		if x.croaks < 0 { // others see that one croak has ended before the next one begins
			x.croaks = 0
			return false
		}
		if t.m.fluids.Water > 0 || !t.b.OnGround || t.walking() || t.e.Body.Pose != t.w.s.known.standing { // a plugin may have laid it down
			return false
		}
		if x.walks = t.m.mind.dice.below(frogWalks) == 0; x.walks {
			return false
		}
		x.croaks = frogCroakLong
		t.plan(deed{do: frogSings})
		return true
	}, stay: func(t *thought) bool { return t.m.Nature.(*Frog).croaks > 0 }, run: func(t *thought) {
		t.m.Nature.(*Frog).croaks -= 2
	}, end: func(t *thought) {
		t.m.Nature.(*Frog).croaks = -1
		t.plan(deed{do: frogStands})
	}}
}

func frogSings(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	s.poses(e, e.Logic.(*Mob), s.Types.Pose("croaking"))
}
