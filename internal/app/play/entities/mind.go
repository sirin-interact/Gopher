package entities

import (
	"cmp"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// mind is what a being thinks about. Nobody else looks at it while the world is frozen.
type mind struct {
	dice         dice
	goals, hunts uint32 // that it follows now, one bit each
	idle         int32  // ticks since a player was close by

	// Where it goes.
	way     []geom.BlockPos
	at      int  // place in way
	low     bool // whether it goes along the ground of the water, after somebody who is not in there
	pace    float64
	goal    geom.Vec3     // that way was found for
	from    geom.BlockPos // where way began
	failed  int32         // ways in a row that did not get there
	refused int32         // one more than its age when it last was not allowed to look for a way
	toll    int32         // places it looked at for its last way, or would
	unsure  bool          // whether it may go that way, until others have been asked
	want    steering
	slides  gait      // to the side, after it has circled
	told    bid       // by its rider
	tells   bid       // its mount
	since   uint64    // when it chose way, or stopped
	origin  geom.Vec3 // where it was when it was looked after last
	slow    int32     // ticks since then
	heels   bool      // whether its way leads to whoever holds its lead
	railed  bool      // whether its way began on rails, so that it does not mind others
	gave    bool      // up its way
	step    toil

	// Where it looks.
	look    geom.Vec3
	looking int32 // ticks
	turn    float32
	lift    float32 // how far up or down its head goes, below 0 for the usual
	posture posture
	went    float64 // blocks that it has got on over the ground since its head turned last

	// Whom it has to do with.
	target  entity.ID
	lost    int32     // ticks since it saw its target, below 0 when it has not seen it yet
	called  bool      // others have asked it to hunt its target
	kept    bool      // somebody did not want it to give its target up
	noted   int32     // age at the last hit it has reacted to, which starts as 0: nobody answers one of its first tick
	grudge  entity.ID // who hurt it before a hit that makes nobody angry
	mate    entity.ID
	feeder  entity.ID // whom it follows for food, 0 when somebody objects
	allowed int32     // its age when others were asked about that
	parent  entity.ID
	feared  entity.ID
	watch   entity.ID
	glance  geom.Vec3 // direction

	mounts bool // a small zombie that has just appeared, and may ride on a chicken
	breaks bool // a zombie that goes through closed doors now

	// Seconds and turns that its goals count.
	watching, calm, courting, retry, rest, chew int32
	aiming, sighted, strafe                     int32
	around, back                                bool

	pursuit pursuit
	muses   uint64 // tick until which a ravager that has given up its way goes after nobody

	stomps stomping
	brain  brain // of those that have one

	door     geom.BlockPos // that it has opened
	ajar     int32         // ticks until it closes that
	wreck    geom.BlockPos // upper half of the door that it hits
	battered int32         // ticks since it began to

	rule    *rule    // of plugins, or nil
	passage *Passage // in place of the usual one, or nil

	quiet int32 // ticks since its last call, from below 0 on
	pout  int32 // ticks that it still shakes its head
}

// toil is the next block of a way, and for how long a being has been on its way.
type toil struct {
	to      geom.BlockPos
	known   bool
	is, may float64 // ticks on its legs since it set out, and after how many it gives up
}

// steering is where the legs carry a being right now.
type steering struct {
	to       geom.Vec3
	pace     float64
	on       bool
	hopping  bool // until it is on the ground again
	sideways bool // moves by ahead and side without turning
	ahead    float64
	side     float64
}

// limb is a part of the body that only one goal can use at a time.
type limb uint8

const (
	walks limb = 1 << iota
	looks
	jumps
	aims
	parts = 4
)

// goal is something a being may want. Those with a lower rank take the parts of the body they need from others.
type goal struct {
	name  string // in the words of the plugin API, "" for one that it does not know
	rank  int8
	uses  limb
	each  bool                // runs in every tick, not only in every second one
	begin func(*thought) bool // whether to start now
	stay  func(*thought) bool
	run   func(*thought) // may be nil
	end   func(*thought) // may be nil
}

// choose decides which goals of a list a being follows, and follows them.
func (t *thought) choose(list []goal, running *uint32, taken uint32) {
	if t.odd() {
		for i := range list {
			if g := &list[i]; *running>>i&1 != 0 && g.each && g.run != nil {
				g.run(t)
			}
		}
		return
	}
	stop := func(i int) {
		*running &^= 1 << i
		if g := &list[i]; g.end != nil {
			g.end(t)
		}
	}
	held := [parts]int{-1, -1, -1, -1}
	for i := range list {
		if *running>>i&1 == 0 {
			continue
		}
		if taken>>i&1 != 0 || list[i].uses&t.yoke != 0 || !t.m.mind.rule.allows(&list[i]) || !list[i].stay(t) {
			stop(i)
			continue
		}
		for part := range parts {
			if list[i].uses>>part&1 != 0 {
				held[part] = i
			}
		}
	}
	for i := range list {
		g := &list[i]
		if *running>>i&1 != 0 || g.uses&t.yoke != 0 {
			continue
		}
		free := taken>>i&1 == 0 && t.m.mind.rule.allows(g)
		for part, by := range held {
			free = free && (g.uses>>part&1 == 0 || by < 0 || list[by].rank > g.rank)
		}
		planned := len(t.m.deeds)
		if t.looked, t.aimed = false, false; !free || !g.begin(t) {
			continue
		}
		t.blames(planned)
		// The way that the new goal has just found must outlive the end of the old ones.
		way, at := t.m.mind.way, t.m.mind.at
		for part, by := range held {
			if g.uses>>part&1 == 0 {
				continue
			}
			if by >= 0 && *running>>by&1 != 0 {
				stop(by)
			}
			held[part] = i
		}
		if t.looked {
			t.m.mind.way, t.m.mind.at = way, at
		}
		*running |= 1 << i
	}
	for i := range list {
		if g := &list[i]; *running>>i&1 != 0 && g.run != nil {
			g.run(t)
		}
	}
}

// blames ties what a goal has planned while it began to whom the being has found in this tick, in case somebody objects to that one.
func (t *thought) blames(planned int) {
	if t.found == 0 {
		return
	}
	for i := planned; i < len(t.m.deeds); i++ {
		if d := &t.m.deeds[i]; d.other == 0 {
			d.other = t.found
		}
	}
}

// odd tells the ticks apart in which goals are not reconsidered. In its first tick each being makes up its mind, except for villagers,
// whose day has its own schedule. Those that are alert do so in all ticks.
func (t *thought) odd() bool {
	if t.m.kind.alert {
		return false
	}
	if t.e.Age == 0 {
		if _, villager := t.m.Nature.(*Villager); !villager {
			return false
		}
	}
	return (t.e.Age+int32(t.e.ID))&1 != 0
}

func (t *thought) think() {
	m := t.m
	if m.mind.unsure { // whoever was to ask has not
		m.mind.unsure = false
		t.halt()
	}
	ruled := m.mind.rule != nil
	var x rule
	if ruled {
		x = *m.mind.rule
	}
	t.reins()
	t.heels()
	if m.kind.picks != nil {
		m.kind.picks(t)
	}
	t.choose(m.kind.hunts, &m.mind.hunts, x.hunts)
	if m.mind.rule != nil || m.mind.kept {
		t.forgives()
	}
	t.choose(m.kind.goals, &m.mind.goals, x.goals)
	t.follow()
	if m.kind.act != nil {
		m.kind.act(t)
	}
	if ruled {
		t.bends(m.mind.rule)
	}
	if !t.follows() {
		t.slide()
		t.steer()
	}
	t.turnHead()
	t.speak()
}

const (
	leastWay     = 2.5000003e-7 // squared
	sharpestTurn = 90
	stepTries    = 60  // ticks for each block of a way at a speed of 1
	restCheck    = 100 // ticks between two looks whether a being gets on
)

// steer turns the wish to be somewhere into the way the legs go.
func (t *thought) steer() {
	m, b, w := t.m, t.b, &t.m.mind.want
	speed := float32(t.hurries(w.pace * m.power(&t.w.s.known).speed))
	if m.kind.wings != nil {
		speed = t.wingbeat()
	}
	switch {
	case w.sideways:
		w.sideways = false
		t.gait.ahead, t.gait.side, t.gait.pace = w.ahead*float64(speed), w.side*float64(speed), speed
		if !t.safe(&t.gait) {
			t.gait.ahead, t.gait.side = float64(speed), 0
		}
		m.mind.slides = gait{side: t.gait.side, pace: speed}
	case w.hopping:
		t.gait.ahead, t.gait.pace = float64(speed), speed
		w.hopping, w.on = !t.legs().OnGround && (m.fluids.Water <= 0 || m.fluids.EyesWet) && m.fluids.Lava <= 0, false
	case w.on:
		w.on = false
		at := t.legs().Pos
		d := geom.Vec3{X: w.to.X - at.X, Y: w.to.Y - at.Y, Z: w.to.Z - at.Z}
		if d.X*d.X+d.Y*d.Y+d.Z*d.Z < leastWay {
			return
		}
		most := float32(sharpestTurn)
		if m.kind.turns > 0 {
			most = m.kind.turns
		}
		b.Rot.Yaw = turned(geom.Rot{Yaw: towards(b.Rot.Yaw, yawTo(d), most)}).Yaw
		if m.kind.turns > 0 && m.kind.legs != nil && !t.free() {
			speed *= shoreEases(between180(yawTo(d) - b.Rot.Yaw))
		}
		t.gait.ahead, t.gait.pace = float64(speed), speed
		if t.gait.heads = true; m.kind.wings != nil {
			// Never level: at the right height it sinks.
			if t.gait.rise = float64(speed); d.Y <= 0 {
				t.gait.rise = -t.gait.rise
			}
		} else if !t.strict() && t.blocked(d) {
			if t.gait.jump, w.hopping = true, true; m.fluids.Lava > 0 {
				b.Vel.Y += hopOut - paddle
			}
		}
	}
}

const (
	slideEases = 0.98 // share of the way to the side that is left after a tick
	slideEnds  = 0.001
)

// slide keeps a being that has circled going to the same side, less and less, whatever else it does.
func (t *thought) slide() {
	x := &t.m.mind.slides
	if x.side == 0 {
		return
	}
	if x.side *= slideEases; math.Abs(x.side) < slideEnds {
		x.side = 0
	}
	if t.gait.side = x.side; t.gait.pace == 0 {
		t.gait.pace = x.pace
	}
}

// blocked reports whether a being has to jump to get on.
func (t *thought) blocked(d geom.Vec3) bool {
	b := t.legs()
	step := t.m.power(&t.w.s.known).step
	if (d.Y > step || d.Y == step && t.m.kind.tamely && t.free()) && d.X*d.X+d.Z*d.Z < float64(max(1, b.Size.Width)) {
		return true
	}
	p := blockAt(b.Pos)
	state, _ := t.w.room.Blocks.Get(p)
	top := t.w.s.terrain.Top(state)
	if top <= 0 || b.Pos.Y >= float64(p.Y)+float64(top) {
		return false
	}
	kind := t.w.s.terrain.Kind(state)
	return kind != path.WoodenDoor && kind != path.OpenDoor && kind != path.IronDoor && kind != path.Fence
}

// safe reports whether there is ground where a being goes without looking.
func (t *thought) safe(g *gait) bool { return t.w.paths.Stands(t.ahead(g)) }

// ahead returns the block into which a step would lead a being.
func (t *thought) ahead(g *gait) geom.BlockPos {
	b := t.legs()
	sin, cos := math.Sincos(float64(t.b.Rot.Yaw) * math.Pi / 180)
	return blockAt(geom.Vec3{X: b.Pos.X + g.side*cos - g.ahead*sin, Y: b.Pos.Y + 0.5, Z: b.Pos.Z + g.ahead*cos + g.side*sin})
}

func yawTo(d geom.Vec3) float32 { return float32(math.Atan2(d.Z, d.X)*180/math.Pi) - 90 }

func pitchTo(d geom.Vec3) float32 {
	return float32(-math.Atan2(d.Y, math.Hypot(d.X, d.Z)) * 180 / math.Pi)
}

// between180 brings an angle into the range from -180 to 180.
func between180(a float32) float32 {
	a = float32(math.Mod(float64(a), 360))
	if a >= 180 {
		a -= 360
	} else if a < -180 {
		a += 360
	}
	return a
}

// towards turns an angle to another one, by no more than most.
func towards(from, to, most float32) float32 {
	return from + min(max(between180(to-from), -most), most)
}

const (
	headTurn     = 10
	headLift     = 40 // up or down
	mostHeadTurn = 75 // away from the body
	lookFor      = 2  // ticks
	usualLift    = -1
)

func (t *thought) lookAt(at geom.Vec3, turn float32) {
	t.m.mind.look, t.m.mind.looking, t.m.mind.turn, t.m.mind.lift = at, lookFor, turn, usualLift
}

func (t *thought) lookAtEntity(o *entity.Entity, turn float32) {
	at := o.Body.Pos
	at.Y += float64(t.w.s.eye(o))
	t.lookAt(at, turn)
}

func (t *thought) turnHead() {
	b, m := t.b, t.m
	x, fox := m.Nature.(*Fox)
	if t.walking() { // the body follows only when it gets on
		m.mind.posture.yaw = b.Rot.Yaw
	}
	ahead := m.mind.posture.ahead(b, m.mind.went, m.kind.firm)
	if m.mind.went = 0; m.mind.looking > 0 {
		m.mind.looking--
		d := geom.Vec3{X: m.mind.look.X - b.Pos.X, Y: m.mind.look.Y - b.Pos.Y - float64(m.eyes), Z: m.mind.look.Z - b.Pos.Z}
		if math.Abs(d.X) > 1e-5 || math.Abs(d.Z) > 1e-5 {
			b.HeadYaw = towards(b.HeadYaw, yawTo(d), m.mind.turn)
		}
		switch pitch, lift := pitchTo(d), m.mind.lift; {
		case lift >= 0 && m.kind.eases:
			b.Rot.Pitch = towards(b.Rot.Pitch, pitch, lift)
		case lift >= 0:
			b.Rot.Pitch = min(max(pitch, -lift), lift)
		case m.kind.nods == 0:
			b.Rot.Pitch = min(max(pitch, -headLift), headLift)
		default:
			b.Rot.Pitch = pitch
		}
	} else {
		b.HeadYaw = towards(b.HeadYaw, ahead, headTurn)
		if m.kind.nods > 0 {
			b.Rot.Pitch = towards(b.Rot.Pitch, 0, m.kind.nods)
		} else if !fox || x.bits&foxSneaks == 0 {
			b.Rot.Pitch = 0
		}
	}
	if fox && x.ambush.flies {
		b.Rot.Pitch = x.ambush.nose
	}
	if ahead != b.Rot.Yaw && m.kind.neck == 0 {
		return
	}
	if t.walking() {
		most := cmp.Or(m.kind.neck, mostHeadTurn)
		b.HeadYaw = b.Rot.Yaw + min(max(between180(b.HeadYaw-b.Rot.Yaw), -most), most)
	}
}

// --- ways ---------------------------------------------------------------------------------------------------------------

func (t *thought) walking() bool { return t.m.mind.at < len(t.m.mind.way) }

func (t *thought) halt() {
	t.m.mind.way, t.m.mind.at, t.m.mind.since, t.m.mind.heels = t.m.mind.way[:0], 0, t.w.s.clock, false
}

const (
	visitsPerBlock = 16
	leastLimit     = 16 // blocks that ways may be long even for those who see less far
	deepest        = 16 // blocks below a goal in the air at which its ground is looked for
	mostDrop       = 3
)

// Looking for a way costs about as much as the places it looks at.
const (
	mostPlaces  = 1 << 14 // of all beings in a tick, before they have to take turns
	chunkPlaces = 1 << 12 // of the beings of one chunk in a tick, or of each 32 of a full one, before the others have to wait
	mostTurns   = 1 << 10
)

// shareOut makes beings look for ways less often the more places they looked at in the last tick.
func (s *Entities) shareOut() {
	places := 0
	for i := range s.workers {
		if f := s.workers[i].paths; f != nil {
			places += f.Looked
			f.Looked = 0
		}
	}
	s.turns = int32(min(1+places*int(s.turns)/mostPlaces, mostTurns))
}

// queue returns how many turns the beings of a chunk, or of the part of a full one, need that were not allowed to look for a way.
func queue(list []*entity.Entity) int32 {
	places := 0
	for _, e := range list {
		if m, ok := e.Logic.(*Mob); ok && m.mind.refused != 0 && e.Age-m.mind.refused <= 1 {
			places += int(m.mind.toll)
		}
	}
	const most = 2 * chunkPlaces                         // each one thinks in every second tick
	return int32(min(1+(places+most-1)/most, mostTurns)) // as soon as one has to wait, or it would always be the same one
}

// mayLook reports whether a being may look for a way now. Lots decide when many want to, the same on any worker.
func (t *thought) mayLook() bool {
	w, m := t.w, &t.m.mind
	full := w.paths.Looked-w.looked >= chunkPlaces
	if !full && (w.turns <= 1 || roll(t.e, 1)*float32(w.turns) < 1) {
		m.refused = 0
		return true
	}
	if m.refused = t.e.Age + 1; full {
		m.toll = w.toll
	}
	return false
}

func (t *thought) sight() float64 { return t.m.power(&t.w.s.known).sight }

// walker describes how a being gets on.
func (t *thought) walker() *path.Walker {
	w := &t.w.who
	*w = path.Walks(t.legs().Size.Width, t.legs().Size.Height)
	w.Costs, w.Climb = t.minds(), max(w.Climb, t.m.power(&t.w.s.known).step)
	w.Swims = t.floats()
	w.Drop = t.mostFall()
	t.m.mind.railed = t.onRails() || t.m.mind.railed && t.walking()
	w.Rails = t.m.mind.railed
	return w
}

// minds returns the costs of a being for its ways.
func (t *thought) minds() *path.Costs {
	k := t.treads()
	costs := &k.costs
	if k.tolls != nil {
		costs = k.tolls(t.m)
	}
	return t.pilot().mind.passage.changes(costs, &t.w.tolls)
}

// floats reports whether its ways lead along the surface of water. Those that wade never walk on the ground below.
func (t *thought) floats() bool {
	m := t.pilot()
	if m.kind.roams == wades {
		return true
	}
	if x := m.mind.passage; x != nil {
		return x.Floats
	}
	return !m.kind.sinks
}

// pilot returns the mob that chooses the ways: the mount of one that steers it.
func (t *thought) pilot() *Mob {
	if t.mount != nil {
		return t.under
	}
	return t.m
}

// onRails reports whether a being stands on rails.
func (t *thought) onRails() bool { return t.w.paths.Kind(blockAt(t.legs().Pos)) == path.Rail }

// inset is how far the middle of a being is from the corner of the blocks it takes up.
func (t *thought) inset() float64 { return float64(int32(t.legs().Size.Width+1)) / 2 }

// leeway is how close to the middle of a block a being has to come before it goes on to the next one.
func (t *thought) leeway() float64 {
	half := float64(t.legs().Size.Width) / 2
	if half > 0.375 {
		return half
	}
	return 0.75 - half
}

// walk looks for a way to a place and starts to follow it. It returns whether the way gets there. Whoever calls it has asked mayLook.
func (t *thought) walk(to geom.Vec3, pace float64, reach int32) bool {
	looked := t.looked
	t.looked = false
	t.setsOut()
	found := t.finds(to, pace, reach)
	if t.looked && t.walking() && !t.quiet && t.w.s.hears&Ways != 0 {
		d := deed{do: asksForWay, at: to, other: t.after}
		if t.after != 0 {
			d.n = 1
		}
		t.m.mind.unsure = true
		t.plan(d)
	}
	t.looked = t.looked || looked
	return found
}

// detours is walk for a being that stays on its old way when the new one does not get there.
func (t *thought) detours(to geom.Vec3, pace float64, reach int32) bool {
	m, w, planned := &t.m.mind, t.w, len(t.m.deeds)
	was := *m
	m.way = w.spare[:0]
	if t.walk(to, pace, reach) {
		w.spare = was.way
		return true
	}
	was.toll, w.spare = m.toll, m.way
	*m, t.m.deeds = was, t.m.deeds[:planned]
	return false
}

// foothold returns where a way begins: in the block that the middle of a being is in. A wide one that has nothing below that begins where one
// of its corners stands, and one that is too close to a wall on the side of its lowest corner.
func (t *thought) foothold(who *path.Walker) geom.BlockPos {
	b, f := t.legs(), t.w.paths
	at := geom.Vec3{X: b.Pos.X, Y: b.Pos.Y + 0.5, Z: b.Pos.Z}
	from, half := blockAt(at), float64(b.Size.Width)/2
	if in := blockAt(b.Pos); t.treads().skims && f.Kind(in) == path.Lava || t.m.fluids.Water > 0 && f.Kind(in) == path.Water && f.Kind(from) != path.Water {
		from = in // one that bobs at the surface does not step up from the air above
	}
	if half <= 0.5 {
		return from
	}
	if b.OnGround && f.Kind(from) == path.Open {
		for i := range 4 {
			p := blockAt(geom.Vec3{X: at.X + half*float64(i/2*2-1), Y: at.Y, Z: at.Z + half*float64(i%2*2-1)})
			if f.Stands(p) {
				from = p
				break
			}
		}
	}
	low := blockAt(geom.Vec3{X: at.X - half, Y: at.Y, Z: at.Z - half})
	for _, p := range [...]geom.BlockPos{from, {X: low.X, Y: from.Y, Z: from.Z}, {X: from.X, Y: from.Y, Z: low.Z}, low} {
		if f.Fits(who, p) {
			return p
		}
	}
	return from
}

func (t *thought) finds(to geom.Vec3, pace float64, reach int32) bool {
	m, b, f := &t.m.mind, t.legs(), t.w.paths
	m.low = t.m.kind.tamely && t.free() && t.after != 0 && t.after == m.target && !t.preyInWater()
	if !m.low && t.glides(to) {
		if t.m.kind.roams == flies && t.e.Vehicle != 0 && t.mount == nil {
			return false // birds do not want to leave what they sit in
		}
		return t.glide(to, pace, reach)
	}
	if t.aloft() {
		return false
	}
	if t.mount != nil && t.m.kind.skims && t.under.kind.skims && f.Kind(blockAt(b.Pos)) == path.Lava {
		return false // striders on the back of others only know their way on land
	}
	who, corner := t.walker(), geom.Vec3{X: t.inset() - 0.5, Z: t.inset() - 0.5}
	if t.mount != nil {
		corner = geom.Vec3{} // who rides goes to the very block, however wide the mount is
	}
	from := t.foothold(who)
	if who.Swims || f.Kind(from) != path.Water {
		from = f.Surface(from)
	} else {
		from = f.Bed(from)
	}
	limit := max(t.sight(), t.m.kind.treks)
	m.way, m.at, m.pace, m.heels = m.way[:0], 0, pace, false
	var found bool
	goal := f.Ground(blockAt(geom.Vec3{X: to.X - corner.X, Y: to.Y, Z: to.Z - corner.Z}), deepest)
	before := f.Looked
	m.way, found = f.Find(m.way, who, from, goal, reach, float32(max(limit, leastLimit)), int(limit*visitsPerBlock))
	m.toll = int32(f.Looked - before)
	t.w.toll = m.toll
	found = t.endsAtTheSun(b) && found
	if m.low && len(m.way) > 0 {
		m.way = slices.Insert(m.way, 0, from)
		for i := range m.way {
			for t.w.wet(m.way[i]) && t.w.wet(beside(m.way[i], geom.Down)) {
				m.way[i].Y--
			}
		}
	}
	m.from, m.goal, m.since, t.looked = blockAt(b.Pos), to, t.w.s.clock, true
	if t.w.s.data.Version.Data <= version263 || t.free() {
		m.origin, m.slow = b.Pos, 0
	}
	m.pursuit.climbs, m.pursuit.up = true, blockAt(to)
	return found
}

// aloft reports whether a being is in the air, where nobody turns around.
func (t *thought) aloft() bool {
	return !t.legs().OnGround && t.m.fluids.Water <= 0 && t.m.fluids.Lava <= 0 && (t.e.Vehicle == 0 || t.mount != nil)
}

// endsAtTheSun makes the way of one that stays in the shade end there. It reports whether all of the way is left.
func (t *thought) endsAtTheSun(b *entity.Body) bool {
	m := &t.m.mind
	if !t.m.kind.shelters || t.mount != nil || !t.w.room.sunny || !t.may("restrict_sun") || t.m.Gear[Head].Count > 0 || t.w.room.Open(blockAt(b.Pos)) {
		return true
	}
	i := slices.IndexFunc(m.way, t.w.room.Open)
	if i < 0 {
		return true
	}
	m.way = m.way[:i]
	return false
}

// leave is walk for a goal that begins with it. It returns whether there is a way at least part of the distance.
func (t *thought) leave(to geom.Vec3, pace float64) bool {
	reach := int32(1)
	if t.strict() {
		reach = 0
	}
	t.walk(to, pace, reach)
	return t.looked && t.walking()
}

// setsOut begins the time that a being spends on its way, unless it is on one already. Whoever gives it a way calls it first.
func (t *thought) setsOut() {
	if !t.walking() {
		t.m.mind.step = toil{}
	}
}

// centers lets a being whose way ends in the block where it is walk to the middle of that.
func (t *thought) centers() {
	if m := &t.m.mind; t.looked && !t.walking() {
		m.way = append(m.way, m.from)
	}
}

// stepsAnew reports whether the next block of a way is another one than before. After 26.3 each has 100 ticks for itself, on legs also when the
// way is found again. Before, each way that is found has.
func (t *thought) stepsAnew() bool {
	m, b := &t.m.mind, t.legs()
	x, next := &m.step, m.way[m.at]
	if x.known && x.to == next {
		return false
	}
	mid := middle(next)
	x.to, x.known = next, true
	x.may = stepTries * math.Hypot(mid.X-b.Pos.X, mid.Z-b.Pos.Z) / t.hurries(m.pace*t.m.power(&t.w.s.known).speed)
	if t.w.s.data.Version.Data > version263 {
		m.origin, m.slow = b.Pos, -1
	}
	return true
}

// strands reports whether a being gives up its way, because it does not get on, or has been on its way for too long.
func (t *thought) strands() bool {
	m, b := &t.m.mind, t.legs()
	if !t.stepsAnew() && !t.free() {
		m.step.is++
	}
	if m.slow++; m.slow > restCheck {
		pace := max(t.headway(), t.m.kind.least)
		if between(b.Pos, m.origin) < pace*pace*restCheck*restCheck/16 {
			return true
		}
		m.origin, m.slow = b.Pos, 0
	}
	return !t.free() && m.step.is > m.step.may
}

// follow goes on with the way of a being.
func (t *thought) follow() {
	m, b := &t.m.mind, t.legs()
	if !t.walking() || m.unsure {
		return
	}
	if t.strict() || m.low && t.free() {
		t.seaFollows()
		return
	}
	next, inset := m.way[m.at], t.inset()
	near := t.leeway()
	center := func(p geom.BlockPos) geom.Vec3 {
		return geom.Vec3{X: float64(p.X) + inset, Y: float64(p.Y), Z: float64(p.Z) + inset}
	}
	at, mid, here := center(next), middle(next), blockAt(b.Pos)
	falls := !t.free() && !b.OnGround && t.m.fluids.Water <= 0 && t.m.fluids.Lava <= 0 && b.Pos.Y > at.Y && here.X == next.X && here.Z == next.Z // it is past what is below it
	// The middle of the block counts, also for those who are so wide that they aim at its corner.
	sinks := t.m.grip == snowGrip && !b.OnGround
	if !sinks && (falls || math.Abs(b.Pos.X-mid.X) < near && math.Abs(b.Pos.Z-mid.Z) < near && math.Abs(b.Pos.Y-at.Y) < 1) || t.m.kind.wings != nil && t.skips() {
		if m.at++; !t.walking() {
			return
		}
		at = center(m.way[m.at])
	}
	if t.strands() {
		m.gave = true
		t.halt()
		return
	}
	if at.Y = float64(m.way[m.at].Y); t.m.kind.wings == nil || t.w.paths.Kind(m.way[m.at]) != path.OnSnow { // wings carry it over powder snow
		at.Y = t.w.paths.Floor(m.way[m.at])
	}
	m.want = steering{to: at, pace: m.pace, on: true, hopping: m.want.hopping}
}

const placeTries = 10

// place picks a spot around a being where it would like to be. Without away it is anywhere, otherwise farther from there.
func (t *thought) place(side, up int32, away *geom.Vec3) (best geom.Vec3, found bool) {
	return t.spot(side, up, away, false)
}

// spot is place. With grounded it passes over what is in the air, instead of taking the ground below.
func (t *thought) spot(side, up int32, away *geom.Vec3, grounded bool) (best geom.Vec3, found bool) {
	return t.draws(side, up, away, func(p geom.BlockPos, y int32) bool { return !grounded || p.Y >= y })
}

// firmSpot is place for those that want ground at just the height that they draw, and a whole block below it that nobody sees through.
func (t *thought) firmSpot(side, up int32) (best geom.Vec3, found bool) {
	return t.draws(side, up, nil, t.firm)
}

func (t *thought) firm(p geom.BlockPos, y int32) bool {
	st, ok := t.w.room.Blocks.Get(geom.BlockPos{X: p.X, Y: p.Y - 1, Z: p.Z})
	return p.Y == y && ok && t.w.s.data.States[st].Flags&registry.SolidRender != 0
}

// draws picks a spot whose ground p fits to the height y that it has drawn.
func (t *thought) draws(side, up int32, away *geom.Vec3, fits func(p geom.BlockPos, y int32) bool) (best geom.Vec3, found bool) {
	if t.free() && !t.m.kind.tamely {
		return t.openSpot(side, up, away)
	}
	m, f, here := &t.m.mind, t.w.paths, blockAt(t.legs().Pos)
	most, railed, fence := math.Inf(-1), t.onRails(), t.fence(side)
	for range placeTries {
		d := geom.BlockPos{X: m.dice.spread(side), Y: m.dice.spread(up), Z: m.dice.spread(side)}
		if away != nil {
			// Turn those that lead towards it around.
			if float64(d.X)*(t.b.Pos.X-away.X)+float64(d.Z)*(t.b.Pos.Z-away.Z) < 0 {
				d.X, d.Z = -d.X, -d.Z
			}
		}
		p := fence.pulls(t, geom.BlockPos{X: here.X + d.X, Y: here.Y + d.Y, Z: here.Z + d.Z})
		if t.heldFrom(p) || fence.shuts(p, false) {
			continue
		}
		if p = f.Ground(p, 2*up); !fits(p, here.Y+d.Y) {
			continue
		}
		if t.m.kind.tamely && t.free() { // it stays in the water, on its ground
			if !t.legs().OnGround {
				return best, false
			}
			if !t.w.wet(p) {
				continue
			}
			for t.w.wet(geom.BlockPos{X: p.X, Y: p.Y - 1, Z: p.Z}) {
				p.Y--
			}
			return middle(p), true
		}
		if k, on := t.treads(), f.Kind(p); k.skims && on == path.Lava {
			p = f.Surface(p)
		} else if !f.Stands(p) || k.costs[on] != 0 && !(railed && on == path.Rail) {
			continue
		}
		if k := t.m.kind; k.keeps != nil && !k.keeps(t.m, middle(p)) {
			continue
		}
		if v := t.likes(p); v > most {
			best, most, found = middle(p), v, true
		}
	}
	return best, found
}

// likes returns how much a being wants to be at a place.
func (t *thought) likes(p geom.BlockPos) float64 {
	k := t.m.kind
	if k.skims {
		if t.w.paths.Kind(p) == path.Lava {
			return 10
		} else if t.m.fluids.Lava > 0 {
			return math.Inf(-1)
		}
	}
	if k.grazes {
		if below, _ := t.w.room.Blocks.Get(geom.BlockPos{X: p.X, Y: p.Y - 1, Z: p.Z}); t.w.s.lawn[t.w.s.data.States[below].Block] {
			return 10
		}
	}
	if k.unmoved {
		return 0
	}
	v := float64(t.w.room.brightness(p))/15 - 0.5
	if k.prowls {
		return -v
	}
	return v
}

// sees reports whether nothing is between the eyes of a being and those of another.
func (t *thought) sees(o *entity.Entity) bool {
	from, to := t.b.Pos, o.Body.Pos
	from.Y += float64(t.m.eyes)
	to.Y += float64(t.w.s.eye(o))
	return between(from, to) <= farSight*farSight && t.w.space.Clear(from, to)
}

const farSight = 128
