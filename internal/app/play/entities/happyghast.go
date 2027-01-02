package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	happySeats  = 4
	happyRide   = 0.275 // most blocks per tick at its usual speed
	happyUsual  = 0.05  // that speed
	happyRoam   = 64    // blocks from its home
	happyCloser = 32    // the same with a harness, or as a ghastling
	happyMoved  = 16    // blocks further away from which on it has a new home
	happyStands = 10    // ticks that it stands still after somebody stood on it
	happyAbove  = 2.0   // blocks over it that count as on it
	happyWatch  = 10.0  // blocks beyond which nobody can be on it
	happyMends  = 30 * perSecond
	happyFast   = 1 * perSecond // the same in rain and clouds
	happyClouds = 192           // height at which they begin
	happyBlue   = 196           // height above which they are gone
	happySees   = 16.0          // blocks to whom a ghastling follows
	happyStarts = 3.0           // it follows those that are farther away
	happyStops  = 2.0           // until it is as close as that
	happyChase  = 1.1

	happyLoud    = 4.0  // 64 blocks
	happyPulls   = 7.0  // blocks from food at which it does not push itself on any longer
	happyLures   = 2.5  // the same as a ghastling
	happyEager   = 1.25 // how much faster a ghastling is then
	happyWakes   = 2    // ticks that a ghastling waits before it goes somewhere for the first time
	happySide    = 10
	happyUp      = 7
	happyLands   = 50  // of 100 flights of a ghastling end on the ground or right above it
	happyFollows = 100 // one of so many times a ghastling looks for company
	happyLead    = 4.0 // blocks that its lead is longer than others
	happyDetours = 10  // places it thinks of at once
	happyBeside  = 15  // blocks to the closest one
	happyRoom    = 1.0 // blocks around it that are free
)

// HappyGhast is what only happy ghasts have.
type HappyGhast struct {
	ridden
	drifter
	Home  geom.BlockPos
	Lives bool  // whether it has a home
	Still int32 // ticks that it does not move

	reach  int32     // blocks around its home
	friend entity.ID // whom a ghastling follows
	tires  int32     // the age at which it gives up the place that it is on its way to
	riders int
	worn   bool
	tied   bool
	seen   bool // whether the three above are known
	firm   bool // in room.still
}

// happyOf returns nil for everything but happy ghasts.
func happyOf(e *entity.Entity) *Mob {
	if m, ok := e.Logic.(*Mob); ok {
		if _, ok = m.Nature.(*HappyGhast); ok {
			return m
		}
	}
	return nil
}

func happyKind() *species {
	k := &species{
		goals: []goal{staysAfloat(0), happyTempted(2, 1), happyJoins(4, happyChase), happyRoams(5, 1), happyFlees(1, 2)},
		costs: path.Airy, voice: "happy_ghast", loud: happyLoud, calls: 120, heels: -1, worth: 1, diet: "minecraft:happy_ghast_food",
		nature: func() nature { return &HappyGhast{} }, act: happyActs, ever: mindless(func(t *thought) { t.happyNotices() }),
	}
	k.roams, k.wings, k.moves, k.airs = flies, &wings{push: ghastPush * happyUsual, light: true, wary: true}, happyMoves, happyAirs
	k.uses, k.wounded, k.sound = happyUses, happyFalls, happySounds
	k.wears, k.robed = func(m *Mob, slot uint8) bool { return slot == BodyArmor && !m.Baby() }, robedNever
	k.rides = &riding{seats: happySeats, flies: true, holds: happyHeeds, pace: func(s *Entities, _ *entity.Entity, m *Mob) float64 {
		return happyRide / happyUsual * m.power(&s.known).airspeed
	}}
	return k
}

func (x *HappyGhast) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Still = max(number(c, "still_timeout", 0), 0)
	x.reach = number(c, "home_radius", happyRoam)
	x.Home, x.Lives = skySpot(c, "home_pos")
	x.Lives = x.Lives && x.reach >= 0
}

func (x *HappyGhast) save(s *Entities, c *nbt.Compound) {
	note(c, "still_timeout", x.Still, x.Still == 0)
	skyNote(c, "home_pos", x.Home, x.Lives)
	note(c, "home_radius", x.reach, !x.Lives)
}

func (x *HappyGhast) rereads(_ *Entities, fresh nature) {
	f := fresh.(*HappyGhast)
	x.Home, x.Lives, x.reach, x.Still = f.Home, f.Lives, f.reach, f.Still
}

func (x *HappyGhast) usual(put func(string, any)) { put("still_timeout", int32(0)) }

func (x *HappyGhast) show(s *Entities, e *entity.Entity) {
	s.hint(e, "HappyGhast", "STAYS_STILL", x.Still > 0, false)
}

