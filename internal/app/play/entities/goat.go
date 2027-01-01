package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Goat is what only goats have. Its horns are a part of the saved form.
type Goat struct {
	screams bool

	leaps, rams int32 // ticks until it may leap and ram again
	phase       goatPhase
	left        int32         // ticks of the phase
	to, way     geom.Vec3     // where it leaps or runs to, and its speed in a leap or the direction of a run
	from        geom.BlockPos // where it lowers its head
	began       geom.Vec3     // where it began to run, and then where it was when it hit somebody
	looked      bool          // it has looked for somebody to ram
	victim      entity.ID
	ran         bool      // since it lowered its head
	sent        entity.ID // whom somebody wants it to ram next, whatever it thinks of that
}

type goatPhase uint8

const (
	goatIdle goatPhase = iota
	goatCrouches
	goatFlies
	goatNears  // the place where it lowers its head
	goatLowers // its head
	goatRuns
)

const (
	goatScreams = "IsScreamingGoat"
	goatLeft    = "HasLeftHorn"
	goatRight   = "HasRightHorn"
	goatLeapt   = "minecraft:long_jump_cooling_down"
	goatRammed  = "minecraft:ram_cooldown_ticks"

	goatHorned   = 775 // protocol from which on kids have horns
	goatHornless = 0.1 // share of the grown ones that miss a horn

	goatWalks = 0.57 // share of its pauses that end with a walk

	goatLasts    = 2   // ticks that each pause takes longer than its number says
	goatPause    = 600 // ticks between two leaps, and at most as many again
	goatRethinks = 300 // the same when it has found no place to leap to
	goatWide     = 5   // blocks to each side, up and down that it leaps
	goatReady    = 40  // ticks before a leap
	goatShort    = 0.5 // blocks from the middle of a place to which its leap is reckoned, and above it
	goatEases    = 0.95
	goatLands    = 0.1 // share of its speed that is left on the ground
	goatLoud     = 2   // volume of its landing
)

var goatSteep = [...]float64{65 * math.Pi / 180, 70 * math.Pi / 180, 75 * math.Pi / 180, 80 * math.Pi / 180}

// goatLouder are the shares of screaming children, by the number of parents that scream.
var goatLouder = [...]float64{screamers, 0.51, 1}

// Estimates.
const (
	goatSafe     = 10  // damage of a fall that it does not feel
	goatFastest  = 1.5 // blocks per tick of a leap
	goatAirborne = 100 // most ticks in the air
	goatTries    = 20  // places that it thinks about before a leap
)

func goatKind() *species {
	k := animal("goat", 2, 1.25, 1.25, "minecraft:goat_food")
	k.nature = func() nature { return &Goat{} }
	k.brained(goatWalks, false, temptedNear, 2)
	k.goals = append(k.goals, goatRams(4), goatLeaps(4), gazes(7, gaze{player: 1}))
	k.act, k.moves, k.uses, k.sound, k.smacks = goatWaits, goatMoves, goatMilk, goatSound, true
	k.spawns, k.born, k.bears = onBlocks("minecraft:goats_spawnable_on"), goatBorn, goatBears
	k.soft, k.grows = goatSafe, goatGrows
	k.costs[path.OnSnow] = -1
	return k
}

func (x *Goat) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.leaps, x.rams = goatRecalls(c, goatLeapt), goatRecalls(c, goatRammed)
}

func (x *Goat) save(_ *Entities, c *nbt.Compound) {
	goatRemembers(c, goatLeapt, x.leaps)
	goatRemembers(c, goatRammed, x.rams)
}

func (x *Goat) rereads(_ *Entities, fresh nature) {
	f := fresh.(*Goat)
	x.leaps, x.rams = f.leaps, f.rams
}

func goatRemembers(c *nbt.Compound, name string, left int32) {
	if left > 0 {
		farmRemembers(c, name, nbt.NewCompound().Put("value", left-1))
	} else {
		farmRemembers(c, name, nil)
	}
}

// goatRecalls returns the ticks of a saved pause, which is still there for a tick when it is at 0.
func goatRecalls(c *nbt.Compound, name string) int32 {
	left := number(farmMemory(c, name), "value", -1)
	return max(left+1, 0)
}

