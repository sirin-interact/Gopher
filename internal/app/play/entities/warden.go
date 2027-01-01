package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	wardenEmerging  = 134 // ticks
	wardenDigging   = 102
	wardenRoaring   = 85
	wardenSniffing  = 86
	wardenCalm      = 60 * perSecond  // ticks without noticing anybody until it digs itself in
	wardenSniffGap  = 5*perSecond + 1 // ticks until the next sniff: up to twice as many from the start of one, so many when it was of use
	wardenRoarsLate = 26              // ticks until one hears a roar that one sees
	wardenSniffLate = 1
	wardenWary      = 5 * perSecond // ticks for which it minds the last sign of somebody
	wardenBreath    = 2             // ticks after a roar until it thinks of another one
	wardenRest      = 30            // ticks until it thinks of a walk again, or up to twice as many
	wardenWalks     = 2.0 / 3       // share of these thoughts that lead to one
	wardenSettles   = 3             // ticks after its birth until it thinks of a first one
	wardenFirst     = 0.475         // share of the first thoughts
	wardenStrolls   = 150           // ticks that such a walk lasts at most, and up to 100 more
	wardenAlien     = 29            // ticks at most until it knows those again whom it has hated in a file
	wardenPause     = 19            // ticks between two blows
	wardenShield    = 5 * perSecond // ticks for which a blow takes a shield away
	wardenClose     = 5.0           // blocks from which who shoots at it hears no roar
	wardenFollows   = 0.7           // pace on the way to a vibration
	wardenSetsOut   = 2             // ticks before each such way
	wardenNear      = 2             // blocks from its end at which it stops
	wardenLow       = 1.0           // blocks that are out of the ground while it digs
	wardenSmellSide = 6.0           // blocks
	wardenSmellUp   = 20.0

	wardenRoarsOn = 4790 // version of the data of 26.1.2, in which it never hunts the ghast that it roars at

	wardenDark       = 120  // ticks between two times
	wardenDarkens    = 20.0 // blocks
	wardenVoice      = float32(4)
	wardenEmergeLoud = float32(5)
	wardenDigLoud    = float32(5)
	wardenRoarLoud   = float32(3)
	wardenSniffLoud  = float32(5)
	wardenBlowLoud   = float32(10)
	wardenHeedLoud   = float32(10)
)

// What keeps a warden busy, and the pose that shows it.
const (
	wardenEmerges = iota
	wardenDigs
	wardenRoars
	wardenSniffs
)

var wardenPoses = [...]string{wardenEmerges: "emerging", wardenDigs: "digging", wardenRoars: "roaring", wardenSniffs: "sniffing"}

// Warden is what a warden knows of those around it.
type Warden struct {
	Grudges []wardenGrudge // by UUID
	unread  []*nbt.Compound

	busy    [len(wardenPoses)]int32 // ticks left
	calm    int32                   // ticks until it digs itself in
	sniffed int32                   // ticks until it sniffs again
	booms   int32                   // ticks until its next sonic boom
	charged int32                   // its age when that began
	hunted  entity.ID               // target that it has taken up
	near    entity.ID               // the closest being when it last looked around
	struck  entity.ID               // who has just hit it
	foe     entity.ID               // at whom it is about to roar, or roars
	spared  entity.ID               // whom others do not let it hunt
	raves   bool                    // has roared to the end
	sulks   int32                   // ticks until it can roar again
	strange int32                   // ticks until it knows again whom it hates
	place   geom.Vec3               // of the last sign of somebody
	curious bool                    // about that place
	aim     geom.BlockPos           // around it, where it goes
	sets    int32                   // ticks until it sets out for it
	wary    int32                   // ticks for which it minds that place
	scent   bool                    // has begun to sniff
	waits   int32                   // ticks until it thinks of a walk
	strolls int32                   // ticks until it has walked long enough
	touched int32                   // ticks until it feels who touches it

	heard, coming vibration
	fresh         bool      // out of a file: the first vibration that it feels shows twice
	dulled        int32     // ticks in which it feels no other
	shooter       entity.ID // of the last projectile
	recent        int32     // ticks in which another one of theirs counts in full
}

type wardenMemory struct {
	name string
	left *int32
}

// memories are the times that a warden remembers in the files of the game.
func (x *Warden) memories() [5]wardenMemory {
	return [...]wardenMemory{
		{"minecraft:dig_cooldown", &x.calm}, {"minecraft:sniff_cooldown", &x.sniffed}, {"minecraft:sonic_boom_cooldown", &x.booms},
		{"minecraft:vibration_cooldown", &x.dulled}, {"minecraft:is_emerging", &x.busy[wardenEmerges]},
	}
}