func happySounds(m *Mob, sound string) (key.Key, float32, float32) {
	if m.Baby() {
		return key.Key("minecraft:entity.ghastling." + sound), 1, 1
	}
	return key.Key("minecraft:entity.happy_ghast." + sound), m.kind.loud, 1
}

func (s *Entities) happyHarnessed(m *Mob) bool { return s.happyHarness(m.Gear[BodyArmor]) }

func (s *Entities) happyHarness(st item.Stack) bool {
	return st.Count > 0 && s.data.Tagged(itemTypes, "minecraft:harnesses", st.Item)
}

// --- harness ------------------------------------------------------------------------------------------------------------

func happyHeeds(s *Entities, _ *Player, _ *entity.Entity, m *Mob) bool {
	return s.happyHarnessed(m) && m.Nature.(*HappyGhast).Still == 0
}

func happyUses(s *Entities, c *click) (done, swings bool) {
	switch {
	case c.m.Baby():
		return false, false
	case !s.happyHarnessed(c.m) || c.Sneaks || len(c.e.Riders) == 0 && s.isItem(c.st, "minecraft:shears"):
		return false, false
	}
	s.Mount(c.p.Entity, c.e)
	return true, true
}

func happyFalls(s *Entities, e *entity.Entity, m *Mob, _ *Hit) {
	if m.Dead() && s.happyHarnessed(m) {
		SetDropChance(e, BodyArmor, alwaysDropped)
	}
}

// --- what it does -------------------------------------------------------------------------------------------------------

func happyActs(t *thought) {
	x, b := t.m.Nature.(*HappyGhast), t.b
	if parted := t.happyNotices(); !x.Lives || parted || t.happyAstray() > happyMoved {
		t.happySettles()
	}
	x.reach = int32(t.happyReach())

	was := x.Still > 0
	if x.Still = max(x.Still-1, 0); t.happyCarries() {
		x.Still = happyStands
	}
	if was != (x.Still > 0) {
		t.plan(deed{do: showsItself})
	}
	if x.Still > 0 {
		if !x.firm && !t.m.Baby() {
			t.plan(deed{do: happyHardens})
		}
		t.halt()
		t.m.mind.want.on, t.m.mind.looking, b.Vel = false, 0, geom.Vec3{}
		b.Rot = geom.Rot{Yaw: between180(float32(math.Round(float64(b.Rot.Yaw)/90) * 90))}
		b.HeadYaw = b.Rot.Yaw
	}
	if t.m.Health < float32(t.m.Value(t.w.s.known.maxHealth)) {
		pause := int32(happyMends)
		if t.happyCloudy() {
			pause = happyFast
		}
		if (t.e.Age+1)%pause == 0 {
			t.plan(deed{do: mends})
		}
	}
}

// happyNotices moves the goggles when the first one gets on or the last one off, and reports whether something has changed that makes it settle anew.
func (t *thought) happyNotices() (parted bool) {
	x := t.m.Nature.(*HappyGhast)
	riders, worn, tied := len(t.e.Riders), t.w.s.happyHarnessed(t.m), t.w.room.leads[t.e.ID] != nil
	if x.seen && (riders == 0) != (x.riders == 0) {
		t.plan(deed{do: happyGoggles, n: float32(riders)})
	}
	parted = x.seen && (riders < x.riders || worn != x.worn || x.tied && !tied)
	x.riders, x.worn, x.tied, x.seen = riders, worn, tied, true
	return parted
}

func happyHardens(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	r := s.roomOf(e)
	r.still, m.Nature.(*HappyGhast).firm = append(r.still, e), true
}

// findStill makes the happy ghasts that stand still as solid as blocks.
func (r *room) findStill() {
	r.ents.Solid = r.ents.Solid[:0]
	r.still = slices.DeleteFunc(r.still, func(e *entity.Entity) bool {
		m := e.Logic.(*Mob)
		x := m.Nature.(*HappyGhast)
		if x.firm = r.ents.ByID(e.ID) == e && x.Still > 0 && !m.Baby() && !m.Dead(); x.firm {
			r.ents.Solid = append(r.ents.Solid, e.Body.Box())
		}
		return !x.firm
	})
}

func happyGoggles(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	sound := key.Key("minecraft:entity.happy_ghast.harness_goggles_up")
	if d.n > 0 {
		sound = "minecraft:entity.happy_ghast.harness_goggles_down"
	}
	s.play(e, sound, 1, 1, true)
}

// happySettles makes the place where a happy ghast is its home.
func (t *thought) happySettles() {
	x := t.m.Nature.(*HappyGhast)
	x.Home, x.Lives = blockAt(t.b.Pos), true
}