func (x *Goat) show(_ *Entities, e *entity.Entity) { x.screams, _ = e.Extra.Bool(goatScreams) }

// rests draws the pauses with which the life of a goat begins.
func (x *Goat) rests(d dice) { x.leaps, x.rams = goatPause+d.below(goatPause), x.goatRest(&d) }

func goatBorn(s *Entities, e *entity.Entity, m *Mob, b *birth) {
	s.farmGroup(e, b, 1, farmBabies)
	m.Nature.(*Goat).rests(dice(s.rand.Uint64()))
	horns := !m.Baby() || s.goatKidsHorned()
	e.Extra.PutBool(goatLeft, horns).PutBool(goatRight, horns)
	if !m.Baby() && s.rand.Float64() < goatHornless {
		e.Extra.PutBool([...]string{goatLeft, goatRight}[s.rand.IntN(2)], false)
	}
}

func goatBears(s *Entities, child, a, b *entity.Entity) {
	child.Logic.(*Mob).Nature.(*Goat).rests(dice(s.rand.Uint64()))
	n := 0
	for _, e := range [...]*entity.Entity{a, b} {
		if loud, _ := e.Extra.Bool(goatScreams); loud {
			n++
		}
	}
	horns := s.goatKidsHorned()
	child.Extra.PutBool(goatScreams, s.rand.Float64() < goatLouder[n]).PutBool(goatLeft, horns).PutBool(goatRight, horns)
}

// goatKidsHorned reports whether kids have horns from their birth on. In older versions they grow when a kid does.
func (s *Entities) goatKidsHorned() bool { return s.data.Version.Protocol >= goatHorned }

func goatGrows(s *Entities, e *entity.Entity, _ *Mob) {
	if !s.goatKidsHorned() {
		e.Extra.PutBool(goatLeft, true).PutBool(goatRight, true)
		s.mark(e, "Goat", "DATA_HAS_LEFT_HORN", true)
		s.mark(e, "Goat", "DATA_HAS_RIGHT_HORN", true)
	}
}

func goatMilk(s *Entities, c *click) (done, swings bool) {
	if !s.isItem(c.st, "minecraft:bucket") || c.m.Baby() {
		return false, false
	}
	made, ok := s.milks(c.p, c.e, c.slot, c.Off, c.st)
	if !ok {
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
	x := t.m.Nature.(*Goat)
	x.leaps, x.rams = max(x.leaps-1, 0), max(x.rams-1, 0)
}

// --- leaps --------------------------------------------------------------------------------------------------------------

// goatLeaps takes a goat across gaps and onto ledges.
func goatLeaps(rank int8) goal {
	return goal{rank: rank, uses: walks | looks | jumps, each: true, begin: func(t *thought) bool {
		x := t.m.Nature.(*Goat)
		if x.leaps > 0 || t.walking() || !t.goatMay() {
			return false
		}
		if t.farmStandsOn() == honey || !t.goatLedge(x) {
			x.leaps = goatLasts + goatRethinks + t.m.mind.dice.below(goatRethinks)
			return false
		}
		x.phase, x.left = goatCrouches, goatReady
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
			if x.phase = goatIdle; t.b.OnGround {
				x.phase, x.left = goatFlies, goatAirborne
				t.b.Vel, t.b.Rot.Yaw, t.b.OnGround = x.way, turned(geom.Rot{Yaw: yawTo(x.way)}).Yaw, false
				t.plan(deed{do: goatTakesOff})
			}
		case x.phase == goatFlies && (x.left <= 0 || x.left < goatAirborne-1 && t.b.OnGround || t.m.fluids.Water > 0):
			x.phase, t.b.Vel.X, t.b.Vel.Z = goatIdle, t.b.Vel.X*goatLands, t.b.Vel.Z*goatLands
			t.plan(deed{do: goatTouchesDown})
		}
	}, end: func(t *thought) {
		x := t.m.Nature.(*Goat)
		if x.phase == goatFlies {
			t.plan(deed{do: goatTouchesDown})
		}
		x.phase, x.leaps = goatIdle, goatLasts+goatPause+t.m.mind.dice.below(goatPause)
	}}
}

