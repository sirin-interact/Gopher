package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// --- cats on blocks -----------------------------------------------------------------------------------------------------

const (
	catSeek      = 4 // blocks to what it sits on
	catSeekPause = 40
	catSeekPace  = 1
	catArrives   = 0.6 // blocks to the middle of its seat
	catTires     = 200 // ticks to get there
	catSitsLeast = 600 // ticks
	catSitsMore  = 1200
)

// perching is what a cat remembers from tick to tick about the blocks that it sits on.
type perching struct {
	spot geom.BlockPos // the block it wants to sit on
	left int32         // half ticks until it gives up, or gets up
	on   bool
}

// begins reports whether a cat wants a seat now.
func (x *perching) begins(t *thought) bool {
	if (t.e.Age+int32(t.e.ID))%catSeekPause != 0 {
		return false
	}
	at, ok := t.seek(catSeek, 0, t.m.Nature.(*Cat).finds.perches)
	if !ok || !catSeat(t, at) || !t.mayLook() {
		return false
	}
	*x = perching{spot: at, left: catTires / 2}
	return x.climbs(t)
}

func (x *perching) climbs(t *thought) bool {
	t.walk(middle(geom.BlockPos{X: x.spot.X, Y: x.spot.Y + 1, Z: x.spot.Z}), catSeekPace, 0)
	return t.looked && t.walking()
}

// goesOn reports whether a cat that wanted a seat still does.
func (x *perching) goesOn(t *thought) bool { return x.left > 0 && catSeat(t, x.spot) }

// sits takes a cat to its seat, and reports whether it sits there now.
func (x *perching) sits(t *thought) bool {
	if t.odd() {
		return x.on
	}
	x.left--
	if p := middle(x.spot); !t.b.OnGround || t.b.Pos.Y <= p.Y || !petNear(geom.Vec3{X: t.b.Pos.X, Y: p.Y, Z: t.b.Pos.Z}, p, catArrives) {
		if x.on = false; !t.walking() && t.mayLook() {
			x.climbs(t)
		}
		return false
	}
	if t.halt(); !x.on {
		x.on, x.left = true, (catSitsLeast+t.m.mind.dice.below(catSitsMore))/2
	}
	return true
}

// --- foxes by day -------------------------------------------------------------------------------------------------------

const (
	foxNods      = 40 // ticks between two tries to fall asleep
	foxListens   = 20 // ticks between two looks around while it sleeps
	foxShadeWait = 100
	foxShadeSide = 10 // blocks
	foxShadeUp   = 3
	foxShadePace = 0.8
)

// foxDay is what a fox remembers from tick to tick about the sun and its sleep.
type foxDay struct{}

func foxDrowsy(t *thought) bool { return t.w.room.sunny && foxIdles(t) }

// foxSafe reports whether a fox can sleep where it is: by day, where it does not see the sky.
func foxSafe(t *thought) bool { return foxDrowsy(t) && !t.w.room.Open(blockAt(t.b.Pos)) }

// seeksShade returns where a fox runs to that wants to be out of the sun now.
func (x *foxDay) seeksShade(t *thought) (to geom.Vec3, pace float64, ok bool) {
	here := blockAt(t.b.Pos)
	if (t.e.Age+int32(t.e.ID))%foxShadeWait != 0 || !foxDrowsy(t) || !t.w.room.Open(here) || !t.mayLook() {
		return to, 0, false
	}
	d := &t.m.mind.dice
	for range placeTries {
		p := t.w.paths.Ground(geom.BlockPos{X: here.X + d.spread(foxShadeSide), Y: here.Y + d.spread(foxShadeUp), Z: here.Z + d.spread(foxShadeSide)}, 2*foxShadeUp)
		if t.w.paths.Stands(p) && !t.w.room.Open(p) {
			return middle(p), foxShadePace, true
		}
	}
	return to, 0, false
}

// fallsAsleep reports whether a fox sleeps from now on.
func (x *foxDay) fallsAsleep(t *thought) bool {
	return foxSafe(t) && (foxOf(t.m).bits&foxSleeps != 0 || (t.e.Age+int32(t.e.ID))%foxNods == 0 && !foxMinds(t))
}

// sleepsOn reports whether a fox that sleeps still does.
func (x *foxDay) sleepsOn(t *thought) bool {
	return foxSafe(t) && ((t.e.Age+int32(t.e.ID))%foxListens != 0 || !foxMinds(t))
}

// --- foxes and their prey -----------------------------------------------------------------------------------------------