// load is for wardens of files and of commands with data. Without a memory of the last sign of somebody they dig themselves in.
func (x *Warden) load(s *Entities, e *entity.Entity, c *nbt.Compound) {
	m := e.Logic.(*Mob)
	m.mind.target, x.struck, x.foe, x.raves, x.busy[wardenRoars] = 0, 0, 0, false, 0
	x.loadAnger(c)
	x.loadVibration(s, c)
	for _, one := range x.memories() {
		*one.left = number(farmMemory(c, one.name), "ttl", 0)
	}
	if m.Stays && e.Age > 0 {
		x.calm = max(x.calm, 2*perSecond) // files of older versions do not have the memory of those that never vanish
	}
	if x.strange = 0; len(x.Grudges) > 0 {
		x.strange = 2 + s.rand.Int32N(wardenAlien)
	}
}

func (x *Warden) save(s *Entities, c *nbt.Compound) {
	x.saveAnger(s, c)
	x.saveVibration(s, c)
	for _, one := range x.memories() {
		var v *nbt.Compound
		if *one.left > 0 {
			v = nbt.NewCompound().Put("value", nbt.NewCompound()).Put("ttl", int64(*one.left))
		}
		farmRemembers(c, one.name, v)
	}
}

// rereads lets a warden know at once whom it hates, as long as nobody else has changed that.
func (x *Warden) rereads(_ *Entities, fresh nature) {
	f := fresh.(*Warden)
	if !slices.EqualFunc(x.Grudges, f.Grudges, func(a, b wardenGrudge) bool { return a.who == b.who && a.points == b.points }) {
		x.Grudges, x.strange = f.Grudges, f.strange
		x.struck, x.foe, x.raves, x.busy[wardenRoars] = 0, 0, false, 0
	}
	x.unread, x.heard, x.coming = f.unread, f.heard, f.coming
	x.calm, x.sniffed, x.booms, x.dulled, x.busy[wardenEmerges] = f.calm, f.sniffed, f.booms, f.dulled, f.busy[wardenEmerges]
}

// show keeps one low that is partly in the ground. Clients hear of its anger once in a second.
func (x *Warden) show(s *Entities, e *entity.Entity) {
	if x.buried() && e.Body.Pose != s.known.standing {
		edit(e, func(b *entity.Body) { b.Size.Height = wardenLow })
	}
}

func newWarden() *species {
	rises := func(t *thought, x *Warden) bool {
		return x.busy[wardenEmerges] > 0 && x.busy[wardenEmerges] <= wardenEmerging
	}
	k := &species{
		hunts: []goal{wardenHates(1)},
		goals: []goal{
			staysAfloat(0),
			wardenBusy{what: wardenEmerges, lasts: wardenEmerging, sound: "emerge", loud: wardenEmergeLoud, when: rises}.goal(0),
			wardenBusy{what: wardenDigs, lasts: wardenDigging, sound: "dig", loud: wardenDigLoud, when: wardenRetires, done: goesAway}.goal(0),
			wardenBusy{what: wardenRoars, lasts: wardenRoaring, sound: "roar", loud: wardenRoarLoud, late: wardenRoarsLate, when: wardenWarns}.goal(1),
			wardenBooms(2),
			closesIn(3, 1.2, wardenPause, wardenStrikes),
			wardenBusy{what: wardenSniffs, lasts: wardenSniffing, sound: "sniff", loud: wardenSniffLoud, late: wardenSniffLate, when: wardenSeeks}.goal(4),
			wardenListens(5), wardenRoams(6, 0.5),
		},
		costs: path.Plain, act: wardenLives, voice: "warden", loud: wardenVoice, calls: 80, worth: 5, prowls: true,
		nature: func() nature { return &Warden{calm: wardenCalm, waits: wardenSettles} },
	}
	for _, kind := range [...]path.Kind{path.Fire, path.Thorns, path.Snow, path.Lava, path.Water, path.Rail, path.NearFire, path.NearThorns, path.NearWater} {
		k.costs[kind] = 0
	}
	k.spares = func(t *thought, o *entity.Entity) bool { return o.Type == t.e.Type }
	k.loner, k.alert, k.ghasts = true, true, true
	k.born = func(s *Entities, e *entity.Entity, m *Mob, b *birth) {
		x := m.Nature.(*Warden)
		if x.calm = wardenCalm; b.why == Naturally { // a shrieker has called it
			x.busy[wardenEmerges] = wardenEmerging + 1
			s.wardenPoses(e, x)
		}
	}
	k.stays = func(*Mob) bool { return true } // until it digs itself in
	k.wards = func(s *Entities, _ *entity.Entity, m *Mob, h *Hit) bool {
		return m.Nature.(*Warden).buried() && !s.hurtOf(h.Type).ignoresInvulnerable
	}
	k.wounded = func(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
		if h.By == nil {
			return
		}
		x := m.Nature.(*Warden)
		if h.Direct == nil || h.Direct == h.By || between(h.By.Body.Pos, e.Body.Pos) <= wardenClose*wardenClose {
			x.struck = h.By.ID
		}
		s.wardenAngers(e, m, h.By, wardenHurt)
	}
	k.sound = func(m *Mob, sound string) (key.Key, float32, float32) {
		if x := m.Nature.(*Warden); sound == "ambient" {
			switch top := x.top(); {
			case x.buried() || x.busy[wardenRoars] > 0:
				return "", 0, 0
			case top >= wardenAngry:
				sound = "angry"
			case top >= wardenAgitated:
				sound = "agitated"
			}
		}
		return key.Key("minecraft:entity.warden." + sound), wardenVoice, 1
	}
	return k
}

