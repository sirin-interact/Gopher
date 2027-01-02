package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// --- cats on blocks -----------------------------------------------------------------------------------------------------

const (
	catSeek     = 7 // blocks to each side
	catSeekPace = stalkUsual
	catArrives  = 1.0  // blocks to the middle of the block above its seat
	catAnew     = 40   // ticks between two looks for the way there
	catTires    = 1200 // ticks that it tries to get there
	catRests    = 1200 // ticks that it sits, at least
	catWaits    = 100  // half ticks between two looks for a seat, at least
)

// perching is what a cat remembers from tick to tick about the blocks that it sits on.
type perching struct {
	spot  geom.BlockPos // the block it wants to sit on
	pause int32         // half ticks until it looks for another one
	away  int32         // ticks that it was not there, less those that it was
	rests int32         // how far below zero that gets before it gets up
	on    bool
}

// begins reports whether a cat wants a seat now.
func (x *perching) begins(t *thought) bool {
	if x.pause--; x.pause > 0 || !t.mayLook() {
		return false
	}
	d := &t.m.mind.dice
	at, ok := catFinds(t)
	if *x = (perching{spot: at, pause: catWaits + d.below(catWaits), rests: catRests + d.below(catRests+d.below(catRests))}); !ok {
		return false
	}
	x.climbs(t)
	return true
}

func (x *perching) climbs(t *thought) {
	if c := t.m.Nature.(*Cat); c.beds {
		c.comes = 0 // the way to its owner goes on at once
		return
	}
	t.walk(middle(beside(x.spot, geom.Up)), catSeekPace, 0)
}

// goesOn reports whether a cat that wanted a seat still does.
func (x *perching) goesOn(t *thought) bool {
	return x.away >= -x.rests && x.away <= catTires && catSeat(t, x.spot)
}

// sits takes a cat to its seat, and reports whether it sits there now.
func (x *perching) sits(t *thought) bool {
	over := middle(x.spot)
	over.Y += 1.5
	if x.on = between(t.b.Pos, over) < catArrives*catArrives; x.on {
		x.away--
		t.halt()
	} else if x.away++; x.away%catAnew == 0 && t.mayLook() {
		x.climbs(t)
	}
	return x.on
}

// catFinds returns where a cat likes to sit best: on the smallest square around it, and there close to its own column and row.
func catFinds(t *thought) (seat geom.BlockPos, found bool) {
	here, least := blockAt(t.b.Pos), int32(0)
	t.around(here, catSeek, 0, math.MaxInt32, t.m.Nature.(*Cat).finds.perches, func(p geom.BlockPos, _ int32) int32 {
		dx, dz := outwards(p.X-here.X), outwards(p.Z-here.Z)
		if far := (max(dx, dz)+1)/2<<16 | dx<<8 | dz; (!found || far < least) && catSeat(t, p) {
			seat, least, found = p, far, true
		}
		return math.MaxInt32
	})
	return seat, found
}

// outwards numbers the steps to both sides of a place: 0, 1, -1, 2, -2 and so on.
func outwards(d int32) int32 {
	if d > 0 {
		return 2*d - 1
	}
	return -2 * d
}

// --- foxes by day -------------------------------------------------------------------------------------------------------

const (
	foxNods      = 70  // half ticks that it stands before it sleeps, at most
	foxBasks     = 100 // half ticks between two runs out of the sun
	foxShadeSide = 10  // blocks
	foxShadeUp   = 3
	foxShadePace = 1.25
)

// foxDay is what a fox remembers from tick to tick about the sun and its sleep.
type foxDay struct {
	tired bool  // whether dozes is set, which happens anew after each sleep
	dozes int32 // half ticks until it can sleep
	basks int32 // half ticks since its last run, less half of the pause
}

func foxDrowsy(t *thought) bool { return t.w.room.sunny && foxIdles(t) }

// foxSafe reports whether a fox can sleep where it is: by day, where it does not see the sky.
func foxSafe(t *thought) bool { return foxDrowsy(t) && !t.w.room.Open(blockAt(t.b.Pos)) }

// seeksShade returns where a fox runs to that wants to be out of the sun now. Whether the sun shines there, too, it does not look at.
func (x *foxDay) seeksShade(t *thought) (to geom.Vec3, pace float64, ok bool) {
	if x.basks++; x.basks <= foxBasks/2 || !t.mayLook() {
		return to, 0, false
	}
	x.basks = -foxBasks / 2
	here, d := blockAt(t.b.Pos), &t.m.mind.dice
	if !foxDrowsy(t) || !t.w.room.Open(here) {
		return to, 0, false
	}
	for range placeTries {
		p := t.w.paths.Ground(geom.BlockPos{X: here.X + d.spread(foxShadeSide), Y: here.Y + d.spread(foxShadeUp), Z: here.Z + d.spread(foxShadeSide)}, 2*foxShadeUp)
		if t.w.paths.Stands(p) {
			return middle(p), foxShadePace, true
		}
	}
	return to, 0, false
}