// happyReach is how far a happy ghast goes from its home.
func (t *thought) happyReach() float64 {
	if t.m.Baby() || t.w.s.happyHarnessed(t.m) {
		return happyCloser
	}
	return happyRoam
}

// happyAstray returns how many blocks a happy ghast is outside of its home.
func (t *thought) happyAstray() float64 {
	return math.Sqrt(between(middle(t.m.Nature.(*HappyGhast).Home), t.b.Pos)) - t.happyReach()
}

// happyCarries reports whether a player stands on a happy ghast.
func (t *thought) happyCarries() bool {
	if _, far := t.nearest(); t.m.Baby() || far > happyWatch*happyWatch {
		return false
	}
	box := t.b.Box()
	for _, g := range t.w.humans(nearSight) {
		p := t.w.room.players[g.who]
		if p.Vehicle != 0 {
			continue
		}
		up, side := p.Body.Pos.Y-box.Max.Y, float64(p.Body.Size.Width)/2
		if at := p.Body.Pos; up > -boxMargin && up < happyAbove && at.X+side > box.Min.X && at.X-side < box.Max.X && at.Z+side > box.Min.Z && at.Z-side < box.Max.Z {
			return true
		}
	}
	return false
}

// happyCloudy reports whether a happy ghast touches the clouds, or is outside while it rains, in any biome.
func (t *thought) happyCloudy() bool {
	r, at := t.w.room, t.b.Pos
	if at.Y+float64(t.b.Size.Height) >= happyClouds && at.Y <= happyBlue && r.Dim.Type == t.w.s.data.ID("minecraft:dimension_type", "minecraft:overworld") {
		return true
	}
	p := blockAt(at)
	c := r.Blocks.Column(p.Chunk())
	return r.raining && c != nil && c.Height(world.MotionBlocking, p.X, p.Z) <= p.Y
}

func happyAirs(t *thought) bool { return t.m.Baby() }

// happyMoves lets a ghastling fly like birds, and a grown one like ghasts.
func happyMoves(t *thought, g gait) bool {
	if t.m.Baby() {
		return t.soar(g)
	}
	x := t.m.Nature.(*HappyGhast)
	if g.pace > 0 {
		x.to, x.roams = t.m.mind.want.to, true
		t.ghastRoams(&x.drifter, nil)
	}
	if v := t.b.Vel; (v.X != 0 || v.Z != 0) && x.Still == 0 && t.m.mind.looking == 0 {
		t.b.Rot.Yaw = turned(geom.Rot{Yaw: yawTo(v)}).Yaw
		t.b.HeadYaw = t.b.Rot.Yaw
	}
	return ghastDrifts(t, g)
}

// --- goals --------------------------------------------------------------------------------------------------------------

// happyTempted is tempted for those that like other things as they grow up, and that never come too close.
func happyTempted(rank int8, pace float64) goal {
	likes := func(t *thought, st item.Stack) bool {
		food := t.m.kind.eats(st)
		return food || st.Count > 0 && !t.m.Baby() && !t.w.s.happyHarnessed(t.m) && t.w.s.data.Tagged(itemTypes, "minecraft:happy_ghast_tempt_items", st.Item)
	}
	return lured(goal{name: "tempt_for_non_pathfinders", rank: rank, run: func(t *thought) {
		near, pace := happyPulls, pace
		if t.m.Baby() {
			near, pace = happyLures, pace*happyEager
		}
		t.happyGoes(t.feeder(), near, pace)
	}, end: happyLeaves}, func(t *thought) (best *Player) {
		if _, far := t.nearest(); far > sq(temptSight) {
			return nil
		}
		reach := t.m.Value(t.w.s.known.temptRange)
		most := reach * reach
		for _, g := range t.w.room.humans {
			if far := between(g.at, t.b.Pos); far < most {
				if p := t.w.room.players[g.who]; likes(t, p.Gear[MainHand]) || likes(t, p.Gear[OffHand]) {
					best, most = p, far
				}
			}
		}
		return best
	})
}

// happyFlees is how ghastlings get away from what hurts them. Grown ones stay calm.
func happyFlees(rank int8, pace float64) goal {
	g := brainFears(rank, pace)
	begin := g.begin
	g.begin = func(t *thought) bool { return t.m.Baby() && begin(t) }
	return g
}

// happyGoes brings a happy ghast closer to somebody.
func (t *thought) happyGoes(o *entity.Entity, near, pace float64) {
	t.lookAtEntity(o, headTurn)
	if between(o.Body.Pos, t.b.Pos) <= near*near {
		t.halt()
	} else if !t.m.Baby() {
		t.chase(o, pace, 1)
	} else if t.looksFor(o) {
		at := o.Body.Pos
		at.Y++ // off the ground, and off what burns there
		t.walk(at, pace, 1)
	}
}