func (x *Warden) pose() string {
	for i, left := range x.busy {
		if left > 0 {
			return wardenPoses[i]
		}
	}
	return "standing"
}

// buried reports whether a warden is partly in the ground.
func (x *Warden) buried() bool { return x.busy[wardenEmerges] > 0 || x.busy[wardenDigs] > 0 }

// notices makes a warden mind a sign of somebody.
func (x *Warden) notices(at geom.Vec3) {
	x.place, x.curious, x.sets = at, true, wardenSetsOut
	x.wary, x.sniffed = wardenWary, wardenSniffGap
}

// wardenNotices is what a sign of somebody does to a warden: it gets angrier, and minds the place when there is nobody whom it is after. by
// may be nil, and at is nil when it minds another place already.
func (s *Entities) wardenNotices(e *entity.Entity, m *Mob, by *entity.Entity, points int32, at *geom.Vec3) {
	x := m.Nature.(*Warden)
	if x.calm = wardenCalm; by != nil && points > 0 {
		s.wardenAngers(e, m, by, points)
		s.wardenHeeds(e, x)
	}
	if at != nil && m.mind.target == 0 && s.roomOf(e).wardenFoe(e, x) == nil {
		x.notices(*at)
	}
}

// wardenBusy is something that a warden does for some ticks.
type wardenBusy struct {
	what  int
	lasts int32
	sound string
	loud  float32
	late  int32 // ticks until one hears it
	when  func(*thought, *Warden) bool
	done  func(s *Entities, e *entity.Entity, m *Mob, d *deed) // may be nil
}

func (w wardenBusy) goal(rank int8) goal {
	sound := key.Key("minecraft:entity.warden." + w.sound)
	return goal{rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		x := t.m.Nature.(*Warden)
		if x.busy[w.what] > 0 && w.what == wardenSniffs { // it has gone on while something else came first
			t.halt()
			return true
		}
		if !w.when(t, x) {
			return false
		}
		t.halt()
		x.busy[w.what] = w.lasts
		return true
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Warden)
		return x.busy[w.what] > 0 && (w.what != wardenRoars || t.wardenRoarsAt(x) != nil)
	}, run: func(t *thought) {
		x := t.m.Nature.(*Warden)
		if w.what == wardenRoars {
			t.lookAtEntity(t.wardenRoarsAt(x), headTurn)
		}
		switch left := x.busy[w.what]; {
		case left == 1 && w.done != nil:
			t.plan(deed{do: w.done})
		case left == w.lasts-w.late:
			t.plan(deed{do: wardenSounds, name: sound, n: w.loud})
		}
	}, end: func(t *thought) {
		x := t.m.Nature.(*Warden)
		if w.what != wardenSniffs {
			x.busy[w.what] = 0
		}
		if w.what == wardenRoars {
			x.foe, x.raves = 0, false
		}
	}}
}

func wardenSounds(s *Entities, e *entity.Entity, _ *Mob, d *deed) { s.play(e, d.name, d.n, 1, true) }

func wardenPosed(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	s.wardenPoses(e, m.Nature.(*Warden))
}