// fallsAsleep reports whether a fox sleeps from now on.
func (x *foxDay) fallsAsleep(t *thought) bool {
	if !x.tired {
		x.tired, x.dozes = true, t.m.mind.dice.below(foxNods)
	}
	x.dozes--
	return foxSafe(t) && (foxOf(t.m).bits&foxSleeps != 0 || x.dozes < 0 && !t.walking() && !foxMinds(t))
}

// sleepsOn reports whether a fox that sleeps still does.
func (x *foxDay) sleepsOn(t *thought) bool { return foxSafe(t) && !foxMinds(t) }

// --- foxes and their prey -----------------------------------------------------------------------------------------------

const (
	foxCreeps = 6    // blocks from which on it crouches
	foxNears  = 1.5  // its pace until then
	foxAims   = 26   // ticks that it crouches before it jumps
	foxHasty  = 4671 // last version of the data in which it does so for less long
	foxLeap   = 0.9  // blocks per tick that a jump adds upwards
	foxGlide  = 0.8  // and ahead
	foxRoom   = 3    // blocks above its feet that a jump needs
	foxBites  = 2.0  // blocks to its prey in a jump
	foxSteep  = 0.15 // blocks per tick up or down in which its nose follows its way
	foxEvens  = 0.8  // share of the angle of its nose that is left otherwise
	foxTurns  = 30   // degrees per tick by which that turns to its prey
	foxLevel  = 15   // degrees of its nose at which a jump is over
)

// ambush is what a fox remembers from tick to tick about whom it jumps at.
type ambush struct {
	since int32   // its age when it crouched
	flies bool    // until its nose is level again
	bites bool    // in this jump
	nose  float32 // the angle of its nose, while it flies
}

// foxCreepsTo returns whom a fox wants to creep up to, or nil.
func foxCreepsTo(t *thought) *entity.Entity {
	x, o := foxOf(t.m), t.prey()
	if o == nil || x.defends || x.bits&foxSneaks != 0 || o.Type == x.finds.turtle || !contains(x.finds.foxPrey, o.Type) {
		return nil
	}
	return o
}

// foxFights reports whether a fox runs at its target and bites it, as others do.
func foxFights(t *thought) bool { return t.prey() != nil && foxOf(t.m).bits&foxSneaks == 0 }

// foxStalks brings a fox to a prey that it wants to jump at, until it is close enough to crouch.
func foxStalks(rank int8) goal {
	far := func(t *thought) bool {
		o := foxCreepsTo(t)
		return o != nil && !petNear(o.Body.Pos, t.b.Pos, foxCreeps)
	}
	return goal{name: "fox_stalk_prey", rank: rank, uses: walks | looks, begin: far, stay: far, run: func(t *thought) {
		if o := t.prey(); o != nil {
			t.lookAtEntity(o, foxTurns)
			t.chase(o, foxNears, 0)
		}
	}, end: func(t *thought) {
		x := foxOf(t.m)
		if o := foxCreepsTo(t); o != nil && foxMayJump(t, o) {
			t.lookAtEntity(o, foxTurns)
			x.poses(foxSneaks | foxTilts)
			x.ambush.since = t.e.Age
		}
		t.halt()
	}}
}

// foxMayJump reports whether nothing is in the way between a fox and its prey, which is not below it.
func foxMayJump(t *thought, o *entity.Entity) bool {
	from, to := blockAt(t.b.Pos), blockAt(o.Body.Pos)
	for step := range foxCreeps {
		share := float64(step) / foxCreeps
		p := blockAt(geom.Vec3{X: t.b.Pos.X + share*(o.Body.Pos.X-t.b.Pos.X), Y: t.b.Pos.Y, Z: t.b.Pos.Z + share*(o.Body.Pos.Z-t.b.Pos.Z)})
		for range foxRoom {
			p.Y++
			if state, _ := t.w.room.Blocks.Get(p); t.w.s.data.States[state].Flags&(registry.Air|registry.Replaceable) == 0 {
				return false
			}
		}
	}
	return to.Y >= from.Y
}

