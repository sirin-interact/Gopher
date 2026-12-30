package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Goat is what only goats have. Its horns are a part of the saved form.
type Goat struct {
	screams bool

	ready       bool  // the pauses have begun
	leaps, rams int32 // ticks until it may leap and ram again
	phase       goatPhase
	left        int32     // ticks of the phase
	to, way     geom.Vec3 // where it leaps or runs to, and the direction of a run
	victim      entity.ID
	sent        entity.ID // whom somebody wants it to ram next, whatever it thinks of that
}

type goatPhase uint8

const (
	goatIdle goatPhase = iota
	goatCrouches
	goatFlies
	goatLowers // its head
	goatRuns
)

const (
	goatScreams = "IsScreamingGoat"
	goatLeft    = "HasLeftHorn"
	goatRight   = "HasRightHorn"
	goatLeapt   = "minecraft:long_jump_cooling_down"
	goatRammed  = "minecraft:ram_cooldown_ticks"

	goatHornless = 0.1 // share of the grown ones that miss a horn

	goatPause = 600 // ticks between two leaps, and at most as many again
	goatHigh  = 10  // blocks that it leaps up
	goatDeep  = 5   // blocks that it leaps down
	goatWide  = 5
	goatTries = 20
)

// goatLouder are the shares of screaming children, by the number of parents that scream.
var goatLouder = [...]float64{screamers, 0.51, 1}

// Estimates.
const (
	goatSafe     = 10 // damage of a fall that it does not feel
	goatReady    = 40 // ticks before a leap
	goatLeast    = 2  // blocks that a leap goes
	goatOver     = 0.5
	goatLeap     = 0.42 // least speed upwards of a leap
	goatStrength = 2.0  // the most
	goatSteeper  = 0.2
	goatAirborne = 100 // most ticks in the air
)

func goatKind() *species {
	k := animal("goat", 2, 1.25, 1.25, "minecraft:goat_food")
	k.nature = func() nature { return &Goat{} }
	k.goals = append(k.goals, goatRams(4), goatLeaps(4))
	k.act, k.uses, k.sound = goatWaits, goatMilk, goatSound
	k.spawns, k.born, k.bears = onBlocks("minecraft:goats_spawnable_on"), goatBorn, goatBears
	k.wards = func(s *Entities, _ *entity.Entity, _ *Mob, h *Hit) bool { return s.farmFalls(h, goatSafe) }
	return k
}

func (x *Goat) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.leaps, x.rams = number(farmMemory(c, goatLeapt), "value", 0), number(farmMemory(c, goatRammed), "value", 0)
	x.ready = x.leaps > 0 || x.rams > 0
}

func (x *Goat) save(_ *Entities, c *nbt.Compound) {
	goatRemembers(c, goatLeapt, x.leaps)
	goatRemembers(c, goatRammed, x.rams)
}

func goatRemembers(c *nbt.Compound, name string, left int32) {
	if left > 0 {
		farmRemembers(c, name, nbt.NewCompound().Put("value", left))
	} else {
		farmRemembers(c, name, nil)
	}
}

func (x *Goat) show(_ *Entities, e *entity.Entity) { x.screams, _ = e.Extra.Bool(goatScreams) }

func goatBorn(s *Entities, e *entity.Entity, m *Mob, b *birth) {
	s.farmLitter(e, b)
	e.Extra.PutBool(goatLeft, true).PutBool(goatRight, true)
	if !m.Baby() && s.rand.Float64() < goatHornless {
		e.Extra.PutBool([...]string{goatLeft, goatRight}[s.rand.IntN(2)], false)
	}
}

func goatBears(s *Entities, child, a, b *entity.Entity) {
	n := 0
	for _, e := range [...]*entity.Entity{a, b} {
		if loud, _ := e.Extra.Bool(goatScreams); loud {
			n++
		}
	}
	child.Extra.PutBool(goatScreams, s.rand.Float64() < goatLouder[n]).PutBool(goatLeft, true).PutBool(goatRight, true)
}

func goatMilk(s *Entities, c *click) (done, swings bool) {
	made := s.one("minecraft:milk_bucket")
	if !s.isItem(c.st, "minecraft:bucket") || c.m.Baby() || made.Count <= 0 {
		return false, false
	}
	s.play(c.e, c.m.Nature.(*Goat).voice("milk"), 1, 1, true)
	return true, s.swap(c.p, c.slot, made)
}

func (x *Goat) voice(sound string) key.Key {
	if x.screams {
		return key.Key("minecraft:entity.goat.screaming." + sound)
	}
	return key.Key("minecraft:entity.goat." + sound)
}

func goatSound(m *Mob, sound string) (name key.Key, volume, pitch float32) {
	return m.Nature.(*Goat).voice(sound), 1, 1
}

// goatWaits counts the ticks until a goat leaps and rams again.
func goatWaits(t *thought) {
	x, d := t.m.Nature.(*Goat), &t.m.mind.dice
	if !x.ready {
		x.ready, x.leaps, x.rams = true, goatPause+d.below(goatPause), x.goatRest(d)
	}
	x.leaps, x.rams = max(x.leaps-1, 0), max(x.rams-1, 0)
}

// --- leaps --------------------------------------------------------------------------------------------------------------