// wardenPoses shows what a warden does. In the ground it is not as high.
func (s *Entities) wardenPoses(e *entity.Entity, x *Warden) {
	if s.poses(e, e.Logic.(*Mob), s.Types.Pose(x.pose())); x.buried() {
		edit(e, func(b *entity.Body) { b.Size.Height = wardenLow })
	}
}

// wardenRetires reports whether a warden digs itself in, not before it is where it goes. Where it swims it cries out and vanishes.
func wardenRetires(t *thought, x *Warden) bool {
	if x.calm >= 0 || x.foe != 0 || t.prey() != nil || t.walking() {
		return false
	}
	if swimming(t) {
		t.plan(deed{do: wardenGivesUp})
		return false
	}
	return t.b.OnGround
}

func wardenGivesUp(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	s.play(e, agitated, 5, 1, true)
	goesAway(s, e, m, d)
}

// wardenRoarsAt returns at whom a warden roars, or nil when there is no reason any more.
func (t *thought) wardenRoarsAt(x *Warden) *entity.Entity {
	if o := t.w.room.ents.ByID(x.foe); alive(o) && wardenMinds(t.e, o) && t.prey() == nil {
		return o
	}
	return nil
}

// wardenWarns reports whether a warden roars at somebody, whom it hunts afterwards.
func wardenWarns(t *thought, x *Warden) bool {
	if x.foe == 0 || t.wardenRoarsAt(x) == nil {
		x.foe = 0
		return false
	}
	x.raves = true
	t.plan(deed{do: wardenAngered, other: x.foe, n: wardenRoared})
	return true
}

// wardenSeeks reports whether a warden sniffs. It does that only while somebody is near.
func wardenSeeks(t *thought, x *Warden) bool {
	if x.sniffed > 0 || x.near == 0 || t.prey() != nil || !t.b.OnGround {
		return false
	}
	x.sniffed, x.scent = wardenSniffGap+t.m.mind.dice.below(wardenSniffGap), true
	return true
}

// wardenSmells takes a warden to the closest being when it has noticed nobody else, and makes it angry when that is very close.
func wardenSmells(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	o := s.roomOf(e).wardenNearest(e)
	if o == nil {
		return
	}
	points := int32(0)
	if math.Hypot(o.Body.Pos.X-e.Body.Pos.X, o.Body.Pos.Z-e.Body.Pos.Z) <= wardenSmellSide && math.Abs(o.Body.Pos.Y-e.Body.Pos.Y) <= wardenSmellUp {
		points = wardenNoticed
	}
	at := &o.Body.Pos
	if m.Nature.(*Warden).wary > 0 {
		at = nil
	}
	s.wardenNotices(e, m, o, points, at)
}

// wardenHeeds lets others hear that a warden has noticed something.
func (s *Entities) wardenHeeds(e *entity.Entity, x *Warden) {
	if left := x.busy[wardenRoars]; left > 0 && left < wardenRoaring { // not in the tick in which it begins to roar
		return
	}
	name := key.Key("minecraft:entity.warden.listening")
	if x.top() >= wardenAgitated {
		name = "minecraft:entity.warden.listening_angry"
	}
	s.play(e, name, wardenHeedLoud, s.voice(), true)
}

// wardenListens takes a warden to where it has noticed somebody. It heads for a random block around that, stops close to it, and tries
// another one while that is not next to the place.
func wardenListens(rank int8) goal {
	goes := func(t *thought, x *Warden) bool {
		at, here := blockAt(x.place), blockAt(t.b.Pos)
		if x.sets > 0 || x.wary <= 0 || !x.curious && touching(at, here) || !t.b.OnGround && !swimming(t) || !t.mayLook() {
			return false
		}
		dice := &t.m.mind.dice
		x.aim = t.w.paths.Ground(geom.BlockPos{X: at.X + dice.spread(1), Y: at.Y, Z: at.Z + dice.spread(1)}, deepest)
		found := t.walk(middle(x.aim), wardenFollows, wardenNear)
		if !t.looked {
			return false
		}
		if x.curious = false; !found && !t.walking() {
			x.sets = wardenSetsOut + dice.below(closesInAgain)
		}
		return t.walking()
	}
	return goal{rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		return t.prey() == nil && goes(t, t.m.Nature.(*Warden))
	}, stay: walking, run: func(t *thought) {
		x := t.m.Nature.(*Warden)
		if x.curious {
			goes(t, x)
		} else if path.Apart(blockAt(t.b.Pos), x.aim) <= wardenNear {
			x.sets = wardenSetsOut
			t.halt()
		}
		t.lookAt(x.place, headTurn)
	}, end: halts}
}