// foxPounces makes a fox that has crouched jump at its prey, and hold it afterwards until something else draws its look away.
func foxPounces(rank int8) goal {
	return goal{name: "fox_pounce", rank: rank, uses: walks | jumps, begin: func(t *thought) bool {
		x, o := foxOf(t.m), t.prey()
		if x.bits&foxSneaks == 0 {
			return false
		}
		aims := int32(foxAims)
		if t.w.s.data.Version.Data <= foxHasty {
			aims = 16
		}
		if o != nil && t.e.Age-x.ambush.since < aims {
			return false
		}
		if o == nil || !t.b.OnGround || !foxMayJump(t, o) {
			x.poses(0)
			return false
		}
		way := geom.Vec3{X: o.Body.Pos.X - t.b.Pos.X, Z: o.Body.Pos.Z - t.b.Pos.Z}
		ahead := foxGlide / max(math.Hypot(way.X, way.Z), foxGlide/10)
		t.b.Vel = plus(t.b.Vel, geom.Vec3{X: way.X * ahead, Y: foxLeap, Z: way.Z * ahead})
		x.ambush = ambush{flies: true, nose: t.b.Rot.Pitch}
		return true
	}, stay: func(t *thought) bool {
		x := &foxOf(t.m).ambush
		return t.m.fluids.Water <= 0 && t.e.Vehicle == 0 && !(t.b.OnGround && math.Abs(float64(x.nose)) < foxLevel)
	}, run: func(t *thought) {
		x, o := foxOf(t.m), t.prey()
		x.poses(foxSneaks | foxFlies)
		if o == nil {
			return
		}
		if t.lookAtEntity(o, foxTurns); between(o.Body.Pos, t.b.Pos) < foxBites*foxBites {
			x.ambush.bites = true
			t.plan(deed{do: hits, other: o.ID})
		}
	}, end: func(t *thought) {
		x := foxOf(t.m)
		x.poses(0)
		here, _ := t.w.room.Blocks.Get(blockAt(t.b.Pos))
		if x.ambush.flies = false; !x.ambush.bites && t.b.OnGround && t.w.s.data.BlockOf(here).Class == "SnowLayerBlock" {
			x.stuck = foxStuck
		}
	}}
}

// tips turns the nose of a fox that jumps: after its way, and then to whomever it looks at. Nobody else turns it meanwhile.
func (x *ambush) tips(t *thought) {
	m := &t.m.mind
	if !t.odd() {
		if x.nose *= foxEvens; math.Abs(t.b.Vel.Y) > foxSteep {
			x.nose = pitchTo(t.b.Vel)
		}
	}
	to, most := float32(0), float32(headLift)
	d := geom.Vec3{X: m.look.X - t.b.Pos.X, Y: m.look.Y - t.b.Pos.Y - float64(t.m.eyes), Z: m.look.Z - t.b.Pos.Z}
	if m.looking > 0 {
		if to = pitchTo(d); m.turn == foxTurns {
			most = foxTurns
		}
	}
	x.nose = towards(x.nose, to, most)
}

// --- everybody ----------------------------------------------------------------------------------------------------------

// posture is what a being remembers from tick to tick about how it stands. It is empty again when somebody else puts it somewhere or turns it.
type posture struct {
	stands     bool
	yaw        float32 // when it last went or turned
	body, head float32 // yaw of the body, which nobody is told, and of the head when it last turned
	still      int32   // ticks since then
}

const (
	bodyMinds = 15 // degrees that the head may turn and still counts as still
	bodyWaits = 10 // ticks for which the head has to be still until the body turns after it
	bodyTurns = 10 // ticks that it takes then, at most
)

// ahead returns the yaw to which the head of a being turns when there is nothing to look at. went is how many blocks the being has got on over the
// ground since it was asked last. The body of somebody who stands follows the head and stays there, of firm ones only when the head goes
// farther than that.
func (x *posture) ahead(b *entity.Body, went float64, firm float32) float32 {
	if !x.stands || went > 0 || b.Rot.Yaw != x.yaw {
		*x = posture{stands: true, yaw: b.Rot.Yaw, body: b.Rot.Yaw, head: b.HeadYaw}
		return x.body
	}
	if x.still++; math.Abs(float64(between180(b.HeadYaw-x.head))) > bodyMinds {
		x.head, x.still = b.HeadYaw, 0
	}
	most := float32(mostHeadTurn * min(max(bodyWaits+bodyTurns-x.still, 0), bodyTurns) / bodyTurns)
	if firm > 0 {
		most = firm
	}
	x.body = b.HeadYaw - min(max(between180(b.HeadYaw-x.body), -most), most)
	return x.body
}

// BodyYaw returns how the body of somebody stands. That of a mob follows its head, of which clients know without being told.
func BodyYaw(e *entity.Entity) float32 {
	if m, ok := e.Logic.(*Mob); ok && m.mind.posture.stands && m.mind.posture.yaw == e.Body.Rot.Yaw {
		return m.mind.posture.body
	}
	return e.Body.Rot.Yaw
}

const fallKeeps = 0.33 // of its full health, which a being that hunts does not risk when it jumps down

// fallSpares are the points of health that it does not risk either, by difficulty.
var fallSpares = [...]float32{peaceful: 12, easy: 8, normal: 4, hard: 0}

// mostFall returns how many blocks a being jumps down on its way, at most. One that hunts puts up with some harm.
func (t *thought) mostFall() int32 {
	m := t.m
	if m.mind.target == 0 {
		return mostDrop
	}
	if _, creeper := m.Nature.(*Creeper); creeper {
		return mostDrop + max(int32(m.Health-1), 0)
	}
	keeps := float32(float32(m.Value(t.w.s.known.maxHealth)) * fallKeeps) // rounded by itself, or 50 of 100 lose a block on some processors
	return mostDrop + max(int32(m.Health-keeps-fallSpares[min(t.w.room.difficulty, hard)]), 0)
}