const (
	foxCreeps  = 6    // blocks from which on it crouches
	foxAims    = 10   // half ticks that it crouches before it jumps
	foxLeap    = 0.9  // blocks per tick
	foxGlide   = 9.85 // blocks that it gets in a jump for each block per tick
	foxRoom    = 3.5  // blocks above it that a jump needs
	foxEagerly = 40
)

// ambush is what a fox remembers from tick to tick about whom it jumps at.
type ambush struct {
	struck bool  // in this jump
	aims   int32 // half ticks that it has crouched
	eager  int32 // age until which it runs after its prey
}

// foxFights reports whether a fox runs at its target and bites it, as others do.
func foxFights(t *thought) bool {
	x, o := foxOf(t.m), t.prey()
	return o != nil && (x.defends || x.ambush.eager > t.e.Age || !contains(x.finds.foxPrey, o.Type))
}

// foxStalks brings a fox to a prey that it wants to jump at.
func foxStalks(rank int8) goal {
	stalks := func(t *thought) bool { return t.prey() != nil && !foxFights(t) }
	return goal{name: "fox_stalk_prey", rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		foxOf(t.m).ambush.aims = 0
		return stalks(t)
	}, stay: stalks, run: func(t *thought) {
		x, o := foxOf(t.m), t.prey()
		if o == nil {
			return
		}
		t.lookAtEntity(o, 30)
		if !petNear(o.Body.Pos, t.b.Pos, foxCreeps) {
			x.ambush.aims = 0
			x.poses(0)
			t.chase(o, foxRun, 0)
			return
		}
		t.halt()
		x.poses(foxSneaks | foxTilts)
		x.ambush.aims++
	}, end: func(t *thought) {
		foxOf(t.m).poses(0)
		t.halt()
	}}
}

// foxPounces makes a fox jump at its prey.
func foxPounces(rank int8) goal {
	return goal{name: "fox_pounce", rank: rank, uses: walks | looks | jumps, each: true, begin: func(t *thought) bool {
		x, o := &foxOf(t.m).ambush, t.prey()
		if o == nil || x.aims < foxAims || !t.b.OnGround || foxFights(t) {
			return false
		}
		if x.aims = 0; !t.sees(o) || !t.w.space.Free(t.b.Size.At(plus(t.b.Pos, geom.Vec3{Y: foxRoom})), entity.Stance{}) {
			x.eager = t.e.Age + foxEagerly // it cannot jump from here
			return false
		}
		way := geom.Vec3{X: o.Body.Pos.X - t.b.Pos.X, Y: foxLeap, Z: o.Body.Pos.Z - t.b.Pos.Z}
		t.b.Vel = geom.Vec3{X: way.X / foxGlide, Y: way.Y, Z: way.Z / foxGlide}
		x.struck = false
		return true
	}, stay: func(t *thought) bool { return !t.b.OnGround && t.m.fluids.Water <= 0 && t.e.Vehicle == 0 }, run: func(t *thought) {
		x := foxOf(t.m)
		x.poses(foxFlies)
		if o := t.prey(); o != nil && !x.ambush.struck && t.reaches(o) {
			x.ambush.struck = true
			t.plan(deed{do: foxSnaps, other: o.ID})
		}
	}, end: func(t *thought) {
		x := foxOf(t.m)
		x.poses(0)
		here, _ := t.w.room.Blocks.Get(blockAt(t.b.Pos))
		if !x.ambush.struck && t.b.OnGround && t.w.s.data.BlockOf(here).Class == "SnowLayerBlock" {
			x.stuck = foxStuck
			return
		}
		x.ambush.eager = t.e.Age + foxEagerly
	}}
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
// ground since it was asked last. The body of somebody who stands follows the head and stays there.
func (x *posture) ahead(b *entity.Body, went float64) float32 {
	if !x.stands || went > 0 || b.Rot.Yaw != x.yaw {
		*x = posture{stands: true, yaw: b.Rot.Yaw, body: b.Rot.Yaw, head: b.HeadYaw}
		return x.body
	}
	if x.still++; math.Abs(float64(between180(b.HeadYaw-x.head))) > bodyMinds {
		x.head, x.still = b.HeadYaw, 0
	}
	most := float32(mostHeadTurn * min(max(bodyWaits+bodyTurns-x.still, 0), bodyTurns) / bodyTurns)
	x.body = b.HeadYaw - min(max(between180(b.HeadYaw-x.body), -most), most)
	return x.body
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