// touching reports whether two blocks are the same or neighbors, also across a corner.
func touching(p, q geom.BlockPos) bool {
	return max(p.X-q.X, q.X-p.X) <= 1 && max(p.Y-q.Y, q.Y-p.Y) <= 1 && max(p.Z-q.Z, q.Z-p.Z) <= 1
}

// wardenRoams takes a warden somewhere while nobody is near. It thinks of that whenever a pause is over that also goes on while it walks.
func wardenRoams(rank int8, pace float64) goal {
	return goal{name: "water_avoiding_random_stroll", rank: rank, uses: walks, begin: func(t *thought) bool {
		x, dice := t.m.Nature.(*Warden), &t.m.mind.dice
		if x.waits > 0 || x.wary > 0 || x.near != 0 || x.foe != 0 || t.prey() != nil || !t.mayLook() {
			return false
		}
		share := wardenWalks
		if t.e.Age <= wardenSettles {
			share = wardenFirst
		}
		if dice.share() < share {
			if to, ok := t.spot(10, 7, nil, true); ok {
				if t.walk(to, pace, 0); t.looked && t.walking() {
					x.strolls = wardenStrolls + dice.below(wardenStrolls*2/3+1)
					return true
				}
			}
		}
		x.waits = wardenRest + dice.below(wardenRest+1)
		return false
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Warden)
		return t.walking() && x.wary <= 0 && x.strolls > 0
	}, end: halts}
}

const pushKeeps = 0.6 // share of its speed that a being keeps when it pushes somebody with a blow

const (
	closesInAfter = 3  // ticks
	closesInAgain = 40 // up to so many more ticks after it has given up its way
)

// closesIn makes a being run to its target after a moment, and stand still where it can hit it.
func closesIn(rank int8, pace float64, pause int32, hit func(*Entities, *entity.Entity, *Mob, *deed)) goal {
	return goal{name: "melee_attack", rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		t.m.mind.retry, t.m.mind.gave = closesInAfter+1, false
		return t.prey() != nil
	}, stay: func(t *thought) bool { return t.prey() != nil }, run: func(t *thought) {
		m, o := &t.m.mind, t.prey()
		m.rest = max(m.rest-1, 0)
		if t.lookAtEntity(o, headTurn); !t.reaches(o) || !t.sees(o) {
			switch {
			case t.walking() && between(o.Body.Pos, m.goal) < 1:
				m.retry = closesInAfter // it goes to the end, and rests there when that is not close enough
			case m.gave:
				m.gave, m.retry = false, closesInAfter+m.dice.below(closesInAgain)
			case t.b.OnGround || swimming(t):
				t.runsUp(o, pace)
			default:
				m.retry--
			}
			return
		}
		if t.walking() { // its legs stop a tick later
			t.follow()
			t.halt()
		}
		if m.rest == 0 {
			m.rest = pause
			if t.plan(deed{do: hit, other: o.ID}); t.m.Value(t.w.s.known.attackPush) > 0 {
				t.b.Vel.X, t.b.Vel.Z = t.b.Vel.X*pushKeeps, t.b.Vel.Z*pushKeeps
			}
		}
	}, end: halts}
}

// runsUp is chase for those that rest between two ways, and longer when the target is far away or no way leads there.
func (t *thought) runsUp(o *entity.Entity, pace float64) {
	m := &t.m.mind
	if m.retry--; m.retry > 0 || !t.mayLook() {
		return
	}
	m.retry = 2 + m.dice.below(4)
	if far := between(o.Body.Pos, t.b.Pos); far > 32*32 {
		m.retry += 5
	} else if far > 16*16 {
		m.retry += 2
	}
	t.after = o.ID
	found := t.walk(o.Body.Pos, pace, 0)
	if t.after = 0; found {
		m.failed = 0
		return
	}
	m.failed = min(m.failed+1, mostFailed)
	m.retry += 7 * m.failed
}