// goatLeaps takes a goat onto ledges that no way leads to.
func goatLeaps(rank int8) goal {
	return goal{rank: rank, uses: walks | looks | jumps, each: true, begin: func(t *thought) bool {
		x := t.m.Nature.(*Goat)
		if x.leaps > 0 || !t.goatMay() || t.farmStandsOn() == honey {
			return false
		}
		x.leaps = goatPause
		to, ok := t.goatLedge()
		if !ok {
			return false
		}
		x.to, x.phase, x.left = to, goatCrouches, goatReady
		t.halt()
		return true
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Goat)
		return x.phase == goatCrouches || x.phase == goatFlies
	}, run: func(t *thought) {
		x := t.m.Nature.(*Goat)
		t.halt()
		t.lookAt(x.to, mostHeadTurn)
		x.left--
		switch {
		case x.phase == goatCrouches && x.left <= 0:
			x.phase, x.left = goatIdle, 0
			if v, ok := t.goatArc(x.to); ok && t.b.OnGround {
				x.phase, x.left = goatFlies, goatAirborne
				t.b.Rot.Yaw = yawTo(geom.Vec3{X: x.to.X - t.b.Pos.X, Z: x.to.Z - t.b.Pos.Z})
				t.plan(deed{do: goatTakesOff, at: v})
			}
		case x.phase == goatFlies && (x.left <= 0 || x.left < goatAirborne-2 && t.b.OnGround || t.m.fluids.Water > 0):
			// It stands up at once, before it slides into a wall that is close by.
			x.phase, t.b.Vel.X, t.b.Vel.Z = goatIdle, 0, 0
			t.plan(deed{do: goatLands})
		}
	}, end: func(t *thought) {
		x := t.m.Nature.(*Goat)
		x.phase, x.leaps = goatIdle, goatPause+t.m.mind.dice.below(goatPause)
		t.plan(deed{do: goatLands})
	}}
}

// goatLedge picks a place around that a leap reaches.
func (t *thought) goatLedge() (to geom.Vec3, ok bool) {
	d, f, here := &t.m.mind.dice, t.w.paths, blockAt(t.b.Pos)
	for range goatTries {
		dx, dz := d.spread(goatWide), d.spread(goatWide)
		if max(dx, -dx, dz, -dz) < goatLeast {
			continue
		}
		p := f.Ground(geom.BlockPos{X: here.X + dx, Y: here.Y + d.below(goatHigh+goatDeep+1) - goatDeep, Z: here.Z + dz}, goatHigh)
		if p.Y > here.Y+goatHigh || p.Y < here.Y-goatDeep || !f.Stands(p) || t.m.kind.costs[f.Kind(p)] != 0 {
			continue
		}
		to = middle(p)
		to.Y = f.Floor(p)
		if _, ok = t.goatArc(to); ok {
			return to, true
		}
	}
	return to, false
}

// goatArc returns the speed that takes a goat to a place through the air, and whether nothing is in its way.
func (t *thought) goatArc(to geom.Vec3) (v geom.Vec3, ok bool) {
	b, gravity := t.b, t.m.power(&t.w.s.known).gravity
	if gravity <= 0 || !t.w.space.Free(b.Size.At(to), entity.Stance{}) {
		return v, false
	}
	rise := to.Y - b.Pos.Y
	for up := goatLeap; up <= goatStrength; up += goatSteeper {
		if leapHeight(up, gravity) < max(rise, 0)+goatOver {
			continue
		}
		n, y, falls := 0, 0.0, up
		speed, sum := 1.0, 0.0 // sideways
		for ; n < goatAirborne && (falls > 0 || y > rise); n++ {
			y, sum = y+falls, sum+speed
			falls, speed = (falls-gravity)*airDrag, speed*float64(legDrag)
		}
		v = geom.Vec3{X: (to.X - b.Pos.X) / sum, Y: up, Z: (to.Z - b.Pos.Z) / sum}
		if n < goatAirborne && t.goatFlight(v, n, gravity) {
			return v, true
		}
	}
	return v, false
}

// goatFlight reports whether a goat may fly for so many ticks without touching anything.
func (t *thought) goatFlight(v geom.Vec3, ticks int, gravity float64) bool {
	at, size := t.b.Pos, t.b.Size
	for ; ticks > 1; ticks-- {
		next := plus(at, v)
		if !t.w.space.Free(goatSweep(size, at, next), entity.Stance{}) {
			return false
		}
		at, v = next, overlay(geom.Vec3{X: v.X, Y: v.Y - gravity, Z: v.Z}, float64(legDrag), airDrag, float64(legDrag))
	}
	return true
}

// goatSweep returns the space that a body takes up on a straight way.
func goatSweep(size entity.Size, from, to geom.Vec3) geom.AABB {
	a, b := size.At(from), size.At(to)
	return geom.AABB{
		Min: geom.Vec3{X: min(a.Min.X, b.Min.X), Y: min(a.Min.Y, b.Min.Y), Z: min(a.Min.Z, b.Min.Z)},
		Max: geom.Vec3{X: max(a.Max.X, b.Max.X), Y: max(a.Max.Y, b.Max.Y), Z: max(a.Max.Z, b.Max.Z)},
	}
}

func goatTakesOff(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	s.play(e, m.Nature.(*Goat).voice("long_jump"), 1, 1, true)
	s.poses(e, m, s.Types.Pose("long_jumping"))
	edit(e, func(b *entity.Body) { b.OnGround = false })
	s.SetVelocity(e, d.at)
}

func goatLands(s *Entities, e *entity.Entity, m *Mob, _ *deed) { s.poses(e, m, s.known.standing) }