func happyLeaves(t *thought) {
	t.halt()
	t.happySettles()
}

// happyJoins makes ghastlings follow players, or else grown animals.
func happyJoins(rank int8, pace float64) goal {
	return goal{name: "follow_mob", rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		if !t.m.Baby() || t.m.mind.dice.below(happyFollows) != 0 {
			return false
		}
		x, o := t.m.Nature.(*HappyGhast), (*entity.Entity)(nil)
		if p, far := t.nearest(); p != nil && far <= happySees*happySees {
			o = p.Entity
		} else {
			o = t.closest(happySees, happySees, func(o *entity.Entity, m *Mob) bool {
				return !m.Baby() && t.w.s.data.Tagged(entityTypes, "minecraft:followable_friendly_mobs", o.Type) && between(o.Body.Pos, t.b.Pos) <= happySees*happySees
			})
		}
		if o == nil || between(o.Body.Pos, t.b.Pos) <= happyStarts*happyStarts {
			return false
		}
		x.friend = o.ID
		return true
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*HappyGhast)
		o := t.w.room.ents.ByID(x.friend)
		if o == nil || !t.m.Baby() {
			return false
		}
		far := between(o.Body.Pos, t.b.Pos)
		return far > happyStops*happyStops && far <= happySees*happySees
	}, run: func(t *thought) {
		t.happyGoes(t.w.room.ents.ByID(t.m.Nature.(*HappyGhast).friend), happyStops, pace)
	}, end: happyLeaves}
}

func happyRoams(rank int8, pace float64) goal {
	return goal{name: "random_float_around", rank: rank, uses: walks, each: true, begin: func(t *thought) bool {
		x := t.m.Nature.(*HappyGhast)
		if !x.Lives {
			return false
		}
		if !t.m.Baby() {
			return true
		}
		home, reach := middle(x.Home), t.happyReach()
		if t.e.Age < happyWakes || !t.mayLook() {
			return false
		}
		x.tires = t.e.Age + wingTires + t.m.mind.dice.below(wingVaries)
		if between(home, t.b.Pos) > reach*reach {
			return t.leave(home, pace)
		}
		to, ok := t.roost(happySide, happyUp, float64(t.b.Rot.Yaw), wingWide, t.happyPerch)
		return ok && between(home, to) <= reach*reach && t.leave(to, pace)
	}, stay: func(t *thought) bool {
		return !t.m.Baby() || t.walking() && t.e.Age < t.m.Nature.(*HappyGhast).tires
	}, run: func(t *thought) {
		if !t.m.Baby() {
			t.ghastRoams(&t.m.Nature.(*HappyGhast).drifter, t.happySpot)
		}
	}, end: halts}
}

// happyPerch brings every other place down to the ground or right above it. Plants count as ground.
func (t *thought) happyPerch(p geom.BlockPos) geom.BlockPos {
	if d := &t.m.mind.dice; d.below(100) < happyLands {
		p = t.w.paths.Ground(p, 2*deepest)
		p.Y += d.below(2)
	}
	for _, q := range [...]geom.BlockPos{p, {X: p.X, Y: p.Y - 1, Z: p.Z}} {
		if !t.skyOpen(q) && t.w.paths.Stands(q) {
			p.Y++
			break
		}
	}
	return p
}

// happySpot is some place around a happy ghast that is not too far from its home, and close to something. Where nothing is, it sinks.
func (t *thought) happySpot() geom.Vec3 {
	home, reach := middle(t.m.Nature.(*HappyGhast).Home), t.happyReach()
	may := func(to geom.Vec3) bool { return between(home, to) <= reach*reach && !t.heldFrom(blockAt(to)) }
	for range happyDetours {
		if to := t.ghastSpot(); may(to) && t.happyFits(to) {
			return to
		}
	}
	to := t.ghastSpot()
	if to.Y = min(to.Y, 2*t.b.Pos.Y-to.Y); may(to) {
		return to
	}
	return home
}

// happyFits reports whether a place has room for a happy ghast, and some block straight above, below or beside it.
func (t *thought) happyFits(to geom.Vec3) bool {
	if !t.w.space.Free(entity.Grow(t.b.Size.At(to), happyRoom, happyRoom, happyRoom), entity.Stance{}) {
		return false
	}
	at := blockAt(to)
	for side := range geom.Face(6) {
		for n := range int32(happyBeside) {
			if !t.skyOpen(block.Far(at, side, n+1)) {
				return true
			}
		}
	}
	return false
}