// goatMoves lets a goat fly without losing speed to the air.
func goatMoves(t *thought, g gait) bool {
	if t.m.Nature.(*Goat).phase != goatFlies || t.b.OnGround || t.m.fluids.Water > 0 || t.e.Friction == entity.Always {
		return t.stride(g, &t.drift)
	}
	able := t.m.power(&t.w.s.known)
	traits := entity.Traits{Stance: t.w.s.feet(t.e, &t.m.Living), Gravity: able.gravity, Drag: float32(airDrag), Step: float32(able.step), Living: true}
	if !t.step(&t.drift, &traits, false) {
		return false
	}
	t.b.Vel.Y -= able.gravity
	return true
}

// goatLedge picks a place around that a leap reaches and that a goat cannot simply walk to, more often one that is far away.
func (t *thought) goatLedge(x *Goat) bool {
	d, f, here := &t.m.mind.dice, t.w.paths, blockAt(t.b.Pos)
	for range goatTries {
		p := geom.BlockPos{X: here.X + d.spread(goatWide), Y: here.Y + goatWide, Z: here.Z + d.spread(goatWide)}
		if d.below(2*goatWide*goatWide) >= flatly(here, p) {
			continue
		}
		for ; p.Y >= here.Y-goatWide; p.Y-- {
			if on := f.Kind(p); !f.Stands(p) || on != path.Rail && t.m.kind.costs[on] != 0 || t.frogWalks(here, p) {
				continue
			}
			if v, ok := t.goatArc(p); ok {
				x.to, x.way = middle(p), v
				return true
			}
		}
	}
	return false
}

// goatArc returns the speed that takes a goat to a place at one of the angles of goats, if nothing is in its way.
func (t *thought) goatArc(p geom.BlockPos) (v geom.Vec3, ok bool) {
	to, gravity := middle(p), t.m.power(&t.w.s.known).gravity
	to.Y = t.w.paths.Floor(p)
	if gravity <= 0 || !t.w.space.Free(t.b.Size.At(to), entity.Stance{}) {
		return v, false
	}
	d := geom.Vec3{X: to.X - t.b.Pos.X, Y: to.Y - t.b.Pos.Y, Z: to.Z - t.b.Pos.Z}
	far, first := math.Hypot(d.X, d.Z), t.m.mind.dice.below(int32(len(goatSteep)))
	way, rise := far-goatShort, d.Y+goatShort
	for i := range goatSteep {
		sin, cos := math.Sincos(goatSteep[(int(first)+i)%len(goatSteep)])
		over := way*sin/cos - rise
		if way <= 0 || over <= 0 {
			continue
		}
		speed := goatEases * math.Sqrt(gravity*way*way/(2*cos*cos*over))
		v = geom.Vec3{X: d.X / far * speed * cos, Y: speed * sin, Z: d.Z / far * speed * cos}
		if speed <= goatFastest && t.goatFlight(v, to.Y, gravity) {
			return v, true
		}
	}
	return v, false
}

// goatFlight reports whether a goat may fly up to where it comes down without touching anything.
func (t *thought) goatFlight(v geom.Vec3, floor, gravity float64) bool {
	at := t.b.Pos
	for range goatAirborne {
		next := plus(at, v)
		if v.Y < 0 && next.Y <= floor {
			return true
		}
		if !t.w.space.Free(goatSweep(t.b.Size, at, next), entity.Stance{}) {
			return false
		}
		at, v.Y = next, v.Y-gravity
	}
	return false
}

// goatSweep returns the space that a body takes up on a straight way.
func goatSweep(size entity.Size, from, to geom.Vec3) geom.AABB {
	a, b := size.At(from), size.At(to)
	return geom.AABB{
		Min: geom.Vec3{X: min(a.Min.X, b.Min.X), Y: min(a.Min.Y, b.Min.Y), Z: min(a.Min.Z, b.Min.Z)},
		Max: geom.Vec3{X: max(a.Max.X, b.Max.X), Y: max(a.Max.Y, b.Max.Y), Z: max(a.Max.Z, b.Max.Z)},
	}
}

func goatTakesOff(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	s.farmTells(e, m.Nature.(*Goat).voice("long_jump"), 1, 1)
	s.poses(e, m, s.Types.Pose("long_jumping"))
}

func goatTouchesDown(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	s.farmTells(e, "minecraft:entity.goat.step", goatLoud, 1)
	s.poses(e, m, s.known.standing)
}