// wardenStrikes is a blow that also takes the shield away it is caught with.
func wardenStrikes(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x := m.Nature.(*Warden)
	x.booms = sonicPause
	s.emit(e, "START_ATTACKING")
	s.play(e, "minecraft:entity.warden.attack_impact", wardenBlowLoud, s.voice(), true)
	p, _ := s.playerOf(s.roomOf(e).ents.ByID(d.other))
	if p == nil || !p.Blocking() {
		strikes(s, e, m, d)
		return
	}
	shield := p.using.st
	p.lastHurt = max(p.lastHurt, math.SmallestNonzeroFloat32) // it is 0 only after a shield has caught something
	if strikes(s, e, m, d); alive(p.Entity) && p.lastHurt == 0 {
		s.SetCooldown(p, s.groupOf(shield), wardenShield)
		s.StopUsing(p)
		s.play(p.Entity, "minecraft:item.shield.break", 0.8, 0.8+s.rand.Float32()*0.4, true)
	}
}

// wardenLives is what goes on in a warden whatever it does.
func wardenLives(t *thought) {
	x := t.m.Nature.(*Warden)
	x.calm, x.booms, x.dulled, x.recent = x.calm-1, x.booms-1, x.dulled-1, x.recent-1
	x.sniffed, x.wary, x.waits, x.sulks = x.sniffed-1, x.wary-1, x.waits-1, x.sulks-1
	x.sets, x.strolls = x.sets-1, x.strolls-1
	if x.waits <= 0 && t.walking() {
		x.waits = wardenRest + t.m.mind.dice.below(wardenRest+1)
	}
	if t.prey() != nil {
		x.calm, x.foe, x.struck = wardenCalm, 0, 0
	} else if x.hunted = 0; x.foe == 0 && x.sulks <= 0 && x.strange == 0 && !x.buried() {
		if o := t.w.room.wardenFoe(t.e, x); o != nil {
			x.foe = o.ID
		}
	}
	if x.coming.on {
		if x.coming.ticks--; x.coming.ticks <= 0 {
			t.plan(deed{do: vibrated})
		}
	}
	if x.scent && x.busy[wardenSniffs] == 0 {
		x.scent = false
		t.plan(deed{do: wardenSmells})
	}
	if t.b.Pose != t.w.s.Types.Pose(x.pose()) {
		t.plan(deed{do: wardenPosed})
	}
	for i := range x.busy {
		x.busy[i] = max(x.busy[i]-1, 0)
	}
	if t.wardenLost(x) {
		t.plan(deed{do: wardenForgets})
	}
	if x.strange > 1 {
		x.strange--
	}
	if (t.e.Age+1)%perSecond == 0 { // the first tick of a being is number 0
		if x.strange == 1 {
			x.strange = 0
		}
		if t.m.Stays {
			x.calm = wardenCalm
		}
		t.plan(deed{do: wardenCools})
	}
	beat := t.e.Age + int32(t.e.ID)
	if beat%perSecond == 0 {
		x.near = 0
		if o := t.w.room.wardenNearest(t.e); o != nil {
			x.near = o.ID
		}
	}
	if x.touched--; x.touched <= 0 && !x.buried() {
		t.w.room.ents.Around(t.b.Box(), func(o *entity.Entity) bool {
			if o != t.e && wardenMinds(t.e, o) {
				x.touched = perSecond
				t.plan(deed{do: wardenTouched, other: o.ID})
			}
			return true
		})
	}
	if beat%wardenDark == 0 {
		t.plan(deed{do: wardenBlinds})
	}
	if x.heard.on {
		t.plan(deed{do: vibrates})
	}
}

func wardenTouched(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	if o := s.roomOf(e).ents.ByID(d.other); alive(o) && wardenMinds(e, o) {
		s.wardenNotices(e, m, o, wardenNoticed, &o.Body.Pos)
	}
}

// wardenBlinds lets darkness fall over the players around a warden.
func wardenBlinds(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	r, side := s.roomOf(e), s.team(e)
	dark := Effect{ID: s.data.ID(effectTypes, darkness), Ticks: gloomTicks}
	for _, p := range slices.Clone(r.players) {
		if s.still(r, e, m) && s.in(r, p.Entity) && wardenMinds(e, p.Entity) && between(p.Body.Pos, e.Body.Pos) <= wardenDarkens*wardenDarkens &&
			(side == "" || s.team(p.Entity) != side) {
			s.AddEffect(p.Entity, dark, ByWarden, e)
		}
	}
}

// deep adds the monsters of the deep dark and of the pale garden.
func deep() batch {
	return batch{
		kinds: map[string]*species{"Warden": newWarden(), "Creaking": creaking()},
		alters: func(s *Entities, kinds map[string]*species) {
			kinds["Warden"].ghasts = s.data.Version.Data != wardenRoarsOn
		},
	}
}
